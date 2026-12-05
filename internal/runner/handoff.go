package runner

import (
	"fmt"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// One agent giving work to another.
//
// An agent that finds something it cannot do itself used to have one move: say
// so, and wait for a person to read it and press a button. That is right for a
// suggestion and wrong for a fleet - the agent watching the website knows
// perfectly well which colleague rewrites the page, and making somebody
// retype it is ceremony.
//
// So an agent may write a handoff the same way it writes its step: a file in
// its own working copy, which the runner reads afterwards. Nothing new to
// reach, nothing new to authenticate, and the same shape everything else here
// uses.
//
// It is bounded three ways, because an agent that can make jobs can spend money
// in a loop: by name (only the colleagues it was given), by number (a cap each
// day), and by whether a person still presses the button (per grant).

const handoffFile = ".knockbot/handoff.json"

// Handoff is what an agent writes.
type Handoff struct {
	To       string `json:"to"`
	Title    string `json:"title"`
	Brief    string `json:"brief"`
	Workflow string `json:"workflow,omitempty"`
	Why      string `json:"why,omitempty"`
}

// ReadHandoffs reads and clears the file. One of four things an agent writes beside
// its step file, all read the same way: see readJSONList in colleague.go.
func ReadHandoffs(dir string) ([]Handoff, error) {
	out, err := readJSONList[Handoff](dir, handoffFile)
	if err != nil {
		return nil, err
	}
	return clean(out), nil
}

func clean(in []Handoff) []Handoff {
	var out []Handoff
	for _, h := range in {
		h.To = strings.TrimSpace(h.To)
		h.Title = strings.TrimSpace(h.Title)
		h.Brief = strings.TrimSpace(h.Brief)
		h.Workflow = strings.TrimSpace(h.Workflow)
		if h.To != "" && h.Title != "" {
			out = append(out, h)
		}
	}
	return out
}

// Refused says why a handoff cannot happen, or "" when it can. The agent is
// told the reason in its next step: a refusal it cannot see is a bug it will
// repeat every run.
func (r *Runner) Refused(from store.Agent, h Handoff) string {
	if !r.holdsHandoff(from) {
		return "you have not been given the skill to hand work to anybody"
	}
	if h.To == from.ID {
		return "an agent cannot hand work to itself"
	}
	if !from.Handoff.Allowed(h.To) {
		if len(from.Handoff.To) == 0 {
			return "you have not been given anybody to hand work to"
		}
		return fmt.Sprintf("you may hand work to %s, and nobody else",
			strings.Join(from.Handoff.To, ", "))
	}
	to, ok := r.Store.Agent(h.To)
	if !ok {
		return h.To + " does not exist"
	}
	if to.Project != from.Project {
		return to.ID + " works for another business"
	}
	if n := r.handedToday(from.ID); !from.Handoff.Unlimited() && n >= from.Handoff.Cap() {
		return fmt.Sprintf("that is %d today, which is the limit set for you", n)
	}
	return ""
}

// holdsCap is the plain question: has this agent been granted that capability,
// and is it switched on.
func (r *Runner) holdsCap(a store.Agent, id string) bool {
	usable, _ := r.Registry.Effective(a)
	for _, c := range usable {
		if c.ID == id {
			return true
		}
	}
	return false
}

func (r *Runner) holdsHandoff(a store.Agent) bool {
	return a.Handoff != nil && r.holdsCap(a, "hand-off")
}

// handedToday counts what this agent has already passed on. The count comes
// from the jobs themselves - every handed job records who asked for it - so
// there is no separate tally to drift or be lost in a restart.
func (r *Runner) handedToday(from string) int {
	today := time.Now().Format("2006-01-02")
	n := 0
	for _, t := range r.Store.Snapshot().Tasks {
		if t.Source == HandoffSource(from) && strings.HasPrefix(t.Created, today) {
			n++
		}
	}
	return n
}

// HandoffSource is what a handed job records as its origin, so the job list can
// say where work came from and the cap can be counted without a ledger.
func HandoffSource(from string) string { return "handoff:" + from }

// HandoffPrompt tells an agent what it may do with work that is not its own.
// Only when it may do something: an agent with no colleagues to hand to is not
// told about a skill it has not got.
func (r *Runner) HandoffPrompt(a store.Agent) string {
	if !r.holdsHandoff(a) || len(a.Handoff.To) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nWork that is not yours to do\n")
	fmt.Fprintf(&b, "You may pass work to: %s.\n", strings.Join(a.Handoff.To, ", "))
	b.WriteString("Do it by writing " + handoffFile + " in this folder, alongside your step file:\n")
	b.WriteString(`  [{"to": "agent-id", "title": "short title", "brief": "what they need to know", "why": "why it is theirs"}]` + "\n")
	if a.Handoff.Start {
		b.WriteString("Each one becomes a job on their list straight away.\n")
	} else {
		b.WriteString("Each one is offered to the person, who decides whether it starts.\n")
	}
	if a.Handoff.Unlimited() {
		b.WriteString("There is no daily limit, which makes it your judgement: ")
	} else {
		fmt.Fprintf(&b, "At most %d a day. ", a.Handoff.Cap())
	}
	b.WriteString("Hand over work that is genuinely theirs rather than " +
		"splitting your own job up, and say in your summary what you passed on.\n")
	return b.String()
}

// handOver acts on what an agent wrote in its handoff file, and returns what to
// tell it next time round.
//
// A refusal is told back to the agent rather than only logged: a rule it cannot
// see is a rule it breaks again on every run, and the person reading the job
// would have no idea why nothing happened.
func (r *Runner) handOver(dir string, task store.Task, agent store.Agent) []string {
	if dir == "" {
		return nil
	}
	handoffs, err := ReadHandoffs(dir)
	if err != nil {
		r.Log("!!! " + task.ID + ": " + err.Error())
		return []string{"Your handoff file could not be read: " + err.Error()}
	}
	var notes []string
	for _, h := range handoffs {
		if why := r.Refused(agent, h); why != "" {
			r.Log(fmt.Sprintf("    %s: handoff to %s refused - %s", task.ID, h.To, why))
			notes = append(notes, fmt.Sprintf("Your handoff to %s did not happen: %s.", h.To, why))
			continue
		}
		to, _ := r.Store.Agent(h.To)
		brief := h.Brief
		if h.Why != "" {
			brief = strings.TrimSpace(brief + "\n\nWhy it is yours: " + h.Why)
		}
		brief = strings.TrimSpace(brief + "\n\nHanded over by " + agentName(agent) + " while working on " + task.ID + ".")

		if !agent.Handoff.Start {
			if r.Offer == nil {
				notes = append(notes, "Your handoff to "+h.To+" did not happen: nothing here can offer it.")
				continue
			}
			if err := r.Offer(to, agent, h.Title, brief); err != nil {
				notes = append(notes, "Your handoff to "+h.To+" did not happen: "+err.Error()+".")
				continue
			}
			r.Log(fmt.Sprintf("*** %s offered %s work: %s", agent.ID, to.ID, h.Title))
			notes = append(notes, fmt.Sprintf("You offered %s: %q. It starts when a person says so.", to.ID, h.Title))
			r.Say(task, "I have put this to "+agentName(to)+": "+h.Title, nil, "step")
			continue
		}

		made, err := r.Store.AddTask(store.Task{
			Agent: to.ID, Project: to.Project, Title: h.Title, Details: brief,
			Workflow: r.workflowIfReal(h.Workflow), Source: HandoffSource(agent.ID),
		})
		if err != nil {
			notes = append(notes, "Your handoff to "+h.To+" did not happen: "+err.Error()+".")
			continue
		}
		r.Log(fmt.Sprintf("*** %s handed %s %s: %s", agent.ID, to.ID, made.ID, h.Title))
		notes = append(notes, fmt.Sprintf("You handed %s %s: %q.", to.ID, made.ID, h.Title))
		r.Say(task, "I have handed this to "+agentName(to)+": "+h.Title+" ("+made.ID+")", nil, "step")
		r.changed()
	}
	return notes
}

// workflowIfReal keeps a handoff from naming a recipe that does not exist: the
// job would run from its brief anyway, and the name would be a lie in the job
// list.
func (r *Runner) workflowIfReal(id string) string {
	if id == "" || r.LoadWorkflows == nil {
		return ""
	}
	if r.LoadWorkflows()[id] == nil {
		return ""
	}
	return id
}

func agentName(a store.Agent) string {
	if a.Name != "" {
		return a.Name
	}
	return a.ID
}
