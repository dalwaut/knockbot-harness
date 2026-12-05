package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/prompt"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workflow"

	"github.com/dalwaut/knockbot-harness/internal/drafts"
)

// Step is what an agent writes at the end of every step, to
// .knockbot/step.json inside its working copy.
//
// A file rather than parsed stdout, on purpose: stdout can carry an error, a
// warning, or nothing at all, and reading a result out of it is how a failure
// gets mistaken for an answer.
type Step struct {
	// State is one of: continue, done, ask, blocked.
	State string `json:"state"`
	// Summary is one line for the history: what this step did.
	Summary string `json:"summary"`
	// Asking is the question for Dale, when State is "ask".
	Asking string `json:"asking,omitempty"`
	// PickMany says several of the options can be chosen at once, so they are
	// drawn as boxes to tick and one button to send. Without it a question like
	// "which of these should I fix" is answered by whichever one got tapped, and
	// the rest are silently discarded.
	PickMany bool `json:"pick_many,omitempty"`
	// Options are the answers worth a tap, when there are some.
	//
	// They used to have to be encoded into the question as "1) this 2) that", and
	// the viewer parsed them back out - so an agent that wrote its choices as
	// prose, or put them in its summary instead of in the question, got a plain
	// yes/no and the choices were lost. Asking for a list and being given a list
	// removes the formatting discipline and the parsing both.
	Options []string `json:"options,omitempty"`
	// WantsWords says the answer is prose, so a surface must offer somewhere to
	// type and must not offer a yes-or-no pair.
	//
	// The absence of options cannot carry this, and that is the whole reason the
	// field exists. "Publish it now?" arrives with no options and one tap really
	// is the whole answer to it, so the desk drew "Yes, go ahead" and "No, stop
	// it" under every option-less question - which on 2026-10-06 was the entire
	// reply surface for "what do we do about a booking for 120 guests". Two
	// buttons, neither of them an answer, and nowhere to write one. Nothing in a
	// step told those two shapes apart, so the surface guessed, the same way
	// every time.
	//
	// Default false, so every agent that does not say otherwise keeps exactly
	// the behaviour it has today.
	WantsWords bool `json:"wants_words,omitempty"`
	// Decides names the thing this question settles, when the answer is worth
	// keeping rather than only acting on: a finding's reference, a row, a
	// proposal. The answer is then recorded as a decision that something else
	// can check before acting - which is what an approval has to be if it is to
	// gate anything. Written in prose in a file, it gates nothing and the asker
	// can write it themselves.
	Decides string `json:"decides,omitempty"`
	// Why explains a "blocked".
	Why string `json:"why,omitempty"`
	// Drafts is every email this step drafted, skipped or escalated, and
	// DraftsFolder where a person goes to read the drafts. Kept on the task across
	// steps and reported when the job finishes - see internal/drafts.
	Drafts       []drafts.Draft `json:"drafts,omitempty"`
	DraftsFolder string         `json:"drafts_folder,omitempty"`
	// Amend is a change to how this agent works, made from a job: the same shape
	// and the same bounds as a conversation's (see Amendment, prompt.KeepRight).
	Amend []Amendment `json:"amend,omitempty"`
	// Attach is what a question carries that is too long to read inline - a
	// drafted email, a page of copy. Written into the job's working copy, sent
	// as a file under the question in Telegram and shown as a chip on the desk.
	// Dale, 2026-10-13: "our draft content in a temporary file attached to the
	// message so we can click and view it" - the question stays short and the
	// long thing is one tap away. See attach.go.
	Attach []Attachment `json:"attach,omitempty"`
}

const (
	StateContinue = "continue"
	StateDone     = "done"
	StateAsk      = "ask"
	StateBlocked  = "blocked"
)

const stepFile = ".knockbot/step.json"

// ReadStep reads and clears the step file. Clearing matters: a stale file from
// the previous step would be read as this step's answer.
func ReadStep(dir string) (Step, error) {
	path := filepath.Join(dir, stepFile)
	b, err := os.ReadFile(path)
	if err != nil {
		return Step{}, fmt.Errorf("the agent wrote no %s - it did not finish the step", stepFile)
	}
	_ = os.Remove(path)
	var s Step
	if err := json.Unmarshal(b, &s); err != nil {
		return Step{}, fmt.Errorf("%s is not valid JSON: %w", stepFile, err)
	}
	switch s.State {
	case StateContinue, StateDone, StateAsk, StateBlocked:
	default:
		return Step{}, fmt.Errorf("%s has an unknown state %q", stepFile, s.State)
	}
	return s, nil
}

// WorkflowPrompt builds the instructions for one step of a recipe. It is the
// same prompt as a free-text job, plus what this step is for and how to end it.
func WorkflowPrompt(w *workflow.Workflow, step *workflow.Step, round int, approved bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are following the workflow %q, at step %q.\n\n", w.Name, step.ID)
	if step.Do != "" {
		fmt.Fprintf(&b, "What this step is:\n%s\n\n", w.Fill(step.Do))
	}
	if step.Decide != "" {
		fmt.Fprintf(&b, "What you are judging:\n%s\n\n", w.Fill(step.Decide))
	}
	if step.Skill != "" {
		fmt.Fprintf(&b, "Skill for this step: %s\n\n", step.Skill)
	}
	if step.Loop != nil {
		fmt.Fprintf(&b, "This step is a review loop, round %d of %d.\n", round+1, step.Loop.MaxRounds)
		fmt.Fprintf(&b, "Show: %s\nIt is finished when: %s\n", w.Fill(step.Loop.Show), w.Fill(step.Loop.Until))
		b.WriteString("If it is finished, say so in your summary using the word SATISFIED.\n\n")
	}
	if step.Checkpoint {
		b.WriteString("This step is a CHECKPOINT: it ends with a question for Dale,\n")
		b.WriteString("so set state to \"ask\" and put the question in \"asking\".\n\n")
	}
	if step.Approval == "required" {
		// Once the gate is open, saying "ask" again is an instruction to ask
		// for something you already have. The agent obeys it, the job parks a
		// second time, and that second question is not a gate - so neither the
		// desk nor Telegram can offer an Approve button for it, and the only
		// way on is to type. Measured on t0037: approved 00:48, asking again
		// 00:49.
		if approved {
			b.WriteString("Dale has ALREADY APPROVED this step. Carry it out now.\n")
			b.WriteString("Do not ask him to confirm it again - the approval is his answer.\n\n")
		} else {
			b.WriteString("This step NEEDS APPROVAL before it takes effect. Prepare it and ask.\n\n")
		}
	}
	fmt.Fprintf(&b, "Where the job is going (context, NOT a list to do now):\n%s\n",
		w.Fill(w.Result.Requirement))
	for i, ex := range w.Result.Examples {
		fmt.Fprintf(&b, "\nExample %d of an acceptable finished result:\n%s\n", i+1, ex)
	}
	// Without this the agent reads the result requirement as a to-do list and
	// finishes the whole job in step one, then walks the remaining steps
	// re-verifying work it has already done. Measured: a post went live at
	// step 3 and the job ran four more steps and two more minutes before
	// saying so.
	fmt.Fprintf(&b, "\nDo ONLY step %q. The later steps are somebody else's turn -\n", step.ID)
	b.WriteString("doing them now costs a Claude call each to confirm work already done.\n")
	b.WriteString("If this step's work is genuinely already complete, say so in one line\n")
	b.WriteString("and set state to continue rather than redoing it.\n")
	return b.String()
}

// Prompt builds what the agent is told at the start of a step.
//
// Everything an agent is allowed to do comes from the registry, and its limits
// come from its own Operates line - the same text a human wrote when defining
// it, and the same text ChatGPT already honoured unprompted.
// colleagues is who this agent may ask a question: its own business, plus any
// coordinator. Handed in rather than looked up, because the prompt is built from
// what it is given and the runner is what knows who exists.
// skills carries each granted skill with the know-how behind it, built by the caller
// because only it knows where the bodies live. caps.Skills is still the plain list
// and is what skills is built from, so the two cannot disagree about what is granted.
func Prompt(agent store.Agent, task store.Task, caps registry.Summary, stepNo int,
	history []string, said []string, desk string, budget time.Duration,
	skills, connections []prompt.Skill, colleagues ...string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "You are %s, a KnockBot agent. Your job: %s\n\n", agent.Name, agent.Job)
	fmt.Fprintf(&b, "How you operate (these are limits, not suggestions):\n%s\n\n", agent.Operates)
	if agent.Voice != "" {
		// Deliberately after the limits and marked as manner, so an agent
		// cannot read "be relaxed about it" as permission to be relaxed about
		// the rules.
		fmt.Fprintf(&b, "How you talk (manner only - it changes nothing you are "+
			"allowed to do):\n%s\n\n", agent.Voice)
	}

	fmt.Fprintf(&b, "Business: %s\nTask %s: %s\n\n", task.Project, task.ID, task.Title)
	if task.Details != "" {
		// Briefs answered before the label changed still say "[you answered:",
		// and "you" here is the agent. Put right on the way out rather than in
		// the store, so a job already looping on it is freed by the next step.
		details := strings.ReplaceAll(task.Details, "[you answered: ", "[Dale answered: ")
		fmt.Fprintf(&b, "The brief:\n%s\n\n", details)
	}

	// One list of what it may use, with each skill's know-how named beside it.
	// This used to print the skill names here and nothing about how to use any of
	// them, which made the thing meant to carry know-how carry a label.
	b.WriteString(prompt.Capabilities(skills, connections, caps.NeedsApproval, caps.HumanOnly))

	// The third kind of memory, and the only one an agent does not own.
	//
	// Its own folder is what it remembers and drifts; the job's working copy is
	// scratch; the business brain is what the owner of the business says is
	// true. Without this paragraph an agent holds a brain capability and treats
	// it as one more place to look, which is the failure the whole thing exists
	// to remove: it was told the same five facts about a business in every job
	// and believed its own stale summary over the file.
	//
	// The precedence line is the load-bearing sentence. An agent that does not
	// know which of two sources wins picks whichever it read last.
	b.WriteString(prompt.Brain(caps.Knowledge))
	// How to report a fault in the harness, for the agent whose job that is. Only
	// when it is granted: boilerplate that does not apply is how a prompt stops
	// being read, and a business bot filing findings about KnockBot instead of
	// doing the work is a worse bot.
	if holds(agent.Grants, "report-findings") {
		b.WriteString(prompt.Finding(finding.File))
	}
	// Who it may ask a question. Only when it has been granted the skill and there
	// is somebody to ask: an agent told how to ask with nobody to ask is told about
	// a skill it has not got.
	if holds(agent.Grants, "ask-a-colleague") {
		b.WriteString(prompt.Colleagues(askFile, colleagues, AskDefaultMax))
	}
	// Calling several of them in at once. Only the kinds that are built are offered:
	// a kind named in a prompt and then refused teaches an agent that the harness is
	// arbitrary.
	if holds(agent.Grants, "call-a-group") {
		b.WriteString(prompt.Group(groupFile, colleagues, GroupMax, BuiltGroupKinds))
	}

	// A job on a codebase is a different animal and has to be told so. Without
	// this the agent reads a folder full of somebody else's code as a blank
	// working copy, and the first thing it does is tidy it.
	if task.Repo != "" {
		fmt.Fprintf(&b, "This job is a change to the %s codebase, and your working "+
			"copy is a real branch of it: %s, cut from %s.\n", task.Repo,
			orOne(task.Branch, "a branch of its own"), "the main line")
		b.WriteString("So the code around you is not yours and was not written for " +
			"this task. Change what the brief is about and leave the rest alone - " +
			"your work is read as a diff, and a hundred tidied lines around a " +
			"three-line fix means nobody can see the fix.\n\n")
		b.WriteString("When you say you are done, that repository's own checks are " +
			"run against your branch. Not by you - you have no shell - and not to " +
			"catch you out: it is how a change gets handed over as something " +
			"somebody can trust rather than something you believe is right. If it " +
			"fails you will be given the output in .knockbot/CHECK-FAILED.md and " +
			"asked to go again.\n\n")
		b.WriteString("Fix what a failing check is actually complaining about. Never " +
			"change the check itself to make it pass, never delete or skip a test " +
			"that fails, and never work around a test instead of the thing it " +
			"found. A suite you edited to be green proves nothing, and the whole " +
			"point of this is that somebody can trust the green without reading " +
			"every line.\n\n")
		b.WriteString("You cannot merge this, push it anywhere public, or deploy " +
			"anything, and there is no tool here that would let you. Getting it " +
			"green and handing over the branch IS finishing.\n\n")
		b.WriteString("Before you say done, write .knockbot/HANDOFF.md for whoever " +
			"picks this up. Four short parts, in this order:\n" +
			"  1. What was wrong, in a sentence somebody who has not read the code " +
			"would follow.\n" +
			"  2. The whole path the fault runs along, end to end - where the data " +
			"is produced, every place it is copied or transformed on the way, and " +
			"where it is consumed - and which of those you changed. A fix that " +
			"names only the two ends is how a fault gets declared solved while the " +
			"part in the middle still drops it on the floor.\n" +
			"  3. What you did NOT check, plainly. Anything you reasoned about " +
			"rather than ran, any surface you did not open, anything you assumed " +
			"was already right.\n" +
			"  4. How to undo it.\n" +
			"Part 3 is the one that earns its place. Say it even when it is " +
			"awkward, and especially when the check passed - a green suite says " +
			"the tests that exist are happy, not that you looked everywhere.\n\n")
		if task.Proved != "" && !task.Green {
			b.WriteString("The check has already failed once on this job - read " +
				".knockbot/CHECK-FAILED.md before anything else.\n\n")
		}
	}
	b.WriteString("You are working in this folder. It is yours; stay inside it.\n")
	b.WriteString("Do not send, publish, pay or delete anything outside it.\n\n")

	// Agents kept treating their own folder as a fact about them rather than a
	// place to work. It is the only thing they keep between jobs, so anything
	// meant to last has to go there - and a folder nobody prunes becomes a
	// folder nobody reads.
	if desk != "" {
		fmt.Fprintf(&b, "Your own folder is %s. It is yours across every job, like a\n", desk)
		b.WriteString("desk, and it is the only thing that survives this job.\n")
		// 3.3: a sweep across 75 lists reported counts, and when asked which
		// twelve, the agent had to redo the sweep. The finding was in the run and
		// nowhere afterwards.
		b.WriteString("When a step produces a result somebody may ask about - a list, a\n")
		b.WriteString("set of findings, an answer that took work - write the RESULT there,\n")
		b.WriteString("not a count of it. \"26 overdue, 12 live\" cannot be ranked later;\n")
		b.WriteString("the twelve names can.\n")
		b.WriteString("Use it. Anything worth having next time goes there - what you\n")
		b.WriteString("learned, a format you settled on, a list you will need again. This\n")
		b.WriteString("job's folder is scratch and goes stale; that one does not.\n")
		// 4.16: an agent told to change how it reports wrote the correction onto its
		// desk, exactly as this prompt asks, and the next run never looked. Seven
		// lines here were about writing and none about reading, so a settled rule
		// became a note written to nobody - and the agent then failed the same way
		// and apologised for it, which reads as an agent that will not learn rather
		// than a harness that cannot carry a correction forward.
		b.WriteString("Read it before you start. It is where you were corrected last\n")
		b.WriteString("time and where you wrote down how to do this properly, so going\n")
		b.WriteString("straight to the work means making the same mistake again and being\n")
		b.WriteString("told about it again. If something there contradicts this brief, the\n")
		b.WriteString("brief wins for this job - say so rather than quietly picking one.\n")
		b.WriteString("Keep it tidy as you go: update the file that already covers\n")
		b.WriteString("something rather than adding a second one beside it, and delete what\n")
		b.WriteString("is finished with or superseded. Say in your summary what you wrote\n")
		b.WriteString("or removed there, because it is not obvious from outside.\n\n")
	}

	// What was said in the conversation after this brief was written. A brief is
	// frozen at the moment the job starts and the talking carries on around it, so
	// without this a job asks what was answered thirty seconds ago - which reads
	// as not listening, and is.
	if len(said) > 0 {
		b.WriteString("Said in the conversation since this brief was written. " +
			"Treat it as part of the brief, and never ask what has already been " +
			"answered here:\n")
		for _, line := range said {
			fmt.Fprintf(&b, "  %s\n", line)
		}
		b.WriteString("\n")
	}

	if len(history) > 0 {
		b.WriteString("What you have already done:\n")
		for i, h := range history {
			fmt.Fprintf(&b, "  %d. %s\n", i+1, h)
		}
		b.WriteString("\n")
	}

	// The number, not an adjective. "A couple of minutes, not an hour" is not
	// something work can be budgeted against, and three jobs in one day were
	// killed mid-step having recorded nothing - each one attempting in a single
	// step what had taken four.
	fmt.Fprintf(&b, "This is step %d. You have %s before this step is killed.\n",
		stepNo, budget)
	b.WriteString("That is a hard limit and you will not be warned. Work to it:\n")
	b.WriteString("  - Do one step's worth, not the whole job.\n")
	b.WriteString("  - If the work will not fit, do as much as fits, write what you\n")
	b.WriteString("    have where it will survive, and end the step with \"continue\".\n")
	b.WriteString("    You will be called again and can pick it up.\n")
	b.WriteString("  - Never start something you cannot finish or record inside it. A\n")
	b.WriteString("    step that runs out of time is worth less than a smaller one that\n")
	b.WriteString("    finished, because the summary is how anybody knows what happened.\n\n")

	b.WriteString(prompt.Formatting())
	b.WriteString("Your summary is read as you speaking to the person you work for.\n")
	b.WriteString("Say what you did and what it means for them, in a sentence a\n")
	b.WriteString("colleague would say. Not a commit message, not a status field.\n\n")

	b.WriteString(prompt.Choices("\"asking\""))
	b.WriteString("If the question settles something somebody will act on later - " +
		"a finding, a row in a list, a proposal you have written down somewhere - " +
		"put that thing's reference in \"decides\". The answer is then kept as a " +
		"decision anything can look up, instead of living only in your notes where " +
		"you are the one who wrote it down. Use the reference exactly as it is " +
		"written wherever the thing lives. Leave it empty for an ordinary question " +
		"about how to get on with the work.\n\n")
	b.WriteString(prompt.Drafts())
	b.WriteString("Then write .knockbot/step.json with exactly these fields:\n")
	b.WriteString(`  {"state": "continue|done|ask|blocked", "summary": "one line", ` +
		`"asking": "your question, if state is ask", ` +
		`"options": ["each answer worth a tap"], "pick_many": false, ` +
		`"decides": "what this settles, if anything", ` +
		`"why": "if blocked", ` +
		`"drafts": [{"to": "who", "decision": "drafted|skipped|escalated|closed", ` +
		`"why": "a few words", "link": "the draft or the email"}], ` +
		`"drafts_folder": "link to the drafts folder", ` +
		`"attach": [{"name": "file.txt", "text": "a long thing the question refers to"}]}` + "\n\n")
	b.WriteString("Keep \"asking\" short enough to read on a phone. Anything long that the\n")
	b.WriteString("question is about - a drafted email, a page of copy - goes in \"attach\":\n")
	b.WriteString("it arrives as a file under the question, one tap to open.\n\n")
	b.WriteString("  continue - more to do, you will be called again\n")
	b.WriteString("  done     - the task is finished\n")
	b.WriteString("  ask      - you need a decision or approval from Dale\n")
	b.WriteString("  blocked  - you cannot proceed and nobody can unblock it quickly\n\n")
	b.WriteString("Writing that file is how the step ends. Without it the step did not happen.\n")

	return b.String()
}

func orNone(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func orOne(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
