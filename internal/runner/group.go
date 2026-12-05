package runner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Several bots on one job.
//
// The last of the four ways context moves between bots, and the one the design has
// called "later" since it was written. A shared file, a handoff and a direct message
// are built; this is the group.
//
// The rule that makes it a group and not a handoff, settled by Dale 2026-10-06:
//
//	"the bot that calls the other bots for a question or reason runs the work/job."
//
// So a group moves nothing. The convener keeps its job, its budget and its gates;
// everybody else contributes and goes back to what they were doing. A handoff is for
// when the work is somebody else's.
//
// And a group has a kind, chosen when it is called:
//
//	"if a group conversation is started with multiple bots then we will delegate if
//	 the conversation is a shared thread, delegated by a lead bot or me, or if it is
//	 a roundtable type of discussion."

// The three kinds a group can be.
const (
	// Thread is a shared conversation: everybody in it sees everything said.
	Thread = "thread"
	// Led is one of them, or a person, directing who does what.
	Led = "led"
	// Roundtable is a round of opinions on one question.
	Roundtable = "roundtable"
)

// LeadIsAPerson is what Lead says when a person is leading rather than an agent.
// Dale: "delegated by a lead bot or me".
const LeadIsAPerson = "a person"

// GroupMax is how many agents may be in one.
//
// Small, and for the same reason the question cap is: every member is a think, paid
// for the moment the group is called, with nobody pressing anything. Four bots on one
// question is four times the cost of asking the one who actually knows.
const GroupMax = 4

// Group is several agents called in on one job.
type Group struct {
	// Kind is Thread, Led or Roundtable.
	Kind string `json:"kind"`
	// With are the agents called in. Never the convener itself.
	With []string `json:"with"`
	// About is what they are being called in about.
	About string `json:"about"`
	// Lead is who directs a Led group: an agent id, or LeadIsAPerson.
	Lead string `json:"lead,omitempty"`
}

// Round is what a group produced, and who still owns the job.
type Round struct {
	// Owner is the agent whose job this is, which is always the convener. Kept on
	// the result rather than assumed, because the thing most likely to go wrong
	// here is a group quietly behaving like a handoff.
	Owner string
	Kind  string
	Said  []Contribution
}

// Contribution is one member's part.
type Contribution struct {
	Agent string
	Text  string
}

var kinds = []string{Thread, Led, Roundtable}

// BuiltGroupKinds are the kinds that actually run, which is what a prompt may offer.
//
// Separate from kinds, which is what RefusedGroup will accept as a name. The two lists
// were different while only a roundtable ran, and the difference was the honest state of
// the feature; they agree now. A person-led group is still answered rather than run, for
// a reason that is about shape and not about work left to do: see hold.
var BuiltGroupKinds = []string{Roundtable, Thread, Led}

// ThreadRounds is how many times round a shared thread goes.
//
// Two: everybody says something, then everybody sees what the others said and may answer
// it. That is what makes it a thread rather than a roundtable, where the views never meet.
//
// Not three. Every extra round is one think per member, paid the moment the group is
// called, with nobody pressing anything - and the second round is where the disagreement
// surfaces, which is the thing worth paying for.
const ThreadRounds = 2

// RefusedGroup says why a group will not be called, or "" if it will.
func (r *Runner) RefusedGroup(from store.Agent, g Group) string {
	if !holds(from.Grants, "call-a-group") {
		return "you have not been given the skill to call a group together"
	}
	if !oneOf(kinds, g.Kind) {
		return fmt.Sprintf("a group is one of %s, not %q: say which it is when you call it",
			strings.Join(kinds, ", "), g.Kind)
	}
	if strings.TrimSpace(g.About) == "" {
		return "say what the group is about, or nobody in it knows what they are being asked"
	}
	if len(g.With) == 0 {
		return "a group needs somebody in it"
	}
	if len(g.With) > GroupMax {
		return fmt.Sprintf("at most %d in a group, and you named %d: every one of them "+
			"is a think, paid for when you call it", GroupMax, len(g.With))
	}
	if g.Kind == Led && strings.TrimSpace(g.Lead) == "" {
		return fmt.Sprintf("a led group needs a lead: name one of them, or %q if a "+
			"person is leading it", LeadIsAPerson)
	}
	// Everybody in it has to be somebody this agent could have asked on its own. A
	// group must not be a way round the business wall, so the same predicate decides
	// both rather than a second copy of it deciding this one.
	for _, id := range g.With {
		if id == from.ID {
			return "you are not a member of your own group: you do not pay to hear your own opinion"
		}
		if why := r.RefusedQuestion(from, Question{Agent: id, Question: g.About}); why != "" {
			return fmt.Sprintf("%s cannot be in it: %s", id, why)
		}
	}
	if g.Kind == Led && g.Lead != LeadIsAPerson &&
		g.Lead != from.ID && !oneOf(g.With, g.Lead) {
		return fmt.Sprintf("%s is leading and is not in the group", g.Lead)
	}
	return ""
}

// hold calls the group together and returns what it produced.
//
// Only a roundtable runs today. A thread and a led group are named here because the
// kind is a thing an agent says when it calls one, and a kind the harness understands
// and cannot carry out must say so rather than quietly doing something else - which
// for a led group would mean behaving like a handoff, the one thing a group is not.
func (r *Runner) hold(g Group, task store.Task, from store.Agent) (Round, string) {
	if why := r.RefusedGroup(from, g); why != "" {
		return Round{}, why
	}
	round := Round{Owner: from.ID, Kind: g.Kind}

	// A group a person is leading is not run here, and that is about shape rather than
	// work left to do. Asking a person something parks the job until they answer, which
	// the agent already knows how to do with "asking" and "options", and a group that
	// parks is a different thing from one that returns views on the next step. Pointing
	// the agent at the mechanism that exists beats building a second one.
	if g.Kind == Led && g.Lead == LeadIsAPerson {
		return round, fmt.Sprintf("a group you want a person to lead is a question for "+
			"them, not a group: ask it yourself with %q as your options, and call the "+
			"group once they have said who should answer what. Putting it to them is "+
			"what parks the job until they reply, and a group does not park.",
			strings.Join(g.With, ", "))
	}
	if r.Answerer == nil {
		return round, "this harness has no way to put anything to anybody, so the group " +
			"was not called"
	}

	members := append([]string{}, g.With...)
	sort.Strings(members)

	// A lead is asked first, and what it says directs what the others are asked. It is
	// directing the conversation, never the work: the job is still the convener's, so
	// "do this" from a lead is a view like any other and the convener decides.
	direction := ""
	if g.Kind == Led {
		lead, ok := r.Store.Agent(g.Lead)
		if !ok {
			return round, g.Lead + " is leading and does not exist"
		}
		said, err := r.Answerer(lead, fmt.Sprintf("%s has called a few of you in on "+
			"something and asked you to lead it. Say who should be asked what, and why. "+
			"You are not taking the work on and neither is anybody else: %s still owns "+
			"it and decides. Who is in it: %s.\n\nThe matter:\n\n%s",
			agentName(from), agentName(from), strings.Join(members, ", "), g.About))
		if err != nil {
			return round, "the lead could not answer: " + err.Error()
		}
		direction = strings.TrimSpace(said)
		if direction == "" {
			return round, "the lead had nothing to say, so nobody else was asked"
		}
		round.Said = append(round.Said, Contribution{Agent: lead.ID, Text: direction})
		r.say(store.Task{ID: task.ID, Agent: lead.ID, Project: lead.Project}, lead.ID,
			fmt.Sprintf("%s asked me to lead on: %s", agentName(from), g.About), "group")
		r.say(store.Task{ID: task.ID, Agent: lead.ID, Project: lead.Project}, lead.ID,
			direction, "group")
	}

	rounds := 1
	if g.Kind == Thread {
		rounds = ThreadRounds
	}
	for n := 1; n <= rounds; n++ {
		// What everybody said last time round, which is what makes a thread a thread.
		// Built fresh each round from what is on the record so far, so a member joining
		// the second round sees the first and nobody sees a round that has not happened.
		var seen []string
		if n > 1 {
			for _, c := range round.Said {
				seen = append(seen, c.Agent+": "+c.Text)
			}
		}
		for _, id := range members {
			if g.Kind == Led && id == g.Lead {
				continue // already heard from, as the lead
			}
			other, ok := r.Store.Agent(id)
			if !ok {
				continue
			}
			said, err := r.Answerer(other, r.groupAsk(g, from, direction, seen))
			if err != nil {
				r.Log("!!! " + task.ID + ": " + other.ID + " could not answer the group: " + err.Error())
				continue
			}
			if strings.TrimSpace(said) == "" {
				continue
			}
			round.Said = append(round.Said, Contribution{Agent: other.ID, Text: strings.TrimSpace(said)})
			r.say(store.Task{ID: task.ID, Agent: other.ID, Project: other.Project}, other.ID,
				fmt.Sprintf("%s called me in on: %s", agentName(from), g.About), "group")
			r.say(store.Task{ID: task.ID, Agent: other.ID, Project: other.Project}, other.ID,
				strings.TrimSpace(said), "group")
		}
	}
	return round, ""
}

// groupAsk is what one member is asked, which differs by kind and by whether anybody has
// spoken yet.
//
// Every one of them says plainly that the convener still owns the job, because a bot told
// only "here is a question from a colleague" reads it as work arriving.
func (r *Runner) groupAsk(g Group, from store.Agent, direction string, seen []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s has called a few of you in on one matter. ", agentName(from))
	switch {
	case g.Kind == Thread && len(seen) > 0:
		b.WriteString("You have all had a first say and this is the second round: you can " +
			"see what the others said below, and you may agree, disagree or add to it. ")
	case g.Kind == Thread:
		b.WriteString("This is a shared conversation: the others are being asked the same " +
			"thing now, and you will see what they said in a second round. ")
	case g.Kind == Led:
		b.WriteString("Somebody else is leading it and has said what you should be asked. ")
	default:
		b.WriteString("Each of you is giving a view separately. You are not talking to " +
			"the others and there is no reply coming. ")
	}
	fmt.Fprintf(&b, "%s still owns the work and decides what to do with what you say: "+
		"nothing has been handed to you.\n\nThe matter:\n\n%s\n", agentName(from), g.About)
	if direction != "" {
		fmt.Fprintf(&b, "\nWhat the lead said to ask you:\n\n%s\n", direction)
	}
	if len(seen) > 0 {
		fmt.Fprintf(&b, "\nWhat has been said so far:\n\n%s\n", strings.Join(seen, "\n\n"))
	}
	return b.String()
}

// oneOf is membership. Named rather than reusing the test helper of the same shape,
// which lives in brain_test.go and is not production code.
func oneOf(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

const groupFile = ".knockbot/group.json"

// ReadGroups reads what an agent asked for and takes the file away.
func ReadGroups(dir string) ([]Group, error) {
	return readJSONList[Group](dir, groupFile)
}

// callGroups holds whatever groups an agent called, and returns the views as notes for
// its next step.
//
// The views come back into its history, never into its working copy, and the job stays
// its own throughout: that is what a group is. A member's opinion is something it was
// told, and whoever reads the job afterwards needs to be able to tell the difference
// between that and work somebody did.
func (r *Runner) callGroups(dir string, task store.Task, agent store.Agent) []string {
	if dir == "" {
		return nil
	}
	groups, err := ReadGroups(dir)
	if err != nil {
		r.Log("!!! " + task.ID + ": " + err.Error())
		return []string{"Your group file could not be read: " + err.Error()}
	}
	var notes []string
	for _, g := range groups {
		round, why := r.hold(g, task, agent)
		if why != "" {
			r.Log(fmt.Sprintf("    %s: group refused - %s", task.ID, why))
			notes = append(notes, "You did not get to call that group: "+why)
			continue
		}
		if len(round.Said) == 0 {
			notes = append(notes, "Nobody in the group had anything to say. Carry on without it.")
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "You called %d in on %q and this is what they each said. "+
			"The job is still yours: nothing has been handed over.\n", len(round.Said), g.About)
		for _, c := range round.Said {
			fmt.Fprintf(&b, "  %s: %s\n", c.Agent, c.Text)
		}
		r.Log(fmt.Sprintf("*** %s held a %s with %d others", agent.ID, g.Kind, len(round.Said)))
		r.say(task, agent.ID, b.String(), "group")
		notes = append(notes, b.String())
	}
	return notes
}
