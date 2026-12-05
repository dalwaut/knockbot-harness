# The Go port

Started and finished 2026-09-09. The Python spike stays in `spike/` as the
prototype and — more usefully — as the **acceptance test**.

## Why Go

The constraint was never speed. It was: *"widely compatible … we dont want a
special purpose harness built for only this machine."* That makes distribution
the deciding axis, and it makes the real fork **how Claude gets driven**:

| Route | Languages | Consequence |
|---|---|---|
| `claude -p` as a subprocess | any | distribution is free to be the priority |
| Claude Agent SDK | Python and TypeScript only | the SDK picks the language, not the users |

Go wins because we were barely going to use the Agent SDK anyway — its value is
the harness it brings, and KnockBot already has its own approval gate, workspaces
and capability registry. One static binary, nothing for the user to install.

## Layout

| Package | Holds |
|---|---|
| `internal/paths` | Where things live. `KNOCKBOT_HOME` and nothing hard-coded |
| `internal/store` | Agents and tasks. Atomic writes — temp file, then rename |
| `internal/registry` | Capabilities, grants, the kill switch, credential locations |
| `internal/workspace` | Project trees, job git repos, path containment |
| `internal/oauth` | DCR, PKCE, tokens, refresh, the approval passphrase |
| `internal/mcp` | JSON-RPC, the two tools, protocol version negotiation |
| `internal/server` | Routing, the request log, the sign-in pages |
| `internal/tunnel` | The public door, separate from the service on purpose |
| `cmd/knockbot` | The binary: `serve`, `status`, `panic`, `door`, `cap`, `agents` |

## How it was verified

**`spike/selftest.py` passes unchanged against the Go server — all 28 checks.**
It speaks only HTTP, so it has no idea which implementation is answering. That is
a stronger statement than new Go tests agreeing with new Go code.

Then the same suite against the **live service, through the public tunnel**. Plus
`go test ./...` for the parts the protocol suite cannot reach — path containment,
symlink escapes, git working copies, the kill switch, credential scoping.

`./verify.sh` runs all of it from a cold start.

## The upgrade bug this found

`install.sh` used `systemctl --user enable --now`, which is a **no-op on an
already-running service**. The unit file changed to point at the Go binary, the
installer reported success, and the service went on happily serving the Python
one. The only reason it was caught: the status endpoint reported
`"knockbot": "spike"` instead of a version number.

Now the installer enables and then **restarts explicitly**. The general lesson is
on the checklist as "upgrade path": a deploy that reports success while serving
the old code is the worst possible outcome, and it is the default behaviour.

## What did not come across

- The Python `registry.py` / `workspace.py` CLIs — replaced by `knockbot cap …` and `knockbot agents`.
- `--mint-client` moved to `knockbot mint-client NAME --url URL`.
- The Python server keeps `--no-auth` and `--json-only`; so does Go.

The spike is not deleted. It is the second implementation that keeps the first
one honest.
