# Routines

> **Status: built.** Schedules fire and create jobs. Nothing has run overnight yet.

A **routine** is a standing instruction: run this job on a schedule. It's why
KnockBot is a service and not an app you open — without routines, an agent is
only useful while you're typing at it.

## Adding one

```bash
knockbot routine add ledger "Chase overdue invoices" \
    --every "every Monday 08:00" \
    --details "Anything unpaid past 30 days. Drafts only."
```

It tells you what it understood, which is the point:

```
r001 added: Chase overdue invoices
  understood as: Monday at 08:00
  first run: 2026-09-14T08:00:00
```

> A schedule nobody can read is worse than no schedule — it looks set up and
> never fires. KnockBot refuses one it can't parse, at the moment you write it.

## Schedules it understands

| You write | It means |
|---|---|
| `every Monday 08:00` | That weekday, that time |
| `Monday and Thursday at 9am` | Both days |
| `every day at 08:00`, `daily 6pm` | Every day |
| `weekdays at 18:00` | Monday to Friday |
| `weekends 10am` | Saturday and Sunday |
| `every 30 minutes`, `every 2 hours` | An interval |
| `9:30am` | Every day at that time |

## Managing them

```bash
knockbot routine list
knockbot routine off r001     # paused is a state, and it's shown as one
knockbot routine on r001
knockbot routine remove r001
```

## What happens when it fires

A real job lands on the agent's list, with its own working copy, exactly as if
you'd assigned it — and the job says where it came from (`routine r001`).

## Two things it won't do

**It won't fire twice.** The check and the mark happen together, so a slow tick
can't fire the same routine two ways.

**It won't try to catch up.** A routine missed while the machine was off runs
**once, late** — not once for every slot that passed. Ten copies of Monday's
briefing arriving on Thursday helps nobody.

## In the app

An agent's page has a **Routines** tab, and its chat has **⏱ Routines** at the top.
Each routine says when it runs in the words it was understood as, when it runs
next, what it does (a workflow or a brief), what it checks first, what that check
said the last time it looked, and how many times it has run and skipped.

**New routine** opens over the page with two ways in:

- **✦ Describe it** — one or two sentences: *every weekday at 8am, work through
  new suggestions, but only if one hasn't been dealt with yet*. The helper builds
  the whole routine **from what the agent already has** — its job and rules, its
  own workflows, and the places its connections reach — and fills the same card
  you would have filled in, with a sentence at the top saying what it adds up to.
  Anything it could not do within those bounds, or had to guess, it says. The
  service checks the draft rather than trusting it: a workflow the agent does not
  have is removed, and a check looking outside the agent's places is flagged.
- **Set it up myself** — the same card, empty.

The card is three sections — **What**, **When**, **Only start when** — under the
sentence it all adds up to.

**When** has the common ones — every hour, every day at 08:00, weekdays, Mondays —
and **Custom…**:

| Repeat | You choose |
|---|---|
| Every day | one or more times |
| On certain days | Mon–Sun, and one or more times |
| Monthly, on a weekday | 1st / 2nd / 3rd / 4th / last, the weekday, and times |
| Monthly, on a date | the day of the month (the 31st runs on the last day of a shorter month), and times |
| Every few hours / minutes | how many |

The picker writes the same plain words a person would type — *the 1st Friday of
the month at 08:00* — so there is one parser and one meaning, and it reads back
what it understood and when it next runs.

**Only start when** is a dropdown, and the fields under it change with it. The
helper that writes a check from a sentence is tucked under it until wanted.

## Only start when…

A routine can check whether there is work before it spends anything. The check is
answered without a model, on this machine or another (`user@host:/path`), and if
it cannot tell — a host is down, a path is wrong — the routine **skips and says
why**. It never guesses.

| Only start when… | Asks |
|---|---|
| **Something is in a folder** | the folder has anything, or only folders, in it |
| **Something changed** | names, sizes or times under the place differ from last time |
| **A file contains…** | some file (optionally only ones named e.g. `suggestion.md`) has — or does **not** have — a pattern |
| **A file gains lines** | a file has more lines than last time |
| **A command says so** | a command run in that folder exits 0 |

**Test it now** asks the check from inside the service — the same place a routine
will ask it — and says whether it would start or skip, and why.

**Or tell me when, and I'll set it up**: say what counts as work, and roughly where
to look. The service reads what is there, and the first lines of one file so the
format is real rather than guessed, and the helper writes the check — in fields,
and in one plain sentence. If it is not sure what marks something as handled, it
says so and asks, and gives its best guess to test.

> [!tip] When items stay after they are handled, "not empty" is the wrong check
> The Vela suggestions folder keeps every suggestion, handled or not — so it is
> never empty and a not-empty check wakes the agent every time. The right check is
> *a `suggestion.md` that does not contain `^- status: closed`*. From the live
> service: six folders, four still open.
