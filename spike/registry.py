#!/usr/bin/env python3
"""The capability registry: one list of skills and connections, granted per agent.

Import a thing once, then decide which agents may use it. Two switches decide
whether an agent can actually use a capability:

    global enabled   - the kill switch. Off = nobody uses it, no matter what
    agent grant      - this agent may use it

effective = enabled AND granted AND project matches

That is the whole model: a table and a join. It is also where credential scoping
and approval boundaries live, which is why it is worth having before there are
agents to retrofit.

    python3 registry.py list
    python3 registry.py show gmail
    python3 registry.py disable gmail            # kill switch, all agents
    python3 registry.py grant ledger gmail
    python3 registry.py revoke ledger gmail
    python3 registry.py effective ledger
    python3 registry.py add --id xero --kind connection --name Xero \
        --summary "Accounting" --approval required --credential "pass: knockbot/xero"
    python3 registry.py selftest
"""

import argparse
import datetime
import json
import os
import sys

from paths import DATA, REGISTRY_PATH, STATE_PATH  # noqa: F401

KINDS = ("skill", "connection")
# none     - the agent may just do it
# required - stops at the approval gate every time
# never    - a human does this, always. Passwords, 2FA, CAPTCHAs.
APPROVALS = ("none", "required", "never")

SEED_REGISTRY = {
    "capabilities": [
        {"id": "gmail", "kind": "connection", "name": "Gmail",
         "summary": "Read, search, label and draft email.",
         "enabled": True, "approval": "required",
         "credential": "pass: knockbot/<project>/gmail-oauth", "projects": []},
        {"id": "google-drive", "kind": "connection", "name": "Google Drive",
         "summary": "Read and write files in Drive.",
         "enabled": True, "approval": "required",
         "credential": "pass: knockbot/<project>/google-oauth", "projects": []},
        {"id": "clickup", "kind": "connection", "name": "ClickUp",
         "summary": "Tasks and lists.",
         "enabled": True, "approval": "required",
         "credential": "pass: knockbot/clickup-token", "projects": []},
        {"id": "wordpress", "kind": "connection", "name": "WordPress",
         "summary": "Read and publish posts and pages.",
         "enabled": True, "approval": "required",
         "credential": "pass: knockbot/<project>/wp-app-password",
         "projects": ["vela"]},
        {"id": "ga4", "kind": "connection", "name": "Google Analytics 4",
         "summary": "Read traffic and conversion data. Read-only by nature.",
         "enabled": True, "approval": "none",
         "credential": "pass: knockbot/<project>/ga4-service-account",
         "projects": []},
        {"id": "telegram", "kind": "connection", "name": "Telegram",
         "summary": "The live channel to Dale.",
         "enabled": True, "approval": "none",
         "credential": "pass: knockbot/telegram-bot-token", "projects": []},
        {"id": "bank-export", "kind": "connection", "name": "Bank export folder",
         "summary": "Read-only folder of downloaded statements.",
         "enabled": True, "approval": "none",
         "credential": "local path, no credential", "projects": ["boxwood"]},

        {"id": "draft-email", "kind": "skill", "name": "Draft an email",
         "summary": "Write a reply in Dale's voice. Never sends.",
         "enabled": True, "approval": "none", "credential": None, "projects": []},
        {"id": "send-email", "kind": "skill", "name": "Send an email",
         "summary": "Actually sends a drafted email.",
         "enabled": True, "approval": "required", "credential": None, "projects": []},
        {"id": "reconcile-invoices", "kind": "skill", "name": "Reconcile invoices",
         "summary": "Match invoices against the bank export and flag what doesn't.",
         "enabled": True, "approval": "none", "credential": None,
         "projects": ["boxwood"]},
        {"id": "weekly-traffic-summary", "kind": "skill", "name": "Weekly traffic summary",
         "summary": "Summarise the week's numbers with links to the source.",
         "enabled": True, "approval": "none", "credential": None, "projects": []},
        {"id": "publish-post", "kind": "skill", "name": "Publish a post",
         "summary": "Puts an article live on the site.",
         "enabled": True, "approval": "required", "credential": None,
         "projects": ["vela"]},
        {"id": "solve-captcha", "kind": "skill", "name": "Sign-in challenges",
         "summary": "Passwords, 2FA codes and CAPTCHAs.",
         "enabled": True, "approval": "never", "credential": None, "projects": []},
    ]
}

SEED_GRANTS = {
    "ledger": ["bank-export", "reconcile-invoices", "draft-email", "gmail"],
    "inbox": ["gmail", "draft-email", "telegram"],
    "analytics": ["ga4", "weekly-traffic-summary"],
}


# --------------------------------------------------------------------------


def load(path, default):
    try:
        with open(path) as fh:
            return json.load(fh)
    except (OSError, ValueError):
        return json.loads(json.dumps(default))


def save(path, obj):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "w") as fh:
        json.dump(obj, fh, indent=2)
    os.replace(tmp, path)


def load_registry():
    return load(REGISTRY_PATH, SEED_REGISTRY)


def save_registry(reg):
    save(REGISTRY_PATH, reg)


def load_state():
    state = load(STATE_PATH, {"agents": [], "tasks": []})
    for agent in state.get("agents", []):
        agent.setdefault("grants", SEED_GRANTS.get(agent["id"], []))
    return state


def save_state(state):
    save(STATE_PATH, state)


def find(reg, cap_id):
    for cap in reg["capabilities"]:
        if cap["id"] == cap_id:
            return cap
    return None


def find_agent(state, agent_id):
    for agent in state["agents"]:
        if agent["id"] == agent_id:
            return agent
    return None


def effective(agent, reg):
    """What this agent can actually use, and why anything else can't be used.

    Returns (usable, blocked) where blocked is a list of (capability, reason).
    """
    usable, blocked = [], []
    for cap_id in agent.get("grants", []):
        cap = find(reg, cap_id)
        if cap is None:
            blocked.append(({"id": cap_id, "name": cap_id}, "not in the registry"))
        elif not cap.get("enabled", True):
            blocked.append((cap, "globally disabled"))
        elif cap.get("projects") and agent.get("project") not in cap["projects"]:
            blocked.append((cap, f"scoped to {', '.join(cap['projects'])}"))
        else:
            usable.append(cap)
    return usable, blocked


def summarise_for_agent(agent, reg):
    """One-line-per-kind summary, used by the list_agents MCP tool."""
    usable, _ = effective(agent, reg)
    out = {}
    for kind in KINDS:
        ids = [c["id"] for c in usable if c["kind"] == kind]
        out[kind] = ids
    gated = [c["id"] for c in usable if c.get("approval") == "required"]
    human_only = [c["id"] for c in usable if c.get("approval") == "never"]
    out["needs_approval"] = gated
    out["human_only"] = human_only
    return out


def credentials_for(agent, reg):
    """Where each credential this agent may use lives. Locations, never values.

    An agent gets a credential only if the capability is enabled, granted to it,
    and in its project. Nothing else is visible to it - that is the whole point
    of per-agent grants.
    """
    usable, _ = effective(agent, reg)
    return {c["id"]: c["credential"] for c in usable
            if c["kind"] == "connection" and c.get("credential")}


def resolve_secret(location):
    """Turn a location into the actual secret, at the moment it is needed.

    Supported: env:NAME, file:/path, pass:entry. Anything else returns None -
    including plain prose like "local path, no credential", which is deliberate.

    The value is returned, never logged and never written anywhere.
    """
    if not location or ":" not in location:
        return None
    scheme, _, rest = location.partition(":")
    rest = rest.strip()
    if scheme == "env":
        return os.environ.get(rest)
    if scheme == "file":
        try:
            with open(os.path.expanduser(rest)) as fh:
                return fh.read().strip()
        except OSError:
            return None
    if scheme == "pass":
        import subprocess
        try:
            out = subprocess.run(["pass", "show", rest], capture_output=True,
                                 text=True, timeout=15)
            return out.stdout.splitlines()[0] if out.returncode == 0 and out.stdout else None
        except (OSError, subprocess.SubprocessError):
            return None
    return None


def redact(value):
    """For logs. Never print a secret, even a broken one."""
    if not value:
        return "<none>"
    return f"<{len(value)} chars>"


# --------------------------------------------------------------------------
# CLI
# --------------------------------------------------------------------------


def cmd_list(args):
    reg = load_registry()
    state = load_state()
    grants = {}
    for agent in state["agents"]:
        for cap_id in agent.get("grants", []):
            grants.setdefault(cap_id, []).append(agent["id"])

    rows = [c for c in reg["capabilities"] if not args.kind or c["kind"] == args.kind]
    if not rows:
        print("nothing in the registry")
        return
    width = max(len(c["id"]) for c in rows)
    print(f"{'ID'.ljust(width)}  KIND        ON   APPROVAL  AGENTS")
    print("-" * (width + 42))
    for cap in sorted(rows, key=lambda c: (c["kind"], c["id"])):
        who = ",".join(grants.get(cap["id"], [])) or "-"
        print(f"{cap['id'].ljust(width)}  {cap['kind']:<10}  "
              f"{'yes' if cap.get('enabled', True) else 'NO ':<3}  "
              f"{cap.get('approval', 'none'):<8}  {who}")


def cmd_show(args):
    reg = load_registry()
    cap = find(reg, args.id)
    if not cap:
        sys.exit(f"no capability {args.id!r}")
    print(json.dumps(cap, indent=2))


def _toggle(cap_id, value):
    reg = load_registry()
    cap = find(reg, cap_id)
    if not cap:
        sys.exit(f"no capability {cap_id!r}")
    cap["enabled"] = value
    save_registry(reg)
    word = "enabled" if value else "DISABLED for every agent"
    print(f"{cap_id} {word}")


def cmd_enable(args):
    _toggle(args.id, True)


def cmd_disable(args):
    _toggle(args.id, False)


def cmd_grant(args):
    reg, state = load_registry(), load_state()
    if not find(reg, args.id):
        sys.exit(f"no capability {args.id!r} - add it first")
    agent = find_agent(state, args.agent)
    if not agent:
        sys.exit(f"no agent {args.agent!r}")
    if args.id in agent["grants"]:
        print(f"{args.agent} already had {args.id}")
        return
    agent["grants"].append(args.id)
    save_state(state)
    print(f"{args.agent} granted {args.id}")


def cmd_revoke(args):
    state = load_state()
    agent = find_agent(state, args.agent)
    if not agent:
        sys.exit(f"no agent {args.agent!r}")
    if args.id not in agent["grants"]:
        print(f"{args.agent} did not have {args.id}")
        return
    agent["grants"].remove(args.id)
    save_state(state)
    print(f"{args.agent} no longer has {args.id}")


def cmd_effective(args):
    reg, state = load_registry(), load_state()
    agent = find_agent(state, args.agent)
    if not agent:
        sys.exit(f"no agent {args.agent!r}")
    usable, blocked = effective(agent, reg)
    print(f"{agent['name']} ({agent['id']}) - project {agent.get('project', '-')}\n")
    print("can use:")
    for cap in usable or []:
        note = {"required": "  [needs approval]", "never": "  [human only]"}.get(
            cap.get("approval"), "")
        print(f"  {cap['kind']:<10} {cap['id']}{note}")
    if not usable:
        print("  nothing")
    if blocked:
        print("\ngranted but unavailable:")
        for cap, why in blocked:
            print(f"  {cap['id']} - {why}")


def cmd_credentials(args):
    reg, state = load_registry(), load_state()
    agent = find_agent(state, args.agent)
    if not agent:
        sys.exit(f"no agent {args.agent!r}")
    creds = credentials_for(agent, reg)
    print(f"{agent['name']} ({agent['id']}) may use {len(creds)} credential(s):\n")
    if not creds:
        print("  none")
    for cap_id, location in sorted(creds.items()):
        line = f"  {cap_id:<16} {location}"
        if args.check:
            line += f"   -> {redact(resolve_secret(location))}"
        print(line)
    print("\nLocations only. The value is fetched at the moment it is used, "
          "and never written down.")


def cmd_add(args):
    reg = load_registry()
    if find(reg, args.id):
        sys.exit(f"{args.id} already exists")
    if args.kind not in KINDS:
        sys.exit(f"kind must be one of {KINDS}")
    if args.approval not in APPROVALS:
        sys.exit(f"approval must be one of {APPROVALS}")
    reg["capabilities"].append({
        "id": args.id, "kind": args.kind, "name": args.name,
        "summary": args.summary, "enabled": True, "approval": args.approval,
        "credential": args.credential,
        "projects": [p for p in (args.projects or "").split(",") if p],
        "added": datetime.date.today().isoformat(),
    })
    save_registry(reg)
    print(f"added {args.id} ({args.kind}); nobody is granted it yet")


def cmd_selftest(_args):
    """Assertions against a scratch copy - never touches the real files."""
    global REGISTRY_PATH, STATE_PATH
    import tempfile
    fails = 0

    def check(label, cond, detail=""):
        nonlocal fails
        print(f"{'PASS' if cond else 'FAIL'}  {label}{'  ' + detail if detail else ''}")
        if not cond:
            fails += 1

    with tempfile.TemporaryDirectory() as tmp:
        REGISTRY_PATH = os.path.join(tmp, "registry.json")
        STATE_PATH = os.path.join(tmp, "state.json")
        reg = SEED_REGISTRY
        save_registry(reg)
        state = {"agents": [
            {"id": "ledger", "name": "Ledger", "project": "boxwood",
             "grants": ["bank-export", "gmail", "publish-post", "ghost-cap"]},
            {"id": "analytics", "name": "Analytics", "project": "vela",
             "grants": ["ga4", "publish-post"]},
        ], "tasks": []}
        save_state(state)

        agent = find_agent(load_state(), "ledger")
        usable, blocked = effective(agent, load_registry())
        ids = sorted(c["id"] for c in usable)
        check("granted + enabled + in project = usable", ids == ["bank-export", "gmail"], str(ids))
        reasons = {c["id"]: why for c, why in blocked}
        check("capability scoped to another project is blocked",
              "scoped to vela" in reasons.get("publish-post", ""), reasons.get("publish-post", ""))
        check("grant of an unknown capability is reported, not crashed",
              reasons.get("ghost-cap") == "not in the registry")

        cap = find(load_registry(), "gmail")
        cap["enabled"] = False
        r = load_registry()
        find(r, "gmail")["enabled"] = False
        save_registry(r)
        usable, blocked = effective(find_agent(load_state(), "ledger"), load_registry())
        ids = sorted(c["id"] for c in usable)
        check("global kill switch removes it from every agent", ids == ["bank-export"], str(ids))
        check("and says why", any(w == "globally disabled" for _, w in blocked))

        other = find_agent(load_state(), "analytics")
        usable, _ = effective(other, load_registry())
        check("the same capability is usable by an agent whose project matches",
              "publish-post" in [c["id"] for c in usable])

        creds = credentials_for(find_agent(load_state(), "analytics"), load_registry())
        check("an agent sees only its own granted credentials",
              list(creds) == ["ga4"], str(list(creds)))
        check("and gets a location, not a value",
              creds["ga4"].startswith("pass:"), creds["ga4"])
        bare = {"id": "nobody", "name": "Nobody", "project": "vela", "grants": []}
        check("an agent with no grants gets no credentials",
              credentials_for(bare, load_registry()) == {})
        check("a secret is redacted for logs", redact("hunter2") == "<7 chars>")

        summary = summarise_for_agent(find_agent(load_state(), "analytics"), load_registry())
        check("summary splits skills from connections",
              summary["connection"] == ["ga4"] and "publish-post" in summary["skill"], str(summary))
        check("summary flags what needs approval",
              summary["needs_approval"] == ["publish-post"], str(summary["needs_approval"]))

    print(f"\n{'ALL PASS' if not fails else str(fails) + ' FAILURE(S)'}")
    sys.exit(1 if fails else 0)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("list", help="everything in the registry")
    p.add_argument("--kind", choices=KINDS)
    p.set_defaults(func=cmd_list)

    p = sub.add_parser("show", help="one capability in full")
    p.add_argument("id")
    p.set_defaults(func=cmd_show)

    for name, fn, helptext in (("enable", cmd_enable, "turn on for everyone"),
                               ("disable", cmd_disable, "kill switch: off for everyone")):
        p = sub.add_parser(name, help=helptext)
        p.add_argument("id")
        p.set_defaults(func=fn)

    for name, fn in (("grant", cmd_grant), ("revoke", cmd_revoke)):
        p = sub.add_parser(name, help=f"{name} a capability for one agent")
        p.add_argument("agent")
        p.add_argument("id")
        p.set_defaults(func=fn)

    p = sub.add_parser("effective", help="what an agent can actually use, and why not")
    p.add_argument("agent")
    p.set_defaults(func=cmd_effective)

    p = sub.add_parser("credentials",
                       help="which credentials an agent may use, and where they live")
    p.add_argument("agent")
    p.add_argument("--check", action="store_true",
                   help="also report whether each one actually resolves (never prints it)")
    p.set_defaults(func=cmd_credentials)

    p = sub.add_parser("add", help="import a new skill or connection")
    p.add_argument("--id", required=True)
    p.add_argument("--kind", required=True, choices=KINDS)
    p.add_argument("--name", required=True)
    p.add_argument("--summary", default="")
    p.add_argument("--approval", default="required", choices=APPROVALS)
    p.add_argument("--credential", default=None,
                   help="WHERE the credential lives. Never the value.")
    p.add_argument("--projects", default="", help="comma separated; blank = all")
    p.set_defaults(func=cmd_add)

    sub.add_parser("selftest", help="check the model holds").set_defaults(func=cmd_selftest)

    args = ap.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
