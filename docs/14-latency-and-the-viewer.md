# Where the lag actually is

Measured on `t0025`, a real `Boxwood-ideas-post` run, 2026-09-11.

| Time | What |
|---|---|
| 21:21:00 | step 1 starts |
| **21:22:17** | **step 3: the post is live, both vault files written** |
| 21:23:13 | step 4 — "SATISFIED, already live" |
| 21:23:42 | step 5 — "Verified: row published, idea marked, entry added" |
| 21:24:06 | step 6 — same again |
| 21:24:30 | step 7 — same again, job ends, **knock sent** |

The site and the vault changed at 21:22:17. The knock arrived at 21:24:30.
**Two minutes and thirteen seconds, and four Claude calls, spent confirming
work that was already finished.**

## Telegram is not the cause

Delivery is under a second. The gap was the agent doing the whole job in step
one and then walking the remaining steps to re-verify it.

Why it did that: every step's prompt carries the workflow's **result
requirement** — what the finished job must be. Read as context that is correct;
read as a to-do list it says "publish the post and update two files", so the
agent does exactly that on its first turn.

The prompt now says plainly that the requirement is where the job is going and
not a list to do now, and to do only the named step. A step whose work is
genuinely already done should say so in one line rather than redoing it.

## What a desktop viewer actually fixes

Not notification speed — the knock is already instant once the job ends.

What it fixes is **the wait being invisible**. Today the only signal between
"started" and "finished" is silence, so watching the site change before being
told feels like lag. A viewer can show:

- the current step and how long it has been running
- the working copy changing as files are written
- the diff growing, rather than only at the gate
- the cost so far, rising

None of that is faster. All of it is the difference between waiting and
wondering.

## A real, small latency to fix

The runner polls for claimable work every five seconds, so a job sits up to
5s before it starts. Worth closing with an event when there is something to
hang it on; not worth it while a step costs a minute.

## Styling

Not a Telegram clone. Telegram's shape is what fits a chat — a knock, a card,
buttons. A viewer has room for a list that stays put, a working copy pane, and
progress that updates in place rather than as new messages. The one thing worth
carrying over is that a knock finds you; everything else should look like an
application, not a transcript.

## Two notes for when the viewer is built

**Its own app, not a Telegram clone.** Show the same things — jobs, what needs
you, what it cost — with its own layout: where jobs sit, where buttons sit, how
progress reads. Telegram's shape is a consequence of being a chat; a viewer is
not one.

**The writing needs to sound like a person.** Deferred on purpose until the
foundation is done. Text and appearance can be moulded once the shape underneath
is right, and doing it earlier means doing it twice.
