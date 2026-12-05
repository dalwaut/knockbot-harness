# KnockBot

**A self-hosted harness for AI agents that do business work**: invoices,
enquiries, bookings, listings, posts. Not code. You describe a job, an agent works
it with that business's tools, and anything that leaves the building (an email, a
post, a payment, a deletion) waits for you first. When an agent needs you, it
**knocks**: a Telegram message with buttons, or a card on the desk, and the
default sound is a knock at a door.

![The desk: five agents across three businesses, each waiting on one decision](docs/screenshots/desk.png)

*The desk. Every agent that is waiting on you, across every business, with the
decision it needs as buttons. Answer here or in Telegram; the job picks up where
it stopped.*

## Why it exists

Coding agents have plenty of harnesses. Running a small business with agents
needs different things:

- **Silence is the failure mode.** A stuck agent you don't hear about wastes the
  day. So every agent either finishes, asks, or says it is blocked, and asking
  reaches your phone.
- **Outbound actions need a person.** Drafting a reply is fine; sending it is a
  decision. Approval is part of the harness, not a prompt the model might ignore.
- **Several businesses, one person.** Each business gets its own Telegram bot and
  group, its own folders and credentials, and its own agents. A partner in one
  business sees that business and nothing else.
- **It runs on a subscription.** Agents think through Claude Code (`claude -p`)
  on a Claude plan, so there is no per-token API bill to babysit. KnockBot counts
  what each run would have cost and warns you against a budget you set.

## How it is shaped

The layout is borrowed from Grok Bot's team design, rebuilt as one Go binary you
host yourself:

```
Bot      →  a business
Group    →  its workspace
Topic    →  an agent in it
Message  →  a job
```

An agent is a **role with a queue**, not a running process: a short name, one
main job, and how it operates ("remind once at 14 days; never send without
approval"). Ten idle agents cost nothing.

A job runs in **short steps**. After each one the agent commits to its own git
working copy and writes `.knockbot/step.json` saying `continue`, `done`, `ask` or
`blocked`. A step that writes nothing counts as a failure, never as done. That
lets a run survive a reboot or a subscription limit, and turns a bad run into a
`git reset` instead of a cleanup.

![Talking to an agent: it reports what it did and asks before changing a booking](docs/screenshots/chat.png)

*Talking to an agent. Concierge says what it did, then asks before it changes a
booking. The question is also a job, with its own buttons.*

![A job at its approval step, with Approve and Refuse](docs/screenshots/job.png)

*A job that has reached the step its workflow marks as needing you. It shows the
workflow, the step, the round, what it cost so far, and the brief it was given.*

## What's in it

| Piece | What it does |
|---|---|
| **Job store and runner** | Queue, state, history and audit for every job. One job per agent at a time, claimed so nothing runs twice |
| **Approval gates** | Send, publish, pay and delete are parked until you answer. Each capability is set to *just do it*, *ask me first* or *never* |
| **Telegram** | One bot per business, a forum topic per agent. Questions arrive with buttons; your tap goes straight back to the waiting job |
| **The viewer** | A web app embedded in the binary: the desk, a chat per agent, job history, an agent-building wizard, routines and workflows. Works on a phone |
| **Capability registry** | Skills (know-how) and connections (MCP servers, folders, keys) granted per agent and scoped per business. Keys stay in your config; the wizard that builds agents never sees them |
| **Workflows** | JSON recipes: the steps, what is judged at each, where you are asked, and what "done" has to look like. The agent still thinks; it just stops re-deciding the shape of the job |
| **Routines** | Jobs on a schedule (`--every "every Monday 08:00"`), or a plain command whose output is delivered word for word |
| **MCP front door** | An OAuth 2.1 MCP server (discovery, dynamic client registration, PKCE, refresh), so ChatGPT or another client can push work in |
| **Usage and budget** | What each run cost, against a day and week budget you set |
| **People** | Accounts for partners and staff, each limited to the businesses they belong to |

![Capabilities: what each agent may use, and whether it has to ask first](docs/screenshots/capabilities.png)

*Capabilities. Every skill and connection an agent can be granted, who holds it,
which businesses it is allowed in, and whether the agent may just do it, must ask
first, or must leave it to a person.*

## More screens

| | |
|---|---|
| ![Businesses](docs/screenshots/businesses.png) | ![A workflow](docs/screenshots/workflow.png) |
| **Businesses.** Each has its own Telegram bot, agents, open jobs, routines and weekly spend | **Workflows.** The steps an agent follows, where it asks, where it loops, and where it waits for approval |
| ![Building an agent](docs/screenshots/new-agent.png) | |
| **Building an agent.** The wizard drafts its rules and steps from a sentence, marks the step that waits for you, and lists what it will be granted | |

## Requirements

- Linux with systemd. It installs as a **user** service; no root
- Go 1.27+ and git
- [Claude Code](https://claude.com/claude-code), signed in (`claude` on `PATH`)
- A Telegram bot per business, made at BotFather (one each, so a leaked token is
  one business)
- Optional: [Tailscale](https://tailscale.com) or `cloudflared` to reach the viewer
  or the MCP endpoint from other devices
- Optional: Chromium, for the browser checks in `verify.sh`

## Quick start

```bash
git clone https://github.com/dalwaut/knockbot-harness.git && cd knockbot-harness
./verify.sh                       # tests, vet, build, protocol suite, browser checks
./install.sh --tunnel none        # build, install and start the user service
knockbot business add acme        # asks for its BotFather bot token; a business is configuration, not a fork
knockbot open                     # the viewer; build your first agent from there
```

Or from the command line:

```bash
knockbot agent add collector "chases invoices" --project acme \
  --operates "Remind once at 14 days, again at 30. Never send without approval."
knockbot cap grant collector draft-email
knockbot assign collector "Chase overdue invoices" \
  --details "Work from the invoices folder. Done is a drafted reminder for each one over 30 days. Send nothing."
knockbot jobs
```

> **Agents run on the machine itself**, not in a container. They can do
> anything your user account can, within the capabilities you grant them. Read
> [How the agents run](wiki/05-how-agents-run.md) before granting anything.

## Repository layout

| Path | What's in it |
|---|---|
| `cmd/knockbot/` | The CLI and service entry point |
| `internal/` | Runner, store, gates, Telegram, MCP/OAuth server, registry, workflows, routines, usage |
| `web/` | The viewer, embedded into the binary from `internal/server/assets` |
| `overseer/` | An MCP server for reading what a job actually did, not just the line it reported |
| `workflows/` | Example workflow recipes |
| `wiki/` | Setting it up and using it, in plain language. [Start here](wiki/Home.md) |
| `docs/` | Design records: why it is shaped this way. [Coding standards](docs/00-STANDARDS.md) |

## Status

In daily use for real work across several small businesses, each with its own bot
and agents. Every business, person, host and figure in the examples, tests and
screenshots is made up (`Harbor Tours`, `Pine Lodge`, `Boxwood`, `homeserver`,
`x.test`). This public tree starts with fresh history; the private history it was
built in is not included.

## License

MIT. See [LICENSE](LICENSE).
