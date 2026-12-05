# How a job runs

> **Status: working.** An agent completed a job start to finish on 2026-09-09.

## The shape

An agent is **not a running program**. It's a role with a queue — ten idle
agents cost nothing. Work happens like this:

1. A job lands on an agent's list (from ChatGPT, the command line, or a routine).
2. The agent **claims** it. Nobody else touches it, and that agent does one job at a time.
3. It works in **short steps**, committing to its own working copy after each one.
4. It finishes, asks you something, or stops — and says which.

## Why steps and not one long run

Three separate problems, one answer:

| Problem | Steps fix it because |
|---|---|
| A long single run **stalls** and never returns | Each step is small enough to finish |
| The Claude subscription can run out mid-job | It stops between steps and picks up later |
| The machine reboots | The work is committed; resuming means reading where it got to |

## How a step ends

The agent writes a small file, `.knockbot/step.json`, saying what happened:

| State | Means |
|---|---|
| `continue` | More to do — it gets called again |
| `done` | Finished |
| `ask` | It needs a decision from you |
| `blocked` | It can't proceed and nobody can fix that quickly |

**Writing that file is how the step ends.** A step that writes nothing did not
happen, and KnockBot treats it as a failure rather than quietly calling it done.

## When it needs you

The job parks in **"waiting on you"**, KnockBot knocks, and the agent picks up
its next job. You're shown the actual diff of everything it has done — not a
description of it.

```bash
knockbot inbox                       # everything waiting on you
knockbot answer t0006 "yes, send it" # unparks the job with your reply
```

If you'd rather an agent sat and waited instead of moving on, set
`KNOCKBOT_WAIT_AT_GATE=1`.

## When the credit runs out

Every agent shares one Claude subscription, so when it's gone they all stop.
KnockBot finishes the current step, commits it, parks everything, and tells you
**once**. It tries again on its own after a while.

```bash
knockbot jobs paused
knockbot resume      # put everything back on its list now
```

## Watching it

```bash
knockbot jobs           # everything, newest first
knockbot jobs running
knockbot inbox
journalctl --user -u knockbot -f
```

## Settings

| Variable | Does |
|---|---|
| `KNOCKBOT_MAX_CONCURRENT` | Cap how many agents work at once. Unset = no cap |
| `KNOCKBOT_WAIT_AT_GATE` | `1` makes agents wait on a parked job instead of moving on |
| `KNOCKBOT_MAX_STEPS` | Give up on a job that won't finish. Default 40 |

> **No cap by default is a spending choice.** Agents are cheap idle, but three
> working at once burn three times as fast against one subscription. The cap is
> there for when the bill says so.

## What an agent can touch

Only its own working copy — read and write files, nothing else. No shell, no
web, no network. What it can reach *in the world* is a separate question,
answered by [capabilities](15-capabilities.md).
