# Design spec

The viewer is its own application, not the chat with a wider screen. GrokBot is
the reference for **feel**: near-black, quiet chrome, colour carried almost
entirely by the agents themselves.

## Palette

Chrome is monochrome. If something is coloured, it is because it means
something.

| Token | Value | Used for |
|---|---|---|
| `--bg` | `#0b0b0c` | the window |
| `--panel` | `#141416` | rails, side panes |
| `--card` | `#1a1a1d` | a job, a row |
| `--card-hi` | `#212125` | hover, selected |
| `--edge` | `#26262b` | every border |
| `--ink` | `#f2f2f3` | text |
| `--ink-2` | `#9a9aa2` | secondary text |
| `--ink-3` | `#6a6a72` | labels, timestamps |
| `--accent` | `#7c6cf5` | the one interactive colour |
| `--ok` | `#4ade80` | finished |
| `--warn` | `#fbbf24` | needs you |
| `--bad` | `#f87171` | failed, refused |

**Agent colours are separate** and only ever appear in an agent's icon. Eight of
them, picked from the id. Nothing else in the interface uses them, so a colour
in the chrome never competes with an agent's identity.

## Type

System stack. One family, four sizes, two weights.

| | Size | Weight | Used for |
|---|---|---|---|
| Title | 15px | 600 | agent name, job title |
| Body | 13.5px | 400 | everything you read |
| Meta | 12px | 400 | status, step, cost |
| Label | 11px | 500, `letter-spacing:.08em`, uppercase | section headings |

Monospace (`ui-monospace`) for job ids, filenames, diffs — anything that is an
identifier rather than a sentence.

## Space and shape

A 4px grid: `4 8 12 16 24 32`. Radii: `6px` controls, `10px` cards, `14px`
panes. Borders are always 1px `--edge`; elevation is a lighter surface, never a
shadow.

## Buttons

| Kind | Look | For |
|---|---|---|
| Primary | filled `--accent`, dark text | the one thing to do — Approve, the offered answers |
| Default | `--card-hi`, 1px `--edge` | everything else |
| Quiet | no border, `--ink-2` | Close, Cancel, Back |
| Danger | `--bad` text, border on hover | Refuse, Stop |

Rules: **at most one primary in a row.** Labels are verbs, sentence case, no
full stop. A restricted choice is always buttons — never "type 1, 2 or 3".

## Chrome the window owns

Scrollbars are part of the application, not the operating system's guess at one:
thin, dark, transparent track, and a thumb only as loud as it needs to be to say
where you are. The desktop's default light scrollbar in a near-black window is
the single loudest thing on the screen, and it is the one element carrying no
information at all.

## Motion

Fast enough to feel like the app responded, slow enough to see what moved.

| | Duration | Curve |
|---|---|---|
| Hover, focus | 120ms | `ease` |
| Pane open/close | 180ms | `cubic-bezier(.22,.61,.36,1)` |
| Something arriving | 500ms | `ease`, fade in **where it belongs** |
| Something leaving | 500ms | `ease`, fade out, then it goes |
| Working pulse | 1.6s | `ease-in-out`, opacity only |

Nothing bounces. Nothing slides more than 12px. A pane that opens shifts the
layout once, not twice.

**Nothing is ever reloaded to be seen.** Anything created, edited or saved
appears on its own, and the fade is the standard way it arrives and leaves —
half a second: long enough to watch, short enough not to wait for.

**A fade happens in place.** A new row is put where it belongs before it starts
to fade, never appended to the foot of the pane and then moved. Something that
arrives at the bottom and snaps upwards has not been animated, it has been
interrupted.

**A fade is for arrival and departure, not for change.** Text that has merely
become different text — a rename, an edited brief, a cost going up — is swapped
where it stands with no animation at all: a card that blinks every time a number
moves is worse than one that never moved. A draw builds the new screen off to
one side and patches the difference into the live one, so what did not change is
not touched, and nothing is taken out from under a cursor.

## Agents move

An agent's icon moves according to what it is doing, in the list, on its profile
and at the top of its conversation — one function (`moodOf`) decides, so the same
agent is never doing two things in two places.

| State | Animation |
|---|---|
| idle | looks slowly left and right, blinks |
| working | eyes read line by line |
| waiting on you | looks at you, eyes a touch wider, a slow pulse |
| paused | asleep: eyes shut to lines, slow breathing |
| failed | sad: eyes lowered and tipped, a slump, a sigh |
| done, not yet closed | happy: ^ ^ eyes |

Colour never signals state; movement does. Body and eyes move as separate groups,
so every animation works on every silhouette and keeps the agent's own eye
position, and a timing offset from the id stops a list of agents blinking in
unison. Reduced motion stops everything but keeps the meaningful poses.

### Reactions

One moment of movement for one event, then back to the state. They are noticed by
comparing each fresh state with the last, so a job started from Telegram still
makes the agent jump on the desk.

| Event | Reaction |
|---|---|
| a job starts running | **jump** |
| you send a message, answer, approve, refuse or ask for changes | **nod** |
| you asked it something and the reply has not landed | **thinking** (until it does, three minutes at most) |
| something new needs you — a question or a gate | **double-take** |
| a job finishes | **done** — one nod with ^ ^, then happy while it stays open |
| a job is picked back up after the service restarted | **dizzy** |
| its last open job is closed | **roll** |
| a weekly budget threshold is crossed | **shiver**, every agent, once |
| you click its icon | **wobble** |

The full set is designed and checked in `web/tests/animations-preview.html`. Change an animation there first, then copy
the block between `ANIMATION CSS START` and `END` into `style.css`.

## Messaging

The wording is part of the design.

- **Say what happened, not that something happened.** "Poster is back on it" beats "Success".
- **Name the actor.** A sentence with no subject sounds like a machine.
- **Never blame the user.** "That job has gone" not "Invalid ID".
- **A number without a unit is not information.** `$0.81`, `3 steps`, `round 2 of 5`.
- **Vary acknowledgements.** The same eight words every time is a tick-box.
- **Empty states say what to do**, not that there is nothing. "Nothing on Poster's list. Give it something →"

## What the layout owes the chat

Nothing, except this: **a knock finds you.** Everything else is free to be an
application — a list that stays put, a pane that updates in place, state that is
visible without scrolling back.
