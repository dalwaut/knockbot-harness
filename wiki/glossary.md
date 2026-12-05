# Glossary

Plain definitions. Each term is defined **here** and linked from elsewhere.

| Term | In plain words |
|---|---|
| **Harness** | The program that runs agents and keeps track of what they did. KnockBot is a harness |
| **Agent** | An AI worker given a job, tools, and limits |
| **Job** | One unit of work in KnockBot's queue, with a state and a history |
| **MCP** | A standard way for an app like ChatGPT to call tools on a server you run |
| **MCP tool** | One named action a server offers — e.g. "create a task" |
| **Read / write tool** | A read tool only looks; a write tool changes something. Some plans allow only reads |
| **Streamable HTTP** | The way an MCP server is reached over the web. The alternative (stdio) only works for programs on the same machine |
| **Tailscale** | A private network joining your machines wherever they are |
| **Tailnet** | Your private Tailscale network |
| **MagicDNS** | Tailscale's naming, so machines reach each other by name. It resolves your `ts.net` name to a **private** address — the reason a local test can fool you |
| **Funnel** | A Tailscale feature that makes one local port reachable from the public internet over HTTPS |
| **Cloudflare Tunnel** | Same idea as Funnel, but on your own domain name |
| **OAuth** | The "sign in and approve access" flow. What ChatGPT uses to reach your server |
| **Dynamic Client Registration (DCR)** | The client signs itself up automatically instead of you creating credentials by hand |
| **Refresh token** | Lets access keep working after the first sign-in expires. Without one, the connection dies quietly |
| **System of record** | The one place that holds the truth. For KnockBot, that's KnockBot |
| **`claude -p`** | The Claude Code command run in one-shot mode: give it a prompt, get an answer back. How KnockBot uses Claude |
| **Sandbox / VM** | A throwaway computer an agent works inside, so mistakes stay contained. **KnockBot has none** — agents work on the real machine |
| **Approval gate** | The stop before anything leaves the building — an email, a payment, a deletion. It waits for a human |
| **Working copy** | A bot's own copy of the files it's working on, with every change tracked so it can be reviewed or undone |
| **Routine** | A bot's standing instruction — run on a schedule, or when something happens |
| **Handoff** | Passing a job from one bot to another, history included |
| **The service** | The part of KnockBot that's always running: schedules and bots. Works with nobody watching |
| **The viewer** | The window you open to watch bots and talk to them. Closing it doesn't stop the work |
