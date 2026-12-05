# First ChatGPT connection attempt — 2026-09-09

**Result: OAuth worked completely. The MCP handshake failed on our side, not
theirs.** ChatGPT showed an error and returned to the app.

## What the log proves

Read in order, this is a much better outcome than it looked:

| Line | Meaning |
|---|---|
| `*** DCR: 'ChatGPT' registered as kb-client_BNDZ…` redirect `https://chatgpt.com/connector/oauth/nMmB99RawqjK` | **ChatGPT signed itself up.** Dynamic client registration works |
| `*** AUTHORIZED: code issued` | The Allow screen worked |
| `*** TOKEN ISSUED … scope='offline_access knockbot'` | **Token exchange worked, refresh scope included** |
| `POST /mcp … Authorization: Bearer …` with `User-Agent: openai-mcp/1.0.0` | ChatGPT is calling the MCP endpoint **authenticated** |
| `*** INITIALIZE from openai-mcp 1.0.0` | The handshake reached us |

So: **no plan restriction on connecting, signing in, or reaching the endpoint on
a Plus account.** That was the thing in doubt.

## The bug

```
*** INITIALIZE from openai-mcp 1.0.0 asked=2025-11-25 answering=2026-07-28
```

ChatGPT asked for protocol **2025-11-25**. Our supported list was
`["2026-07-28", "2025-06-18", "2025-03-26"]`, so we fell through to our default
and answered a version it had not asked for.

The MCP spec says a client that does not support the version the server answers
**disconnects**. It did. It retried `initialize` once more (id 1, then id 0) and
then stopped — no `notifications/initialized`, no `tools/list`, no error to us.

> **This is exactly the symptom of the 2026-08-20 field report** that made us
> build the spike: "OAuth completed, initialize completed, then no tools/list,
> no actions in the UI." That report was read as evidence of a Plus restriction.
> It may simply have been this — a version the server could not answer.
> **A silent hangup after initialize is a version mismatch until proven otherwise.**

## The fix

`PROTOCOL_VERSIONS` now includes `2025-11-25`, and initialize **echoes the
client's version whenever we know it**. We implement a version-agnostic subset —
initialize, tools/list, tools/call — so echoing is honest.

Also added:

- A loud `!!! PROTOCOL MISMATCH` log line whenever we cannot answer what was asked. This must never be silent again.
- `Mcp-Protocol-Version` on the initialize response.
- Three selftest checks that each supported version is echoed back, not replaced. **27 checks now.**
- `--json-only`, the second lever: force plain JSON instead of SSE if a client goes quiet after initialize for some *other* reason.

## Also seen

`server/discover` — an OpenAI-specific method sent before initialize, carrying
`io.modelcontextprotocol/ui` and `openai/visibility` capabilities. We answer
`-32601 Method not found` and ChatGPT proceeds to `initialize` anyway, so it is
optional. Left unimplemented deliberately; revisit only if something needs it.

Their probe also arrives with a `Mcp-Method: server/discover` header and Datadog
tracing headers, and comes from several source IPs in the same exchange — worth
knowing before anyone tries to key state on a client IP.

## Second attempt, same day — the fix worked

```
20:28:16  !!! unknown method 'server/discover'
20:28:16  *** INITIALIZE from openai-mcp 1.0.0 asked=2025-11-25 answering=2025-11-25
20:28:17  *** INITIALIZED - the client is live
20:28:17  *** TOOLS/LIST - the client asked what we can do
```

Dale reports both actions visible in ChatGPT: `list_agents` and `assign_task`.

**So on a ChatGPT Plus account, a self-hosted custom connector can register, sign
in, complete the handshake and have its tools discovered.** The 2026-08-20 field
report that prompted this spike described exactly the failure we caused
ourselves with a version answer — it is now more likely that report was this bug
than a plan restriction.

The connector reconnected **without being re-added**: `data/oauth.json` was never
deleted, so the registration and refresh token survived the restart.

## The write tool fires. Question answered.

```
20:33:09  *** TOOLS/CALL list_agents args={}
20:34:24  *** TOOLS/CALL assign_task args={"agent": "ledger", "project": "Boxwood",
          "title": "Chase September invoices", "recurrence": "every Monday 08:00", ...}
20:34:24  *** WRITE ACCEPTED: task t0006 -> agent ledger ('Chase September invoices')
20:34:24      working copy: ~/.local/share/knockbot/workspaces/Boxwood/jobs/t0006
```

**On a ChatGPT Plus account, a self-hosted custom MCP connector can expose a
write tool, and ChatGPT will call it.** No plan restriction anywhere in the
chain: registration, sign-in, handshake, tool discovery, read call, write call.

The ClickUp-as-transport fallback is not needed. Neither is a Business upgrade.

### The chain end to end

ChatGPT → `assign_task` → task record → git-backed working copy with the brief
committed:

```
$ git -C ~/.local/share/knockbot/workspaces/Boxwood/jobs/t0006 log --oneline
d05bab5 Job t0006 opened
```

### The unexpected part

ChatGPT wrote the brief itself, and **carried Ledger's operating rules into it
without being asked**:

> "…Follow Ledger's operating rules: reconcile against the bank export, flag
> anything unmatched, and **do not send any email without approval**."

It read the `operates` field from `list_agents` and treated it as a contract on
the task it was creating. That is exactly the behaviour the three-field agent
definition was chosen for — the limits belong *in the definition*, and an
orchestrator that can see them will honour them.

It also inferred `project: Boxwood` and formatted `recurrence` as
`every Monday 08:00` from plain English.
