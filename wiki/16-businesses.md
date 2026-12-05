# Businesses

> **Status: built.** One bot per business, each with its own group.

```
Bot      →  a business
Group    →  its workspace
Topic    →  an agent in it
Message  →  a job
```

## Why this shape

**A bot per business, not per agent.** A bot has to be made by hand at
BotFather and the account is capped at twenty. For agents — created in
conversation, many of them — that would break the builder. For businesses you do
it once, roughly never.

What it buys beyond tidiness:

- **Separation that's real.** Different groups mean different people can be in them. A partner in the Boxwood group sees Boxwood, not another client's jobs in the next topic. In one shared group a topic is a divider, not a wall.
- **Notifications per business.** Friday's job for one client doesn't buzz during another's hours.
- **Blast radius.** A leaked token is one business.

**Topics are agents, not jobs.** Jobs are short-lived and there are many; topics
are long-lived and Telegram never cleans them up. Topics-per-job would leave
hundreds of dead threads within months. A job lives as a knock in its agent's
thread, which is where its history belongs.

## Setting one up

```bash
knockbot business add Boxwood
```

It walks you through it:

1. **@BotFather** → `/newbot` → a bot for this business
2. **A Telegram group** for it, with **Topics** turned on
3. **Add the bot** and make it an **admin** with **Manage Topics**
4. Paste the token, then send `/pair CODE` in the group

> Without admin the bot cannot see ordinary messages, and pairing looks broken
> with nothing to explain why.

```bash
knockbot business list
knockbot business pair Boxwood      # re-pair, or move it to another group
knockbot business remove Boxwood    # unpair; agents and jobs untouched
```

## What each group can do

Everything in a business's group is about **that business** and nothing else:

| | |
|---|---|
| `/jobs` | Its jobs. In an agent's topic, that agent's jobs |
| `/agents` | Its agents · `/newagent` adds one, already belonging to it |
| `/spend` | What this business has cost |
| Capability toggles | Grant what exists to its agents |

`/newagent` doesn't ask which business — the group *is* the business. That's the
point of the shape.

## What stays at the desk

**Creating a capability.** Granting is a decision and belongs on a phone;
creating one handles keys, tokens and certificates. A chat is the wrong place to
type a secret and the wrong place for it to live afterwards.

```bash
knockbot cap add        # guided, local
knockbot cap test ID    # does it actually reach anything?
```

## No manager bot

Everything one would do — create a business, see everything at once, check
total spend — is looking after the system rather than doing work. That's what
the app is for, and the CLI does all three today.

> Kept as an option someone can turn on, for the one case that justifies it:
> wanting the cross-business overview on a phone, which can't open a desktop
> app. It would be strictly read-only — overview and spend, no creation, no
> jobs.

## Moving from a single bot

If you paired before businesses existed:

```bash
knockbot business migrate Boxwood
```

The chat, its topics and the token move across, so a group you already set up
isn't set up twice.

## Or make one from the viewer

**Businesses → Add a business** does the same thing with a form: the name, the
token from @BotFather, then the `/pair` code to send in the group. The token is
verified before it is stored, and never displayed again. New agents are made on
the same screen, with their topic.

The command line still works, and does the same thing to the same files:
`knockbot business add NAME` · `knockbot business pair NAME`.
