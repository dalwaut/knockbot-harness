# KnockBot

A harness for agents that do **business** work (invoices, enquiries, listings,
posts, bookings) rather than coding work. You describe a job, an agent does it
with that business's tools, and anything that leaves the building (an email, a
post, a payment, a deletion) waits for you first. When an agent needs you, it
**knocks**: a Telegram message, with the sound of a knock at a door.

The layout is borrowed from Grok Bot's team design (a bot per business, a topic
per agent, a message per job), rebuilt as a self-hosted Go service that runs
agents through Claude Code on a Claude subscription.

```
Bot      →  a business
Group    →  its workspace
Topic    →  an agent in it
Message  →  a job
```

## What's in it

| Piece | What it does |
|---|---|
| **Job store and runner** | Queue, state, history and audit for every job. Each job gets its own git working copy, so a bad run is a `git reset`, not a cleanup |
| **Approval gates** | Agents cannot send, publish, pay or delete on their own. The step is shown to you and parked until you answer |
| **Telegram** | One bot per business, a forum topic per agent. Questions arrive with buttons; answers go straight back to the waiting job |
| **Viewer** | A web app (embedded in the binary) to watch agents work, answer them, and build new ones with a wizard |
| **MCP server** | OAuth 2.1 (DCR + PKCE) MCP endpoint, so ChatGPT or another client can push work in |
| **Capability registry** | What each agent may reach (MCP servers, folders, keys), scoped per business, with per-capability approval rules |
| **Routines and workflows** | Scheduled jobs, and JSON recipes with your checkpoints in them |
| **Usage and budget** | What each run cost, against a day and week budget you set |

## Requirements

- Linux with systemd (installs as a **user** service, no root)
- Go 1.27+ and git
- [Claude Code](https://claude.com/claude-code) signed in (`claude` on `PATH`). Agents run via `claude -p` on your subscription; no API key needed
- Optional: a Telegram bot from BotFather, and [Tailscale](https://tailscale.com) or `cloudflared` if you want the MCP endpoint reachable from outside

## Quick start

```bash
git clone https://github.com/dalwaut/knockbot-harness.git && cd knockbot-harness
./verify.sh                    # tests, vet, build, protocol suite, browser checks
./install.sh --tunnel none     # build, install and start the user service
knockbot business add acme     # a business is configuration, not a fork
knockbot business telegram acme   # connect its BotFather bot
```

Then open the viewer (the installer prints its address) and create an agent.

> **Agents run on the machine itself**, not in a container. They can do
> anything your user account can, within the capabilities you grant them. Read
> [How the agents run](wiki/05-how-agents-run.md) before granting anything.

## Read next

| | |
|---|---|
| [wiki/](wiki/Home.md) | Setting it up and using it, in plain language |
| [docs/](docs/) | Design records and decisions: why it is shaped this way |
| [docs/00-STANDARDS.md](docs/00-STANDARDS.md) | The coding standards every change is held to |

## Status

Running daily for real business work: several businesses, each with its own
bot and agents. Names, hosts and data in the examples and tests are placeholders
(`homeserver`, `Boxwood`, `Vela`, `x.test`).

This public tree starts fresh; the private history it came from is not included.

## License

MIT. See [LICENSE](LICENSE).
