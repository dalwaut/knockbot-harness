# KnockBot Wiki

Everything here is written to be **read once and acted on** — short sections,
tables, examples. If you want the design reasoning instead, that's `../docs/`.

> **Where the project is:** the ChatGPT front door is built and passes its own
> tests; nothing else is. Pages below say plainly what exists and what doesn't.

## Start here

| Page | Read it when |
|---|---|
| [What KnockBot is](01-what-knockbot-is.md) | You've never heard of it |
| [How it fits together](02-how-it-fits-together.md) | You want the picture before the steps |
| [Setting up the front door](03-front-door-funnel.md) | You're installing it — **start of the real setup** |
| [Connecting ChatGPT](04-connecting-chatgpt.md) | You want to hand out work from ChatGPT — **the server for this is built** |
| [How the agents run](05-how-agents-run.md) | You want to know where a bot actually does the work — **and what it can reach** |
| [Memory and teamwork](06-memory-and-teamwork.md) | You want to know what a bot remembers, and how two bots share work |
| [Schedules and routines](07-schedules-and-routines.md) | You want bots working while you're not watching |
| [Workspaces](09-workspaces.md) | You want to know where a bot's work lives and how to undo it — **built** |
| [How a job runs](10-how-a-job-runs.md) | You want to know what actually happens when an agent works — **built** |
| [Routines](11-routines.md) | You want a job to run on a schedule — **built** |
| [Usage and budget](12-usage-and-budget.md) | You want to know what it's costing — **built** |
| [Workflows](13-workflows.md) | You want an agent to follow a recipe, with your checkpoints in it — **built** |
| [Telegram](14-telegram.md) | You want to be told when an agent needs you — **built** |
| [Capabilities](15-capabilities.md) | You want to control what a bot can reach, and to make a granted thing actually work — **start here before granting** |
| [Businesses](16-businesses.md) | One bot per business, topics per agent — **the shape of the whole thing** |
| [The viewer](17-the-viewer.md) | Watching agents work, in a window — **built** |
| [Glossary](glossary.md) | A word here made no sense |
| [Wiki rules](00-wiki-rules.md) | You're **writing** in this wiki (human or agent) |

## The one-line version

You describe work. KnockBot turns it into a job, an agent does it, and nothing
leaves the building without you seeing it first.
- [[18-setting-up-an-agent|Setting up an agent]] — the wizard, its stages, and why keys never reach the helper
