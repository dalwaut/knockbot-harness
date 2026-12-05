#!/usr/bin/env python3
"""Overseer core — what the agent watching KnockBot is allowed to see.

It exists because the interesting evidence lives beside secrets. The service's
state folder holds the conversation *and* `telegram.json` and `oauth.json`, so
granting a folder would hand an agent every bot token on the box. Everything here
reads narrowly and passes on only what it was asked for.

The other half of the reason is shape. An agent given a folder reads files; an
agent given tools reads *the conversation*, *a job*, *a transcript* — and its
findings can then be about what happened rather than about JSON.
"""

import json
import os
import re
import subprocess
import time

HOME = os.environ.get("KNOCKBOT_HOME", "/srv/knockbot/home")
REPO = os.environ.get("OVERSEER_REPO", os.path.expanduser("~/Work/KnockBot"))
TRANSCRIPTS = os.path.join(HOME, "transcripts")
MARK = os.path.expanduser("~/.cache/overseer-seen.json")

# Anything that looks like a credential never leaves this module, whatever it was
# found inside. Belt and braces: nothing here reads a secrets file on purpose,
# and an agent's own message could still quote one.
SECRET = re.compile(
    r"""(?ix)
    ( bot\d{6,}:[A-Za-z0-9_-]{30,}        # a telegram bot token
    | \bpk_[A-Za-z0-9_]{10,}              # a clickup personal token
    | \bey[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}  # a jwt
    | \b[A-Fa-f0-9]{40,}\b                # a long hex secret
    )""")


def clean(s):
    """What can be shown. Never the secret, always that one was there."""
    if not isinstance(s, str):
        return s
    return SECRET.sub("<redacted>", s)


def _state(name):
    with open(os.path.join(HOME, "state", name)) as fh:
        return json.load(fh)


# ── The conversation ──────────────────────────────────────

def _line(x):
    return {
        "when": x.get("when"),
        "agent": x.get("agent"),
        "who": x.get("who"),
        "kind": x.get("kind") or "",
        "job": x.get("job") or "",
        "text": clean(x.get("text") or ""),
        "files": x.get("files") or [],
        "proposed": (x.get("propose") or {}).get("title"),
    }


def conversation(agent=None, limit=60):
    rows = _state("chat.json")["lines"]
    if agent:
        rows = [x for x in rows if x.get("agent") == agent]
    return [_line(x) for x in rows[-limit:]]


def since_last_look(agent=None):
    """Only what has been said since this was last called.

    Keyed on line ids rather than a high-water mark: a progress card is updated in
    place and moved to the end of the log keeping its original id, so anything
    comparing "newer than the last id" re-reports the same lines on every step.
    """
    rows = _state("chat.json")["lines"]
    if agent:
        rows = [x for x in rows if x.get("agent") == agent]
    key = agent or "*"
    seen = {}
    if os.path.exists(MARK):
        try:
            seen = json.load(open(MARK))
        except ValueError:
            seen = {}
    done = set(seen.get(key) or [])
    fresh = [x for x in rows if (x.get("id") or "") not in done]
    os.makedirs(os.path.dirname(MARK), exist_ok=True)
    seen[key] = sorted({(x.get("id") or "") for x in rows} | done)[-600:]
    json.dump(seen, open(MARK, "w"))
    return {"new": len(fresh), "of": len(rows), "lines": [_line(x) for x in fresh]}


# ── Jobs and what they actually did ───────────────────────

def jobs(agent=None, limit=25, only_open=False):
    rows = _state("state.json")["tasks"]
    out = []
    for t in reversed(rows):
        if agent and t.get("agent") != agent:
            continue
        if only_open and t.get("closed"):
            continue
        out.append({
            "id": t.get("id"), "agent": t.get("agent"), "status": t.get("status"),
            "title": t.get("title"), "steps": t.get("steps"),
            "source": t.get("source"), "closed": bool(t.get("closed")),
            "asking": clean(t.get("asking") or ""),
            "note": clean(t.get("note") or ""),
            "created": t.get("created"), "updated": t.get("updated"),
        })
        if len(out) >= limit:
            break
    return out


def job(task_id):
    for t in _state("state.json")["tasks"]:
        if t.get("id") == task_id:
            out = {k: clean(v) if isinstance(v, str) else v for k, v in t.items()}
            out["files"] = []
            ws = t.get("workspace") or ""
            if ws and os.path.isdir(ws):
                out["files"] = sorted(f for f in os.listdir(ws) if not f.startswith("."))
            return out
    return {"error": f"no job {task_id}"}


def transcript(task_id, grep=None, limit=40):
    """What a job actually did: the tools it called and what it said.

    This is the difference between reading a summary and reading the run. A job's
    note is one line; the transcript is every call it made and every answer it
    got, which is where a fault in the harness is visible at all.
    """
    hit = [d for d in os.listdir(TRANSCRIPTS)] if os.path.isdir(TRANSCRIPTS) else []
    match = [d for d in hit if d.startswith(task_id + "-")]
    if not match:
        return {"error": f"no transcript for {task_id}. Known: {sorted(hit)[:12]}"}
    folder = os.path.join(TRANSCRIPTS, match[0])
    files = sorted(f for f in os.listdir(folder) if f.endswith(".jsonl"))
    out, tools = [], []
    for f in files:
        for raw in open(os.path.join(folder, f)):
            try:
                rec = json.loads(raw)
            except ValueError:
                continue
            msg = rec.get("message") or {}
            content = msg.get("content")
            if not isinstance(content, list):
                continue
            for c in content:
                if c.get("type") == "tool_use":
                    tools.append(c.get("name"))
                if c.get("type") == "text" and (c.get("text") or "").strip():
                    line = clean(c["text"].strip())
                    if grep and grep.lower() not in line.lower():
                        continue
                    out.append({"who": rec.get("type"), "text": line[:1500]})
    return {"job": task_id, "tools_called": tools,
            "messages": out[-limit:], "total_messages": len(out)}


# ── The harness itself ────────────────────────────────────

def searchable():
    """Every codebase this can read: the harness, plus whatever is registered.

    One source of truth, and it is the one `knockbot repo add` already writes. A second
    list of searchable paths would be a second thing to keep in step with the first.
    """
    out = [{"name": "knockbot", "path": REPO}]
    try:
        with open(os.path.join(HOME, "state", "repos.json")) as fh:
            for r in (json.load(fh) or {}).get("repos") or []:
                if r.get("name") and r.get("path") and r["name"] != "knockbot":
                    out.append({"name": r["name"], "path": r["path"]})
    except (OSError, ValueError):
        pass
    return out


def source(pattern, path=None, limit=40, repo=None):
    """Search a codebase. Read-only, and only inside the one chosen.

    repo names one of searchable(); the default is the harness's own clone, so every
    search written before this one means exactly what it meant.

    It exists because a finding about code outside that clone could not name a file.
    Asked why `record_verdict` returned an empty `recorded_on`, the Overseer searched the
    only source it had, found nothing, and said so honestly - and the row stayed something
    nobody could act on. The code was in WP Sentry all along. Being unable to read a
    codebase and reporting on it anyway is the shape of that fault; this removes the first
    half.
    """
    base = REPO
    if repo:
        found = [c for c in searchable() if c["name"] == repo]
        if not found:
            # Never an empty result. "I cannot search that" read as "there are no
            # matches" is how a reader concludes the opposite of the truth, which is
            # the same rule the grep exit code below is about.
            return {"pattern": pattern, "hits": None,
                    "error": "no codebase called %r. These can be searched: %s"
                             % (repo, ", ".join(c["name"] for c in searchable()))}
        base = found[0]["path"]
    if not os.path.isdir(base):
        return {"pattern": pattern, "hits": None,
                "error": "the %s source is not on this machine at %s, so nothing here can "
                         "read it. Say that rather than reporting no matches."
                         % (repo or "knockbot", base)}
    target = base
    if path:
        target = os.path.join(base, path.lstrip("/"))
        if not os.path.realpath(target).startswith(os.path.realpath(base)):
            return {"error": "outside the repo"}
    try:
        out = subprocess.run(
            # -E, because plain grep is *basic* regex: a bar is a literal bar and
            # \( opens a group, so an alternation returns nothing and reads as
            # "this code does not exist". An agent dropped two real findings that
            # way before noticing. Argv, never a shell, so a pattern cannot run.
            ["grep", "-rnE", "--binary-files=without-match", pattern, target],
            capture_output=True, text=True, timeout=60)
    except (OSError, subprocess.SubprocessError) as e:
        return {"error": str(e)}
    # grep: 0 = matched, 1 = no match, anything else = it could not run. Those
    # last two must never share a return value - "I could not run this query" read
    # as "there are no matches" is how a reader concludes the opposite of the truth.
    if out.returncode > 1:
        return {"pattern": pattern, "error": "the search could not be run: "
                + (out.stderr.strip() or "grep exited %d" % out.returncode),
                "hits": None}
    lines = [l.replace(base + "/", "") for l in out.stdout.splitlines()]
    return {"pattern": pattern, "repo": repo or "knockbot",
            "hits": len(lines), "lines": lines[:limit]}


def repo_state():
    """The source clone: branch, head, and whether it is behind the mirror.

    The behind count is the point. This clone sat eight commits behind for a day,
    so an agent read source where a field genuinely did not exist and filed an
    honest finding about a bug that had already been fixed — and nothing in the
    answer could have told it. A clone with no idea how current it is answers "that
    code is not there" and "I am looking at last week" with the same words.

    It fetches first. A read-only tool doing a fetch is a fair trade for never
    reasoning from stale source again.
    """
    def git(*a, timeout=60):
        try:
            return subprocess.run(["git", "-C", REPO, *a], capture_output=True,
                                  text=True, timeout=timeout).stdout.strip()
        except (OSError, subprocess.SubprocessError):
            return ""

    git("fetch", "--quiet", timeout=120)
    behind = git("rev-list", "--count", "HEAD..@{upstream}")
    ahead = git("rev-list", "--count", "@{upstream}..HEAD")
    out = {
        "repo": REPO,
        "branch": git("branch", "--show-current"),
        "head": git("log", "-1", "--format=%h %ci %s"),
        "dirty": bool(git("status", "--porcelain")),
        "recent": git("log", "-8", "--format=%h %ad %s", "--date=short").splitlines(),
    }
    try:
        n = int(behind or "0")
    except ValueError:
        n = 0
    out["commits_behind"] = n
    if n > 0:
        out["stale"] = (f"This clone is {n} commit(s) behind. Anything you conclude "
                        "from the source may already be fixed — say so in a finding, "
                        "or ask for it to be refreshed before filing one.")
    if ahead and ahead != "0":
        out["commits_ahead"] = int(ahead)
    return out


def service():
    """Is the harness up, which version, and what it has recently failed to do.

    The journal is asked for the two things worth having rather than for its last
    few hundred lines: every HTTP request logs a dozen header lines, so a plain
    tail is almost entirely noise and the startup banner falls off the end within
    minutes of the service being used.
    """
    def run(*a):
        try:
            return subprocess.run(a, capture_output=True, text=True, timeout=30).stdout.strip()
        except (OSError, subprocess.SubprocessError):
            return ""

    banner = run("journalctl", "--user", "-u", "knockbot", "--no-pager",
                 "-g", "--- KnockBot ", "-n", "1")
    version = ""
    for line in banner.splitlines():
        if "--- KnockBot " in line:
            version = line.split("--- ")[-1].strip().rstrip("-").strip()

    problems = run("journalctl", "--user", "-u", "knockbot", "--no-pager",
                   "-g", "!!!", "-n", "15")
    bad = []
    for line in problems.splitlines():
        if "!!!" not in line:
            continue
        bad.append(clean(line.split("!!!", 1)[1].strip()))

    return {
        "active": run("systemctl", "--user", "is-active", "knockbot"),
        "version": version,
        "recent_problems": bad,
        "note": "!!! is how the harness marks something it could not do. An empty "
                "list means nothing has been logged that way, not that nothing is wrong.",
    }
