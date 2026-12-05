# The viewer

> **Status: first version.** Three panes, live, and it is its own app rather
> than a copy of the chat.

```bash
knockbot open        # or "KnockBot" in the app menu
```

A Chromium `--app` window: no tabs, no address bar. The difference between an
application and a page.

## What it shows

```
┌──────────────┬───────────────────────────────┬──────────────────┐
│ boxwood    │  Poster                       │ t0026 — working  │
│              │  Reads the vault for ideas…   │  copy            │
│ ◐ Poster   2 │                               │ status  running  │
│   working    │  ● Chase invoices      t0031  │ workflow …       │
│ ◍ Ledger     │    step 3 — working           │ step    publish  │
│   idle       │    [ Stop ] [ Close ]         │ cost    $0.81    │
│ ⬡ Inbox      │                               │                  │
│   paused     │  ● Post 4              t0030  │ Files            │
│              │    Which topic should…        │  draft.md        │
│              │    [1] [2] [3] [Reply…]       │  draft.meta.json │
│              │                               │                  │
│ $18.60 week  │                               │ Changes          │
└──────────────┴───────────────────────────────┴──────────────────┘
```

**Left** — agents, grouped by business, each with its own icon. A badge counts
what is waiting on you; a dot means it is working.

**Middle** — that agent's jobs, what needs you sorted to the top. Buttons on
each: the answers it offered, approve and refuse at a gate, stop, close.

**Right** — the job's working copy: status, workflow, step, cost, the files it
has made (tap to read one), and the diff so far.

## It is live

The service pushes a change whenever anything moves — a step finishes, a job
parks, a knock goes out — and the page redraws. No polling, and no refresh
button worth pressing.

**The app reloads itself when the service changes.** A window can sit open for
days, and "did you reload?" is not a reasonable thing to ask somebody about
their own application: the state carries the build it came from, and a viewer
that sees a new one reloads. Yesterday's app running against today's service is
a whole class of bug that looks like the fix never happened.

**Nothing has to be reloaded to be seen.** Create a business, rename an agent,
grant a capability: it is on screen as soon as the service confirms it. New
elements fade in over 240ms and removed ones fade out; anything that has only
changed its words changes them in place, without a flicker, because a card that
blinks every time a cost ticks up is worse than one that sits still. A draw
builds the new screen off to one side and patches the difference into the live
one — so a file you have opened stays open, and a half-typed sentence stays half
typed. `web/tests/patch.html` proves it in a real browser.

> **A heartbeat is not a change.** The stream also sends a comment every twenty
> seconds so an idle connection is not dropped, and the viewer ignores it. It
> used to arrive as a change event every three seconds: every card rebuilt,
> every animation replayed, and anything half typed vanished. It looked like the
> page reloading itself. The viewer now also compares the state it fetched
> against the state it is showing and does nothing if they match.

That is the thing the chat could not do. A step takes minutes, and in Telegram
those minutes are silence; here they are a step name, a growing diff and a
rising cost.

## The icons

An agent is a flat shape with two capsule eyes. The silhouette, the colour and
where the eyes look all come from the agent's id, so the same agent looks the
same everywhere and nobody has to draw one.

Animated states — idle variants, working, waiting on you — come later. The
system is built for it: expression is two rotated capsules, so a state is a
transform rather than a redrawn character.

## Editing an agent

The **Agents** section is the agent's own page, and it is editable in place —
the card becomes the form, and the save is the only filled button on screen.

- **What it does** — the one line the roster and the Telegram topic header show.
- **How it operates** — its standing rules, read before every step. It cannot be
  saved empty: an agent with no rules is an agent with no limits.

Under those, everything it could be granted:

```
Connections
  Boxwood post ideas (vault)   bb-post-ideas          [ Granted ]
  The post idea list · reaches a folder
  BEFORE ANYONE USES THIS   [ Just do it ] [ Ask me first ] [ Never ]

  Boxwood Supabse              bb-supabase            [ Grant ]
  Read and write to the site's supabase project · reaches a server
```

Granting is one tap, and it writes to the same store the chat writes, so the two
surfaces can never disagree about who may use what. Held capabilities sort to
the top; a connection says what it actually reaches, and one that reaches
nothing says so before anybody grants it.

> **Approval belongs to the capability, not to the grant.** Those three buttons
> change the rule for every agent that holds it. The screen says "before anyone
> uses this" for exactly that reason.

## Giving an agent work

**New job** on an agent's Work screen, or **Give it a job** from its row on the
business page. It asks for the same things the chat does and refuses the same
way:

- a **title**, one line, which is what the list and the knock will call it;
- a **brief** — what to work from, what done looks like, what not to touch. Five
  words is not a brief. An agent given only a title invents the rest, which is
  expensive and usually wrong;
- **how it should work**: just the brief, or one of the workflows on this
  machine, each a recipe with its own steps and gates;
- **repeat**: once, or on a schedule, in the same plain English a routine takes.

This is the piece that makes Telegram genuinely optional. Without it the viewer
could watch, answer and approve but never *ask* for anything — which would make
the chat compulsory by the back door.

## Work is the conversation

The header says what the agent is **doing** — working on something and which
step, waiting on you about something, so many waiting to start, paused, or idle.
Its one-line job is a fact about the agent and lives on its profile; a header
that says "posts blog content" while nothing is running is telling you about the
job description rather than the day.

The centre pane **is** the chat, the way GrokBot's is — an owner talking to
somebody who works for them. Work does not get lifted out of it into cards of
its own: the agent narrates itself: what it picked
up, what each step did in its own words, what it wants to know, what it
finished. You answer in the same box.

What happens to what you type depends on what the agent is waiting for, which is
how it works with a person and the reason there is one box rather than three
forms:

- it asked you something → your message is the answer, and it carries on;
- it is at an **approval gate** → your message is noted, and it says so: a yes
  typed in a sentence is not approval. The gate needs the button, which is on
  the message itself;
- it **asked you a question** → the agent decides whether what you said settles
  it. Picking one of its options does; so does telling it plainly what to do.
  Asking its opinion, asking for more choices, or asking how it is getting on
  does not — it answers you and goes on waiting;
- otherwise it **answers**, for itself, with its own work in front of it. That
  is a real call: read-only, its own job folder, one short reply. Ask how far it
  has got and it says what is done and what is left, because it can see.

It never starts work because a sentence sounded like a request — asking "how far
have you got" once created a second job. If it understands you to want something
new it **offers**: a title, what it understood, and a **Start it** button. The
press is the consent, exactly as at a gate.

When a message is about a job, the job does not move into the middle of the
sentence — it is a **pill** underneath: its state, its title, what it has cost,
and one click to open it in the right-hand pane. The full list is **▤ Jobs** at
the top, and everything about one job is in the pane.

A numbered list is a menu, not prose: the question stays a question and each
choice becomes a button with its own words on it, stacked one per line. Nobody
types "3". Once that job has moved on the choices stay in the message as a
record of what was on the table, greyed rather than gone.

A link in a message is live, and the first one or two get a **card** — title,
description and site, fetched by the service, because the viewer is a local page
and cannot read another origin. It is a preview, not a renderer: enough to know
whether to click.

Files it mentions are chips on the message, and only on the message whose step
actually made them — a draft repeated under six messages is noise, and the sixth
copy is the one nobody reads. Clicking one opens **the file in a window of its
own**, over the app, closed with Escape or a click outside — and it is rendered
rather than dumped: markdown gets its headings, lists and links, JSON and code
get colour, and **Raw** shows the bytes if that is what you wanted. Clicking one opens the working copy
beside the conversation, already showing that file.

The box sits **below** the conversation, outside it — not stuck to the bottom of
the scroll. A message must never end up underneath the place you type.

**⊕ With a workflow**, next to the box, opens the structured version of the same
request — a recipe to follow, a schedule to repeat on — above the box you were
typing in, because it is the same conversation and not another screen.

Answers and approvals given with the buttons appear in the thread too. Two ways
to do the same thing have to leave the same trail, or the conversation is a lie.

### One card, not four messages

A job does not narrate itself line by line any more. Its steps fold into **one
card** that updates in place: the workflow's plan across the top — grey for what
is still to come, amber for what is in hand, green for what is done — and
underneath it, the latest thing the agent actually said. Published, recorded,
finished, finished was four messages for one event, and only the last was read.

Questions and gates stay as messages of their own, because they need an answer
and an answer needs somewhere to be.

### At a gate

An approval shows what it is approving. The message carries the draft itself —
rendered, scrollable, with **Open it** for the whole thing — then three answers,
because a gate has three: **Yes, go ahead**, **Changes first** (say what should
be different and the work goes back a step and returns), and **No, hold it**.
Asking for a change used to mean another question and another round of the
decision you had already made. Anything else the job made is a chip beside it.
Approving something you cannot see is not approving it.

### The right-hand pane

GrokBot's right pane is the agent's cloud computer. We have no VM, so the slot
holds what a job actually is: state, workflow, step, cost, when it was asked
for, the question it is waiting on, the brief, the files, and the diff — plus
the buttons that settle it. Approve, refuse, the answers it offered, stop,
close, run again. The conversation never has to carry a control panel.

### How it looks

An agent's icon is derived from its id — shape, colour, and where its eyes sit —
and any of the three can be chosen instead, on its Profile tab: eleven colours
(black among them, because black is a choice here and not a mistake), the six
silhouettes, and eight eye positions. **From its name** puts any of them back.

### How it talks

An agent has a **voice** as well as rules: brisk, warm, dry, whatever suits. It
is edited on the Profile tab, sits in its prompt *after* the limits and is
labelled as manner, so "be relaxed about it" can never be read as permission to
be relaxed about the rules. Its step summaries are written as one colleague
telling another what they did — not a commit message, not a status field.

## What it has on

**▤ Jobs** sits at the right of the header, next to Pause agent, on both the
Work and Agents screens. It drops a list of everything that agent has open —
newest need first — and closes when you click anywhere else. Clicking a job
opens its working copy.

The same list has a tab of its own on the agent's page, between Profile and
History: **Jobs** is what is open now, **History** is everything it has ever
been given.

### The seven states

A job is only ever in one of these, and the colour is the state:

| | State | Means |
|---|---|---|
| 🟢 pulsing | `running` | an agent is working on it now |
| 🟠 pulsing | `waiting on you` | stopped at a gate, needs an answer |
| ⚪ | `waiting` | on the list, nobody has picked it up |
| ⭘ | `paused` | stopped by hand, or out of credit |
| 🟢 | `done` | finished |
| 🔴 | `failed` | stopped short |
| 🔴 | `cancelled` | called off |

Green means going: pulsing while an agent is on it, steady once it landed. Amber
is the only colour that means *you*. Grey is sitting still. **Closed** is not a
state — it is a job of any state that has been filed away, and closed jobs only
appear under History.

Every list that shows states carries a legend, because a colour on its own is a
quiz.

## An agent's history

**History** on an agent's page swaps the pane, keeping its face at the top:
every job it has ever been given, newest first, with what each one cost over its
whole life rather than this week's share of it. Clicking one opens its working
copy in the side pane, finished or not.

The agent itself can be renamed, moved to another business — its finished jobs
keep the business they were done for, because that is what happened — and
deleted, but not while it has work open. Its finished jobs stay in the record:
deleting somebody does not undo what they did.

The **Skills** section lists the registry the other way round — each capability,
who holds it, and the switch that turns it off for everyone at once.

**Creating one stays at the desk.** A new capability means a key, a certificate
or an account, and those are never typed into a chat window:
`knockbot cap add`, then `knockbot cap test ID`.

## Businesses

The **Businesses** section is where one gets made, and it is the only screen in
KnockBot that takes a secret.

```
boxwood                                        @Boxwood_KnockBot
  group          paired · 1 topic
  agents         1
  weekly report  Tuesday 08:00
  Weekly spend report   [ Tuesday ] [ Monday ] [ Friday ] [ None ]
  [ New agent ]  [ Pair again ]
```

A business card is a summary you can click. Its own page carries the face, the
numbers, and **who works here** — every agent in it, folded:

```
▸ ◍ Poster      Reads the vault for ideas…          ● 2 waiting on you
▸ ◍ Ledger      Bookkeeping and invoice chasing     ● working
▾ ◍ Inbox       Email triage and drafting           ● idle
     ● Chase the September invoices   running · publish · $0.81   t0031
     [ Open Inbox ]  [ Pause ]
```

Opening one shows what it is doing right now and nothing else on the screen
moves.

Each business — its card in the list and its own page — has **Jobs (n)**, folded:
open it for every job in flight across that business's agents. Finished and
filed-away jobs are left out; a failed one stays, because it still needs looking
at. Clicking a job opens that agent's conversation with the job beside it. Jobs
themselves stay per agent; this is only a view of them. Everything you can *change* about a business lives on that page too, so
the list of businesses stays a list.

**Add a business** asks for an id and, optionally, what to call it. That is the
whole requirement — **Telegram is a connection a business may have, not what a
business is.** Without it, knocks arrive in the viewer and nothing else changes.

**Connect Telegram** is a four-step wizard on the card: make the bot at
@BotFather, make the group and turn Topics on, add the bot as an admin with
Manage Topics, then paste the token. The token is checked against Telegram
before anything is saved, written to this machine with owner-only permissions,
and never shown again — not even in part, and not in an error message. A pairing
code then appears: send `/pair knock-1234` in that group and the service, which
is already polling, claims it. **Disconnect** removes the token from the machine
and forgets the group; agents, jobs and history are untouched.

A business can be renamed — the label is only ever displayed, because the id it
was made with is in every job and every workspace path — and deleted, though not
while agents still belong to it. An agent whose business has gone is an agent
whose jobs have nowhere to live.

> **Why here and not in the chat?** Keys, certificates and account credentials
> never travel through Telegram. The viewer is not a chat — it runs on your
> machine and answers 404 to anything arriving through the tunnel — so it is the
> desk, and the desk is where a secret may be typed.

**New agent** takes an id, its one main job, and how it operates. The rules
cannot be left empty: they travel with every job it ever runs, and an agent with
no rules is an agent with no limits. If the group is paired, its Telegram topic
is made at the same time, so there is somewhere to talk to it immediately.

## It is not reachable from the internet

The tunnel proxies the whole port, so every route is exposed the moment the door
is open **unless it says otherwise**. The viewer and its API answer **404** to
anything arriving through the tunnel; a connector gets `/mcp` and the sign-in
endpoints and nothing else.

```
$ curl -H "Tailscale-Funnel-Request: ?1" http://127.0.0.1:8787/api/state
404
```

## Still to come

- Animated agent states
- Creating an agent, and creating a business with its bot
- A place to read and edit a workflow
- Its own writing — the wording is the chat's for now, and deliberately so

## Developer items

**Settings → Developer items** decides whether test material is shown. **Off**
(the default) is the app as it would be handed to someone: no engine self-tests,
no trial routines, no jobs those ran — they are left out of what the service sends
the page at all, not just hidden by it. **On** shows them, each with a **TEST**
badge, and puts a **Test material** switch on every workflow, skill or connection,
agent and routine so anything new made while trying things out can be marked and
tucked away with the same toggle.

A workflow marked as a tool is test material, and so is any job run from one.
