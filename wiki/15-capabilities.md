# Capabilities — making them real

> [!summary] The four things, and which is which
> | | What it is |
> |---|---|
> | **Skill** | How to use a tool, and the different ways it can be used |
> | **Workflow** | The process of using skills in a certain manner to reach an outcome |
> | **Connection** | A link to an outside tool or service |
> | **Routine** | When a workflow kicks off, and the gates it needs |
>
> A bot is **not** limited to what the workflow and the routine say. It is limited to
> what it has been granted, and the gates on it.

## A skill's how-to

The registry says an agent *may* use a skill. The how-to says *how*, and it is where
what has been learned about using that tool is kept, including the ways of using it
that no workflow has needed yet.

```bash
knockbot skill list              # every skill, and which have a how-to
knockbot skill show draft-email
knockbot skill set draft-email how-to.md
```

One markdown file per skill under `skills/`, with a `.history` beside it. An agent is
told where its skills' how-tos are and reads the one it needs; they are not pasted
into every prompt.

**A connection can have one too**, in the same place and keyed the same way, because a
connection is a capability. It is where you say what a server actually offers: an agent is
told it holds a connection, and its tools are hidden behind a search, so without a how-to
it has to already suspect a tool exists before it can find it. One job stopped and asked
Dale to fetch two files the server beside it was already serving.

A skill scoped to one business is that business's agents' to improve, and they can
rewrite the how-to from a chat. One held by every business is not: changing it would
change it for all of them, so that is a person's edit.


> **Status: the mechanism is built.** The list that ships is examples. Most of
> them reach nothing, and KnockBot now says so.

## The thing to understand first

A granted capability only means something if there's a **mechanism** behind it.
"gmail" on a list tells an agent nothing and gives it nothing.

```
$ knockbot cap list connection

ID            KIND        ON   APPROVAL  REACH    AGENTS
gmail         connection  yes  required  NONE     ledger,inbox
vault-notes   connection  yes  none      folder   scribe

7 connection(s) reach NONE: granted, they give an agent nothing.
```

**REACH** is the column that matters:

| | |
|---|---|
| `folder` | A directory the agent may read |
| `server` | An MCP server it can call |
| `NONE` | A note on a form. Granting it does nothing |

Check one properly:

```
$ knockbot cap test gmail
gmail (connection)
  secret   pass: knockbot/<project>/gmail-oauth — DOES NOT RESOLVE
  reach    nothing — this connection has no server, so granting
           it gives an agent nothing it can act on
```

## Building a real one

```bash
knockbot cap add
```

It asks, in order:

1. **Skill or connection** — something it knows how to do, or something it can reach
2. **Id, name, what it is**
3. **Approval** — `none`, `required`, or `never` (you do it, always)
4. **Which businesses**, or all
5. **How an agent reaches it** — a folder, a local MCP server, a remote one, or nothing yet
6. **Where the secret lives** — `pass`, a file, or an environment variable

Then:

```bash
knockbot cap test <id>        # does it actually work?
knockbot cap grant <agent> <id>
```

## Changing the approval level

```bash
knockbot cap approval bb-supabase required
```

| Level | What it means |
|---|---|
| `none` | The agent just does it |
| `required` | It stops and asks you, every time |
| `never` | You do it, always — passwords, 2FA, card details |

In Telegram it's the right-hand button on each capability, and tapping cycles
▶ → ⚠ → ✋. Approval is a policy decision, not a secret, so it belongs wherever
you are — unlike **creating** a capability, which handles keys and stays at the
desk.

> A capability sitting at `none` is one nothing will stop. Worth a look at
> `knockbot cap list` after adding anything that writes.

## Why this isn't in Telegram

**Granting** a capability is a decision — one tap, and it belongs on a phone.
**Creating** one means handling keys, tokens and certificates. A chat is the
wrong place to type a secret and the wrong place for it to live afterwards.

So: build capabilities here, grant them from anywhere.

## What KnockBot stores

**Where the secret is, never the secret.** `pass: knockbot/gmail`,
`file:~/.config/knockbot/secrets/gmail`, `env:GMAIL_TOKEN`. It's read at the
moment it's used and never written back.

When an agent runs, the connections it was granted are assembled into a config
the agent can use — with the credentials filled in, mode 600, inside the job
folder, **deleted when the step ends**.

The servers it was granted are also **allowed by name** (`mcp__bb-supabase`).
Handing over the config without that hands an agent a connection and then
refuses every call on it — which is exactly as useful as not granting it.

> **Strictly what was granted.** The agent is run with `--strict-mcp-config`, so
> it gets exactly the servers its grants allow and none of your own. Without
> that a grant would decide nothing — the agent would inherit every MCP server
> you have configured for yourself.

If a granted connection's credential doesn't resolve, the job log says so rather
than letting the agent discover a connection that isn't there:

```
!!! ledger is granted gmail but the credential does not resolve — it will run without them
```

## Clearing the examples

```bash
knockbot reset capabilities --yes
knockbot reset agents --yes
knockbot reset all --yes
```

Jobs and workspaces are untouched.

## Managing them in the app

**Skills and connections** in the side bar lists every skill and connection — a
connection that needs a key it does not have says so in the list. Choosing one
shows everything about it:

- an **on/off switch** — off means nobody may use it, whatever they are granted;
- **how it's reached** and where, with **Test it** — asked from inside the service;
- its **key**: saved or not, and a box to save or **replace** it. The box empties
  the moment the key is saved; the key lives in a file only you can read and is
  never shown again. Keys can only be typed here, on this machine;
- **before an agent uses it** — just do it, ask me first, or never;
- **held by** — every agent granted it, each with **Take it away**, and **Grant**
  for the agents in businesses that may use it.

**Edit** changes its name, description, how it is reached, where, whether it
needs a key, and which businesses may use it. Changing where a connection points
keeps its saved key. **New skill** and **New connection** add one without going
through the agent wizard. **Remove it** is refused while any agent holds it —
removing one an agent is granted leaves it believing it can do something it can't.

## A business brain

The one capability that is really two. A brain is the owner's own record of what
is true about a business, so reading it needs nobody's permission and writing to
it is never the bot's call:

```bash
# the reading half
knockbot cap add --id brain-vela --kind connection --name "Vela's brain" \
  --summary "What Vela's owner says is true about the business" \
  --approval none --projects vela --knowledge VelaTours \
  --mcp-command /home/ops/brain/bin/brain-agent \
  --mcp-env BRAIN_AGENT_BUSINESS=Vela --mcp-env BRAIN_AGENT_MODE=read

# the proposing half
knockbot cap add --id brain-vela-propose --kind connection \
  --name "Propose to Vela's brain" \
  --summary "File a proposal. It is not true until the owner promotes it" \
  --approval required --projects vela --knowledge VelaTours \
  --mcp-command /home/ops/brain/bin/brain-agent \
  --mcp-env BRAIN_AGENT_BUSINESS=Vela --mcp-env BRAIN_AGENT_MODE=propose \
  --mcp-env BRAIN_AGENT_AUTHOR=scout
```

`--knowledge` is what puts the precedence paragraph in the agent's prompt: that
the brain is the source of truth, that it beats the bot's own notes, and that
the bot cannot change it. A brain granted without it is a connection the agent
is never told how to treat.

> **Granting a brain is not free, even with no routine.** The paragraph goes
> into every prompt, and the read half attaches its tools to every chat turn and
> every hand-assigned job. It does nothing to a `--command` routine, which
> builds no prompt at all — so "it costs nothing until a routine fires" is false
> for any agent somebody talks to.
>
> It is also a correctness risk against a nearly-empty brain: telling a bot the
> brain beats its own notes, when the brain holds one note, is telling it to
> prefer nothing over something. Put the knowledge in first.

`BRAIN_AGENT_AUTHOR` is the bot's own name, and it is load bearing twice over:
it is the git author of anything filed, and it is how the commit trigger knows
not to wake the bot up with the bot's own work.

→ `06-memory-and-teamwork.md` for what a brain is and why a proposal is not truth.
