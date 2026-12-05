# The shape

Settled 2026-09-10, after a pause to think rather than build.

## One bot per business

| Layer | What it is |
|---|---|
| **Bot** | One business |
| **Group** | That business's workspace |
| **Topic** | An agent in it — Poster, Analytics, Inbox |
| **Message** | A job |

### Why a bot per business, when a bot per agent was refused

The objection to a bot per agent was that creating an agent must stay a
conversation — a trip to BotFather for each one breaks the builder, and the
account is capped at twenty.

At three or four businesses that objection mostly disappears. You do it once per
business, roughly never.

What it buys, beyond tidiness:

- **Separation that is real, not cosmetic.** Different groups mean different people can be in them. A partner in the Boxwood group sees Boxwood, not Vela's jobs in the next topic. In one group a topic is a divider, not a wall.
- **Notifications per business.** Friday's Vela job does not buzz during Boxwood hours.
- **Identity matching the mental model** — Boxwood's bot replying about Boxwood.
- **Blast radius.** A leaked token is one business.

### Why topics are agents and not jobs

Jobs are short-lived and there are many; topics are long-lived and Telegram
never cleans them up. Topics-per-job means hundreds of dead threads within
months, closed by hand, with the live one harder to find every week.

Agents are the opposite: few, and they persist. A job lives as a knock in its
agent's thread, which is where its history belongs anyway.

## The line between Telegram and the desk

| | Where |
|---|---|
| **The work** — jobs, answers, drafts, approvals | Telegram, in the business's group |
| **The system** — businesses, credentials, spend, what is running everywhere | The app: CLI now, desktop later |

Telegram is the channel that finds you when you are away from the desk. Anything
you would only do *at* the desk does not need to be there.

**Agent creation and capability granting live in the business group.** An agent
only means anything inside a business, and the person who knows what Poster
needs is the one standing in Boxwood's room. Creating an agent from a manager
surface would mean picking a business off a list first, which is a worse version
of being in the right place.

**Creating a capability stays at the desk.** Granting is a decision and belongs
on a phone; creating one handles keys, tokens and certificates. A chat is the
wrong place to type a secret and the wrong place for it to live afterwards.

## No manager bot, for now

Everything a manager bot would do — create a business, see what is running
everywhere, check spend — is looking after the system rather than doing work,
and that is what the app is for. The CLI does all three today.

> [!note] Kept as an option, not a plan
> The one real argument for it: you are away from the desk and want the
> cross-business overview on a phone, which cannot open a desktop app. That
> makes a **strictly read-only** manager bot defensible — overview and spend,
> no creation, no jobs.
>
> It should ship as something a user can turn on, not something the install
> assumes. Adding it later is the simplest thing in this system.

## Every job belongs to a business

Required, not defaulted. A job with no business has no group to knock in, no
workspace to live in, and no credentials that apply to it — so the failure
would surface later and somewhere confusing.

## What this costs to build

Everything currently assumes one bot and one chat:

- A token and a chat per business
- Topics keyed by business **and** agent
- Knocks routed by the job's business
- Agent and capability commands scoped to the group they are sent in
- Pairing that names which business it is pairing

Contained, but not a small edit.
