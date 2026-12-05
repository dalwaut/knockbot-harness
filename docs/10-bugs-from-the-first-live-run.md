# Four bugs from the first live run

2026-09-09. Installing the runner onto a machine that already had a queue found
more in twenty minutes than the tests had in a day. All four are the same shape:
**something reported success and nothing happened.**

## 1. Two processes, one state file, last writer wins

`knockbot cancel` printed "cancelled" for seven jobs. Twenty seconds later they
were `waiting` again.

The service holds the store in memory and saves on every change; the CLI opened
the same file, changed it, and saved. The service's next save overwrote it. No
error anywhere — the command was right, the outcome was silently discarded.

**Fixed:** every read re-reads from disk, every write reloads-then-writes, all
under an exclusive `flock` on the state directory. The same fix was needed for
the routine book and the usage ledger, which had it worse: the service never
reloaded them at all, so a routine added from the CLI **never fired** while
`routine list` cheerfully showed it as scheduled.

> The real answer is that the CLI should ask the service rather than share its
> files. That is on the checklist. The lock makes the current shape safe.

## 2. A retry that was really a loop

Out of credit parked everything, then immediately restarted a job, parked
everything, restarted, three times over.

`time.Parse` reads a stamp with no timezone as **UTC**. The machine is five
hours behind, so every pause looked five hours old, the fifteen-minute retry
window was always satisfied, and the runner probed on every tick.

**Fixed:** `time.ParseInLocation` with `time.Local`, and a test that pins both
ends — a fresh pause must not probe, an old one must.

## 3. "Out of credit" that probably wasn't

The limit detector matched `"429"` and `"quota"` **anywhere** in the output. The
output is JSON full of numbers: a token count of 429, a cost of $0.429, a
duration of 42900 ms. Any of those parks every job in the system.

**Fixed:** only phrases that appear in a real limit message — "usage limit",
"limit reached", "quota exceeded", "too many requests", "upgrade to". Plus a log
line recording that a limit was *decided*, so next time there is evidence.

## 4. Installing a runner into an old queue starts spending

The service had ten leftover selftest tasks sitting in `waiting`. The moment a
runner existed, it began working through them at roughly $0.77 a step, with no
concurrency cap.

Caught within a minute and it cost under a dollar, but the lesson is general:
**a queue is not inert once something exists to drain it.** `knockbot cancel
--status waiting` now exists for exactly this, and `knockbot pause` is the first
thing to reach for.
