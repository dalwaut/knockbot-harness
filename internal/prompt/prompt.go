// Package prompt holds the rules every KnockBot agent is told, built once.
//
// A bot gets its instructions down two paths: a job step (internal/runner/step.go)
// and a conversation (internal/runner/talk.go). Anything true of both used to be
// written out in both, by hand, in prose. Three of those pairs had already stopped
// agreeing by the time anybody looked:
//
//   - The formatting rule was five identical lines in both files, and then one
//     copy grew a clause forbidding bullet lists while the other permitted them.
//     The same bot was told opposite things depending on which half was asking.
//   - The choices rule was two different wordings of one idea, and the job copy
//     carried two clauses the chat copy never had.
//   - The brain's precedence rule was in the job path only, so a bot could prefer
//     its own stale note over the business brain the moment it was in a chat.
//
// So the rules live here as functions. A rule in a function cannot drift from
// itself, and verify.sh fails when a prompt string over forty characters turns up
// in more than one prompt-building file. See docs/00-STANDARDS.md section 1.
package prompt

import (
	"fmt"
	"strings"
)

// Formatting is what a bot may write, and what is not its business.
//
// The last sentence is the load-bearing one. An agent asked to improve its own
// replies will invent a layout scheme if nothing tells it that layout is not its
// to invent, and then describe the scheme in the reply.
func Formatting() string {
	return "Write plain prose. You may use **bold**, *italic*, `code`, fenced code\n" +
		"blocks, bullet lists and numbered lists, and they are rendered where\n" +
		"they are read - in the app and in Telegram. Prefer a list to a paragraph\n" +
		"when you are naming three or more of anything. How it ends up looking is\n" +
		"not yours to decide and not yours to describe: do not invent a layout\n" +
		"scheme, do not draw tables out of dashes, and do not explain your\n" +
		"formatting.\n\n"
}

// Choices is the rule for offering answers worth a tap.
//
// `where` names the field the question goes in, because that is the only thing
// that differs between a step and a reply: a step asks in "asking", a reply asks
// in the reply itself. Everything else is the same rule and is stated once.
func Choices(where string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "If you offer choices, put the question in %s and the choices\n", where)
	b.WriteString("in \"options\" - one short phrase each, in the order you would have them\n")
	b.WriteString("considered. They become buttons, so never number them yourself, never\n")
	b.WriteString("say \"reply with a number\", and never write the choices into the question\n")
	b.WriteString("as prose as well: a question ending \"A, B, or C?\" with an empty options\n")
	b.WriteString("list is a question nobody can answer with one tap. Do not preface the\n")
	b.WriteString("question with what you have not done yet - asking already says that.\n\n")
	b.WriteString("Set \"pick_many\" when several answers can be chosen together - they\n")
	b.WriteString("become boxes to tick with one button to send. Leave it off when exactly\n")
	b.WriteString("one answer makes sense: asking \"which of these\" with pick_many off means\n")
	b.WriteString("the first tap decides and the rest are thrown away.\n\n")
	return b.String()
}

// Brain is the precedence rule for a business that keeps one, and the empty
// string for a business that does not.
//
// Told in every job and in every conversation, which is what the wiki has always
// said and what only the job path did. The precedence line is the load-bearing
// sentence: an agent that does not know which of two sources wins picks whichever
// it read last.
//
// Empty when there is no brain, deliberately. Boilerplate that does not apply is
// how a prompt stops being read.
func Brain(businesses []string) string {
	if len(businesses) == 0 {
		return ""
	}
	whose := strings.Join(businesses, " and ")
	var b strings.Builder
	fmt.Fprintf(&b, "%s keeps a business brain, and it is the source of truth for\n", whose)
	b.WriteString("this business - not a reference you may consult. Read its standing\n")
	b.WriteString("context before you start, and search it for a fact rather than\n")
	b.WriteString("listing folders or reading a home page to find one.\n")
	b.WriteString("Where the brain and your own notes disagree, the brain is right and\n")
	b.WriteString("your note is stale: say so and move on rather than arguing with it.\n")
	b.WriteString("Where the brain and a live system disagree, that is worth reporting;\n")
	b.WriteString("do not quietly pick one.\n")
	b.WriteString("You cannot change anything in it. If you establish something it does\n")
	b.WriteString("not know, propose it - that is a separate step and it stops for\n")
	b.WriteString("approval. A proposal is filed as a proposal and is not true until\n")
	b.WriteString("somebody promotes it, so say what you filed and what it claims.\n\n")
	return b.String()
}

// Finding is how to report a fault in the harness itself, for an agent whose job
// is watching it.
//
// The clause exists because the findings it replaces were true, thorough and
// unanswerable. One read, in full:
//
//	`runner.Ask` in `internal/runner/talk.go:141-145` sets
//	`quick.Tools = {Read, Glob, Grep}` and `quick.MCPConfig, quick.MCPServers
//	= "", nil` - it strips every server the chat had just been given.
//
// Nothing in that tells the person what they are being asked to decide, so
// deciding meant opening the codebase, which in practice meant opening a second AI
// session to have the finding explained first.
//
// Only given to an agent that can actually report one, like every other clause
// here: boilerplate that does not apply is how a prompt stops being read.
func Finding(file string) string {
	var b strings.Builder
	b.WriteString("Reporting a fault in KnockBot itself\n")
	fmt.Fprintf(&b, "Write %s, beside your step file, as a list of findings.\n", file)
	b.WriteString("Each one is these fields:\n")
	b.WriteString(`  {"breaks": "", "costs": "", "choice": "", "options": [], ` +
		`"pick_many": false, "confidence": "", "evidence": "", "fix": ""}` + "\n\n")
	b.WriteString("  breaks     one sentence naming no file, no function and no line.\n")
	b.WriteString("             \"A bot can see a connection and cannot use it.\"\n")
	b.WriteString("  costs      what actually happened and who paid for it. Name the\n")
	b.WriteString("             agent and the moment. This is the part worth reading.\n")
	b.WriteString("  choice     what you are asking them to decide, as a question.\n")
	b.WriteString("  options    the answers, two or more. They become buttons.\n")
	b.WriteString("  confidence exactly one of: certain, likely, a hunch.\n")
	b.WriteString("  evidence   ids, timestamps, the file and the line. Required: a\n")
	b.WriteString("             finding with no evidence is an opinion.\n")
	b.WriteString("  fix        what you would change, if you know. Optional, and\n")
	b.WriteString("             leaving it empty is honest - finding a fault without\n")
	b.WriteString("             knowing the cure is a real state, and guessing a fix\n")
	b.WriteString("             to fill the field in is worse than an empty one.\n\n")
	b.WriteString("Write it for the person who has to decide, not the person who has to\n")
	b.WriteString("fix it. They will read breaks, costs and choice on a phone and answer\n")
	b.WriteString("from those three alone; evidence and fix are folded away for whoever\n")
	b.WriteString("implements it. So never open a finding with a function name, and never\n")
	b.WriteString("put the decision after the evidence.\n\n")
	b.WriteString("A finding missing any required field is refused and handed back to\n")
	b.WriteString("you with what was missing, and it is not recorded until you send it\n")
	b.WriteString("again complete.\n\n")
	b.WriteString("Nobody answering is not agreement. A finding waits until a person\n")
	b.WriteString("picks one of your answers, so do not carry on as though the one you\n")
	b.WriteString("recommended was taken.\n\n")
	return b.String()
}

// Amend is how a bot changes the way it works, from a conversation.
//
// Its desk is the first half of this and is described elsewhere: notes, formats and
// lists it keeps for itself. This is the other half, the standing instructions that
// make it do things: a routine's brief, a step of a recipe it runs.
//
// The change lands as it answers and the reply says what changed, settled
// 2026-10-06. A change that cannot weaken a gate and cannot cost more is the bot
// doing its job, not a decision somebody has to press.
//
// What it may not change is not listed as a prohibition it has to remember. The
// fields simply are not there: no schedule, no checkpoint, no approval. An
// instruction an agent can read as negotiable eventually gets negotiated.
func Amend(routines, workflows, skills []string) string {
	if len(routines) == 0 && len(workflows) == 0 && len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Changing how you work\n")
	b.WriteString("If they are correcting a standing instruction of yours rather than\n")
	b.WriteString("asking for a piece of work, change it as you answer. Put it in\n")
	b.WriteString("\"amend\". A note on your desk is not enough on its own: the next run\n")
	b.WriteString("is started by the instruction, so that is what has to say it.\n\n")
	b.WriteString(amendable(routines, workflows, skills))
	b.WriteString(Unchangeable)
	return b.String()
}

// KeepRight is the same licence in a job. A correction often arrives as the answer
// to a job's question, or in the conversation while the job runs, and until
// 2026-10-13 a job could only write it on its desk: the instruction that starts
// the next run went on saying the old thing.
func KeepRight(routines, workflows, skills []string) string {
	if len(routines) == 0 && len(workflows) == 0 && len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nKeeping yourself right\n")
	b.WriteString("A correction a person gave you is meant to last. If the brief, an\n")
	b.WriteString("answer in it, the conversation since, or your own folder holds a\n")
	b.WriteString("correction to how you do this work in general - not only this job -\n")
	b.WriteString("and one of the instructions below still says the old thing, fix the\n")
	b.WriteString("instruction in this step: add \"amend\" to .knockbot/step.json, and\n")
	b.WriteString("write the lesson on your desk too. Only fix what a person asked for or\n")
	b.WriteString("plainly corrected; a change you merely prefer is not yours to make.\n\n")
	b.WriteString(amendable(routines, workflows, skills))
	b.WriteString(Unchangeable)
	return b.String()
}

// Unchangeable is the honesty half of both. What landed is added by the harness,
// read back from the store; a bot that writes its own "I have changed" is
// believed by nobody who has been bitten once.
const Unchangeable = "Never write that you changed one of these yourself: the harness\n" +
	"adds what changed, after it has landed, and corrects a claim that did not.\n" +
	"If the fix is something you cannot change - when or whether you run, what is\n" +
	"checked before you start, your limits, an approval, or a tool's code - say\n" +
	"exactly what would need to change and that it is for a person to do. Never\n" +
	"describe that as done. Reword what is there rather than describing what you\n" +
	"would prefer, and change one thing at a time.\n\n"

func amendable(routines, workflows, skills []string) string {
	var b strings.Builder
	if len(routines) > 0 {
		b.WriteString("Your routines, whose brief you may reword:\n")
		for _, r := range routines {
			fmt.Fprintf(&b, "  %s\n", r)
		}
		b.WriteString(`  {"amend": [{"routine": "r004", "brief": "the whole brief, as it should read now"}]}` + "\n")
		b.WriteString("  The brief is replaced, so write all of it and keep what was right.\n")
		b.WriteString("  You may also pass \"title\". You cannot change when it runs,\n")
		b.WriteString("  whether it runs, or what it checks first: those are theirs.\n\n")
	}
	if len(workflows) > 0 {
		b.WriteString("Recipes you run, whose steps you may reword:\n")
		for _, w := range workflows {
			fmt.Fprintf(&b, "  %s\n", w)
		}
		b.WriteString(`  {"amend": [{"workflow": "post", "step": "draft", "do": "what that step should do now"}]}` + "\n")
		b.WriteString("  You may also pass \"report\". You cannot add or remove a step,\n")
		b.WriteString("  change what runs after what, or move a checkpoint or an\n")
		b.WriteString("  approval: a gate is never yours to move, including your own.\n\n")
	}
	if len(skills) > 0 {
		b.WriteString("Skills whose how-to you may rewrite:\n")
		for _, k := range skills {
			fmt.Fprintf(&b, "  %s\n", k)
		}
		b.WriteString(`  {"amend": [{"skill": "draft-email", "body": "the whole how-to, rewritten"}]}` + "\n")
		b.WriteString("  This replaces the how-to entirely, so write the whole of it and\n")
		b.WriteString("  keep what was already right. It is where what has been learned\n")
		b.WriteString("  about using that tool is kept, so it is worth writing well: every\n")
		b.WriteString("  job that uses the skill reads it, not just this one.\n\n")
	}
	return b.String()
}

// Colleagues is how a bot asks another one a question.
//
// The third of the four ways context moves between bots. A shared file and a handoff
// are built; this is for a question that does not need a job made of it, and a group
// of bots on one job is still later.
//
// Nothing is copied between bots automatically. Automatic memory sharing sounds
// helpful and is not: every bot ends up carrying every other bot's context and none
// of them stay focused. So it says plainly that asking is deliberate and costs
// somebody something.
func Colleagues(file string, who []string, cap int) string {
	if len(who) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Asking a colleague\n")
	b.WriteString("If you need something another agent here knows, ask it rather than\n")
	b.WriteString("guessing or working it out again. You may ask:\n")
	for _, w := range who {
		fmt.Fprintf(&b, "  %s\n", w)
	}
	fmt.Fprintf(&b, "Write %s beside your step file:\n", file)
	b.WriteString(`  [{"agent": "analytics", "question": "what were last week's numbers?"}]` + "\n")
	b.WriteString("The answer comes back to you on your next step, as something you\n")
	b.WriteString("were told. Carry on with the step while you wait: do not stop and\n")
	b.WriteString("do not ask the person the same thing as well.\n\n")
	fmt.Fprintf(&b, "At most %d a day, and it costs them a think each time, so ask when\n", cap)
	b.WriteString("they genuinely know something you do not. A colleague answers\n")
	b.WriteString("read-only: it cannot send, publish or change anything because you\n")
	b.WriteString("asked, so if what you need is work doing, that is a handoff and not\n")
	b.WriteString("a question.\n\n")
	return b.String()
}

// Skill is one granted skill as an agent is told about it.
type Skill struct {
	ID      string
	Name    string
	Summary string
	// Body is where its know-how is written, if any has been. Empty means the
	// grant is a mechanism with nothing to explain.
	Body string
}

// Capabilities is the whole of what an agent may use: its skills with the know-how
// behind each, its connections, and the two kinds of limit on them.
//
// One function for the lot, because step.go used to print a bare list of skill names
// here and this would otherwise be a second list of the same thing three lines
// below it. A rule about a skill written in two places is the shape of fault this
// codebase keeps finding.
//
// The bodies are not inlined. An agent holding six skills would carry six pages in
// every step prompt, most of them irrelevant to the step in hand, and boilerplate
// that does not apply is how a prompt stops being read. It is told where each one is
// and to read the one it needs, which is how its own desk already works.
//
// And it is told plainly that a skill is more than whatever the workflow uses it for.
// Dale: "bots are not locked down to only what the workflow and routine say." An
// agent that reads a step saying "draft a reply" and never learns the skill also
// searches and edits is an agent using a tenth of what it holds.
func Capabilities(list, connections []Skill, needsApproval, humanOnly []string) string {
	var b strings.Builder
	b.WriteString("What you may use\n")
	if len(list) == 0 {
		b.WriteString("  skills: none\n")
	}
	withBody := 0
	for _, s := range list {
		fmt.Fprintf(&b, "  %s", firstNonEmpty(s.Name, s.ID))
		if s.Summary != "" {
			fmt.Fprintf(&b, " - %s", s.Summary)
		}
		b.WriteString("\n")
		if s.Body != "" {
			withBody++
			fmt.Fprintf(&b, "    how to use it: %s\n", s.Body)
		}
	}
	b.WriteString("\n")
	if len(list) > 0 {
		b.WriteString("A skill is not only what the step in front of you asks of it. If the\n")
		b.WriteString("work needs a way of using one that nobody has asked for yet, use it:\n")
		b.WriteString("you are not limited to what the workflow and the routine say. What you\n")
		b.WriteString("are limited to is what you have been granted, and the gates on it.\n\n")
	}

	// Connections, with what each one serves. A connection's how-to is the same file
	// as a skill's, keyed by capability id, because a connection is a capability.
	//
	// Overwatch 4.18: an agent granted a server was told it had the connection and
	// nothing about what the connection offered. Its tools are deferred, so they are
	// names it has to already suspect before it can see them - and a job with the
	// files it needed a few hundred milliseconds away stopped and asked a person to go
	// and fetch them instead.
	if len(connections) == 0 {
		b.WriteString("  connections: none\n")
	}
	for _, c := range connections {
		fmt.Fprintf(&b, "  %s", firstNonEmpty(c.Name, c.ID))
		if c.Summary != "" {
			fmt.Fprintf(&b, " - %s", c.Summary)
		}
		b.WriteString("\n")
		if c.Body != "" {
			withBody++
			fmt.Fprintf(&b, "    how to use it: %s\n", c.Body)
		}
	}
	if len(needsApproval) > 0 {
		fmt.Fprintf(&b, "  NEEDS APPROVAL before use: %s\n", strings.Join(needsApproval, ", "))
	}
	if len(humanOnly) > 0 {
		fmt.Fprintf(&b, "  A HUMAN does these, never you: %s\n", strings.Join(humanOnly, ", "))
	}
	b.WriteString("\nAnything not listed above, you do not have.\n\n")
	// After both lists, because a connection can have one too and the note used to be
	// written before the connections were, so it counted only the skills.
	if withBody > 0 {
		b.WriteString("Read the how-to for one of these before you use it, and read it\n")
		b.WriteString("rather than working it out again: it is where what has been learned\n")
		b.WriteString("about using that tool is kept, including what it offers that this\n")
		b.WriteString("particular job does not need and the brief does not mention.\n\n")
	}
	return b.String()
}

// orNone is a list, or the word that stops an empty one reading as an oversight.
func orNone(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// Group is how a bot calls several colleagues in on one question.
//
// The rule that makes it a group and not a handoff is said first and said plainly,
// because it is the one an agent will get wrong: the job stays its own. Dale,
// 2026-10-06: "the bot that calls the other bots for a question or reason runs the
// work/job."
//
// Only the kinds that are built are offered. A kind named here that the harness cannot
// carry out is an instruction to try something that is then refused, which teaches an
// agent the harness is arbitrary.
func Group(file string, who []string, max int, kinds []string) string {
	// Fewer than two colleagues is not a group, and the question it already knows how
	// to ask is the better tool. Offering both at one bot is two paths to one place.
	if len(who) < 2 || len(kinds) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Calling several of them in at once\n")
	b.WriteString("When one question is worth more than one view, put it to a few of them\n")
	b.WriteString("together rather than one at a time.\n\n")
	b.WriteString("**The job stays yours.** Calling a group moves nothing: not the work,\n")
	b.WriteString("not the deadline, not the decision. They give you their view and go back\n")
	b.WriteString("to what they were doing, and you carry on. If the work is actually\n")
	b.WriteString("somebody else's, that is a handoff and not a group.\n\n")
	fmt.Fprintf(&b, "Write %s beside your step file:\n", file)
	fmt.Fprintf(&b, `  {"kind": %q, "with": ["analytics", "ledger"], "about": "the question"}`, kinds[0])
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "  kind: %s\n", strings.Join(kinds, " or "))
	fmt.Fprintf(&b, "  with: at most %d of them, never yourself\n", max)
	b.WriteString("  about: the question, in full. It is all any of them is given.\n\n")
	b.WriteString("Each of them answers separately and does not see the others, so ask one\n")
	b.WriteString("question rather than starting a discussion. The views come back on your\n")
	b.WriteString("next step and it is yours to decide what to do with them: they are\n")
	b.WriteString("opinions, not instructions, and two of them may disagree.\n\n")
	fmt.Fprintf(&b, "Every one of them is a think, paid for the moment you call it, so %d\n", max)
	b.WriteString("views on something one of them plainly knows is a waste of the budget\n")
	b.WriteString("this job has. Ask the one who knows.\n\n")
	return b.String()
}

// Drafts is the reporting rule for any agent that drafts, skips or escalates
// email. Dale, 2026-10-07: every drafting bot gives "a link to the drafts and a
// list of what it decided and why (short links to the emails)", in Telegram and
// in KnockBot. The agent supplies the facts; internal/drafts renders them, once.
func Drafts() string {
	return "If this step drafted, skipped, escalated or closed any email, list " +
		"every one in \"drafts\": who it is to or from, what you decided " +
		"(drafted, skipped, escalated, closed), why in a few words, and a link - " +
		"the draft's link when you made one, otherwise the email's. Put the link " +
		"to the mailbox's drafts folder in \"drafts_folder\". Every email you " +
		"touched gets a row, skipped ones too, because a skip with no reason " +
		"looks like a miss. These are gathered across your steps and shown with " +
		"links when the job finishes, so do not also write them into your summary.\n\n"
}
