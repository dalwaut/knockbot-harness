# Workflows

> **Status: engine built.** One real workflow ships: `workshop-post`.

A **workflow** is a recipe an agent follows: the steps, what it's judging at
each one, where you get asked, and what the finished thing has to be.

The agent still thinks. The workflow stops it re-deciding the *shape* of the job
every time, and makes your checkpoints part of the work rather than something
the agent might skip.

## Seeing them

```bash
knockbot workflows
```

```
workshop-post    Workshop post from the vault
                 6 steps · checkpoint at shortlist · loop at review (max 5)
                 done = A row in blog_posts with published = false...
```

## Running one

```bash
knockbot assign scribe "Suggest posts from recent notes" --workflow workshop-post
```

## What a definition holds

| Part | What it's for |
|---|---|
| `steps` | The order, and which skill fires at each |
| `do` / `decide` | What this step is, and what the agent is judging |
| `checkpoint` | Stops and asks you. **Always** stops, even if the agent thought it could carry on |
| `loop` | A review round with a way out and a cap |
| `result.requirement` | What done looks like |
| `result.examples` | One or two finished results, so the shape isn't guessed |
| `bindings` | The per-copy bits — which inbox, which site, which table |

Those last three are the ones normally left out, and they're the difference
between the right output and a plausible one.

## The review loop

```
              ┌─────────── revise ◀──────────┐
              ▼                              │
  draft ──▶ show you ──▶ your answer ────────┤ changes?
                                             │
                                             └──▶ ready ──▶ stage
```

```json
"loop": {
  "show": "the draft, and what changed since last round",
  "until": "Dale says it is ready",
  "revise": "draft",
  "max_rounds": 5,
  "on_exhausted": "stop and say the draft is not converging"
}
```

Naming the loop buys three things a repeated question can't: KnockBot **knows**
it's a loop so it can say "round 3 of 5", there's a stated **way out**, and
there's a **cap**. A draft loop with no cap runs until the money's gone —
`max_rounds` is required, and a workflow without one is refused.

## Sharing and copying

A workflow isn't owned by an agent. Copy the file, change the **bindings** —
different inbox, different site, different required output — and the steps stay
the same.

## Where they live

| Folder | |
|---|---|
| `~/.local/share/knockbot/workflows/` | Yours. Edits here survive upgrades |
| the app's `workflows/` | The ones that ship |

A workflow that doesn't parse, or whose steps point at each other wrongly, is
**refused with a reason** — not loaded half-working. One that looks complete and
stops halfway is worse than none.

## Whose workflow is it

A definition can say which business it was written for, and whether it is
business work at all:

```json
{ "id": "boxwood-ideas-post", "project": "boxwood" }
{ "id": "selftest-workflow", "tool": true }
```

- **`project`** — only offered to agents in that business, and refused outright
  if a job tries to use it elsewhere. A recipe about one company's blog has no
  business being offered for another company's books.
- **`tool`** — not business work: an engine test, a scratch recipe. Kept out of
  the way rather than deleted.

Three ship with KnockBot: `boxwood-ideas-post` and `workshop-post` (both
Boxwood's), and `selftest-workflow`, which proves the engine end to end
against invented data and touches nothing real. Delete any you do not want from
`~/.local/share/knockbot/workflows/`.

## Picking one when you give out a job

In the viewer, **How it should work** is that choice. Work from the brief means
the agent reads what you wrote and decides the shape of the job itself. Picking
a workflow means the shape is already decided: fixed steps, its own checkpoints,
and a review loop that cannot run away with itself. The line under the choice
says how many steps it has and how many of them stop and wait for you.

With a workflow chosen, the brief becomes optional — the recipe is the
instruction. What you write there is what is different about *this* run: which
topic, which month, what to leave alone.

## In the app

**Workflows** in the side bar lists every workflow grouped by the business it
belongs to, with tools last. Choosing one draws it: one box per step, a line
between, **amber** for a step that waits for your approval, **violet** for one
that asks you a question, the skill each step uses (rest on it for its
description), where "Changes first" sends the work back to, and — before
anything else — **what uses it**: routines that run it and jobs still open on it.

**Edit** turns the same drawing into the editor. Each step has a name, whether it
does work or reports back, whether it runs straight through / waits for approval /
asks a question, the skill it uses, and what it does; steps move up and down, are
added after one another, and are removed. Loops are shown and kept as they are.
The order on screen is the order it runs: saving chains each step to the next.

Saving checks the workflow hangs together — a step pointing at one that does not
exist is refused, with that sentence — and keeps the version it replaced in
`workflows/.history/`. **Duplicate** starts a new one from an existing one;
**Remove** moves the file into history, and is refused while a routine or an open
job depends on it.
