# KnockBot standards

The rules this build is held to. Numbered `00` because it is read before the rest
of `docs/`, which is a record of how things came to be rather than a statement of
how they must be.

Written 2026-10-05 from a full audit at `7a379c8`. Every rule here came from
something that actually went wrong, and says which thing, because a rule whose
reason is lost is a rule the next person talks themselves out of.

## How to use this file

1. **Before writing a feature**, read §0, the touch map. It says what else your
   change has to reach and what it must leave alone.
2. **While writing it**, the rule sections are the contract. A `Check` line names
   the guard in `verify.sh` that proves it. A rule with no check is a rule that
   will be broken, so adding the check is part of adding the rule.
3. **After writing it**, if you learned a rule that is not here, add it, with its
   incident and its check. This file is kept current the way the wiki is: every
   session, not on request.

> **Every `Check` below is built, as of 2026-10-06.** One of them was marked
> *(specified, not built)* for a day, which is what that marking is for: a rule can be
> written down before its guard exists, so the guard lands with the change it guards
> rather than being remembered later. What it must never do is let somebody read "it is
> in the standards" as "something would catch it".
>
> This paragraph counted the checks and listed them by section, and went stale within a
> day of being written: it said six of seven and named five. Counting them here was a
> second place the number lived. It does not say a number any more.

> **The rule about the rules.** No rule in this file may be stated in two places
> in the code. If it has to be true in two places, it is built once and called
> twice. Every section below exists because something was written twice and the
> copies stopped agreeing.

## 0. The touch map

What a change has to reach, and what it must not.

| If you add or change | You must also | Never touch |
|---|---|---|
| A rule a bot must follow in its prompt | Put it in `internal/prompt` once. `step.go` and `talk.go` both get it from there | Do not write it a second time in either file. That is §1 |
| A rule that is true in a job | Ask whether it is true in a conversation too, and put it in `internal/prompt` if it is | Assuming the two paths are told the same thing. The brain's precedence rule reached jobs only, for two months |
| The way a bot asks a question | The structured `options` field, the Telegram keyboard in `telegram/card.go`, and the viewer's renderer | The two prose scrapers. They are a compatibility shim, not a path to extend |
| A capability every agent should hold | `Default: true` in source, the list in the appendix of this file, and a test that a new agent gets it | Per-agent grant lists in a live store. Defaults are applied at creation, not backfilled by hand |
| A way to create an agent | Call `Registry.Defaults()` from it, and add the path to the table in §3 | `Grants: []string{}` is never correct in new code |
| A file in `web/` | Copy it to `internal/server/assets/` and reference it from `index.html` | Nothing, but `verify.sh` fails if you skip either half |
| An MCP tool surface | A new value in an existing action enum | `list_agents` and `assign_task`. Frozen, see §11 |
| A Telegram callback verb | The 64 byte budget in `card.go`, which the id shares | Long verbs. The data carries an id as well as the verb |
| A service KnockBot can set up | One `Service` row in `registry/services.go` | A new path through the wizard. That is the point of the catalogue |
| A field on a business or an agent | Say which of two kinds it is where it is defined: for a bot (wired into a prompt in the same change) or for the owner (a screen, and nothing else) | Leaving it unsaid. A field nobody can tell the kind of costs a code search every time somebody asks whether the bots read it. §5 |
| A routine that watches a brain | Name the exact file or folder in `--check-command` | A business-wide watch. §7 |
| A built-in capability's description | `BuiltIns()`, which `ensureBuiltIns` keeps current | A person's choices about it: whether it is `enabled`, and its `approval` |
| A wiki page | The page that already covers the subject, and `Home.md` | Creating a second page on one subject. §9 |
| Anything that both reads and writes | Split it into two capabilities, one either side of the gate | One capability doing both. §6 |

## 1. One rule, one place

**Do** build a rule once, in a function, and call it from everywhere it applies.

**Don't** keep two hand-written copies of one rule, in prose or in code, however
short.

**Check** *(built)* `TestNoPromptRuleIsWrittenTwice` in `internal/prompt` fails
when a prose literal of 40 characters or more is handed to a model from more than
one prompt-building file. A Go test rather than a `verify.sh` line on purpose: it
then runs with `go test ./...` and there is no second runner for somebody to
forget. It is paired with `TestTheGuardCanActuallyReadTheseFiles`, because a
source-scanning regex that silently stops matching passes for ever while guarding
nothing.

**Because** three separate instances of this were live at `7a379c8`:

- The formatting rule, written twice, with the copies contradicting each other on
  whether a bot may use bullet lists (F5).
- The options rule, written twice, already diverged on two clauses (F6).
- The option parser, written twice in two languages with different regexes, so a
  bot numbering its choices `1.` got buttons on a phone and prose in the viewer
  (F1).

And before this file existed, the worst case of it: `status === "waiting on you"
&& !closed` written out six times in `app.js`, with exactly one copy missing
`!closed`. Five right and one wrong is what a duplicated predicate eventually is.

> Four filters agreeing is not the same as the rule being written once.

## 2. How a bot talks

This is the display contract. It holds for every bot, in every surface, now and
for any bot added later. A bot does not get to have its own style of asking.

### Questions are buttons

**Do** put the question in `asking` and the answers in `options`, one short
phrase each, in the order you would have them considered.

**Do** split a question's choices **once, server side**, in `lineAsk`. Both
surfaces read the list it produces, and whatever it scraped out of the text it also
strips from the text, or the line reads "1. yes 2. no" above two buttons saying the
same thing.

**Don't** give a surface its own parser. There were two, in two languages, and
Go's accepted `1)` and `1.` while the viewer's accepted `1)` with a single digit,
so a bot numbering its choices `1.` got buttons on a phone and prose in the app.

**Don't** let a surface ignore the structured list. `telegram.Card` had no
`Options` field at all, so the knock that reaches a phone scraped the question and
found nothing whenever a bot did what it was told: it offered "Go ahead" to a
question that was not a yes-or-no one. The same fault had already been fixed for
chat lines and left standing on the job card.

**Do** set `pick_many` when several answers can be chosen together. Leave it off
when exactly one makes sense: with it off, the first tap decides and the rest are
thrown away.

**Don't** number the choices yourself. **Don't** say "reply with a number".
**Don't** write the choices into the question as prose as well.

**Don't** ship a question ending "A, B, or C?" with an empty `options` list. That
is a question nobody can answer with one tap, which is the thing this app exists
to remove.

**Check** *(built)* **One parser for a question's choices** fails when the viewer
grows a choice parser of its own again. The behaviour is covered by the browser
fixture, which renders a line that arrives already split, and by
`TestAProseNumberedLineArrivesAlreadySplit`, which proves the server is what
splits it. Go tests cover the card honouring a structured list over a scraped one,
and a pick-several question not becoming one tap per answer.

The guard is one needle, the name the old copy had. Two looser ones were tried and
both failed on a clean tree: `matchAll`, which the viewer uses for links, and a
regex built to recognise regexes, which matched the syntax highlighter's number
patterns. **A check with a false positive on a clean tree is a check somebody turns
off**, and then it guards nothing.

**Because** an agent that had found five things could only ever offer them as
prose, and the choices were lost on the way to the surface: it asked "which of
these?" and got back a yes.

### The number belongs to the surface, never the bot

Telegram labels a button `2 · publish it`, because the question has scrolled
away on a phone and a button labelled `2` alone is a guess. The viewer shows the
words. Both read the same structured list. A bot writes neither.

**Because** Telegram once turned a numbered question into buttons labelled `1`
and `2`, which is a menu with the menu torn off.

### Lists over paragraphs

**Do** write a list as a list. If a reply names three or more of anything, it is a
list, in chat as much as in a job summary.

**Do** use `**bold**`, `*italic*`, `` `code` ``, fenced blocks, bullet lists and
numbered lists. They are rendered where they are read, in the app and in
Telegram.

**Don't** invent a layout scheme, draw a table out of dashes, or explain your own
formatting. How it looks is not the bot's to decide and not the bot's to describe.

**Don't** use headings in chat. A reply is somebody talking, not a document.

**Because** `talk.go` forbade bullet lists in chat while `step.go` permitted them,
so the same bot was told opposite things depending on which half of the harness
was asking (F5). Chat is where people read, and chat had the wrong rule.

### A toggle says what tapping it will do

**Do** label a control with its effect, not its state: `Pause agent` when it is
running, `Resume agent` when it is paused.

**Because** a toggle whose label never changes is one you cannot tell the state
of.

### A gate is not a question

**Don't** let words settle an approval. Answering a gate with prose must never be
read as a yes.

**Do** keep the two separate in the card: `GateStep` is the step waiting for
approval, and it is not the same field as `Asking`.

**Because** the two questions are different ones. KnockBot's gate asks "was the
bot right to act?" A person promoting something asks "is it actually true?"

### A finding is a shape, not a paragraph

A report a person has to act on is held to more than prose. `internal/finding` is
the type; `Check` refuses one that cannot be decided on.

**Do** lead with what broke, in a sentence naming no file, then what it cost and
who paid, then the question, then the answers.

**Do** fold the evidence away, underneath. The file and the line are for whoever
implements it.

**Do** make the answers real options, two or more, so they arrive as buttons on
the same rail as every other question (§2).

**Do** use one of three words for how sure it is: `certain`, `likely`, `a hunch`.
Its own words read better and cannot be counted, so "show me only the certain ones"
becomes impossible and a hunch phrased confidently reads as a fact.

**Don't** treat nobody answering as agreement. A finding waits.

**Don't** demand a fix. Finding a fault and not knowing the cure is a real state,
and a fix invented to fill the field in is worse than an empty one.

**Check** *(built)* `Check` refuses a finding missing any required field, the book
refuses to store one, and the runner hands the reason back to the agent instead of
dropping it. `ExampleFinding_Markdown` pins the rendered form, so a change to the
shape shows up in a diff.

**Because** the findings this replaces were true, thorough and unanswerable. One
read, in full: `runner.Ask` in `internal/runner/talk.go:141-145` sets
`quick.Tools = {Read, Glob, Grep}` and `quick.MCPConfig, quick.MCPServers = "", nil`.
Nothing in that says what is being asked, so answering meant opening the codebase,
which in practice meant opening a second AI session to have the finding explained
first.

And the shape had already been written down, in prose, in the session document
beside the findings, with the reason spelled out: table cells holding three hundred
words each are unreadable however good the content is, and the agent that wrote
them followed the format it was given faithfully, so the shape was the fault and
not the writing. The findings file next to that paragraph was a table of
three-hundred-word cells. **A shape stated in prose beside the thing that ignores
it is not a shape.**

### An answer is recorded where code can read it

**Do** record an answer as a `Decision`, keyed by the thing's own reference, with
the question kept beside it.

**Don't** let prose in a synced file be the record of a decision. There is nothing
to check, and nothing stops the asker writing the answer it wanted.

**Because** findings were approved in a Call column in a Markdown file, and on
2026-09-25 that column held three different phrasings of "approved", every one
written by the agent whose work was being approved.

### A bot talks like a colleague

**Do** say what you did and what it means for the person, in a sentence a
colleague would say. Specific about where you actually are. If you are part way
through, say what is done and what is left.

**Don't** write a commit message, a status field, or progress you cannot see.

**Don't** preface a question with what you have not done yet. Asking already says
that.

## 3. What ships with every business and every agent

**Do** mark a capability every agent should hold with `Default: true` in source,
and list it in the appendix of this file.

**Do** call `Registry.Defaults()` from every path that creates an agent. All of
them:

| Path | File |
|---|---|
| CLI setup wizard | `cmd/knockbot/wizard.go` |
| From the viewer | `cmd/knockbot/viewerbiz.go` |
| `knockbot cap` | `cmd/knockbot/cap.go` |
| From Telegram | `cmd/knockbot/tgadmin.go` |
| Over MCP | `internal/mcp/nouns.go`, via `agent-new` |

**Do** scope a default by business when the capability is scoped: a capability
with no `Projects` goes to every agent everywhere, and one belonging to a business
goes to every agent in that business and nowhere else. Vela's brain lands on Vela's
agents, never on Boxwood's.

**Don't** write `Grants: []string{}` in new code.

**Don't** test `Defaults()` and call it tested. Test the creation path.

**Check** *(built)* `verify.sh` has two guards. **Every agent is built in one
place** fails when any file in `cmd/knockbot/` outside `agentnew.go` constructs a
`store.Agent` literal, because `newAgent` is where the starter set is applied.
**The starter set is listed where people read it** fails when a capability marked
`Default: true` in source does not appear in the appendix below. Go tests cover
`DefaultsFor`'s scoping, the starter set in `BuiltIns()`, and an agent made
through the viewer path holding it.

Checked by looking for the literal rather than for the call. The first version of
the guard tested whether `newAgent` appeared within two lines of the append, and
called the setup wizard a violation, because the wizard calls it earlier and
appends the variable.

**Because** `Default` was added precisely because granting was per agent with no
way to say "all of them", so anything meant for everyone was granted by hand to
whoever existed that day and missed on the next agent made. `tasker` ended up
unable to read its own past work at all, and nothing noticed because nothing
could. The fix then landed in one creation path out of five, and nothing was
marked default at all, so the mechanism was built and never loaded (F2, F3).

## 4. What a bot may change about itself

A bot is supposed to get better on its own. The bounds on that are not
negotiable, and they are what make it safe to widen.

**Do** let a bot change its own desk: its folder, which outlives any one job, and
holds what it learned, formats it settled on, lists it keeps.

**Do** carry that out with its own narrow pass: five tools, one folder of licence,
a time ceiling, and no sight of the job's working copy or any granted folder.

**Do** make it tidy as it goes: update the file that already covers a thing rather
than adding another, and delete what is superseded.

**Do** say in the reply what changed and where. A change nobody was told about is
a change nobody can undo.

**Don't** turn being adjusted into a job. Being told how to write, what to
remember or how to behave has no deliverable. Turning it into a job froze the
brief, landed the answer in chat, and had the job ask what had just been
answered.

**Don't** widen the licence by widening the pass. Anything a bot may change
beyond its own folder gets its own narrow pass, its own tool list, and its own
ceiling.

**Do** let a bot reword its own standing instructions from a conversation: a
routine's brief and title, and what a step of a recipe it runs does and reports. It
lands as the bot answers and the reply says what changed, settled 2026-10-06. A
change that cannot weaken a gate and cannot cost more is the bot doing its job, not
a decision somebody has to press.

**Do** make the bounds the shape of the thing, not a check inside it. `Book.Reword`
has no parameter for a schedule, a check gate or on/off. `Workflow.Reword` has none
for `Checkpoint`, `Approval`, `OnChanges` or `Next`. A bot cannot ask for what it
cannot name.

**Because** `Checkpoint`, `Approval` and `OnChanges` live in the same struct as
`Do`, so a bot editing its own workflow is one keystroke from deleting its own
approval step. A validated field is one somebody eventually validates wrongly; an
absent one cannot be set at all.

**Don't** offer in a prompt what the harness will refuse. The clause lists only
what the agent may change, and the caller leaves out a command routine (no brief a
model reads) and a recipe offered to every business (not one agent's to edit). An
instruction an agent can read as negotiable eventually gets negotiated.

**Don't** let a bot change something shared from a conversation. A workflow with no
`project` is offered to every business, so one bot's wording fix reaches all of
them. That is a person's change.

**Do** say what changed, every time. The reply is the whole of the accountability
when a change lands without a press, so a silent success is the failure to guard
against. The routine's schedule is named in the reply even though it cannot have
changed, because that is the first thing anybody asks about a changed routine.

**Don't** let a bot change the thing that decides whether it is allowed to do
something. Its grants, its `operates`, and its approval levels are a person's.

**Because** a bot that can rewrite its own limits has none.

### A skill carries know-how, not a label

The four things, as Dale settled them on 2026-10-06:

| | What it is |
|---|---|
| **Skill** | How to use a tool, and the different ways it can be used |
| **Workflow** | The process of using skills in a certain manner to reach an outcome |
| **Connection** | A link to an outside tool or service |
| **Routine** | When a workflow kicks off, and the gates it needs |

> **A bot is not locked down to only what the workflow and the routine say.**

**Do** keep a skill's know-how in a file, one per capability id, under `skills/`, with
a `.history` beside it. A body is prose, it can be long, and it wants a diff and a
history. `registry.json` is rewritten every time anything is granted.

**Do** let the registry's `Projects` scope it, rather than inventing a second scope. A
skill belonging to one business is its agents' to perfect, and they may rewrite the
how-to from a chat; one held by every business is not, the same as a shared recipe.

**Do** tell an agent where each body is and let it read the one it needs. Inlining
them puts six pages in every step prompt, most of them nothing to do with the step in
hand, and the agent has Read: being told where a thing is is how its own desk already
works.

**Do** say in the prompt that a skill is more than what the step asks of it, and in
the same breath say what the real limits are: what has been granted, and the gates on
it. Said alone, the first half reads as a licence.

**Don't** let a workflow step be the only place an instruction can live. The skill is
the reusable part and the workflow is one arrangement of it, so putting the know-how
in the arrangement is backwards for everything the bot does outside it.

**Do** give a connection a how-to too, in the same file keyed by the same capability id.
A connection is a capability, and what it serves is know-how like any other.

**Because** an agent granted a server was told it had the connection and nothing about
what the connection offered. Its tools are deferred behind a search, so they are names the
agent has to already suspect before it can see them: a job with the two files it needed a
few hundred milliseconds away stopped, wrote nothing, and spent one of Dale's decisions
asking him to go and fetch them (Overwatch 4.18).

**Don't** treat a skill id as a path. It arrives from a registry entry, a prompt, or a
bot's own reply, and a bot asking to read `../../etc/passwd` must get nothing.

**Because** a skill stored an id, a name, a summary and an approval level, and
nothing about how. Two agents with the same grant behaved differently and nothing
recorded why. Found when the self-rewording work went looking for skill content for a
bot to improve and there was none to improve.

### A bot may ask another bot, and that is not the same as handing it work

**Do** let one bot ask another a question when it needs something that bot knows.
Four ways context moves between bots, and this is the one that needs no job made of
it: a shared file, a handoff, a direct message, a group on one job. The last is
still later.

**Don't** copy context between bots automatically. Every bot then carries every
other bot's context and none of them stay focused.

**Do** keep the business as the wall, with one named exception: an agent holding
`coordinator`, whose job is watching across the lot, may be asked from any business.
Named, not general. The wall is what a bot per business is for.

**Do** cap it, with no way to turn the cap off. A handoff is bounded partly by a
person pressing something; a question is answered with nobody asked, so two bots
asking each other is a bill that arrives with nobody having decided to spend it.

**Do** answer read-only, with the same servers a conversation gets: the ones needing
no approval, and nothing gated. One function draws that line
(`registry.MCPForTalk`), and the answering pass reuses it rather than drawing a
second.

**Because** an answer that could send an email is one bot acting on another bot's
say-so with nobody in between.

**Do** make a chain of questions unrepresentable rather than forbidden. The
answering pass writes no question file and nothing reads one from it, so a bot cannot
ask somebody back on the strength of being asked.

**Do** put the exchange on both records. The usage ledger charges the thinking to the
agent that did it, and a thread showing a cost with no reason beside it is one
nobody can audit.

**Do** build the list a prompt offers from the predicate that enforces the rule. A
list that offers somebody the rule then refuses teaches an agent that the harness is
arbitrary.

### Several bots on one job: the caller keeps it

**Do** keep the job with the bot that called the group. Dale, 2026-10-06: "the bot
that calls the other bots for a question or reason runs the work/job." A group moves
nothing: not the work, not the deadline, not the decision.

**Because** that is the only thing separating a group from a handoff. A group that
moves the job is a handoff with none of a handoff's bounds, which are by name, by a
daily cap, and by whether a person pressed the button.

**Do** put the owner on the result rather than assuming it. The thing most likely to go
wrong here is a group quietly behaving like a handoff, so `Round.Owner` is a field a
test can assert.

**Do** give a group a kind, chosen when it is called: a shared thread, led by a bot or
by a person, or a roundtable.

**Do** keep two lists: the kinds a name may be, and the kinds that actually run. A
prompt offers only the second. While they differ, the difference is the honest state of
the feature; when they agree, a kind in one and not the other is a bug, and a test holds
that either way.

**Don't** let an unbuilt kind quietly do something else. For a led group that
something else is handing work over, which is the one thing a group is not.

**Do** keep a lead directing the conversation, never the work. A lead says who should be
asked what. "Do this" from a lead is a view like any other, and the convener still
decides, because the job never moved.

**Don't** build a second way to ask a person something. A group a person is leading is a
question for them: it parks the job until they answer, which is what `asking` and
`options` already do, and a group that parks is a different shape from one that returns
views on the next step. The harness points the agent at the mechanism that exists rather
than growing one.

**Do** bound a thread by rounds as well as by size. Two rounds: everybody says something,
then everybody sees what the others said. Every extra round is one think per member, paid
when the group is called, with nobody pressing anything, and the second round is where the
disagreement surfaces.

**Do** decide who may be in a group with the predicate that decides who may be asked a
question. A group must not be a way round the business wall, and a second copy of that
rule is how it would become one.

**Do** write one read-and-clear for the files an agent leaves beside its step file.
There are four of them now (handoff, findings, questions, groups) and they were about
to be four copies of one rule.

## 5. Capabilities, credentials and the gate

**Do** record **where** a credential lives, never the value. `pass:
knockbot/<business>/gmail-oauth` is the field's whole content.

**Do** keep the approval ladder at three values and the same three everywhere:

| Value | Means |
|---|---|
| `none` | The bot just does it |
| `required` | Stops at the gate every time |
| `never` | **A person does this, always.** Passwords, 2FA, CAPTCHAs |

**Do** say **why** a granted capability came back unusable. `globally disabled`,
`scoped to vela`, `not in the registry`. The reason is the part that saves time.

**Do** keep the kill switch absolute: off means nobody, no exceptions.

**Don't** add a field that nothing at all reads: no prompt, no screen, no export.

**Do** decide, when you add a field, which of two kinds it is, and say so where it
is defined:

| Kind | Read by | Example |
|---|---|---|
| **For a bot** | A prompt, in the same change that adds the field | `operates`, which travels with every job |
| **For the owner** | A screen, and nothing else | the business's `notes` and `website` |

**Don't** let the second kind look like the first. A field an owner fills in that
no bot will ever read is fine, and useful, as long as nobody is left expecting a
bot to know it. The cost is never the field. The cost is somebody writing the
business's standing rules into a box no bot reads and wondering why the bots do
not follow them.

**Do** put anything a bot must know in the business's brain, which is the thing
built for it, and not in a profile box beside it.

**Check** *(built)* `TestEveryAgentFieldIsReadBySomething` in `internal/store` fails
when a field on `store.Agent` is read by nothing under `internal/runner/`,
`internal/server/`, `cmd/knockbot/` or `web/`. It reads the real struct rather than a
copy of the field list, and refuses to pass if it finds fewer than eight fields or less
than 10KB of source, because a source-scanning check that silently stops matching
passes for ever while guarding nothing.

**Because** a business was asked six description questions (`about`, `offers`,
`audience`, `voice`, `website`, `notes`) that reached no bot's prompt:
`grep Profile internal/runner/` returned nothing (F4). Four of them are now gone.
`notes` and `website` stay, deliberately, as owner-facing boxes that nothing needs,
settled 2026-10-05. The finding was never that the fields existed. It was that
nothing said which kind they were, so the answer "are the bots reading this?" took
a code search.

**Do** keep what was already typed into a field you are removing. Deleting it from
the struct alone drops whatever was in it on that record's next save, which is
somebody's writing thrown away to tidy a screen. `retireOldProfileFields` folds the
four retired fields' text into `notes` at the one point a business is read.

**Don't** let the rescue path double as the write path. A new write of a retired
field must be dropped, not folded in under its old heading, or the field is not
retired: it is renamed. Trimming the questions and the payload while leaving the
setter accepting them is the two-places trap with the halves facing opposite ways,
and it is why the old profile test went on passing after the fields were removed
from the screen.

**Don't** remove a field from a tool schema and then refuse a client that still
sends it. A connector's definitions are frozen when it is approved, so it can go on
sending a field for months. Ignore it; refusing breaks a working connector over
something nothing reads.

**Do** give every field of a capability a way to be changed after it is created. A
setting that can only be chosen at creation can only be corrected by hand-editing the
registry the running service is also writing.

**Because** `research-market` and `model-break-even` were marked as belonging to every
business though they are one business's, and there was no command to narrow them. The
consequence was not untidiness: a capability every business holds is a person's to
change, so its own agent could not perfect its how-to.

**Do** say what a change takes away, at the moment of the change. Narrowing a scope
leaves an agent outside it holding a grant it is now blocked on, which `Effective`
reports correctly the next time anybody looks. `cap scope` names those agents before it
does anything, because the alternative is a surprise three days later.

**Don't** ship an example scoped to one real business. Examples belong to nobody
or they are not examples.

**Because** four of the twelve seeded entries were scoped to `vela` and
`Boxwood`, so a fresh install for anybody else got four rows invisible to every
business they would ever create (F7).

**Don't** make somebody buy a key for something the app already does. A capability
KnockBot provides itself is `BuiltIn`, has `Tools` rather than a credential, and
sits on the same list as everything else with nothing to fill in.

## 6. Knowledge: the brain

**Do** treat a business's brain as the source of truth for that business, not a
reference to consult.

**Do** tell a bot granted one, in every job and every conversation: where the
brain and its own notes disagree, the brain wins and its note is stale. Where the
brain and a live system disagree, say so rather than quietly picking one.

**Do** split reading from writing into two capabilities, one either side of the
gate:

| | Approval | What the bot can do |
|---|---|---|
| `brain-<business>` | `none` | Read, search, read a note, ask what changed |
| `brain-<business>-propose` | `required` | File one proposal, and nothing else |

**Do** tell a conversation what a job is told. `internal/prompt.Brain` is called
from both paths.

**Because** `wiki/06-memory-and-teamwork.md` said a bot granted a brain is told
"in every job and every conversation", and only the job path did it. `TalkPrompt`
was never handed the capability summary, so it had no way to know the business kept
a brain. A bot in chat could prefer its own stale note over the brain, which the
same page calls the exact failure the brain exists to remove. Vela had the first
brain, so this was live.

**Don't** build one capability that does both. It would mean either the search
stops and asks every time, or the write never does. This is the pattern for
anything that reads and writes, not just a brain.

**Don't** let a bot's proposal read as a fact. An approved proposal lands in the
brain's `Proposals` folder, marked as a proposal, attributed to the bot, and
nothing reads it as true until a person moves it.

**Don't** prefer a bot's own memory over the brain. That is the exact failure the
brain exists to remove.

## 7. Watching, scheduling and spending

**Do** watch a named file or folder. The path is the most important part of the
check command.

**Don't** watch a whole business, a whole brain, or a whole vault. Ever.

**Because** a business-wide watch answers "something in Vela changed", which starts
a thinking job whose first task is working out whether the change was any of its
business, and that job costs money whether the answer is yes or no. Tried the
wrong way round on 2026-10-05 on an agent that had never spent a penny on a model.

> **A model may decide what to do. It must never be what decides whether there is
> anything to do.**

**Do** give every job a step budget and a spend ceiling, and keep them whatever
else changes.

**Do** bound anything that can make work: by name, by a daily cap, and by whether
a person still presses the button. An agent that makes its own jobs can spend
money without anybody deciding to.

**Don't** default a cap to unlimited. `NoLimit` is a deliberate choice for an
orchestrator whose whole job is making jobs, never something an agent falls into.

**Don't** let a bot wake itself up. A bot filing an outcome must not fire the
trigger that starts it again. Who counts as a person is an allowlist, so a bot
added later cannot wake itself by having been forgotten in a list of bots.

**Don't** add a flag that skips the check deciding whether something works. A
convenience flag becomes the default, so it must not be able to hide red.

## 8. The viewer

**Do** copy any new or changed file in `web/` into `internal/server/assets/`. They
are two copies of the same files and nothing copies one to the other.

**Do** reference every script from `index.html`. A page that never loads a file
simply does without it, and says nothing.

**Don't** leave a file in `web/` that nothing references. Delete it.

**Check** *(built)* the existing `verify.sh` guard, built from `web/` itself rather than a
list written out by hand, because a list has to be remembered in two places and
the one that gets forgotten is the one nothing tells you about.

**Because** an edit to `web/` alone builds a binary that still serves the old UI,
which is a fix that is live everywhere except in the app.

## 9. Docs and the wiki

**Do** define a term once, in the glossary, and link it.

**Do** say "untested" when something is untested. A page describing an intention
as a fact costs more time than a missing page.

**Do** say what does **not** exist yet.

**Don't** write a second page on a subject a page already covers. Update the one
that is there.

**Don't** leave a page teaching a command that no longer exists.

**Don't** delete a page without repointing what linked to it. A wiki link that
404s is worse than the stale page was: the stale page at least said something.
Deleting `08` left `09` and `10` pointing at it, found by grepping afterwards,
which only works if somebody remembers to grep.

**Check** *(built)* **Every wiki link goes somewhere** fails when a markdown link
between wiki pages points at a file that is not there. `wiki/` only: `docs/` is a
record of how things came to be and is allowed to name a file that no longer
exists, which is the whole difference between the two.

**Because** `wiki/08-skills-and-connections.md` said "no screens yet" and taught
`python3 registry.py` from the Python spike, while `wiki/15-capabilities.md`
covered the same subject correctly in 189 lines and a screen had existed for
weeks. The stale page was the one numbered where a reader reaches it first (F8).

**Do** update the wiki every time the project is worked on. Not on request, not at
the end.

## 10. The repo and shipping

**Do** keep one canonical repo, and keep it current. `github.com/dalwaut/knockbot-harness`.

**Do** source `toolchain.sh` in any script that runs `go`.

**Don't** test for `go` with `command -v`, which a version manager's shim
satisfies with nothing behind it.

**Because** discovery lived in `verify.sh` alone, so `verify.sh` went green,
exported its PATH into a subshell that exited, and `ship.sh`'s `go build` failed
two lines later on the toolchain `verify.sh` had just found. Both files looked
right on their own.

**Don't** let a suite report only red. A suite that says `FAIL` and nothing else
cannot be handed to anybody, person or agent. It cost an afternoon once: an agent
was handed 401 characters saying FAIL and answered, correctly, that it could not
act on that.

**Don't** ship from a dirty tree or a red suite. `ship.sh` refuses both.

**Do** ask the service whether it is answering, not systemd whether it is active.
A binary that starts and fails to open its port is `active` for five seconds at a
time, for ever.

**Do** push what you shipped to the mirror **as main**, whatever branch it was built
from. The far side fast-forwards the server clone's `main` from its upstream, so a branch
landing in the mirror moves nothing the clone follows.

**Because** shipping from a branch moved the binary and left the source alone: a new
binary over a stale clone, and a codebase job still cut from the old base. Two sessions
hit it on the same day, 2026-10-06, and one did not notice until the next ship happened to
come from main. It also made the mirror accumulate a branch per ship, which is a deploy
record that gets harder to read rather than easier.

**Check** *(built)* **A ship moves the source the clone follows** fails if `deploy/ship.sh`
stops pushing `HEAD:main`, or starts pushing a branch ref again.

**Don't** rewind the mirror to make a push succeed. It is the record of what is deployed,
so a rewind makes the update notice describe a change that is no longer live. A rejected
push there means something else shipped since, or this tree is behind: look, do not force.

**Do** put the commit into the binary at link time. Without it a build is a
modification time, and nothing can be said about it beyond that it differs.

### A codebase job is cut from what shipped, on purpose

**Do** read a codebase job's base as *what was last shipped*, not as what is newest on
canonical. `ship.sh` fast-forwards the server clone's `main` from the deploy mirror, so a
job cut before the next ship starts from the commit the live service is running.

**Because** a job whose purpose is fixing the thing that is running should start from the
thing that is running. A fix cut from newest arrives on a base the live service has never
executed. Settled 2026-10-06 against the two alternatives: cut from canonical `main`
instead, which needs the clone to fetch canonical rather than only fast-forward from the
mirror, and make the base a per-job choice, which still has to pick a default.

**Don't** push to the mirror to close the gap. The gap is not drift and it is not a repo
that has fallen behind: it is the deployment record being the deployment record.
`cmd/knockbot/viewerstate.go` anchors `buildID` to the commit baked into the running
binary, and "what changed since you last looked" is computed by reading the clone's
history against that commit. A commit in the mirror that is not in the binary makes the
app describe a change that is not live. The next ship closes the gap on its own.

**Check** *(built)* **A ship moves the source the clone follows** also fails if `ship.sh`
stops fast-forwarding the clone from its upstream, which is the mechanism this rule rests
on. Without that line the clone's base becomes whatever it happened to have, and the
answer to "what is a job cut from" stops being knowable.

## 10a. A watcher reports on what it can read

**Do** let a watching agent search every codebase it is meant to report on, and tell it
which those are.

**Don't** let "I searched and found nothing" stand in for "I cannot read that source".
They are different claims and only one of them is about the code.

**Because** asked why a tool returned an empty `recorded_on`, the Overseer searched the
only source it had, found nothing, and said so honestly. The code was in WP Sentry, which
it could not read. The row stayed unactionable for nine days, a daily routine kept walking
into the fault, and the same answer was paid for three times across two jobs.

**Do** build the searchable list from the codebases already registered with
`knockbot repo add`. A second list of searchable paths is a second thing to keep in step
with the first.

**Do** register a codebase that can be read but not branched from with `--search-only`.
It joins the one registry, so `searchable()` finds it with no second list to maintain, and
it is never offered as somewhere to do a job.

**Because** the registry was answering two questions with one list, and they came apart the
first time something needed reading that had no `.git` of its own. `my-wordpress` is 87
files tracked by a parent repo, and `knockbot repo add` refused it, correctly, with "is not
a git repository": the `.git` check exists so that a job does not fail later inside a
worktree, reading like the agent's fault. But `searchable()` needs a name and a path and
nothing else. The choice was a 17G parent repo whose searches would time out, or a flag.

**Don't** accept `--check` or `--push` alongside `--search-only`. There is no worktree to
run a check in and no branch to hand over, so either one is a promise that cannot be kept,
recorded where something will later read it as a promise.

**Check** *(built)* **What can be read and what can be worked in are two lists** fails if a
conversation goes back to offering every registered codebase, and if either job path stops
asking `Repo.WhyNotWorkable()`. One method, two call sites, so a refusal cannot be written
twice and drift.

**Don't** return an empty result for a question that could not be asked. A name nothing
knows is an error that lists the real ones; a source that is not on this machine says so.
An empty result read as "no matches" is how a reader concludes the opposite of the truth,
which is the same rule the grep exit code has carried since an agent dropped two real
candidates to it.

## 10b. Check the thing, not the account of the thing

**Do** verify a claim against the data it is about: the configuration, the values, the live
state. Not the write-up, the docstring, or the comment describing it.

**Do** weight a check by what happens when it is wrong, not by how likely it is to be
wrong. A guard whose failure is silent needs the evidence a guard whose failure is loud can
do without, and that is backwards from where attention naturally goes.

**Do** say what a negative result means. "I searched and found nothing" and "I cannot read
that source" are different claims, and only one is about the code.

**Don't** measure from a copy without first establishing it is current. A clone with no
configured remote cannot be known to be.

**Because** this check stat'd `Command` and not `Args`, having been written from a finding
whose prose said "the server was moved", so the exact fault it was built for passed it. It
is one of three the same afternoon, across two sessions, each one checking an artefact
written by somebody who already believed the conclusion. The other two cost six days on a
real booking and nine days on an unactionable row, and the difference between nought days
and nine was not how wrong they were but whether anything downstream would have spoken up.

> The full taxonomy is fleet knowledge rather than a build rule, and it is not repeated
> here: `~/Vault/Reference/Tools/A Double That Agrees With Your Code.md` has five forms,
> eighteen instances, and what to do instead. This section is only the part that governs
> what gets written in this repository.

## 11. Frozen: do not touch

| Frozen | Why |
|---|---|
| `list_agents` and `assign_task`, their names and their input schemas | The live ChatGPT connector was approved against them. Renaming either breaks it. A new capability is a new value in an action enum, which needs no re-approval |
| The noun-plus-action-enum shape of the other MCP tools | Same reason. A new tool is a re-approval you are stuck with |
| The 64 byte callback budget in `telegram/card.go` | Telegram's cap, not a preference. The verb and the id share it |
| `ship.sh`'s last step belonging to a person | Swapping the binary restarts the service the agent runs inside. It would die mid-sentence and never report whether it worked |
| `operates` being required on every creation path | An agent with no rules is an agent with no limits, so it is refused rather than defaulted |
| The three approval values | Everything reads them: the registry, the prompts, the Telegram legend |

## Appendix: the starter set

What every agent holds without anybody remembering to grant it. Kept current
here, and `Default: true` in source. A change to this list is a change to both.

### Everywhere, no business scope

| ID | Kind | Why it is default |
|---|---|---|
| `tidy-jobs` | skill | Closing its own stopped jobs is tidying, not deciding. An agent without it has to ask a person to click |
| `telegram` | skill | Its own topic in its business's group. It comes with the business's Telegram connection, nothing to set up |
| `web-search` | skill | Comes with the Claude subscription. There is no key, so there is nothing to decide |
| `business-files` | connection | The business's shared folder: price lists, style guides, templates. Work has to be handed over somehow |

### Scoped to its own business

| ID | Kind | Why it is default |
|---|---|---|
| `brain-<business>` | connection | A bot that does not know what is true about the business is the problem the brain solves. Read only, approval `none` |
| `brain-<business>-propose` | connection | Approval `required`, so it is gated anyway. A bot that finds something new and cannot say so is worth less than the gate costs |

### Deliberately not default

| ID | Why not |
|---|---|
| `hand-off` | It means nothing until `Handoff.To` is filled in, so defaulting it grants a thing that does nothing and reads as broken |
| `report-findings` | Reporting faults in the harness is one agent's job, not every agent's. A business bot that files findings about KnockBot instead of doing the work is a worse bot |
| `ask-a-colleague` | Asking costs a model call on the other agent's side, so it is a grant somebody makes |
| `call-a-group` | Four colleagues is four model calls, paid the moment it is called |
| `coordinator` | The business wall is what a bot per business is for. This is the named exception to it, for a watcher, and never a default |
| Anything with a credential | A key is a decision. Gmail, Drive, ClickUp, WordPress and the rest are granted when somebody sets them up |
| Anything with approval `never` | Passwords, 2FA and CAPTCHAs are a person's, always |
