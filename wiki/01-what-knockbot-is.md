# What KnockBot is

A **harness**: the thing that runs agents and keeps track of what they did.

The agents here do **business** work — chasing invoices, answering enquiries,
updating listings, reconciling bookings — not writing code.

## What it does, in four steps

| Step | What happens |
|---|---|
| **1. Intake** | You describe a job. It lands in KnockBot's queue. |
| **2. Execution** | An agent picks it up and works it with that business's tools. |
| **3. Approval** | Anything that goes *out the door* — an email, a payment, a deletion — is shown to you and waits. |
| **4. Audit** | What was done, what it cost, and what changed, kept. |

## Why it knocks

When an agent needs an answer, the failure mode is silence — you find out an
hour later that it was stuck. So it makes a noise: the default notification
sound is a **knock at a door**.

The name is a joke on the same theme. KnockBot is a knock-off of GrokBot, whose
layout it borrows.

## What it is not

| Not | Because |
|---|---|
| A coding-agent runner | That's a different tool. These agents do business work. |
| One company's setup | A business is **configuration**. Pointing it at a second business should not need a fork. |
| A new AI engine | Claude Code / the Agent SDK does the thinking. KnockBot adds memory, scheduling, approval and a front door. |
| Tied to one computer | It has to run on ordinary Linux machines, not just the one it was built on. |

## What exists today

**Nothing.** The design is settled; no code has been written. The first thing
being built is the front door — see [Setting up the front door](03-front-door-funnel.md).
