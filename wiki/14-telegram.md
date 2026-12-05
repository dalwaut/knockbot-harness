# Telegram — the knock

> **Status: built.** Needs a bot token from you before it can reach anyone.

Telegram is how KnockBot reaches **you**. An agent parks a job waiting on an
answer, and your phone knocks — wherever you are, whether or not the viewer is
open and whether or not the public door is shut.

## Setting it up

**1. Make a bot.** Message **@BotFather** on Telegram, send `/newbot`, give it a
name and a username. It replies with a token.

**2. Give KnockBot the token.**

```bash
knockbot telegram setup 8123456789:AAH...
```

**3. Pair it to you.**

```bash
knockbot telegram pair
```

It prints a code. Send that exact code to your bot. Done.

> **Why a code?** Anyone can find a bot and message it. One that paired with
> whoever spoke first would send your job questions to a stranger.

**4. Check it.**

```bash
knockbot telegram test
knockbot telegram status
```

## A thread per agent

Pair KnockBot to a **group with Topics turned on** and each agent gets its own
thread — Scribe in one, Ledger in another — created automatically the first
time that agent knocks.

**Setting it up:**

1. Make a group in Telegram, open its settings, turn on **Topics**
2. Add your bot and make it an **admin** with **Manage Topics**
3. `knockbot telegram pair` and send the code **in that group**

It'll confirm topics are on. From then on, a new agent means a new thread — no
visit to BotFather, nothing to paste.

> **This is why one bot beats one bot per agent.** A bot has to be made by a
> human at BotFather, and you're capped at 20. A topic is one API call, so
> creating an agent stays a conversation with the builder instead of a chore.

The board (`jobs`) stays in **General**, so you can still see everything at once.
Answers go back to the thread you were asked in.

Pairing to an ordinary chat still works — every agent just shares it.

## What arrives

```
🚪 Tester needs you
t0016 — Engine selftest

Round 1 of 3. final.md now reads: "Maisie sells lemonade..."
Changed since the draft: cut 'has no loyalty to either of them'.

[ ✓ Go ahead ]  [ ✕ Stop this job ]
```

## Answering

| You do | It means |
|---|---|
| Tap **✓ Go ahead** | Answers "yes, go ahead" and the job carries on |
| Tap **✕ Stop this job** | Cancels it |
| **Reply** to the knock with anything | That text becomes your answer |
| Send `jobs` | What is running and what is waiting |

**Reply to the knock**, not to the chat. The job id is in every message and
that's what your answer is matched on — a loose message has nothing to attach to,
and KnockBot will say so rather than guess which job you meant.

## Why Telegram and not the web

KnockBot **polls** Telegram rather than being called. So nothing has to be open
for it to reach you: the tunnel can be shut, the machine can be behind any
router, and it still works. That's the same reason ChatGPT can't be the live
channel — an MCP server can only answer, never start a conversation.

## Where the token lives

`~/.config/knockbot/telegram-token`, readable only by you. **The token is the
whole bot** — anyone with it can read and send everything. It never goes in the
vault and never in the repo.

Turn it off with `knockbot telegram off`. Jobs still run; the knock just goes to
the log only.

## The job board

Send **`jobs`** and you get a numbered list with a button per job:

```
1. 🚪 Scribe — Draft the post
     Which of the three should I write?
2. ⚙️ Ledger — Chasing invoices
     working, step 3
3. • Tester — Button test
     queued

          [ 1 ]  [ 2 ]  [ 3 ]
```

What needs you sorts to the top. Finished jobs are left off — a board you have
to scroll is one nobody reads on a phone.

## Opening a job

Tap its number and you get the card:

```
🚪 Tester — Button test
t0017  waiting on you · 2 step(s) · round 1 · $0.81

Last: Wrote chosen.md recommending idea 2

Asking:
Should I go with idea 2, the cold-weather regular? Or idea 1
(the margins) or idea 3 (the street rivalry)?

3 file(s)

     [ 1 ]  [ 2 ]  [ 3 ]
     [ ✓ Go ahead ]  [ ✕ Stop ]
     [ 📄 Files ]  [ ± Changes ]  [ ← Jobs ]
```

**The answers it offered become buttons.** If the agent listed 1, 2 and 3, you
tap one. Nothing to type.

> Only a *stated* choice becomes buttons — "1, 2 or 3", or lines beginning
> "1." — never prose. "I read 29 notes and found 22 surprises" is a sentence,
> not a menu, and offering those as answers would be offering ones nobody meant.

| Button | Does |
|---|---|
| **1 / 2 / 3** | Answers with that option |
| **✓ Go ahead** | Answers "yes, go ahead" |
| **✕ Stop** | Cancels the job |
| **📄 Files** | Lists what it made — tap one to read it |
| **± Changes** | The diff of everything it has done |
| **🔍 Why** | The last few steps — the story, not the snapshot |
| **⏰ Later** | Snoozes an hour. "Not now" has to mean something, or the job sits unanswered |
| **✎ Note** | Send feedback **without approving**. The next thing you type goes to the agent as a change to make |
| **⏭ Skip gates** | Finish this job without asking again. What it *would* have asked is recorded |
| **🔁 Again** | Re-run a finished job as a fresh copy |
| **⏸ Pause agent** | Stops that agent taking work. The others carry on |
| **$ Spend** | Today and this week, with the bar |
| **← Jobs** | Back to the board |

Which buttons appear depends on where the job is: a finished job offers
**Again** and not **Later**; one still working offers neither.

> **Note is not approval.** A draft loop needs a way to say "change this"
> without saying "ship it" — so feedback goes to the agent as a change to make,
> and the job stays where it is.

> **Skip gates is per job, never a default.** It is the one button that lets an
> agent finish without stopping, so it is set deliberately each time and what it
> skipped is written into the job.

### The numbers stay honest

Every knock quietly refreshes what the numbers mean. Without that they go stale
the moment a new job appears, and `2 go ahead` answers the wrong one.

Knocks carry the same buttons, so answering never needs a second message.

## Reading files

Tap **📄 Files** and each file is its own button. Tap one and it arrives **in
the chat** as an attachment. Nothing is exposed, nothing needs signing in, and
it works with the public door shut.

`BRIEF.md` and the version-control plumbing are left out: one is what you gave
it, the other is how it's tracked. Neither is a result.

> Files larger than about 45 MB can't be sent — and aren't something you want to
> read on a phone anyway.

## Typing still works

| Send | Get |
|---|---|
| `jobs` | The board |
| `2 go ahead` | Answers job 2 |
| `files 2` | What job 2 made |
| `files 2 1` | That file, as an attachment |
| `help` | The list |
| *reply to a knock* | Answers that job |

---

## Setting up the group, step by step

**1. Make the group**

New message (✏️) → **New Group** → add your bot as the member → name it
(e.g. "KnockBot") → create.

**2. Turn on Topics**

Tap the group name → **Edit** (pencil) → toggle **Topics** on.

**3. Make the bot an admin**

Group name → **Edit** → **Administrators** → **Add Admin** → pick your bot →
turn on **Manage Topics**, and leave the message permissions on.

> **This step is not optional, and not only about topics.** A bot in a group
> can't see ordinary messages until it's an admin — Telegram's privacy mode
> hides them. Without it, pairing looks broken: you send the code and nothing
> happens.
>
> The other way round is BotFather → `/setprivacy` → your bot → **Disable**.
> Admin is simpler and you need it for topics anyway.

**4. Pair**

```bash
knockbot telegram pair
```

It prints a code. Send it **in the group** as a command:

```
/pair knock-1234
```

A command always reaches a bot, admin or not — which is why it's offered that
way. Plain `knock-1234` works too once the bot is an admin.

It'll confirm topics are on. Done — each agent's thread appears the first time
it knocks.

### If pairing doesn't respond

| Check | |
|---|---|
| Is the bot actually *in* the group? | Adding it to the member list, not just mentioning it |
| Is it an **admin**? | Otherwise it cannot see plain messages |
| Are you messaging the **right bot**? | `knockbot telegram status` prints the one the token belongs to |
| Is the service running? | Pairing is done by the service, not by the command |

> **Pairing is handled by the running service.** The `pair` command only leaves
> a code and waits — it deliberately does not talk to Telegram itself. Telegram
> gives each message to whichever caller asks first, so two pollers steal from
> each other: the service would answer your pairing message with something
> unrelated, and the command would sit there seeing nothing.

### Messaging the bot directly

Works too — **if you administer the group**. Commands, the board, opening a job
and answering all behave the same; the reply comes back in the direct chat.

Knocks still go to the group, into each agent's thread. The direct chat is a
second way in, not a second place things land.

> **Why only admins.** A bot in a group can be messaged by anyone who finds it.
> Restricting direct messages to the people who run the group is what stops a
> stranger's DM driving your agents. The list is re-read every ten minutes, so
> adding an admin takes effect without a restart.

### Moving to another chat

Pair again. While a code is outstanding the bot accepts it from **any** chat,
which is how it moves to a group it isn't paired with yet. The old topics are
forgotten on the way — thread ids mean nothing in a different chat — and each
agent's thread is remade on its next knock.

---

## The admin surface

There is **one bot**, not one per agent. Admin isn't a separate bot — it's what
you can do from **General**, while each agent's thread holds its own
conversation.

### Commands

They appear in the bot's menu (the ⌘/paperclip), so they're discoverable rather
than remembered.

| Command | Does |
|---|---|
| `/jobs` | The board |
| `/agents` | The roster — who exists, what each may use |
| `/newagent` | Build one, in conversation |
| `/spend` | Today and this week |
| `/help` | All of it |

### The roster

```
Agents

• Scribe — Writes workshop posts for the Boxwood site
     boxwood · 1 skill(s), 1 connection(s)
⏸ Ledger — Bookkeeping and invoice chasing
     boxwood · 2 skill(s), 2 connection(s) · 3 waiting

  [ Scribe ]  [ Ledger ]  [ Tester ]
  [ + New agent ]  [ 📋 Jobs ]
```

Tap one and you get its card: how it operates, what it may use, what it has cost
this week — with buttons to give it work, change its operating rules, toggle its
capabilities, or pause it.

### Building an agent

`/newagent` asks four things, in order:

1. **A name.** One word.
2. **One main job.** A line.
3. **How it operates — and what it must never do.** This is the one that
   matters: it travels with every job, and it's what an orchestrator reads and
   honours. Write the limits here rather than assuming them.
4. **Which business**, or `-` for none.

Then its topic is created and you're taken straight to its capabilities, because
a new agent can do nothing until it's granted something.

Send `cancel` at any point to drop it.

### Granting capabilities

```
What scribe may use
Tap to grant or take away.

  [ ● bb-supabase ]    [ ⚠ asks you ]
  [ ○ bb-post-ideas ]  [ ▶ just does it ]

● granted   ○ not granted
▶ just does it   ⚠ stops and asks you   ✋ you do it, always
```

Left button grants or takes away. Right button cycles what happens when it is
used: ▶ → ⚠ → ✋. Both are policy decisions, so both belong on a phone.

> **Credentials never go through this chat.** Granting says *which* connections
> an agent may use; the secret itself is entered locally with
> `knockbot cap add`. An AI conversation is the last place to type a password,
> and a Telegram thread is the last place to keep one.

## What it costs

`/spend` in the group — the total first, then every agent in it:

```
boxwood — $18.60 this week
$8.98 today

• Poster — $17.20
• Ledger — $1.40
• Inbox — $0.00

across everything: $22.10 of $25.00 this week
```

The total is what you want at a glance; the breakdown is what you want when the
total surprises you. Agents that cost nothing are still listed — a zero says
that agent did not work, not that it is missing.

### Weekly, without asking

```bash
knockbot business spend-report boxwood --every "Tuesday 08:00"
knockbot business spend-report boxwood          # what is set
knockbot business spend-report boxwood off
```

It posts the same report into the group on that schedule. Plain English, the
same shapes a routine takes.

## Finishing with a job

**Stop** and **Close** are different things, which is why both exist:

| | |
|---|---|
| **✕ Stop this job** | End it where it is. Offered while it is still going |
| **✓ Close job** | You have read the result and are done with it. Offered once it has finished |

A finished job **stays on the board until you close it**, marked *"finished —
read it and close it"*. Dropping it the moment it ends means a result nobody
looked at quietly disappears.

Closing is recorded — when, and that it happened — so a job can be looked at
again later:

```bash
knockbot jobs            # what still needs something; closed ones are counted, not listed
knockbot jobs closed     # the ones you have finished with
knockbot jobs --all      # everything
knockbot close t0022
knockbot close --finished   # everything that has ended and not been read
```

## One conversation, two windows

Telegram and the viewer are not two products. Anything an agent says is said
once, kept once, and shown in both places in whatever shape that place has — a
bubble on the desk, a message in its topic on the phone.

- **Plain text in an agent's topic** goes through the same conversation the
  viewer uses. The agent decides whether it answers its outstanding question,
  asks for work, or is just talking — rather than Telegram deciding for it and
  turning "can we shorten that" into a second job.
- **Its running commentary** — picked this up, finished that step — appears in
  the topic too, with the files that step made.
- **Knocks are not doubled.** A question, a gate, a finish and a failure already
  arrive as a card with buttons, so they are not mirrored a second time.
- **Work it offers** arrives with a **Start it** button, the same offer the desk
  makes as a form. The button carries the line that made the offer, so accepting
  one cannot start a different job than the one you read.
