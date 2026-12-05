# Usage and budget

> **Status: built.** Real numbers, recorded per step.

```bash
knockbot usage
```

```
today  $  0.77 / $  5.00  [####------------------------]  15%
week   $  0.77 / $ 25.00  [----------------------------]   3%

1 step(s) today · 28 tokens in · 3,328 out

this week, by agent:
  inbox        $  0.77  1 step(s)
```

## What it's measuring

**What KnockBot itself spent** — not your account's remaining allowance. There's
no scriptable way to read that: `/usage` is an interactive command with no
command-line equivalent. So KnockBot counts its own burn, against a budget you set.

## Setting a budget

```bash
knockbot usage budget --day 5 --week 25
```

You get a knock at **50%, 80% and 100%** of each — **once per threshold**, not
on every step afterwards. A bar that shouts constantly stops being read.

With no budget set, nothing warns you. A limit nobody set shouldn't be reported
as if it were real.

## Worth knowing

**Steps are not cheap.** A single short step measured **$0.77** — most of it
cache creation on a large context, not the words in the prompt. With no
concurrency cap, several agents working at once burn that much several times
over, in parallel.

```bash
KNOCKBOT_MAX_CONCURRENT=2   # the lever, if the bill says so
```

**All agents share one subscription.** When it runs out they all stop at once —
KnockBot finishes the current step, parks everything, and tells you once.

## Setting it from the viewer

**Settings → Budget.** The amount is typed, because it is a number you chose
rather than one of three we thought of; everything else on that screen is
buttons. The warning thresholds are one of 50 · 80 · 100%, 80 · 100%, 100% only,
or never, and they fire once per threshold rather than on every step after it.

> [!warning] A budget warns, it does not stop
> Nothing halts an agent mid-job for being expensive. That is what **Pause** is
> for. A budget exists so the number reaches you before the invoice does.

> [!danger] A removed budget used to come back
> The ledger is one file two processes write. Its reload treated a zero budget
> as "nothing was said", so a budget cleared in one place was restored by the
> next write from the other — a limit nobody had asked for, quietly enforcing
> itself. Whatever is on disk now wins, cleared budgets included.
