# Schedules and routines

> **Status: designed, not built.** This is the reason KnockBot is a *service*
> and not just an app you open.

## The point

Bots should be useful when you're not watching. A **routine** is a bot's standing
instruction:

| Routine | Example |
|---|---|
| On a schedule | "Every Monday at 8am, summarise last week's traffic" |
| After an event | "When an enquiry arrives, draft a reply and hold it for me" |

## What has to be running

| Piece | Must be on | Notes |
|---|---|---|
| **KnockBot service** | Yes, always | Runs the schedule and the bots. Whichever machine it's installed on has to be on |
| **The viewer** | No | It's how you *watch* and talk. Closing it doesn't stop anything |
| **Your laptop** | No — unless it's the machine the service is on | |

That split is deliberate: the service does the work, the viewer is a window onto
it. Close the window, the work continues.

## Which machine to install the service on

| Choice | Good when |
|---|---|
| **Your desktop** | Simplest. Works whenever the desktop is on. **This is where KnockBot starts** |
| **An always-on server** | You want bots running at 3am with everything else off |

The service is meant to move between them without a rewrite. Start on the
desktop; move it when there's a reason.

## Reaching it from elsewhere

The viewer connects to the service over your network, so you can watch bots on
the desktop from a laptop. Telegram works from anywhere and doesn't care where
the service lives — that's what makes it the live channel.

> **Not built yet.** How the viewer finds and authenticates to the service is an
> open design question. It is not "just open the port".
