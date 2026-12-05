package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/usage"
)

// One bot asking another a question.
//
// The third of the four ways context is meant to move between bots. A shared file
// and a handoff are built; this is the one for a question that does not need a job
// made, and a group of bots on one job is still later.
//
// Nothing is copied between bots automatically, here or anywhere. Automatic memory
// sharing sounds helpful and is not: every bot ends up carrying every other bot's
// context and none of them stay focused. So context moves when one of them moves
// it, on purpose, and this is one of the ways.

const askFile = ".knockbot/ask.json"

// AskDefaultMax is how many questions an agent may ask in a day.
//
// Low, and with no way to turn it off, which is the difference between this and a
// handoff. A handoff is bounded partly by a person pressing something; a question is
// answered without anybody being asked, so two bots asking each other is a bill that
// arrives with nobody having decided to spend it.
const AskDefaultMax = 10

// Question is what an agent writes to ask a colleague something.
type Question struct {
	Agent    string `json:"agent"`
	Question string `json:"question"`
}

// ReadQuestions reads what an agent asked, and takes the file away.
func ReadQuestions(dir string) ([]Question, error) {
	return readJSONList[Question](dir, askFile)
}

// readJSONList is a file an agent writes beside its step file, read once and removed.
//
// Clearing matters for the same reason the step file is cleared: yesterday's answer
// read as today's is a whole class of bug. And one or many, because an agent with two
// of something should not have to pick one, and one with a single thing should not have
// to wrap it in a list.
//
// Written once rather than three times. The handoff file, the findings file, the
// question file and the group file were all about to be four copies of this, and four
// copies of one rule is how this codebase's worst faults have all started.
func readJSONList[T any](dir, file string) ([]T, error) {
	path := filepath.Join(dir, file)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil // writing none is the normal case
	}
	_ = os.Remove(path)

	var many []T
	if err := json.Unmarshal(raw, &many); err == nil {
		return many, nil
	}
	var one T
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", file, err)
	}
	return []T{one}, nil
}

// RefusedQuestion says why a question will not be put, or "" if it will.
//
// Told back to the asking agent rather than only logged, the same as a refused
// handoff: a rule it cannot see is a rule it breaks again on every run.
func (r *Runner) RefusedQuestion(from store.Agent, q Question) string {
	if !holds(from.Grants, "ask-a-colleague") {
		return "you have not been given the skill to ask a colleague anything"
	}
	if strings.TrimSpace(q.Question) == "" {
		return "a question with nothing in it would cost a colleague a think to answer \"what?\""
	}
	to := strings.TrimSpace(q.Agent)
	if to == from.ID {
		return "you cannot ask yourself: that is paying twice for one thought"
	}
	other, ok := r.Store.Agent(to)
	if !ok {
		return fmt.Sprintf("there is nobody called %q. You could ask: %s",
			to, strings.Join(r.askable(from), ", "))
	}
	// The business is the wall, and it is the whole reason there is a bot per
	// business. The exception is named rather than general: a coordinator is an
	// agent whose job is watching across the lot, and it sits in one business
	// deliberately.
	if other.Project != from.Project && !holds(other.Grants, "coordinator") {
		return other.ID + " works for another business"
	}
	if n := r.askedToday(from.ID); n >= AskDefaultMax {
		return fmt.Sprintf("that is %d questions today, which is the limit", n)
	}
	return ""
}

// askable is who this agent could ask: its own business, plus any coordinator.
// Given in a refusal because the agent has usually just got a name wrong.
func (r *Runner) askable(from store.Agent) []string {
	var out []string
	for _, a := range r.Store.Snapshot().Agents {
		if a.ID == from.ID || a.Dev {
			continue
		}
		if a.Project == from.Project || holds(a.Grants, "coordinator") {
			out = append(out, a.ID)
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return []string{"nobody - there is no other agent in this business"}
	}
	return out
}

func (r *Runner) askedToday(agent string) int {
	if r.AskedToday == nil {
		return 0
	}
	return r.AskedToday(agent)
}

// askAround puts an agent's questions to its colleagues and returns the answers, as
// notes for the asking agent's next step.
//
// The answer comes back into the asker's history rather than into its working copy:
// a colleague's opinion is something it was told, not a file it produced, and the
// difference matters when somebody reads the job afterwards to work out why it did
// what it did.
func (r *Runner) askAround(dir string, task store.Task, agent store.Agent) []string {
	if dir == "" {
		return nil
	}
	questions, err := ReadQuestions(dir)
	if err != nil {
		r.Log("!!! " + task.ID + ": " + err.Error())
		return []string{"Your question file could not be read: " + err.Error()}
	}
	if len(questions) == 0 {
		return nil
	}
	// Said rather than swallowed. A harness that cannot answer has a feature that
	// is off; one that drops the question has a feature that is broken, and the
	// agent cannot tell the difference unless it is told.
	if r.Answerer == nil {
		r.Log(fmt.Sprintf("!!! %s: %d question(s) asked and nothing here can answer",
			task.ID, len(questions)))
		return []string{fmt.Sprintf("You asked %d question(s) and this harness has "+
			"no way to put them, so nobody was asked. Carry on without the answer, "+
			"and say in your summary that you could not ask.", len(questions))}
	}

	var notes []string
	for _, q := range questions {
		if why := r.RefusedQuestion(agent, q); why != "" {
			r.Log(fmt.Sprintf("    %s: question to %s refused - %s", task.ID, q.Agent, why))
			notes = append(notes, fmt.Sprintf("You did not get to ask %s: %s.", q.Agent, why))
			continue
		}
		other, _ := r.Store.Agent(q.Agent)

		// On the asking agent's record first, so the question is there even if the
		// answer never arrives.
		r.say(task, agent.ID, fmt.Sprintf("I asked %s: %s", agentName(other), q.Question), "asked")
		// And on the answering agent's, because the usage ledger charges the think
		// to it: a thread showing a cost and no reason for it is one nobody can
		// audit.
		r.say(store.Task{ID: task.ID, Agent: other.ID, Project: other.Project},
			other.ID, fmt.Sprintf("%s asked me: %s", agentName(agent), q.Question), "asked")

		answer, err := r.Answerer(other, q.Question)
		if err != nil {
			r.Log("!!! " + task.ID + ": " + other.ID + " could not answer: " + err.Error())
			notes = append(notes, fmt.Sprintf("%s could not answer: %s. Carry on without it.",
				q.Agent, err.Error()))
			continue
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			notes = append(notes, fmt.Sprintf("%s had nothing to say. Carry on without it.", q.Agent))
			continue
		}
		r.say(store.Task{ID: task.ID, Agent: other.ID, Project: other.Project},
			other.ID, answer, "answered")
		r.say(task, agent.ID, fmt.Sprintf("%s said: %s", agentName(other), answer), "answered")
		r.Log(fmt.Sprintf("*** %s asked %s a question and got an answer", agent.ID, other.ID))
		notes = append(notes, fmt.Sprintf("You asked %s %q and it said: %s",
			q.Agent, q.Question, answer))
	}
	return notes
}

// say puts a line on one agent's record, if there is anywhere to put it.
func (r *Runner) say(task store.Task, agent, text, kind string) {
	if r.Say == nil {
		return
	}
	t := task
	t.Agent = agent
	r.Say(t, text, nil, kind)
}

// AnswerAs is how a colleague thinks about a question somebody else asked.
//
// Shaped like the conversation pass and not like a step: Read and its own folder,
// the connections it holds that need no approval, and nothing that can send,
// publish, pay or change anything. The same line the chat already draws, drawn once
// rather than twice (registry.MCPForTalk).
//
// It cannot ask anybody back. Not as a rule it is told, but because nothing in this
// pass writes an ask file and nothing reads one afterwards: a chain of bots asking
// each other is not refused, it is unrepresentable.
//
// It is told who is asking and that it is being asked, so it answers rather than
// reporting. An agent handed a bare question answers as though it were being given
// work.
// c arrives already equipped by the caller, which is the only thing that knows
// where the server config was written. All this does is narrow it.
func AnswerAs(c Claude, to store.Agent, desk, asker, question string) (string, usage.Entry, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s. Your job: %s\n\n", to.Name, to.Job)
	fmt.Fprintf(&b, "%s, a colleague at the same business, has asked you a question "+
		"while working on something of its own. Answer it.\n\n", asker)
	b.WriteString("This is not work being given to you. You are not taking anything on, " +
		"and there is nothing to start: somebody wants to know something you know.\n\n")
	if desk != "" {
		fmt.Fprintf(&b, "Your own folder is %s. Read it before answering anything "+
			"about how you work or what you decided before.\n\n", desk)
	}
	fmt.Fprintf(&b, "They asked:\n%s\n\n", question)
	b.WriteString("Answer in a sentence or three, as a colleague would. Be specific, " +
		"and say plainly when you do not know rather than guessing: they are going to " +
		"act on this.\n")
	b.WriteString("You cannot do anything here, only answer. If what they want needs " +
		"work doing, say so and say it needs to be a job.\n")
	b.WriteString("Reply with the answer and nothing else. No preamble, no sign-off.\n")

	pass := c
	// Read and look, and nothing that changes anything. The servers it was handed
	// are already only the ones needing no approval, so nothing in here can send,
	// publish or pay - the same line the chat draws, drawn once.
	pass.Tools = []string{"Read", "Glob", "Grep"}
	pass.Schema = ""
	if pass.Timeout == 0 {
		pass.Timeout = 2 * time.Minute
	}
	res, err := pass.Step(context.Background(), firstNonEmpty(desk, os.TempDir()), b.String())
	if err != nil {
		return "", res.Usage, err
	}
	return strings.TrimSpace(claudeText(res.Output)), res.Usage, nil
}

// colleaguesFor is who an agent may ask, described so it can pick the right one.
//
// Its own business plus any coordinator, which is the same rule RefusedQuestion
// enforces. Built from the same predicate rather than a second copy of it: a list in
// a prompt that disagrees with the rule behind it teaches an agent to try things
// that are then refused.
func (r *Runner) colleaguesFor(agent store.Agent) []string {
	if r.Store == nil || !holds(agent.Grants, "ask-a-colleague") {
		return nil
	}
	var out []string
	for _, a := range r.Store.Snapshot().Agents {
		if a.ID == agent.ID || a.Dev {
			continue
		}
		if a.Project != agent.Project && !holds(a.Grants, "coordinator") {
			continue
		}
		line := a.ID
		if job := strings.TrimSpace(a.Job); job != "" {
			line += " — " + job
		}
		if a.Project != agent.Project {
			line += " (watches across every business)"
		}
		out = append(out, line)
	}
	sort.Strings(out)
	return out
}
