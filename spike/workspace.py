#!/usr/bin/env python3
"""Workspaces: one folder tree per business, one revision-tracked copy per job.

This is the thing that stands in for the virtual machine we don't have.

    <KNOCKBOT_HOME>/workspaces/
        <project>/                 one business
            shared/                files agents on this project hand each other
            agents/<agent>/        one agent's own scratch space
            jobs/<task-id>/        one job's working copy - a git repo

Two rules, and they are the whole point:

  1. An agent resolves paths against ITS project. A path that climbs out is
     refused, not clamped - a silent clamp turns a bug into a wrong answer.
  2. Every job is a git repo. Work is committed as it goes, so a change can be
     read as a diff and thrown away as a reset.

What this does NOT do: undo a sent email. Files only. The approval gate is the
only thing in front of the one-way doors.

    python3 workspace.py selftest
    python3 workspace.py tree
"""

import os
import shutil
import subprocess
import sys

from paths import HOME, WORKSPACES  # noqa: F401

GIT_ID = ["-c", "user.name=KnockBot", "-c", "user.email=knockbot@localhost"]


class OutsideWorkspace(Exception):
    """An agent tried to reach outside its own project."""


def git(repo, *args, check=True):
    return subprocess.run(["git", *GIT_ID, "-C", repo, *args],
                          capture_output=True, text=True, check=check)


# --------------------------------------------------------------------------
# the folder tree
# --------------------------------------------------------------------------


def project_root(project):
    path = os.path.join(WORKSPACES, project)
    os.makedirs(os.path.join(path, "shared"), exist_ok=True)
    os.makedirs(os.path.join(path, "agents"), exist_ok=True)
    os.makedirs(os.path.join(path, "jobs"), exist_ok=True)
    return path


def agent_home(project, agent):
    path = os.path.join(project_root(project), "agents", agent)
    os.makedirs(path, exist_ok=True)
    return path


def shared(project):
    return os.path.join(project_root(project), "shared")


def resolve(project, relative):
    """Turn an agent-supplied path into a real one, or refuse it.

    Refuses anything that climbs out of the project, follows a symlink out of
    it, or arrives already absolute.
    """
    root = os.path.realpath(project_root(project))
    if os.path.isabs(relative):
        raise OutsideWorkspace(f"absolute paths are not allowed: {relative}")
    target = os.path.realpath(os.path.join(root, relative))
    if target != root and not target.startswith(root + os.sep):
        raise OutsideWorkspace(f"{relative!r} resolves outside {project}'s workspace")
    return target


# --------------------------------------------------------------------------
# job working copies
# --------------------------------------------------------------------------


def job_workspace(project, task_id, brief=""):
    """Create (or return) a job's working copy. A git repo from the first second."""
    path = os.path.join(project_root(project), "jobs", task_id)
    if os.path.isdir(os.path.join(path, ".git")):
        return path
    os.makedirs(path, exist_ok=True)
    git(path, "init", "-q", "-b", "main")
    with open(os.path.join(path, "BRIEF.md"), "w") as fh:
        fh.write(brief or f"# {task_id}\n\nNo brief was given.\n")
    git(path, "add", "-A")
    git(path, "commit", "-q", "-m", f"Job {task_id} opened")
    return path


def snapshot(job, message):
    """Commit whatever the agent has done. Returns the commit, or None if nothing changed."""
    git(job, "add", "-A")
    if not git(job, "status", "--porcelain").stdout.strip():
        # nothing staged and nothing changed
        if not git(job, "diff", "--cached", "--name-only").stdout.strip():
            return None
    git(job, "commit", "-q", "-m", message)
    return git(job, "rev-parse", "--short", "HEAD").stdout.strip()


def changes(job):
    """What the agent has changed since the last commit - the gate's diff."""
    git(job, "add", "-A")
    stat = git(job, "diff", "--cached", "--stat").stdout.strip()
    return stat or "(nothing changed)"


def history(job):
    return git(job, "log", "--oneline").stdout.strip()


def discard(job):
    """Throw the uncommitted work away. The cheap version of deleting a VM."""
    git(job, "reset", "-q", "--hard")
    git(job, "clean", "-qfd")


def revert_to(job, commit):
    git(job, "reset", "-q", "--hard", commit)


def tree():
    if not os.path.isdir(WORKSPACES):
        return f"{WORKSPACES} does not exist yet"
    out = [WORKSPACES]
    for project in sorted(os.listdir(WORKSPACES)):
        out.append(f"  {project}/")
        proot = os.path.join(WORKSPACES, project)
        for part in ("shared", "agents", "jobs"):
            sub = os.path.join(proot, part)
            if not os.path.isdir(sub):
                continue
            entries = sorted(os.listdir(sub))
            out.append(f"    {part}/  ({len(entries)})")
            for e in entries[:8]:
                out.append(f"      {e}")
    return "\n".join(out)


# --------------------------------------------------------------------------


def selftest():
    global WORKSPACES
    import tempfile
    fails = 0

    def check(label, cond, detail=""):
        nonlocal fails
        print(f"{'PASS' if cond else 'FAIL'}  {label}{'  ' + detail if detail else ''}")
        if not cond:
            fails += 1

    with tempfile.TemporaryDirectory() as tmp:
        WORKSPACES = os.path.join(tmp, "workspaces")

        root = project_root("Boxwood")
        check("project tree created",
              all(os.path.isdir(os.path.join(root, d)) for d in ("shared", "agents", "jobs")))

        home = agent_home("Boxwood", "ledger")
        check("agent gets its own folder inside the project", home.startswith(root))

        # containment
        ok = resolve("Boxwood", "shared/october.csv")
        check("a normal path resolves inside the project", ok.startswith(os.path.realpath(root)))
        for bad in ("../vela/shared/secret.csv", "../../etc/passwd", "/etc/passwd"):
            try:
                resolve("Boxwood", bad)
                check(f"refuses {bad}", False, "it was allowed")
            except OutsideWorkspace:
                check(f"refuses {bad}", True)

        # symlink escape
        outside = os.path.join(tmp, "outside")
        os.makedirs(outside, exist_ok=True)
        os.symlink(outside, os.path.join(root, "shared", "escape"))
        try:
            resolve("Boxwood", "shared/escape/loot.txt")
            check("refuses a symlink pointing out of the project", False, "it was allowed")
        except OutsideWorkspace:
            check("refuses a symlink pointing out of the project", True)

        # a project cannot see another project's files
        project_root("vela")
        try:
            resolve("vela", "../Boxwood/shared/october.csv")
            check("one business cannot reach another's workspace", False, "it was allowed")
        except OutsideWorkspace:
            check("one business cannot reach another's workspace", True)

        # job working copies
        job = job_workspace("Boxwood", "t0001", "# Chase invoices\n\nDrafts only.\n")
        check("job workspace is a git repo", os.path.isdir(os.path.join(job, ".git")))
        check("the brief is committed", "BRIEF.md" in git(job, "ls-files").stdout)

        with open(os.path.join(job, "draft.md"), "w") as fh:
            fh.write("Dear customer,\n")
        check("uncommitted work shows as a diff", "draft.md" in changes(job), changes(job))

        sha = snapshot(job, "Agent drafted a reply")
        check("work commits", bool(sha), str(sha))
        check("history reads back", "Agent drafted a reply" in history(job))

        with open(os.path.join(job, "draft.md"), "a") as fh:
            fh.write("...oops\n")
        discard(job)
        check("discard throws away uncommitted work",
              open(os.path.join(job, "draft.md")).read() == "Dear customer,\n")

        revert_to(job, "HEAD~1")
        check("a bad commit can be rolled back",
              not os.path.exists(os.path.join(job, "draft.md")))

        again = job_workspace("Boxwood", "t0001")
        check("reopening a job returns the same copy, not a fresh one", again == job)

    print(f"\n{'ALL PASS' if not fails else str(fails) + ' FAILURE(S)'}")
    return 1 if fails else 0


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "tree"
    if cmd == "selftest":
        sys.exit(selftest())
    elif cmd == "tree":
        print(tree())
    else:
        sys.exit(f"unknown command {cmd!r} - try selftest or tree")
