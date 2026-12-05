# Handing work over, and the folders that outlive a job

Two ways work reaches an agent without anyone typing it into a chat.

## 1. One agent hands work to another

An agent that finds something it cannot do itself — the site watcher that
notices the services page still says 2024 — writes a handoff the same way it
writes its step: a file in its own working copy.

```json
// .knockbot/handoff.json — one object or a list
[{"to": "writer", "title": "Rewrite the services page",
  "brief": "It still says 2024.", "why": "you write the pages"}]
```

The runner reads it after the step, clears it, and acts. Nothing new to reach
and nothing new to authenticate — the same shape as `step.json`.

| Bound | Where it is set | Why |
|---|---|---|
| The skill | grant **Hand work to another agent** (`hand-off`, built in) | without it, a handoff file does nothing |
| To whom | the agent page → **Hands work to** → pick colleagues | only agents in the same business, never itself |
| Start or offer | same card: *Offer it to me first* / *Start it straight away* | per agent, so a watcher can feed a writer automatically while an orchestrator's work still waits for you |
| How many | same card: 3 / 10 / 25 a day (default 10), or **No limit** | an agent that can make jobs can spend money in a loop. No limit is for an orchestrator whose whole job is making jobs — the agent is told the limit is now its own judgement |

**Started** — a job on the other agent's list, in order; pausing or holding
that agent still holds it. The job records `source: handoff:<from>`, which is
also how the daily cap is counted (no separate tally to drift).

**Offered** — a line in the *receiving* agent's conversation with **Start it**,
at the desk and in Telegram. No job exists until someone presses it.

Every refusal is told back to the agent on its next step ("you may hand work to
writer, and nobody else") rather than only logged: a rule it cannot see is one
it breaks on every run.

An **orchestrator** is not a special kind of agent. It is an agent whose job is
deciding what should happen, given `hand-off` and a list of colleagues.

## 2. The folders

| Folder | On disk | Who reaches it |
|---|---|---|
| The business's | `workspaces/<business>/shared` | agents granted **The business's folder** (`business-files`, built in) |
| An agent's own | `workspaces/<business>/agents/<id>` | that agent, always |

Both are on the viewer: the business page has **The business's folder**, and an
agent's **Files** tab has its own (plus the business's, if granted).

- **Open in Files** opens the folder in this machine's file manager, to look at
  and manage it the ordinary way. It is launched as its own transient unit
  (`systemd-run --user … xdg-open`), not as a child of the sandboxed service,
  so the file manager has the desktop's environment and can write where you
  point it. Only offered — and only accepted — for a page on the machine
  KnockBot runs on: from a phone on the portal it would open a window on a desk
  nobody is at, so the button is not there and the request is refused (403).
- In the page as well, for when you are not at the desk: folders first, click
  one to step in, a trail back out; add files (button or drop) into the folder
  you are looking at, make folders, open files, remove. A folder is only removed
  when empty. 25 MB a file.

Every path from the page is cleaned and checked twice: still inside the folder
on paper, and still inside once any symlink on the way is followed. Hidden files
are not part of the folder.

### Acting when something in a folder changes

That is a **routine**, not a folder feature. A folder does not know what should
happen when it changes; the agent's routine does — what to do, which workflow,
how often to look. So there is no Watch button on a folder. On the agent's
Routines tab, **Only start when** takes the target:

| Only start when | Target | Suits |
|---|---|---|
| Something is in a folder | a folder | an in-tray the agent empties as it works |
| Something changed | a file or a folder (three levels deep) | a document people edit |
| A file contains… | a file or folder | a list with an open item in it |
| A file gains lines | a file | a log or a running list |

**Browse…** there starts from **The business's folder** and the agent's **own
folder**, and lets you pick a file as well as a folder. The check runs before any
model is asked anything, so a routine that finds nothing costs nothing.

## Undo

- Take `hand-off` away, or clear the colleagues: nothing is handed over.
- Remove the watch routine: the folder stays, nothing looks at it.
- The folders are ordinary directories; deleting a file from disk is the same as
  **Remove**.
