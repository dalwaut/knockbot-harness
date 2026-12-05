# Memory and teamwork

> **Status: the private half is built.** Every agent has its own folder that
> outlives any one job — `<workspace>/agents/<agent>/` — and it is the only
> place outside the current job's working copy it may write. Notes it needs
> between jobs live there: Poster keeps `offered.json`, so it knows which post
> ideas it has already put in front of you and stops offering the same five.
> Teams and handoffs are still designed, not built.
>
> **The business's brain is built and wired** — the connection, the prompt and
> the commit trigger. Vela is the first business to have one.

## Three kinds of memory

| | Private to one bot | Shared by all bots | The business's brain |
|---|---|---|---|
| **What** | Its role, its preferences, summaries of its past work, its conversation with you | Files in the workspace, credentials, the job history | What the owner of the business says is true about it: standing rules, standards, prices, decisions |
| **Who writes it** | The bot | Any bot on the business | **The owner.** A bot proposes and stops |
| **Why** | Your email bot's chat history is noise to your analytics bot | Work has to be handed over somehow | So a bot starts a job already knowing the business, instead of being told the same five facts every time |

Your conversation with a bot stays **that bot's**. What it produces goes in the
shared workspace where anyone can pick it up.

The third one is the odd one out, and that is deliberate: it is the only memory
the bot does not own. The first two are **what a bot remembers**. The brain is
**what is true**.

## The business's brain

A brain is a separate thing — one vault of Markdown per owner, which they edit
themselves — and KnockBot reaches it as an ordinary connection. Nothing about
the vault's shape lives in KnockBot: it asks the brain, and the brain answers.

A brain is granted as **two** capabilities, because reading and writing sit on
opposite sides of the approval gate:

| | Approval | What the bot can do |
|---|---|---|
| `brain-<business>` | **none** | Read the standing context, search, read a note, ask what changed |
| `brain-<business>-propose` | **required** | File one proposal, and nothing else |

One capability doing both would mean either the search stops and asks you every
time, or the write never does.

A bot granted either is told, in every job and every conversation (one paragraph,
built in `internal/prompt.Brain` and called from both paths, because for two months
it was told in a job only):

- the brain is the **source of truth** for this business, not a reference to consult
- where the brain and its own notes disagree, **the brain wins** and its note is stale
- where the brain and a live system disagree, **say so** — don't quietly pick one
- it **cannot change** anything in there

### A proposal is not truth

A bot that establishes something the brain does not know files a **proposal**.
Two gates, and they ask different questions:

| Gate | The question it answers |
|---|---|
| KnockBot's approval | Was the bot right to act? |
| The owner promoting it | Is it actually true? |

So an approved proposal lands in the brain's own `Proposals` folder, marked as a
proposal and attributed to the bot. It is not a fact until a person moves it,
and nothing else reads it as one.

### A change the owner makes can start a job

The brain is version controlled, so a change is a commit — with the diff, the
author and a sha. A routine's **Only start when** gate reads that:

```bash
knockbot routine add scout "Act on the ad rate card" \
  --every "every hour" \
  --place "/home/ops" \
  --check-command "/home/ops/.local/bin/brain-signal check Vela 'Facts/Ad Rate Card.md' --advance"
```

No `--command`, so the bot **thinks**: the gate decides whether there is
anything to think about, and the bot reads what changed with `brain_changed`.
The one-line why names who changed what, because the first question about any
job a routine started is who asked for it.

> **Watch a named thing, never a whole business.** The path at the end of that
> check command is the most important part of it. Drop it and the gate answers
> "something in Vela changed", which starts a thinking job whose first task is
> working out whether the change was any of its business — and that job costs
> money whether the answer is yes or no.
>
> This was tried the wrong way round on 2026-10-05. `scout` had never spent a
> penny on a model, because both its routines are `--command` routines. One
> business-wide brain watch would have made it cost real money on any afternoon
> the owner spent editing, mostly to conclude "not mine". A model may decide
> **what to do**; it must never be what decides **whether there is anything to
> do**.

`--advance` matters and is easy to get wrong. KnockBot keeps only the **first
line** of a check's output, so a briefed routine never runs a second command —
nothing would move the signal's marker, and it would fire on the same change
for ever. Use `brain-signal run` instead of `--advance` only in the other
shape: a `--command` routine, where stdout is the message and no model is in
the path.

Two things never fire it: the brain's own generated pages, and anything a bot
wrote — otherwise a bot filing an outcome wakes itself up, forever. Who counts
as a person is the `people` row in the brain's own schema, which is an
allowlist: a bot added later cannot wake itself up by having been forgotten in a
list of bots.

> **Setting one up:** `knockbot cap add` names "the business's brain" in the
> service catalogue, or do it from flags — see `15-capabilities.md`.

## A bot perfects its own instructions

A bot's desk is what it remembers. Its **standing instructions** are what make it do
things, and it can correct those from a conversation too:

| It may reword | It may never change |
|---|---|
| A routine of its own: the brief, the title | When it runs, whether it runs, what it checks first |
| A step of a recipe for its business: what it does, what it reports | A checkpoint, an approval, what runs after what, adding or removing a step |

Say "your weekly summary is too long, just the three numbers" and the brief changes
as it answers. The reply says what changed, and names the schedule to make clear it
did not move.

Two things it is not offered at all, rather than being offered and refused:

- A **command routine** has no brief a model reads. Its work is a command that runs.
- A recipe **offered to every business** (no `project`) is not one agent's to edit,
  because one bot's wording fix would reach every business that runs it.

> **A gate is never a bot's to move, including its own.** `Checkpoint` and `Approval`
> sit in the same part of a recipe as the instruction, so this is not a policy: the
> function a bot's change goes through has no way to name them.

## Context moves on purpose, never by accident

Nothing is copied between bots automatically. Context moves when someone moves it:

| Way | Looks like |
|---|---|
| **A shared file** | Analytics writes `october-summary.md`; Inbox reads it |
| **A handoff** | "Ledger, take this from here" — the job changes owner, with its history |
| **A direct message** | One bot asks another a question — **built**, see below |
| **A group** | Several bots on one job — **a roundtable is built**, see below |

Automatic memory sharing sounds helpful and isn't: every bot ends up carrying
every other bot's context, and none of them stay focused.

### Asking a colleague

A bot granted **Ask another agent a question** can put one to a colleague mid-job and
get the answer on its next step. It carries on working while it waits.

| | |
|---|---|
| Who it may ask | any agent at the same business, plus any agent marked **coordinator** |
| What that costs | a think, charged to the agent that answered, with a limit of 10 questions a day and no way to turn it off |
| What the colleague may do | read, and answer. It cannot send, publish or change anything because it was asked |
| Where it shows | both agents' threads: the question, then the answer |

The `coordinator` mark is the one exception to the business wall, for a watcher like
Overwatch that sits in one business and is the thing every business may ask. Give it
to a watcher, never to an agent doing business work.

> **A question is not a handoff.** If what one bot needs is *work doing*, that is a
> handoff, and it is bounded differently: by name, by a daily cap, and by whether a
> person presses the button. A question needs no press, which is why its cap cannot
> be lifted.

### Calling several in at once

When one question is worth more than one view, a bot granted **Call several agents in
on one question** puts it to a few of them together.

> **The bot that calls the group runs the job.** Calling one moves nothing: not the
> work, not the deadline, not the decision. The others give their view and go back to
> what they were doing. That is the whole difference between a group and a handoff.

A group has a **kind**, chosen when it is called:

| Kind | What it is |
|---|---|
| **Roundtable** | A round of views on one question. Each answers separately and does not see the others |
| **Shared thread** | Two rounds. Everybody says something, then everybody sees what the others said and may answer it |
| **Led** | One of them says who should be asked what, and the others are asked that |

A lead directs the **conversation**, never the work. "Do this" from a lead is a view like
any other, and the bot that called the group still decides, because the job never moved.

**A group you want to lead yourself is a question, not a group.** Asking you something
parks the job until you answer, which is what a bot's ordinary question already does, so
the harness points it at that rather than having two ways to ask you the same thing.

Four at most, never itself, and everybody in it has to be somebody that bot could have
asked on its own: a group is not a way round the business wall. A kind that is not
built says so plainly rather than quietly doing something else, because for a led group
"something else" would be a handoff.

## Memory is a summary, not the truth

A bot's memory is **what it remembers**, which drifts. The **system of record is
KnockBot** — the job, its state, its history.

> For anything that matters, a bot should check the current source rather than
> trust its own memory. This is xAI's own advice about GrokBot, and it applies
> here for the same reason.

Where the business has a brain, **that is the current source** for anything the
owner decides — rules, standards, prices, who matters. A bot preferring its own
summary over the brain is the exact failure the brain exists to remove.

## Teams

Groups of bots working one job together — that's a **later** feature. Nothing
about it gets built until a single bot finishes a single job start to finish.
