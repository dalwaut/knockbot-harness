# Workspaces and credential grants

Built 2026-09-09. `spike/workspace.py` (16 checks) and the credential half of
`spike/registry.py` (12 checks). Both green.

These are the two things that turn "agents are scoped per business" from tidiness
into an actual boundary.

## The tree

```
$KNOCKBOT_HOME/workspaces/        default ~/.local/share/knockbot
  boxwood/
    shared/                       files agents on this project hand each other
    agents/ledger/                one agent's own scratch
    jobs/t0001/                   one job's working copy - a git repo
  vela/
    ...
```

`KNOCKBOT_HOME` moves the whole thing, so the harness is not tied to a path on
one machine.

## Rule 1 — a path that climbs out is refused

`workspace.resolve(project, relative)` returns a real path or raises
`OutsideWorkspace`. It refuses:

| Attempt | Why it matters |
|---|---|
| `../vela/shared/secret.csv` | One business reaching another's files |
| `../../etc/passwd` | Climbing out entirely |
| `/etc/passwd` | Absolute paths are refused outright |
| `shared/escape/loot.txt` where `escape` is a **symlink** out | Resolution happens on the *real* path, so a symlink cannot smuggle a way out |

> **Refused, not clamped.** Silently rewriting a bad path to a safe one turns a
> bug into a wrong answer with no evidence. It raises.

## Rule 2 — every job is a git repo

`job_workspace(project, task_id, brief)` creates the folder, `git init`s it, and
commits a `BRIEF.md` before the agent touches anything. Reopening a job returns
the same copy rather than a fresh one.

| Call | What it gives |
|---|---|
| `changes(job)` | The diff the approval gate shows |
| `snapshot(job, msg)` | Commit as work proceeds |
| `history(job)` | What happened, in order |
| `discard(job)` | Throw away uncommitted work — the cheap version of deleting a VM |
| `revert_to(job, commit)` | Undo a committed step |

The MCP `assign_task` tool already does this: a task created from ChatGPT opens a
git-backed working copy with its brief committed, and reports the path back.

> **Files only.** None of this unsends an email or un-spends money. The approval
> gate is the only thing in front of those.

## Credential grants

An agent's credentials are its **granted, enabled, in-project connections** —
nothing else exists as far as it is concerned.

```python
registry.credentials_for(agent, reg)   # {capability_id: location}
registry.resolve_secret(location)      # fetched at the moment of use
registry.redact(value)                 # for logs, always
```

`registry.py credentials <agent> [--check]` prints the locations, and with
`--check` says whether each one *resolves* — never what it resolves to.

Supported locations:

| Form | Reads from |
|---|---|
| `env:NAME` | An environment variable |
| `file:/path` | First line of a file |
| `pass:entry` | `pass show entry` |
| anything else | Returns `None` — deliberately, so prose like "local path, no credential" cannot be mistaken for a secret |

The registry stores **where**, never the value. Resolution happens at the moment
of use and the result is never written down or logged.

## What is still missing

- **Enforcement.** These are the mechanisms; nothing yet forces an agent through them. That lands with the agent runner.
- **A per-agent view of its own workspace** in the UI.
- **Retention.** Nothing prunes old job copies yet.


## Ported to Go, 2026-09-09

All of the above now exists twice: the Python spike (`spike/`) and the Go
implementation (`internal/`). The Go version is what the service runs.

**The Python selftest is the port's acceptance test.** `spike/selftest.py` speaks
only HTTP, so it does not care which implementation answers — pointing it at the
Go server and getting the same 28 passes is a much stronger statement than a new
set of Go tests agreeing with the Go code.
