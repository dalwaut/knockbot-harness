# How it fits together

Three places you interact with it, one place that remembers.

```mermaid
flowchart LR
    You([You])
    GPT[ChatGPT<br/>plan out loud]
    TG[Telegram<br/>live back-and-forth]
    KB[(KnockBot<br/>system of record)]
    AG[Agents<br/>doing the work]

    You --> GPT
    You <--> TG
    GPT -->|push a task in| KB
    TG <-->|questions and answers| KB
    KB --> AG
    AG -->|needs you| TG
```

## Who does what

| Piece | Job | Limit |
|---|---|---|
| **KnockBot** | Remembers everything: jobs, state, history, audit | — |
| **Telegram** | The live channel. An agent asks, you answer | — |
| **ChatGPT** | Think out loud, then push a task in | **Cannot be replied to** |
| **Agents** | Do the work | Cannot send/publish/pay/delete without approval |

## Why ChatGPT is one-way

An MCP server answers questions; it cannot start a conversation. ChatGPT does
not show anything a server sends on its own — results only appear when a tool is
called.

**So:** anything that needs to reach *you* goes through Telegram. ChatGPT is for
planning, not for watching work happen.

> A related trap: in long ChatGPT threads the tools quietly disappear, and the
> model has been seen **inventing** a plausible result instead of saying so. A
> confident-looking reply is not proof the tool ran. Start fresh chats.

## Where each part runs

| Part | Machine |
|---|---|
| KnockBot | Wherever you install it. Built to run **standalone on one machine** |
| Long-running services | Later: a home server, once there's a reason |
| Watching and talking | Your desktop or laptop — the viewer, wherever the harness lives |

Nothing may depend on a specific computer. If a step only works on the machine
it was built on, that's a bug.
