# Workflows — proposed, not built

Raised 2026-09-09: *"Workflows will drive the agents: workflows of how to get the
information you need to do a job requested and report back once done."*

## The examples, and what they have in common

| Example | Shape |
|---|---|
| Check email for appointments → add to calendar → tell me my updated schedule | gather → act → report |
| Read this inbox → pull article-worthy ones → send to me → **wait** → act on my answer → draft → **edit loop** → publish/schedule | gather → checkpoint → act → draft → loop → publish |
| Review analytics via MCP → draft a roundup per client using our notes and their goals → present to me | gather → compose per-item → checkpoint |
| Research this topic → report back → **on my answer**, file it into the vault | gather → checkpoint → file |

Every one is:

**gather → do → show me → act on my answer → (sometimes loop) → finish**

That is the same machine the runner already turns: steps, with an `ask` state
that parks the job and knocks. What is missing is that the sequence is currently
improvised by the agent each time, rather than **written down, named and reused**.

## The proposal

**A workflow is the recipe. A routine or an on-call request is one run of it.**

A workflow says four things:

| Part | Example |
|---|---|
| Where the information comes from | "the Vela inbox, via Gmail" |
| The steps, in order | "pull candidates → draft → publish" |
| Where a human decides | after candidates; after each draft |
| What done looks like | "scheduled on the site, and I've seen it" |

The agent still thinks; the workflow stops it re-deciding the shape of the job
every time — and makes the checkpoints a property of the *work*, not of the
agent's mood.

## It is already half-designed

GrokBot's **Skills** are this: *"reusable processes with steps, decision rules,
output requirements, and approval boundaries."* We wrote that down on day one as
the durable idea in that product. A workflow may simply be what our `skill`
entries grow into, which would mean the registry already has the right shape —
import once, grant per agent, toggle globally.

## Open questions

1. **Owned or shared?** Is a workflow attached to one agent, or is it a recipe any agent can be given? The examples read as shared recipes — "check my emails" isn't specific to one bot.
2. **Is the edit loop first-class?** "draft → I comment → revise → repeat" appears twice. It could be a plain repeat of ask/answer, or a named loop with an exit condition.
3. **Who writes them?** Typed by hand, built by the AI builder, or learned by demonstration the way GrokBot's "teach a task" works?

## What is already true

- The `ask` state parks a job, knocks with the real diff, and `knockbot answer` puts the reply into the brief so the next step sees it. The edit loop works today, unnamed.
- A routine already instantiates a job on a schedule. Pointing it at a workflow instead of a free-text brief is a small change.
- Agents already carry their limits in `operates`, and ChatGPT honoured them unprompted. Workflow-level approval boundaries would sit alongside that, not replace it.

---

## Settled 2026-09-10

### Shared, with copy

A workflow is **not owned by one agent**. It is a recipe any agent can be
granted — and, importantly, **copied and adjusted**: copy this to that agent,
change the email address, change the required output.

That makes a workflow two things: a **definition** and the **bindings** filled in
per use.

| Definition (shared) | Bindings (per copy) |
|---|---|
| The steps and their order | Which inbox, which site, which client list |
| Which skill runs at each step | The required output for this use |
| Where a human decides | Who gets asked |
| What "done" looks like | — |

### What a workflow definition has to contain

So a builder can finish the job when it is not spec'd out by hand:

1. **Steps** — which skill is activated at each one
2. **Decisions** — what the agent is deciding based on that step's output, and where each answer leads
3. **Checkpoints** — where a human sees it and answers
4. **The result requirement** — what done looks like, stated
5. **Examples** — one or a few finished results, so the shape is not guessed

Points 4 and 5 are the ones usually left out, and they are what makes the
difference between a workflow that produces the right thing and one that
produces something plausible.

### The builder

Same tool as the agent builder, or a sibling of it. **Chat first, visual later** —
the eventual form is a flowchart you can read: skill → decision → skill →
result. The visual is not decoration; a workflow you cannot see the shape of is
one nobody will check.

### The gate setting is a real setting

`knockbot settings wait-at-gate on|off` — an agent either stops and waits for
your answer, or parks the job and takes the next one. Kept on disk and re-read
every tick, so it lands without a restart.
