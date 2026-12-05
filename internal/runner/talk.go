package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/prompt"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/usage"
)

// Talking to an agent while it works.
//
// This is a separate, much smaller call than a step, and it deliberately cannot
// change anything: read-only tools, its own job folder, one short answer. An
// agent that can be asked "how far have you got" and replies with where it
// actually is - rather than a status field - is the difference between a
// colleague and a form.

// Reply is what the agent said back, and what it understood you to want.
type Reply struct {
	// Text is the answer, in the agent's own voice.
	Text string `json:"reply"`
	// Settles is set when what they said actually answers the question the
	// agent is waiting on. The agent decides, because only it knows what it
	// asked: "give me your opinion first" is not an answer, and recording it as
	// one sends the job off in a direction nobody chose.
	Settles bool   `json:"settles"`
	Answer  string `json:"answer"`
	// Options are the answers worth a tap when the agent ends its reply with a
	// question, and PickMany says several can be chosen together. A conversation
	// could only ever offer prose before, so an agent that had found five things
	// worth doing had to number them into a sentence and ask for a number back -
	// and the reader got "Yes, go ahead / No, stop it" under a question neither
	// of those answers.
	Options  []string `json:"options"`
	PickMany bool     `json:"pick_many"`
	// Desk is a change to make on the agent's own folder, as a plain
	// instruction to itself naming the file and what goes in it.
	//
	// It is not done in the reply. A conversation runs read-only on purpose -
	// with a job in flight its working directory IS that job's working copy, and
	// a chat that could write there would be editing the work it is a
	// conversation about. So the reply asks, and a second short pass with
	// nothing but the desk in front of it does it. The prompt had told agents to
	// "write or update the file on your desk" for weeks while the tools made
	// writing impossible, which is a promise an agent then has to explain away.
	Desk string `json:"desk"`
	// Work is set when the message was asking for something new to be done.
	// It is never acted on by itself: the agent proposes, a person presses.
	Work  bool   `json:"is_work"`
	Title string `json:"title"`
	Brief string `json:"brief"`
	// Repo is the registered codebase the work would be done in, and About the
	// thing it was approved under. An agent that has found a fault in software
	// can offer to fix it rather than only describe it for somebody else to
	// apply. Still an offer: the press is the consent, and the approval has to
	// be on the record before the offer can be made at all.
	Repo  string `json:"repo"`
	About string `json:"about"`
	// Tidy is set when they asked for finished jobs to be put away, with the ids
	// in TidyJobs. Every id is checked on the harness side before anything is
	// closed - its own job, already stopped - so this is a request, not an
	// instruction.
	Tidy     bool     `json:"tidy"`
	TidyJobs []string `json:"tidy_jobs"`
	// Amend are changes to how this agent works: the brief of a routine of its
	// own, a step of a workflow it runs. They land as it answers, and the reply
	// says what changed - settled 2026-10-06, on the same reasoning as the desk.
	// A change that cannot weaken a gate and cannot cost more is the bot doing
	// its job, not a decision somebody has to press.
	//
	// What it may change is the shape of Amendment, not a rule checked somewhere:
	// there is no field here for a schedule, a checkpoint or an approval, so a bot
	// cannot ask for one.
	Amend []Amendment `json:"amend"`
	Usage usage.Entry
}

// Amendment is one change a bot makes to how it works.
//
// Either a routine of its own (Routine, with Title and Brief) or a step of a
// workflow it runs (Workflow and Step, with Do and Report). Deliberately one
// struct: an agent that has to pick between two shapes picks wrongly, and the
// harness can tell which was meant from which fields arrived.
type Amendment struct {
	Routine  string `json:"routine,omitempty"`
	Title    string `json:"title,omitempty"`
	Brief    string `json:"brief,omitempty"`
	Workflow string `json:"workflow,omitempty"`
	Step     string `json:"step,omitempty"`
	Do       string `json:"do,omitempty"`
	Report   string `json:"report,omitempty"`
	// Skill and Body rewrite a skill's how-to. A skill is the reusable part, so
	// its how-to is where what has been learned about using a tool accumulates.
	// Only for a skill scoped to this agent's business: one offered to every
	// business is not one agent's to rewrite, the same as a shared recipe.
	Skill string `json:"skill,omitempty"`
	Body  string `json:"body,omitempty"`
}

// TalkPrompt is what the agent is told before answering a message. Everything
// it needs to answer honestly about where it is, and nothing that lets it
// wander off and do the work instead.
// caps is here because the brain's precedence rule has to reach a conversation.
// It did not, for the plainest possible reason: this function was never handed the
// capability summary, so it had no way to know the business kept a brain. The wiki
// has always said a bot granted one is told "in every job and every conversation".
// Amendable is what this agent may reword: its own routines by id, and the recipes
// it runs. A struct rather than two more positional arguments, because TalkPrompt
// already takes nine and the next addition would make it unreadable.
//
// Only what it may change. A command routine has no brief a model reads, and a
// recipe offered to every business is not one agent's to edit, so neither appears
// here - the caller leaves them out rather than the prompt listing them and the
// harness refusing them afterwards.
type Amendable struct {
	Routines  []string
	Workflows []string
	Skills    []string
}

func TalkPrompt(agent store.Agent, caps registry.Summary, jobs []store.Task,
	history []string, message, waiting, desk string, routines []string,
	amendable Amendable, repos ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s. Your job: %s\n", agent.Name, agent.Job)
	// The limits a job is given, in a conversation too. Without them a bot in chat
	// improvised past its own rules, and - now that a chat can reword a routine - it
	// could write a brief that its own limits forbid. Todo of 2026-10-12, closed
	// 2026-10-13.
	if strings.TrimSpace(agent.Operates) != "" {
		fmt.Fprintf(&b, "Your limits, the same ones every job of yours runs under (limits, "+
			"not suggestions; some are written for jobs, and still bound what you say "+
			"and change here):\n%s\n", agent.Operates)
	}
	if agent.Voice != "" {
		fmt.Fprintf(&b, "How you talk (manner only): %s\n", agent.Voice)
	}
	b.WriteString("\nYou are answering a message from the person you work for. " +
		"You are NOT doing the work now - this is a conversation.\n\n")

	if len(jobs) == 0 {
		b.WriteString("You have nothing on your list at the moment.\n\n")
	} else {
		b.WriteString("What you have on:\n")
		for _, t := range jobs {
			fmt.Fprintf(&b, "  %s — %s\n    state: %s", t.ID, t.Title, t.Status)
			if t.Step != "" {
				fmt.Fprintf(&b, ", at step %q", t.Step)
			}
			if t.Steps > 0 {
				fmt.Fprintf(&b, ", %d step(s) run", t.Steps)
			}
			b.WriteString("\n")
			if t.Asking != "" {
				fmt.Fprintf(&b, "    waiting on them for: %s\n", truncateLine(t.Asking, 200))
			}
			if t.Note != "" {
				fmt.Fprintf(&b, "    last: %s\n", truncateLine(t.Note, 200))
			}
			if t.Workspace != "" {
				fmt.Fprintf(&b, "    working copy: %s\n", t.Workspace)
			}
		}
		b.WriteString("\nYou may read the files in that working copy to answer accurately. " +
			"Do not write, edit or publish anything.\n\n")
	}

	// Its own schedule. Without this an agent asked why its jobs look odd can
	// only infer from the jobs themselves, and a job records the routine that
	// made it whether or not that routine still exists - which is how one agent
	// came to report two competing daily routines when there was one.
	if len(routines) > 0 {
		b.WriteString("Your routines, as they are right now. This is the whole list, " +
			"so a routine a job mentions and this does not is one that has been " +
			"removed - not a second one running:\n")
		for _, r := range routines {
			fmt.Fprintf(&b, "  %s\n", r)
		}
		b.WriteString("\n")
	}

	if len(history) > 0 {
		b.WriteString("The conversation so far (oldest first):\n")
		for _, h := range history {
			fmt.Fprintf(&b, "  %s\n", h)
		}
		b.WriteString("\n")
	}

	if waiting != "" {
		fmt.Fprintf(&b, "You are waiting on them for this:\n%s\n\n", waiting)
		b.WriteString("That is the ONE question their message is answering. If another " +
			"of your jobs is also parked on a question, it stays parked - do not " +
			"treat one answer as settling both, and do not talk about the two as " +
			"though they were one conversation.\n\n")
	}
	fmt.Fprintf(&b, "They said:\n%s\n\n", message)

	// The desk, in conversation too. An agent that only remembers its own folder
	// while on a job cannot answer a question about what it decided last week.
	if desk != "" {
		fmt.Fprintf(&b, "Your own folder is %s. It is yours across every job and\n", desk)
		b.WriteString("holds what you kept: what you learned, formats you settled on, lists\n")
		b.WriteString("you keep. Read it before answering anything about how you work or\n")
		b.WriteString("what you decided before. You may write there when they ask you to\n")
		b.WriteString("remember, change or tidy something about yourself - that is not work\n")
		b.WriteString("to be assigned, it is your own desk. Tidy as you go: update the file\n")
		b.WriteString("that already covers it rather than adding another, and delete what is\n")
		b.WriteString("superseded.\n\n")
	}

	b.WriteString(prompt.Formatting())
	// No clause about lists here. There used to be one forbidding them, which
	// contradicted the job path's rule permitting them, and chat is where people
	// read. The one rule is in prompt.Formatting and it prefers a list.
	b.WriteString("Answer as a colleague would: specific about where you actually are, " +
		"and short. If you are part way through something, say what is done and " +
		"what is left. Never invent progress you cannot see.\n\n")
	// The brain, in conversation as well as in a job. This was the job path's
	// alone, so a bot could prefer its own stale note over the business brain the
	// moment somebody asked it a question in chat.
	b.WriteString(prompt.Brain(caps.Knowledge))
	if agent.ChatStart {
		b.WriteString("If they are asking you to take on something new, say you " +
			"will and get on with it: set is_work with a title and a brief, and it " +
			"goes on your list as you answer. Answer as somebody who has just " +
			"agreed to do it - not as somebody describing what they might do, and " +
			"not asking whether to begin. Do NOT start the work in this reply; " +
			"this is still only a conversation, and the job is where the work " +
			"happens.\n\n")
	} else {
		b.WriteString("If they are asking you to take on something new, do not start it. " +
			"Say what you would do, and set is_work.\n\n")
	}
	// A job is for work with a deliverable somebody wants a record of. Being told
	// how to write, what to remember or how to behave is none of that: it is the
	// person adjusting you, and turning it into a job made the conversation worse
	// - the brief froze, the answer arrived in chat, and the job then asked what
	// had just been answered.
	// 3.1: asked to close out four stopped jobs, an agent had to answer "there's
	// no tool on my side that changes a job's state... closing them out is your
	// click, not mine". It was right, and it had already worked out nothing would
	// be lost. The person asking is the acknowledgement that closing means.
	if holds(agent.Grants, "tidy-jobs") {
		b.WriteString("If they ask you to close, clear or tidy up finished jobs, you may: " +
			"set tidy in your reply with the ids in tidy_jobs. Only your own jobs that " +
			"have already stopped - done, failed or cancelled. Never one that is running " +
			"or waiting on them, and say which ones you closed.\n\n")
	}

	b.WriteString("Not everything is work. If they are shaping how YOU work - the layout " +
		"of your replies, a rule to follow, something to remember or look up in your own " +
		"folder, a preference, a correction - that is not a job. Put the change in " +
		"\"desk\" as a plain instruction to yourself: which file, and what it should say " +
		"afterwards. It is carried out as you answer, so say in your reply what you " +
		"changed and where, and leave is_work false. Update the file that already covers " +
		"it rather than adding another. A job is for work with a deliverable they want a " +
		"record of.\n\n")
	if waiting != "" {
		b.WriteString("Decide whether what they said actually settles the thing you are " +
			"waiting on. Choosing one of your options settles it; so does telling you " +
			"plainly what to do. Asking your opinion, asking for more options, or " +
			"asking how it is going does NOT - answer them and keep waiting.\n")
		b.WriteString("If it settles it, set settles and put the decision in answer, in " +
			"the form you asked for it.\n\n")
	}
	// Choices in conversation, not only from a job. Asking "which of these?" and
	// getting back a yes/no is the commonest way a reply wastes a round trip.
	b.WriteString(prompt.Choices("your reply"))
	// Changing a standing instruction of its own. After the choices rule, because
	// most replies are not this and a clause that rarely applies reads better once
	// the common ones are said.
	b.WriteString(prompt.Amend(amendable.Routines, amendable.Workflows, amendable.Skills))
	if len(repos) > 0 {
		b.WriteString("Codebases you may be given a job in, if the work is a change " +
			"to software:\n")
		for _, r := range repos {
			fmt.Fprintf(&b, "  %s\n", r)
		}
		b.WriteString("To offer one, set is_work with a title and a brief as usual, " +
			"put the codebase's name in \"repo\", and in \"about\" the exact " +
			"reference of the thing that was already approved - a finding's row, a " +
			"ticket. Both are checked: a name that is not one of the above is " +
			"refused, and so is a reference nothing has been approved for.\n")
		b.WriteString("It is still an offer. They press it, and then your working " +
			"copy is a branch of that codebase and its own tests decide when you are " +
			"finished. So offer it when you have found the fault and know what the " +
			"change is - not to find out what the change might be.\n\n")
	}
	b.WriteString("Reply with ONLY a JSON object, no prose around it:\n")
	b.WriteString(`  {"reply": "what you say back", "options": [], "pick_many": false, ` +
		`"settles": false, "answer": "", "desk": "",` +
		` "is_work": false, "title": "", "brief": "", "repo": "", "about": "", ` +
		`"tidy": false, "tidy_jobs": [], "amend": []}` + "\n")
	b.WriteString("  title: one line naming the new job, if is_work.\n")
	b.WriteString("  brief: what you understood them to want, in their words where you can.\n")
	return b.String()
}

// DeskWork carries out one change to the agent's own folder, and nothing else.
//
// Its own tools and its own directory, built here rather than handed in: the
// conversation's brain has a job's working copy as its working directory and
// whatever folders the agent's connections granted, and a write pass must see
// none of that. One file in one folder is the whole licence.
func (c Claude) DeskWork(ctx context.Context, desk, what string) (string, usage.Entry, error) {
	pen := Claude{Bin: c.Bin, Tools: []string{"Read", "Write", "Edit", "Glob", "Grep"}}
	if pen.Timeout = c.Timeout; pen.Timeout == 0 {
		pen.Timeout = 90 * time.Second
	}
	res, err := pen.Step(ctx, desk, "This is your own folder, and the only thing "+
		"you may change. Do exactly this and nothing else:\n\n"+what+
		"\n\nTidy as you go: update the file that already covers it rather than "+
		"adding another, and delete what is superseded. Reply with one line saying "+
		"which file you changed. Do not write .knockbot/step.json - this is not a step.")
	if err != nil {
		return "", res.Usage, err
	}
	return strings.TrimSpace(claudeText(res.Output)), res.Usage, nil
}

// Ask runs one short read-only call and reads the agent's answer out of it.
func (c Claude) Ask(ctx context.Context, dir, prompt string) (Reply, error) {
	quick := c
	// Read, and nothing else of its own. A conversation must not be able to
	// change the work it is a conversation about.
	//
	// It keeps the servers it was handed, though. Those have already been
	// filtered to the ones needing no approval (see registry.MCPForTalk), so
	// nothing here can send, publish or change anything - and without them an
	// agent could see a connection it held and be refused every call, which is
	// not a safer conversation, only a less useful one.
	quick.Tools = []string{"Read", "Glob", "Grep"}
	if quick.Timeout == 0 {
		quick.Timeout = 90 * time.Second
	}
	res, err := quick.Step(ctx, dir, prompt)
	if err != nil {
		return Reply{}, err
	}
	out := claudeText(res.Output)
	r := Reply{Usage: res.Usage}
	if err := json.Unmarshal([]byte(jsonBlock(out)), &r); err != nil || strings.TrimSpace(r.Text) == "" {
		// A reply that did not come back as JSON is still a reply. Losing what
		// it said because of a brace is worse than the untidiness.
		r.Text = strings.TrimSpace(out)
		r.Work = false
	}
	if r.Text == "" {
		return Reply{}, fmt.Errorf("no answer came back")
	}
	return r, nil
}

// structured pulls the schema-constrained answer out of the envelope, if the
// call had a schema. Already parsed by the CLI, so re-marshalling it cannot
// fail the way scraping braces out of prose did.
func structured(out string) (string, bool) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return "", false
	}
	v, ok := raw["structured_output"]
	if !ok || len(v) == 0 || string(v) == "null" {
		return "", false
	}
	return string(v), true
}

// claudeText digs the assistant's own words out of --output-format json. If
// the shape is not what we expect, the raw output is better than nothing.
func claudeText(out string) string {
	var raw map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return out
	}
	if v, ok := raw["result"].(string); ok && v != "" {
		return v
	}
	return out
}

// jsonBlock pulls the outermost {...} out of whatever came back.
func jsonBlock(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end < start {
		return s
	}
	return s[start : end+1]
}

// Think is one short call with no tools and nothing to read: a question in, an
// answer out. The setup wizard uses it, and it is deliberately unable to touch
// anything - it is being asked for an opinion, not given a job.
func (c Claude) Think(ctx context.Context, dir, prompt, schema string) (string, usage.Entry, error) {
	quick := c
	quick.Tools = []string{"Read"}
	quick.ReadDirs = nil
	quick.MCPConfig, quick.MCPServers = "", nil
	quick.Schema = schema
	if quick.Timeout == 0 {
		quick.Timeout = 3 * time.Minute
	}
	var spent usage.Entry
	// Twice at most. With a schema the first answer is almost always the one;
	// the second attempt is for the rare reply that still does not parse, so
	// that "try again" is something the app does rather than something you do.
	for attempt := 0; attempt < 2; attempt++ {
		res, err := quick.Step(ctx, dir, prompt)
		if err != nil {
			return "", spent, err
		}
		spent.CostUSD += res.Usage.CostUSD
		spent.InTok += res.Usage.InTok
		spent.OutTok += res.Usage.OutTok
		spent.Model = res.Usage.Model
		if v, ok := structured(res.Output); ok {
			return v, spent, nil
		}
		text := jsonBlock(claudeText(res.Output))
		var probe map[string]any
		if json.Unmarshal([]byte(text), &probe) == nil {
			return text, spent, nil
		}
	}
	return "", spent, fmt.Errorf("the answer came back in a shape that could not be read, twice")
}

// holds is whether this agent was granted a capability by id.
func holds(grants []string, id string) bool {
	for _, g := range grants {
		if g == id {
			return true
		}
	}
	return false
}
