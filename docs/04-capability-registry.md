# The capability registry

Built 2026-09-09. `spike/registry.py` + `spike/data/registry.json`.

Dale's proposal, implemented: import a skill or connection **once**, then decide
per agent who may use it, with a global toggle that turns one thing off for
everyone.

## The model — a table and a join

```
capability                     agent.grants[]
  id, kind, name, summary        "gmail"
  enabled     <- kill switch     "draft-email"
  approval                       ...
  credential  <- where, never the value
  projects[]  <- blank = all
```

**effective = `enabled` AND granted AND (no `projects`, or the agent's project is in it)**

Three ways a granted capability still comes back unusable, and the code says which:

| Reason | Message |
|---|---|
| Kill switch off | `globally disabled` |
| Belongs to another business | `scoped to vela` |
| Grant points at nothing | `not in the registry` |

## Why this earns its place before there are agents

It is the same list that answers three questions we need answered anyway:

| Question | Field |
|---|---|
| Which credentials may this agent use? | the agent's grants of `kind: connection` |
| Does this action stop at the gate? | `approval` |
| How do I cut off a service that broke or leaked? | `enabled` |

`approval` has three values, and the third is the one worth having:

| Value | Means |
|---|---|
| `none` | The agent just does it |
| `required` | Stops at the approval gate every time |
| `never` | **A human does this, always.** Passwords, 2FA, CAPTCHAs |

That last one is lifted straight from GrokBot, which keeps passwords, 2FA and
CAPTCHAs human-controlled no matter what else a bot is allowed to do.

## Credentials

The `credential` field records **where a credential lives** — `pass:
knockbot/<project>/gmail-oauth` — and never the value. Same house rule as the
vault.

## Using it

```bash
python3 registry.py list                  # everything, and who is granted what
python3 registry.py list --kind skill
python3 registry.py show gmail
python3 registry.py disable gmail         # kill switch, every agent at once
python3 registry.py enable gmail
python3 registry.py grant ledger gmail
python3 registry.py revoke ledger gmail
python3 registry.py effective ledger      # what it can use, and why not
python3 registry.py add --id xero --kind connection --name Xero \
    --summary "Accounting" --approval required --credential "pass: knockbot/xero"
python3 registry.py selftest              # 8 checks
```

The MCP `list_agents` tool reports each agent's effective skills, connections and
what needs approval — so ChatGPT sees the same picture the UI will.

## What is deliberately not here yet

- **A UI.** The screens come with the viewer; the data model had to exist first.
- **Auto-review rules.** GrokBot lets you write one short natural-language rule per action, with "ask first" winning any conflict. That belongs on top of `approval`, not instead of it.
- **Per-agent credential *values*.** The registry says which credential an agent may use and where it lives. Handing it over is the harness's job.
