# GrokBot UI reference

Screenshots were studied for this; they are third-party and not included. Third-party
captures of GrokBot, kept as a **look-and-layout reference**. We imitate the
shape and the icon idea; we draw our own art.

| File | Shows |
|---|---|
| `7856855f-…png` · `d8e7e69f-…jpg` | Full desktop app, three panes, right-hand Routines |
| `grok-bot-sales-outbound.jpg` | Chat with inline task cards |
| `mobile-inbox.webp` | Mobile list — the icons at their clearest |
| `Grok-Bot-desktop-and-iOS.webp` | Desktop + phone together, Routines list populated |
| `GrokBot-plugins.jpg` | The plugin catalogue |
| `GrokBot-general-settings.png` | Settings, including auto-review rules |
| `4ef26eb…png` | Sidebar, account menu, usage-limit banner |

## The icons — the thing Dale wants a version of

Dead simple, and that is why they work:

- **One flat colour per agent.** No gradients, no outlines, no shading.
- **A silhouette that differs per agent** — circle, teardrop, cloud/blob, hexagon, rounded square, pill, rounded triangle, egg, squircle.
- **Two white "eyes"**, rounded capsules, and *that is the whole face*. No mouth.
- **The eyes are angled and offset differently** on each one — that is what makes one look up, one sideways, one sleepy. Same two marks, different rotation and position.
- Observed palette: purple, blue, green, teal, brown, orange, crimson, pink, indigo.
- **Group conversations show a cluster** of three or four shrunken icons packed together.
- On mobile, the top three agents render **large** as heroes; the rest are list-sized.

Why it matters for us: expression is carried by **two rotated capsules**, so a
state ("working", "waiting on you", "asleep") is a small transform on two shapes.
That is what makes Dale's "variants so they feel alive, not stagnant"
affordable — animate the eyes, not the character.

## Desktop layout — three panes

```
┌──────────────┬───────────────────────────┬──────────────────┐
│ search       │  ◐ Agent name        [▭]  │  agent's screen  │
│              │                           │  (thumbnail)     │
│  ◍  big hero │  ┌─────────────────────┐  │                  │
│  Head Chef   │  │ agent bubble (dark) │  │  Routines        │
│              │  └─────────────────────┘  │  ● Morning brief │
│  ◐ X Brief   │        ┌───────────────┐  │    Every day 8am │
│    preview…  │        │ you (lighter) │  │  ● Inbox cleanup │
│  ◍ Council   │        └───────────────┘  │    Weekdays 6pm  │
│  ⬡ Grok Build│  ┌─ Computer ── ● Done ─┐ │  ● Weekly update │
│  ▬ Codex     │  │ inline task card     │ │    Paused        │
│              │  └──────────────────────┘ │                  │
│  ⚡ Plugins   │  ⊕ Message Agent      🎤  │  [Create Routine]│
│  ◉ Your name │                           │                  │
└──────────────┴───────────────────────────┴──────────────────┘
```

**Left rail.** Search at the top. Optionally one agent rendered large as a
"hero" above the list. Each row: icon · name · optional context chip · time
(right) · one-line preview · unread dot. Bottom of the rail: **Plugins**, then
the account row.

**Centre.** Header is just the agent's icon and name, plus a screen-toggle on the
right. Agent messages are dark bubbles on the left, yours are lighter bubbles on
the right. Inline **cards** appear in the flow — a "Computer" card with a status
pill (`● Done`) and a screenshot thumbnail, a file card with page count and size.
Composer: `⊕`, "Message <Agent>", mic.

**Right.** The agent's screen live, then **Routines** — each with a plain-English
schedule line and a state (`Paused` is shown as a state, not a hidden setting).
Empty state is one sentence plus a **Create Routine** button.

## Settings worth stealing

From `GrokBot-general-settings.png`:

| Setting | Note |
|---|---|
| **Execution on Local Computer** — "Ask every time" | A dropdown, not a checkbox. Ours has no VM either, so this is the same question we have to answer |
| **Auto-review** toggle | "checks each action before it runs and asks you first when needed" |
| **Auto-review Rules** | *"Write one short, natural-language rule for each action. **'Ask first' takes priority if rules conflict.**"* with a "When Grok Bot wants to: [e.g. reply to emails for me]" input |

That conflict rule — **ask-first wins** — is the right default and costs nothing
to adopt. It sits on top of our registry's `approval` field, not instead of it.

Also present: a usage-limit banner rendered **inside the chat** ("You've reached
your usage limit… resets in 3 days"). That is the failure mode we inherit from
running on a subscription, and showing it in the conversation is better than a
bot going quiet.

## The plugin catalogue

`GrokBot-plugins.jpg`: a light modal over the dark app. Search, then category
chips (`All · Featured · Team plugins · Agent Orchestration · Canvas · Customer
Support · Data Analytics · Design · Documents And Files · Finance And Legal ·
Inbox And Collaboration · Infrastructure · MCP · Payments · Productivity ·
Research · Sales · Scheduling`), then cards — icon, name, one-line summary, **Add**
button. A header line reads "2 installed · 2 private".

**This is our capability registry with a face on it.** The list already exists in
`spike/registry.py`; this is what the screen looks like. Note "private" as a
first-class idea — your own connections sit beside the catalogue ones.

## What we change

| GrokBot | KnockBot |
|---|---|
| Right pane = the agent's **cloud computer** screen | We have no VM. The pane becomes the **working copy**: what changed, the diff, what's waiting at the gate |
| Plugins catalogue | Our registry — same shape, but each entry carries its **approval level** and **where its credential lives** |
| One shared computer for all bots | One machine, per-project workspaces |
| Icons: theirs | Same *system* — flat shape, two capsule eyes — our own shapes and palette |
| Hero agent at the top of the rail | Keep. Good for "the one you talk to most" |
| Usage banner in chat | Keep, and make a bot **resume** rather than die |
