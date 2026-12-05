# The workflow format

First real one: `workflows/workshop-post.json`.

A workflow is a **recipe**, not a script. The agent still thinks; the workflow
stops it re-deciding the shape of the job every time, and makes the human
checkpoints a property of the work rather than of the agent's mood.

## The five things a definition carries

| Part | Why it is there |
|---|---|
| `steps` | Which skill fires at each one |
| `decide` | What the agent is judging from that step's output, and where each answer leads |
| `checkpoint` | Where a human sees it and answers |
| `result.requirement` | What done looks like, stated |
| `result.examples` | One or a few finished results, so the shape is not guessed |

The last two are the ones normally left out, and they are the difference between
a workflow that produces the right thing and one that produces something
plausible.

## Bindings

The definition is shared; the **bindings** are per copy. Copy `workshop-post` to
another agent and change `notes`, `site`, `table` — the steps stay the same.
That is what "shared, not owned" means in practice.

## The loop is first-class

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

Naming the loop buys three things a plain repeated question cannot:

- KnockBot **knows** it is a loop, so it can say "round 3 of 5"
- There is a stated **way out** — `until`
- There is a **cap**. A draft loop with no exit runs forever at roughly $0.77 a round, and `max_rounds` is the only thing that stops it

## Not built yet

The format is settled; the engine that reads it is not. Today the runner
improvises the same shape from a free-text brief, which works and is exactly
what `workshop-post` describes formally.
