# How the agents run

> **Status: designed, not built.**

## What a bot is here

A bot is a **role**, not a computer. "You're my analytics manager." "You handle
Telegram." "You're my email manager."

Three fields define one:

| Field | Example |
|---|---|
| **Short name** | Ledger |
| **One main job** | Bookkeeping and invoice chasing |
| **How it operates** | Reconcile against the bank export. Flag anything unmatched. **Never send an email without approval.** |

Keep them narrow. A focused bot has more useful context than a general one, and
the limits belong in the description — not hidden in a settings screen.

## Where the work happens

On **the machine the harness is installed on**. Same disk, same network, same
user account you installed it as. There's no virtual machine.

```mermaid
flowchart TB
    KB[KnockBot service<br/>always running]
    A1[Ledger]
    A2[Inbox]
    A3[Analytics]
    WS[(Shared workspace<br/>files · credentials)]
    AI[Claude<br/>via claude -p]

    KB --> A1 & A2 & A3
    A1 & A2 & A3 --> WS
    A1 & A2 & A3 -.think with.-> AI
```

These are agents for **jobs**, not system administration. Nothing here is aimed
at editing system files or reconfiguring your computer.

## Working copies instead of virtual machines

GrokBot gives each bot a throwaway computer. KnockBot doesn't. Instead, **every
bot works in its own working copy, and every change is revision-tracked** — the
same idea as a branch in version control.

| | What it gives you |
|---|---|
| Each job gets its own working copy | Two bots can't overwrite each other |
| Every change is a revision | You can see exactly what changed, and when |
| Anything can be rolled back | A bad edit is undone, not repaired |
| The approval gate shows a **diff** | You approve a change you can actually see |

> **What this does not protect.** A working copy undoes **files**. It cannot
> unsend an email, un-post a listing, un-delete a record in someone else's
> system, or un-spend money. Those are one-way doors, and the only thing standing
> in front of them is the [approval gate](#the-approval-gate).

## What actually keeps you safe

Three things, in order of how much work they do:

| Control | What it stops |
|---|---|
| **The approval gate** | Anything leaving the building — messages, publishing, deletions, purchases |
| **The workspace boundary** | Bots work in KnockBot's workspace, not wherever they like |
| **Credential scoping** | A bot gets the connectors its job needs, and no others |

**Bots are not security boundaries.** They share one workspace and one credential
store, so treat them as different *roles*, not different walls. Two bots can
reach each other's files by design — that's what makes handoffs possible.

> One case deserves care: a bot that reads **incoming mail or messages** is
> reading text a stranger wrote. Keep its send permission behind approval.

## Do bots need their own user account?

**No — not by default.** Install KnockBot as yourself and the bots run as you.
That's the normal setup and it's what these bots need.

A separate account is an **option**, worth it in two cases:

- The machine is shared with other people
- You want a hard line between the bots' files and your own

It's a fallback for tighter setups, not a requirement.

## The brain

The AI doing the thinking is **Claude**, on a Claude subscription, driven through
the `claude -p` command.

| | |
|---|---|
| Default | Claude via `claude -p` |
| Alternatives | None wired up yet |
| Why | The subscription is already paid for — no per-token bill to watch |

> **Subscription limits are a real failure mode.** GrokBot users report bots
> getting stuck mid-task when a weekly limit runs out. Ours will hit the same
> wall, so a bot must be able to **stop, say why, and resume** — never die
> quietly halfway through a job.

The harness reaches Claude through that one command, so changing brains later is
one seam, not a rewrite.
