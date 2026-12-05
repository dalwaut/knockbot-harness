# GrokBot: what we take, what we skip

Source: `~/Documents/Sources/grokbot-composio-guide/notes.md` (Composio guide,
read 2026-09-09). Third-party write-up — the architecture in it is the author's
inference, not xAI's published design. The feature list is reported behaviour.

## The map

| GrokBot | KnockBot | Why |
|---|---|---|
| Persistent **cloud computer** per account | **The machine the harness is on** | We don't rent a computer. The harness's host *is* the workspace |
| **Shared workspace** — every bot, same files, same browser sessions, same credentials | **Same idea, kept deliberately** | Bots that can't hand each other a file can't collaborate. See below for what replaces the missing isolation |
| Separate screens for parallel work | **Per-bot working copy** | Same purpose — two bots not overwriting each other — done with revision control instead of screens |
| Bot keeps its own role, preferences, summaries | **Take it** | Per-bot memory is the cheap part and the most useful |
| Conversation and learned context stay **separate** per bot | **Take it** | An email bot's chat history is noise to an analytics bot |
| Context moves by **explicit act** — DM, group chat, handoff, shared file | **Take it** | Automatic memory sharing makes every bot's context everyone's problem |
| Groups of **2–6** bots, messaging, ownership transfer | **Later** | Not until one bot works end to end |
| **Skills** — reusable processes with steps, decision rules, output requirements, approval boundaries | **Take it, eventually** | This is the durable idea in the product. "Approval boundaries as part of the skill definition" especially |
| **Routines** — scheduled or event-triggered | **Take it — core, not later** | The whole point of installing a service is that bots work when nobody is watching |
| **Teach a task** — demonstrate a browser flow, get a draft skill | **Nice to have** | Needs browser automation first |
| **Approvals** for messaging, publishing, deletions, purchases, system changes; passwords/2FA/CAPTCHA stay human | **Take it wholesale** | This list is a good default and we have no better one |
| **Computer use** — drive a website with no connector | **Later, maybe** | Brittle by their own account: sites change, block, CAPTCHA |
| Per-bot **virtual machines** | **Skipped** | See "Working copies instead of VMs" |
| Little character icons | **Take the idea, draw our own** | Wanted |

## The line worth stealing outright

> **"Don't treat separate Bots as separate security boundaries."**

True of GrokBot, and true of KnockBot for the same reason: one shared workspace,
one credential store. Two bots are two *roles*, not two walls. Design as if any
bot can reach anything any other bot can.

## Failure modes they hit that we inherit

| Theirs | Ours |
|---|---|
| "Weekly limit is exceeded" leaves bots **stuck mid-task** | We run on a Claude **subscription** via `claude -p`. Same shape of limit, same failure. A bot must be able to stop, say so, and resume — not die silently mid-job |
| Browser automation breaks on site changes and CAPTCHAs | Prefer a real connector/API over driving a page, every time |
| "Swarm creation is a heavy token usage process" | Many bots at once is expensive. Start with one |
| Bot memory drifts from reality — xAI says check the source | Memory is a summary, not a record. The system of record is KnockBot |

## Bot definition, borrowed

Their creation form is three fields, and it's a good shape:

- **Short name**
- **One main job**
- **A clear description of how it operates** — including what it must *not* do

Their advice: keep bots **focused**, because a narrow role gives the bot more
useful context. Their own example ends with "Do not publish or send anything
externally" — the limit is part of the definition, not a setting elsewhere.
