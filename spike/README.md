# The spike

A minimal MCP server that lets ChatGPT see KnockBot's agents and put tasks on
their lists.

**It existed to answer one question:** on a ChatGPT **Plus** account, will a
self-hosted custom connector actually call a **write** tool?

> **Answered 2026-09-09: yes.** Registration, sign-in, handshake, tool discovery,
> read call and write call all work on Plus. Task `t0006` was created from a
> ChatGPT conversation and landed as a real job with a git-backed working copy.

Not production. The task shape here is a sketch, not the real schema.

> **Set `KNOCKBOT_APPROVE_SECRET` before exposing this.** Without it the Allow
> page grants a token to anyone who reaches it. The server says so loudly at
> startup and on the page itself.

## Two tools, on purpose

| Tool | Type | What it does |
|---|---|---|
| `list_agents` | read | Which bots exist, their job, how many tasks are waiting |
| `assign_task` | write | Puts a task on one bot's list — one-off or recurring |

Small on purpose: ChatGPT **freezes** a connector's tool definitions once
approved, so every tool you add is a tool you're stuck with.

## Run it

```bash
python3 knockbot_spike.py                 # OAuth on, 127.0.0.1:8787
python3 knockbot_spike.py --port 9000
python3 knockbot_spike.py --no-auth       # local testing only

# only if a connector form demands a client id before it will talk to us:
python3 knockbot_spike.py --mint-client "ChatGPT" \
    --public-url https://<machine>.<tailnet>.ts.net
```

Then check the server itself is right:

```bash
python3 selftest.py                       # 24 checks
python3 selftest.py https://<host>.ts.net # same checks through the tunnel
```

Three test entry points, all must pass:

```bash
python3 selftest.py            # 24 checks - OAuth and MCP, over HTTP
python3 registry.py selftest   # 12 checks - grants, kill switch, credentials
python3 workspace.py selftest  # 16 checks - containment and working copies
```

`selftest.py` does exactly what ChatGPT does — discovery, self-registration,
sign-in with PKCE, token exchange, refresh, handshake, both tool calls. **If it
fails, the server is wrong. Fix it before blaming any client.**

> `--no-auth` is for poking at it locally. Never use it to test ChatGPT: if the
> connector fails you won't know whether it was the plan limit or the missing
> sign-in.

## Put it on the internet

```bash
tailscale funnel --bg 8787
tailscale funnel status
tailscale funnel --https=443 off      # when done
```

Your MCP address is then `https://<machine>.<tailnet>.ts.net/mcp`.

## Connect ChatGPT

Settings → Apps & Connectors → Advanced → **Developer mode** on → create a
custom connector → paste the `/mcp` URL → sign in → **Scan Tools**.

Then in a **new** chat, enable the connector and ask it to list the agents. If
that works, ask it to assign one a task.

## Reading the log

`requests.log` is the whole point. Watch it live:

```bash
tail -f requests.log
```

The lines that matter:

| Line | Means |
|---|---|
| `*** DCR: ... registered` | ChatGPT signed itself up |
| `*** TOKEN ISSUED` | Sign-in finished |
| `*** INITIALIZE from ...` | The handshake happened |
| `*** TOOLS/LIST` | **ChatGPT asked what we can do.** Its absence is the failure being hunted |
| `*** TOOLS/CALL list_agents` | The read tool fired |
| `*** WRITE ACCEPTED` | **The write tool fired. Question answered.** |
| `[public]` vs `[direct/tailnet]` | Which door the request came through |

### What each outcome means

| What you see | Meaning | Next |
|---|---|---|
| `WRITE ACCEPTED` | No Plus restriction | Build the real intake endpoint |
| `TOOLS/CALL list_agents` but never a write | Read-only gate on Plus | ClickUp as a stopgap pipe, or price Business |
| `INITIALIZE` but no `TOOLS/LIST` | Matches the 2026-08-20 field report | Same fallbacks |
| Nothing at all | Tunnel, DNS or sign-in — **not** a plan limit | Re-run `selftest.py` against the public URL |

> **Optional, never shipped:** if the write tool won't fire, flip its
> `readOnlyHint` to `true` **once**. If it then fires, the filter is reading
> annotations rather than judging behaviour. Revert immediately.

## Files

| Path | What |
|---|---|
| `knockbot_spike.py` | The server. Stdlib only, no dependencies |
| `selftest.py` | 24 checks against a running server |
| `requests.log` | Every request, in full. Not committed |
| `data/state.json` | Agents and the tasks assigned to them |
| `data/oauth.json` | Registered clients and tokens. **Delete to force ChatGPT to re-register** |
| `registry.py` | The capability registry — skills, connections, grants, kill switch. 12 checks |
| `workspace.py` | Per-project folders and per-job git working copies. 16 checks |
| `data/registry.json` | The capability list |
| `funnel-check.py` | Older, dumber logger. Kept for testing a tunnel with no MCP in the way |

> If you restart the server, keep `data/oauth.json` — ChatGPT's registration
> lives there. Deleting it makes an already-connected connector fail quietly.
