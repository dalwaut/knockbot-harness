# Release tests

What has to be true before anyone else uses KnockBot, and how to see it.

Two halves. **Automated** — one command, run it first; if it fails, stop. **By
hand** — the things only a person in front of the app can judge, one table per
area, each with what to do and what passing looks like. A test that needs a real
model call says so, because those cost money.

## 1. Automated — run first

```bash
./verify.sh           # Go tests, vet, build, 28 protocol checks, 57 browser checks
./verify.sh --live    # also: service up, viewer 404 through the tunnel, the real app
                      # against the running service, the public door
```

| Suite | Proves |
|---|---|
| `go test ./...` | store, registry, runner (steps, gates, recovery, pauses, gated routines), routines and schedules, gate checks, probe, chat log, usage ledger, workflows, workspace, Telegram parsing, the portal and the Bridge gate |
| `spike/selftest.py` | the MCP front door: OAuth discovery, client registration, PKCE, refresh, handshake, both tools |
| `web/tests/patch.html` | the viewer in a real browser: patching, fades, focus, chat layout, gates, choices, files, reactions, the wizard, routines, workflows, capabilities, business jobs, settings |
| `web/tests/probe.html` | the real app.js against the running service and real jobs |
| `web/tests/animations-preview.html` | every animation exists and stops under reduced motion (open it) |
| `web/tests/screens-preview.html` | any screen with made-up data, for looking at rather than asserting: `?screen=caps\|flows\|biz\|agent` (`&cap=`, `&flow=`). Serve `web/tests` and open it; screenshot it to check how something reads |

**Passes when:** "Everything passed."

## 2. By hand

Mark each **P** (passed), **F** (failed — note what happened) or **—** (not
applicable to this install). Anything marked **$** makes a real model call.

### A. Install and the service

| # | Do | Passes when |
|---|---|---|
| A1 | On a clean account: `./install.sh` | builds, installs the service, offers the door, writes the launcher; no step needs editing a file |
| A2 | Super menu → KnockBot | the window opens with no browser chrome, Poster's icon in the menu |
| A3 | Settings → Shut it down; then open KnockBot from the menu | it stops; opening it again starts the service and the window |
| A4 | `systemctl --user restart knockbot` with the window open | the window reloads itself onto the new build within ~30 s |
| A5 | Reboot the machine | the service is running at login without anyone starting it |
| A6 | The installer's portal question, answered yes | `knockbot portal status` reads OPEN, with a `ts.net` address and your own login |
| A7 | Restart the service while a job is mid-step | the job comes back on the list and the agent says it is picking it up; it is not stuck "running" |

### A2. Moving it to another machine

| # | Do | Passes when |
|---|---|---|
| M1 | Copy `state/` to a second machine and run `knockbot status` | it says the state points at the old machine, and how to fix it |
| M2 | `knockbot relocate --to <home> --account /home/<user> --this-host <name>` | every change is listed; nothing is written |
| M3 | The same with `--apply`, service stopped | job folders, keys and grants point here; the machine it now runs on is gone from the places; each file has a `.before-relocate` copy |
| M4 | Open a job that already had a working copy | its files are there; the job runs again |
| M5 | `knockbot relocate --apply` while the service is running on that folder | refused, naming the service |

### B. Businesses

| # | Do | Passes when |
|---|---|---|
| B1 | Add a business with no Telegram | it appears, can hold agents and jobs, and says "not on Telegram" |
| B2 | Rename it | the new name shows everywhere; its id does not change |
| B3 | Delete a business that has agents | refused, naming them |
| B4 | Connect Telegram: bad token, then a real one | bad token refused without echoing it; real one saved and a `/pair` code shown |
| B5 | Send the `/pair` code in the group | the business reads paired, with topics |
| B6 | Disconnect Telegram | token file gone; agents, jobs and history untouched |
| B7 | Open a business; fold open Jobs (n) | only jobs in flight — nothing done or closed; a failed one stays; clicking one opens that agent's chat with it |
| B8 | Weekly spend report: pick a day | it shows on the business and arrives in the group on that day |
| B9 | Businesses page | each card: its icon, description (or "no description yet"), agents · open jobs · waiting · routines · this week, each agent as a chip that opens its chat, Answer when something waits, New agent, Edit details, Open in Files (desk only) |
| B10 | Edit details: fill in two fields, leave the rest empty | only those two show — on the business page and on each of its agents' pages; empty ones appear nowhere |
| B11 | Describe the business, then look at a step's prompt in the log | **nothing** from the description is in it — details are display only |
| B11b | Business page → The business's shared folder | it explains what it is for, who can use it, how it is used, and how to act on changes |
| B12 | How it looks: Letters, change colour; A logo, upload a PNG; then an SVG; back to Its own mark; back to A logo | letters and colour everywhere the business appears; the PNG shows; the SVG is refused; the logo comes back without re-uploading |
| B13 | At the desk: **Open the business in Files** | the file manager opens `workspaces/<business>` — jobs, agents and shared; the folder card still manages `shared/` |

### C. Setting up an agent — the wizard

| # | Do | Passes when |
|---|---|---|
| C1 | New agent; click outside the overlay; press Escape | nothing closes |
| C2 | Type a name, press ✕ | asks: keep the draft / throw it away / keep going |
| C3 | Keep the draft; press New agent again | offers to carry on, start a new one, or throw that one away |
| C4 | **$** Write the rules for me | rules appear including what it must never do; no "could not be read" |
| C5 | **$** Work out the steps; then ask it to change one step | a diagram of steps with gates marked; only that step changes |
| C6 | Change the job after the steps exist | How it works says it may be out of date, with Update / Keep |
| C7a | The "what it needs" step | ◆ Skills and ⇄ Connections read as two different things — glyph, colour and a rule down the side — with one line saying what each is |
| C7b | Comes with KnockBot | built-in skills are switches on that step; turning one on grants it, with no helper and no key |
| C7c | **$** Ask for an agent that needs Telegram or web search | neither appears as a connection: no "how is it reached", no fields, no key. They show under "Services it uses" with what they need and where it happens |
| C7 | **$** Work out what it needs | at most three new skills, named for the kind of work, marked shared by default |
| C8 | A location field | red until filled, green once filled |
| C9 | Browse… to a folder here, then on `user@host:/path` | both list folders; Use this folder fills the field |
| C10 | **$** Help me find it, pointed at a machine | up to three candidates with a reason and confidence; Use this fills the field |
| C11 | Give a connection a path that is refused, then create | nothing at all is created — no stray skills |
| C12 | Create; on Connect it, paste a key, Save, Test | box empties on save; test says the key can be read; the key is in no log, registry or chat |
| C13 | Choose a colour, silhouette and eyes in the wizard | the created agent looks like that |
| C14 | Open the agent's profile | How it works shows the agreed steps as a diagram |

### D. An agent's page

| # | Do | Passes when |
|---|---|---|
| D1 | Open an agent from the chat | the page starts at the top |
| D2 | Edit its job, rules and voice | saved; the header status does not show the job description |
| D3 | How it looks: change it; then "Back to the one from its id" | the icon changes everywhere, then returns |
| D4 | Grant and take away a capability | reflected on the capability's page too |
| D5 | Move it to another business; rename it | its finished jobs keep their original business |
| D6 | Delete an agent with open work | refused |
| D7 | Jobs tab / History tab | Jobs is open work only; History is everything with all-time cost |

### D2. Handoff and folders

| # | Do | Passes when |
|---|---|---|
| H1 | Grant an agent **Hand work to another agent** | a **Hands work to** card appears with only same-business colleagues |
| H2 | **$** Pick a colleague, *Offer it to me first*, give it a job that finds work for them | an offer with **Start it** appears in the *colleague's* chat and Telegram topic; no job until pressed |
| H3 | **$** Switch to *Start it straight away*, run again | a job appears on the colleague's list, source `handoff:<agent>`, and runs in order |
| H4 | Pause the colleague, repeat H3 | the job waits; resuming lets it run |
| H5 | Set the cap to 3; make it hand over 4 | the fourth is refused and the agent is told why |
| H6 | Business page → **The business's folder** → drop a file on the card | listed, opens in the file window, removable |
| H5b | Set **No limit** | the card warns that nothing stops a loop but you; a fifth, tenth, fifteenth handoff all go through |
| H7 | At the desk: business folder → **Open in Files** | the file manager opens on that folder; a file made there shows in the card after a refresh |
| H7a | On the portal from a phone: the same card | no **Open in Files**; the in-page browsing works |
| H7b | **$** Agent → Routines → New routine → Only start when *A file gains lines* → **Browse…** | the browser offers *The business's folder* and the agent's own; clicking a file picks it; a job starts after a line is added and not otherwise |
| H7c | Business folder → **New folder**, step into it, drop a file, step back out by the trail | the file is in the new folder; the trail returns you to the top |
| H7d | Remove a folder that has files in it | refused — empty it first |
| H8 | Agent → **Files** | its own folder, plus the business's if granted |

### E. The conversation

| # | Do | Passes when |
|---|---|---|
| E1 | Open an agent's chat | it opens at the newest message; nothing sits under the box you type in |
| E1b | **$** Send a message and watch | the agent's line appears at the desk **before** Telegram shows it, and a small "thinking…" line sits at the foot of the thread until the answer lands |
| E2 | Header | `Name state` on the left with a space — one word ("working", "idle", "2 queued", "replying"), never a sentence; the full version is its tooltip. Icon in the middle, Pause · Jobs · Routines on the right |
| E3 | **$** Ask "how's it going?" while it has a job | a real, specific answer; the job is not changed; no new job |
| E4 | **$** Ask "which would you pick?" while it is waiting on a question | it gives its opinion and **keeps waiting** |
| E5 | **$** Answer "go with your pick" | it records that answer and carries on |
| E6 | **$** Ask for new work in a sentence | it offers it with **Start it**; nothing starts until pressed |
| E7 | A numbered question | one question line, each option a button in its own words |
| E8 | A gate | the draft is shown in the message (not BRIEF.md) with Yes, go ahead / Changes first / No, hold it |
| E9 | Changes first → say what to change | the work goes back to the named step and returns to you |
| E10 | A job running through its steps | one progress card that updates and moves to the bottom — not a message per step |
| E11 | Open a `.md` and a `.json` file from a message | a window over the app: markdown with headings, lists and tables; JSON coloured; Raw works |
| E12 | A finished job's link | the link stops before trailing punctuation; a preview card with title and description |
| E13 | Reactions: start a job, reply, reach a gate, finish, click the icon | jump, nod, double-take, done, wobble — each once, then back to its state |
| E14 | Two jobs for one agent | the second says it will start after the first; it does |

### F. Jobs

| # | Do | Passes when |
|---|---|---|
| F1 | ⊕ With a workflow, choosing one, no title or brief | created, titled from the workflow |
| F2 | A job with a five-word brief and no workflow | refused, and the typed text stays in the form |
| F3 | Jobs drop-down | open jobs coloured by state with a legend; closed ones never pulse |
| F4 | Right pane: Stop, Close, Run again | each does that; closed jobs read "closed" everywhere |
| F5 | The brief in the pane after answering questions | answers listed under "What you settled", not as `[you answered…]` |

### G. Workflows

| # | Do | Passes when |
|---|---|---|
| G1 | Open Workflows | grouped by business; choosing one draws it with its gates and what uses it |
| G2 | Edit: reorder, change a stop, change a skill; save | saved; the order on screen is the run order; the old version is in `workflows/.history/` |
| G3 | Make a step point at one that does not exist | refused with that sentence |
| G4 | Remove a workflow a routine uses | refused, naming the routine |
| G5 | Duplicate | a copy opens in the editor with a new id |

### H. Routines

| # | Do | Passes when |
|---|---|---|
| H1 | Routines in the chat header | a drop-down: green on, grey off, next run; New routine at the foot |
| H2 | **$** Describe it in a sentence | the card fills from what the agent has; anything outside its bounds is flagged |
| H3 | Custom schedule: Tue + Thu 17:00; 1st Friday 08:00; the 31st | each read back correctly with the right next run |
| H4 | Clicking inside the editor | nothing jumps or reloads |
| H5 | Only start when: each kind; Test it now | would start / would skip with a reason; an unreachable host says "couldn't tell, so it would skip" |
| H6 | **$** Let the helper write the check | a check in fields and in a sentence; it asks when unsure |
| H7 | A routine whose check finds nothing, at its time | no job; the card shows the skip and why |
| H8 | Run now, Pause, Remove | each works; removing keeps jobs it already started |

### I. Skills and connections

| # | Do | Passes when |
|---|---|---|
| I0 | Open the page | the rail reads **What agents can do**, says what a skill is and what a connection is, and counts each list |
| I0b | Click any skill | the page opens with its name, a SKILL badge and **What it knows how to do** — before anything about managing it, and without pressing Edit |
| I0c | A skill with no summary | it says nothing is written down yet and points at Edit |
| I1 | A connection missing its key | the list says "needs a key", and its page shows the badge too |
| I2 | Save a key, then Replace it | box empties each time; test passes with the new one |
| I3 | Edit where a connection points | the saved key is kept |
| I4 | Turn a capability off | no agent can use it, whatever it is granted |
| I5 | Remove one an agent holds | refused, naming the agent |
| I6 | Rest the pointer on a skill for two seconds | its description appears |
| I7 | Open **Look things up on the web** | marked built in; no key box, no Remove; turning it off stops every agent using it |
| I8 | **$** In the wizard, ask for an agent whose job needs looking things up | it uses the built-in web skill; it never asks for a search API or a key |
| I7b | **$** Build an agent for a business that is on Telegram | it never asks for a bot token or chat id; the Connect it stage says Telegram is connected and promises the topic |
| I7c | Build an agent for a business with no Telegram; press Connect Telegram in the wizard | the same connect form as the business page, inside the wizard; once connected it reads connected, and pairing is offered there |
| I7d | Create an agent in a paired group with Topics on | its topic exists in the group before anyone messages it, with the "talks here" line |
| I9 | **$** Set up a second agent whose work overlaps the first | it reuses the existing skills rather than making near-duplicates; anything new is named for the kind of work |

### J. Telegram, when connected

| # | Do | Passes when |
|---|---|---|
| J1 | Talk to an agent in its topic | the same conversation as the desk; replies appear in both |
| J2 | A question and a gate in Telegram | buttons; no duplicate "finished" messages |
| J2b | A numbered question in Telegram | each option is its own button **with its words** ("1 · the ports story"), one per row; tapping records the words, not the number; the same question is buttons at the desk too |
| J3 | Try to set a key through Telegram | there is no way to |

### K. Money and settings

| # | Do | Passes when |
|---|---|---|
| K1 | Set a weekly budget, then remove it | it stays removed after a restart |
| K2 | Cross a warning threshold | a knock once per threshold; agents shiver once |
| K3 | Settings → Pause everything; wait 20 minutes | still paused; nothing new started, not even a routine |
| K4 | Resume everything | parked jobs go back on their lists |
| K5 | Settings → Developer items off | no Engine selftest, no trial routines, no jobs they ran, anywhere in the app |
| K6 | Developer items on; mark a workflow, a skill, an agent and a routine as test; turn it off | all four disappear; turning it on shows them with a TEST badge |

### L. Safety

| # | Do | Passes when |
|---|---|---|
| L1 | `curl -H "Tailscale-Funnel-Request: ?1" http://127.0.0.1:8787/api/state` | 404 |
| L2 | Search the logs, registry, chat and state for a key you saved | not found anywhere but its own file |
| L3 | A step needing approval, approved by typing "yes" in chat | not approved; it says the gate needs the button |
| L4 | Settings → Close the door; try the connector from ChatGPT | ChatGPT cannot reach it; local work continues |
| L5 | Disconnect every connector | ChatGPT must be added again |
| L6 | `knockbot portal on`, then open the address on a phone signed in to the tailnet | the viewer, the same as at the desk; the URL is a `ts.net` name |
| L7 | With the portal on, open it from a tailnet device signed in as a different account | 404 — not a login page |
| L8 | `curl -H "Tailscale-Funnel-Request: ?1" https://<machine>.ts.net/api/state` with the portal on | 404 — the public door never becomes the portal |
| L9 | `knockbot portal off` while the front door is open | the portal closes, the connector still works, and it says so |
| L10 | **Server only.** Open the KnockBot tile on Bridge as Dale; then as someone not in `KNOCKBOT_BRIDGE_PEOPLE` | opens for Dale by name; 404 for anyone else — not a login page, nothing |
| L11 | **Server only.** Signed in as a member, try to save a key and to shut it down | both refused ("for the owner, at the desk"); talking to an agent still works |
| L12 | **Server only.** Stop Bridge, reload the tile | the viewer refuses — a gateway that cannot answer has not said yes |

### M. The front door and ChatGPT

| # | Do | Passes when |
|---|---|---|
| M1 | **$** Add the connector in ChatGPT and ask it to give an agent a job | the job appears on the agent's list |

## 3. Clean machine

Before release, run §1 and every row of §2 once on a machine that has never had
KnockBot, following only `README.md` and the installer. Anything that needed a
step not in those is a failure of the installer, not of the tester.
