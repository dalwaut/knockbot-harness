# Agents: scoping, screens, and the builder

Design record from the 2026-09-09 session. Nothing here is built.

## One agent, one scoped job — and a new business gets new agents

**Settled.** When a second business arrives, we create **new agents** rather than
widening existing ones.

The reasoning, in Dale's words: *"so that they get the correct workspace, they
get the correct logins and that sort of thing and we don't clog one agent with
the rest of another agent's access and memory."*

| What scoping per business buys | |
|---|---|
| **Workspace** | Each agent works in its project's folder. No cross-business file mess |
| **Credentials** | An agent holds only that business's logins |
| **Memory** | Context stays about one business, so it stays useful |
| **Blast radius** | A mistake is confined to one business's material |

> [!warning] Scoping is cleanliness first, a wall second
> Agents share one workspace root and one credential store — GrokBot's own
> guidance applies: *"don't treat separate Bots as separate security
> boundaries."* Per-project **workspace folders** and **per-agent credential
> grants** are what turn scoping into something closer to a real boundary. Build
> those two, or the scoping is only tidiness.

Cost to watch: more agents means more setup, which is exactly what the builder
below is for.

## ChatGPT as an orchestrator

The MCP connector exists so ChatGPT can do what Dale would do by hand in the
KnockBot window: look at the agents, and put a properly shaped task on the right
one's list — recurring or not.

The value is that the ChatGPT projects **already hold the context**: the right
structure, the right voice, the right definition of done. Re-typing that into
KnockBot loses it.

Sequence, later: ChatGPT creates **tasks** now; creating **agents** is a
candidate for later, once the agent definition is settled and there's a builder
to imitate.

## Agent detail screen

Per agent, editable:

| Section | Holds |
|---|---|
| Identity | Name, one-line job, how it operates (the limits live here, not in a settings page) |
| Skills | Which skills it may use, from the shared list |
| Connections | Which logins/services it may reach, from the shared list |
| Memory | What it remembers — viewable and **editable**, not a black box |
| Scope | Project/business, workspace path |
| Task list | What's waiting, running, done |
| Icon | Its character and state animations |

The builder (below) is reachable **from this screen**, so editing an agent with
AI help is the same act as creating one with AI help.

## The icons

Little character icons, KnockBot's own — the one GrokBot feature Dale
explicitly wants a version of.

Requirements as stated: **animated eventually**, showing state, **with variants
so they feel alive and active — not a single stagnant "working" or "idle" pose.**

| State | Needs |
|---|---|
| Idle | Several idle variants that cycle. Not one frozen pose |
| Working | Varied activity, not a spinner |
| Waiting on you | Unmistakable — this is the state the knock exists for |
| Blocked / errored | Clearly different from waiting |
| Off | Visibly asleep, not just greyed out |

> Nothing about GrokBot's actual icon set or layout has been captured yet.
> Screenshot the reference before drawing.

## The setup wizard

Asked for 2026-09-09: a wizard **inside the application** that connects an
outside service — and, for the other direction, **exposes KnockBot's own MCP
server with the connection details already filled in**.

Concretely, the wizard should hand over what a connector form asks for rather
than making someone assemble it:

| It produces | From |
|---|---|
| Name and description | Fixed strings |
| The server URL | The tunnel it just brought up |
| Authentication choice | Always OAuth |
| Client id / secret / auth URL / token URL / scope / PKCE | `--mint-client`, which already prints exactly this |

`spike/knockbot_spike.py --mint-client` is the command-line version of this
screen. The wizard is that, plus starting the tunnel, plus copy buttons — and it
should say which door is currently open and offer to close it.

## The agent builder

A guided way to build an agent — scope it correctly, pick its skills, write its
"how it operates" text. Its own screen, **and** reachable from the agent detail
screen so the same tool edits an existing agent.

Why it matters more than it looks: if a new business means new agents, the
per-agent setup cost is paid over and over. The builder is what keeps
"one agent, one job" from becoming tedious enough that someone widens an existing
agent instead.

The builder writes the same three fields a human would: **short name · one main
job · how it operates**, plus skills, connections and scope.

## Controllable lists — skills, connections, and anything else an agent uses

Dale's proposal, marked *"not necessary to build but might be useful"*:

- **Import a thing once** — a skill, a connection — and it lands in a shared list.
- On the agent detail screen or in the builder, **enable/disable** per agent.
- A **global toggle** turns one thing off for *every* agent at once.

**Recommendation: build the data model early, the screens whenever.** The
registry is the natural home for two things we need anyway:

| It also gives us | |
|---|---|
| **Credential scoping** | "Which connections may this agent use" is the same list |
| **Approval boundaries** | A skill can carry its own approval rule, the way GrokBot's skills do |
| **A kill switch** | One toggle stops every agent touching a service that's broken or compromised |

A registry with per-agent enablement is a small table and a join. Retrofitting it
after agents hold their own ad-hoc skill lists is not.

## The viewer should not look like a web page

Settled 2026-09-09. Dale: *"I want it to be like a normal application that you
launch from the desktop… without the tabs and browser top."*

Two stages, deliberately in this order:

| Stage | What | Why now / why later |
|---|---|---|
| **Now** | Web viewer, served by the Go binary, **launched as an app window** | Quickest route to a working UI, and one implementation. A web app manifest plus a `.desktop` entry gives a windowed, chrome-less app in the super menu — the same trick [[Streaming Deck]] uses for the streaming services |
| **Later** | A genuinely native window, no browser | **Wails** is the natural route: the service is Go already, and Wails wraps a Go app in the system webview with a real window. Tauri is the alternative if we want Rust in the picture |

The rule that keeps this from becoming two products: **same UI, different shell.**
The native version wraps the web viewer; it does not reimplement it.

Remote access stays the browser — and that need is largely covered by Telegram,
which is the live channel from anywhere by design.
