# Connecting ChatGPT

ChatGPT is where you **plan and hand out work**. You talk through what needs
doing, then tell it to put the task on a bot's list — and the bot picks it up.

> **Status: working, 2026-09-09.** On a **Plus** account, ChatGPT signs in,
> discovers both actions, and **calls the write tool**. Task `t0006` was created
> from a chat and landed as a real job with its own working copy.

## What ChatGPT can do

| Tool | What it does |
|---|---|
| `list_agents` | See which bots exist and what each one's job is |
| `assign_task` | Put a task on a bot's list — one-off or recurring |

That's it, and that's deliberate: **ChatGPT freezes the tool list** once a
connector is approved, so every extra tool is one you're stuck with.

## Why this is worth doing

Your ChatGPT projects already hold the context — the voice, the structure, what
"done" looks like for a piece of work. Rather than re-typing that into KnockBot,
ChatGPT shapes the task properly and drops it straight onto the right bot's list.

It acts as an **orchestrator**: the same job you'd do by hand in the KnockBot
window.

## Steps

**1. Start the server**

The service runs it. There is nothing to start by hand:

```bash
knockbot status                # service, door, agents, tasks
knockbot start                 # if it is not running
```

> The Python in `spike/` is **not** this server. `spike/selftest.py` is still
> used, by `./verify.sh`, to test the protocol against a throwaway instance. It
> is a test, not a way to run KnockBot.

**2. Open the door**

The public door is separate from the service, so the server can be running with
nothing reachable from outside:

```bash
knockbot door open             # prints the address
knockbot door close            # and shut again when you are done
knockbot door                  # which it is right now
```

**It prints the address, so do not work it out.** `door open` wraps the tunnel and
tells you the URL it ended up on, which depends on how the funnel is set up on that
machine. Taking the port from a wiki page is how you end up pasting an address
nothing is listening on.

**3. Add it to ChatGPT**

> **The published instructions don't match the app.** Guides say "Developer mode
> → Scan Tools". On this account (checked 2026-09-09) **there is no Scan Tools
> button**. What exists is **Plugins**, where you add your own.

So: **Plugins → add a plugin → your own / private.** The form asks for a name, a
description, a connection, authentication, and hides an *Advanced OAuth settings*
section.

| Field | What to put |
|---|---|
| **Name** | `KnockBot` |
| **Description** | `Assign work to KnockBot agents. list_agents shows the bots and their jobs; assign_task puts a task on one's list, one-off or recurring.` |
| **Connection** (server URL / tunnel) | `https://<machine>.<tailnet>.ts.net/mcp` — the `/mcp` matters |
| **Authentication** | **OAuth** |
| **Advanced OAuth settings** | **Leave it alone on the first try** |

Leave the advanced section closed to begin with. The server publishes its own
discovery documents and lets a client sign itself up, so most clients need
nothing but the URL. Only if the form refuses to continue without them:

```bash
knockbot mint-client "ChatGPT"
```

That prints a client ID, a client secret, the authorization and token URLs, the
scope (`knockbot offline_access`) and PKCE (`S256`) — exactly the fields such a
form asks for.

The tools are discovered when it connects; there is nothing to press afterwards.

You'll know it connected by the log, not the UI:

```
*** DCR: ... registered        <- it signed itself up
*** TOKEN ISSUED               <- sign-in finished
*** INITIALIZE from ...        <- handshake
*** TOOLS/LIST                 <- it asked what we can do
```

**4. Use it** — in a **new** chat, turn the plugin on and ask it to list your
agents. Then ask it to assign one a task.

## The question that started this — answered

**Will ChatGPT on a Plus plan call a write tool on a server you host?**

**Yes.** Proven 2026-09-09: registration, sign-in, handshake, tool discovery,
read call and write call all worked on a Plus account.

The published sources disagreed, which is why it needed testing:

| Source | Said |
|---|---|
| Developer-mode guide | Plus is eligible — **correct** |
| Help Center availability article | Write access is Business/Enterprise/Edu only — **not what we observed** |
| A field report (2026-08-20) | Sign-in worked, then no tool list. Almost certainly **the protocol-version bug**, not a plan limit |

## Reading the result

Watch the log while you try it: `tail -f spike/requests.log`

| What you see | Meaning | What to do |
|---|---|---|
| `*** WRITE ACCEPTED` | It works. Best case | Build the real thing |
| Read tool fires, write never does | Plus is read-only | Use ClickUp as a stopgap pipe, or price a Business plan |
| `!!! PROTOCOL MISMATCH` | **Our bug.** ChatGPT asked for a version we don't answer | Add that version to `PROTOCOL_VERSIONS` and restart |
| `INITIALIZE` but no `TOOLS/LIST`, no mismatch line | Matches the field report | Try `--json-only`, then the fallbacks |
| Nothing in the log at all | Tunnel, DNS or sign-in — **not** a plan limit | Re-run `selftest.py` against the public URL |

> **2026-09-09 — it connects.** First attempt failed on *our* protocol-version
> answer (we said `2026-07-28` to a client asking for `2025-11-25`, and it hung
> up with no error). After the fix, ChatGPT completed the handshake and asked for
> the tool list; both actions show in the app.
>
> **A ChatGPT Plus account can register, sign in and discover tools on a
> self-hosted connector.** The field report that prompted all this ("initialize,
> then nothing") was very likely this same bug rather than a plan limit.
> **Treat a silent hangup after initialize as a version mismatch until proven
> otherwise.**
>
> Still unproven: whether the **write** tool fires.

**The log is the evidence.** The failure being hunted is silent: sign-in
succeeds, the handshake succeeds, and the request for the tool list just never
arrives. Only the log tells you that apart from a working connector.

## Things that will bite

| Trap | What to do |
|---|---|
| Nothing can be pushed *into* a chat | Anything that needs to reach you goes to Telegram |
| Tool calls time out somewhere between 1 and 5 minutes | The task is accepted immediately; the work happens after |
| Tool definitions freeze once approved | Keep the tool list tiny. Changing it is expensive |
| Long threads silently lose the tools — and the model may **invent** a result | Start a fresh chat. A confident answer is not proof it ran |
| Apps are picked **per message**, not per conversation | Re-mention the connector on a follow-up |
| Web only | No MCP connectors in the ChatGPT phone app |
| No conversation ID reaches the server | Every task carries an explicit `project`. Never key anything on "the chat" |

## Signing in

The server runs a real sign-in flow, and ChatGPT registers itself automatically.
Two details matter:

- **Refresh tokens are issued.** Without them, access dies quietly when the first
  sign-in expires. `selftest.py` checks for this.
- **Don't test ChatGPT with `--no-auth`.** If it fails you won't know whether it
  was the plan limit or the missing sign-in.

## Other clients

Nothing here is ChatGPT-specific. It is a standard MCP server with standard
OAuth, so any client that supports custom connectors can use it:

| Client | State |
|---|---|
| **ChatGPT** (Plus, web) | **Proven working** 2026-09-09 — both tools, including the write |
| **Claude Code** | **Discovery and sign-up confirmed** 2026-09-09: it fetched the metadata, registered itself, and reported "needs authentication". Finish with `/mcp` in the Claude Code TUI |
| **claude.ai** (web and desktop) | Same custom-connector mechanism. Should work; not yet tried |
| **MCP Inspector / MCPJam** | Useful for isolating whether a problem is ours or the client's |

Adding it to Claude Code:

```bash
claude mcp add --transport http knockbot https://<machine>.<tailnet>.ts.net/mcp
claude mcp list          # "needs authentication" is the expected first answer
```

Each client registers **itself** and gets **its own token**, so several can be
connected at once without treading on each other. They all see the same agents
and the same task lists — which is the point.

> A client on the same tailnet reaches it directly; only the public internet
> needs the tunnel open.
