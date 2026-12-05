// Package store holds KnockBot's own record: agents and the tasks on their lists.
//
// Every write goes through WriteJSON, which writes a temp file and renames it.
// A half-written state file is the kind of failure that only shows up after a
// crash, which is exactly when you cannot afford it.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/drafts"
)

// Agent is a role, not a computer. Three fields define it - the same three
// GrokBot asks for - and the limits live in Operates rather than in a settings
// screen, because an orchestrator that can read them will honour them.
type Agent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Job      string `json:"job"`
	Operates string `json:"operates"`
	// Voice is how it talks to you - brisk, warm, dry. It changes nothing about
	// what the agent does, which is why it is separate from Operates: a
	// personality note must never quietly become a rule.
	Voice string `json:"voice,omitempty"`
	// How it looks, when somebody has chosen. Empty colour and zero shape/eyes
	// mean the icon is derived from the id, which is how every agent starts.
	Colour  string   `json:"colour,omitempty"`
	Shape   int      `json:"shape,omitempty"`
	Eyes    int      `json:"eyes,omitempty"`
	Project string   `json:"project"`
	Grants  []string `json:"grants"`
	// Handoff is what this agent may do with work it cannot do itself. Nil, or
	// an empty To, means it hands work to nobody - which is every agent until
	// somebody says otherwise. The grant alone is not enough: an agent that can
	// make jobs can spend money in a loop, so it is bounded by name, by number,
	// and by whether a person still presses the button.
	Handoff *Handoff `json:"handoff,omitempty"`
	// ChatStart says work asked for in conversation goes straight onto this
	// agent's list instead of arriving as an offer to press.
	//
	// Off by default, and per agent, for the same reason Handoff.Start is: an
	// agent that makes its own jobs can spend money without anybody deciding
	// to. It is on for the ones you talk to like a colleague, where "yes, do
	// that" followed by a button that says "Start it" is the same yes twice.
	// The brakes are unchanged either way - a job still has its step budget and
	// its spend ceiling, and anything outward-facing still stops at the gate.
	ChatStart bool `json:"chat_start,omitempty"`
	// Dev marks a test agent, hidden unless developer items are shown.
	Dev bool `json:"dev,omitempty"`
}

// Handoff bounds one agent's ability to give work to another.
type Handoff struct {
	// To are the agent ids it may hand work to. Never itself.
	To []string `json:"to"`
	// Start says the handed job goes straight onto the other agent's list.
	// False - the default - means it arrives as an offer somebody presses.
	Start bool `json:"start"`
	// Max is how many jobs it may hand over in a day. 0 means the default;
	// NoLimit means none - a deliberate choice for an orchestrator whose whole
	// job is making jobs, never something an agent falls into.
	Max int `json:"max,omitempty"`
}

// HandoffDefaultMax is the cap when nobody has set one. Low on purpose: it is
// the number at which a loop stops being a loop and becomes a bill.
const HandoffDefaultMax = 10

func (h *Handoff) Allowed(agent string) bool {
	if h == nil {
		return false
	}
	for _, id := range h.To {
		if id == agent {
			return true
		}
	}
	return false
}

// NoLimit is the Max that means no daily cap at all.
const NoLimit = -1

func (h *Handoff) Cap() int {
	if h == nil || h.Max == 0 {
		return HandoffDefaultMax
	}
	if h.Max < 0 {
		return NoLimit
	}
	return h.Max
}

// Unlimited says nobody set a daily cap on purpose.
func (h *Handoff) Unlimited() bool { return h != nil && h.Max < 0 }

type Task struct {
	// Drafts and DraftsFolder gather what a drafting bot reported across the
	// job's steps, for the finishing message. See internal/drafts.
	Drafts       []drafts.Draft `json:"drafts,omitempty"`
	DraftsFolder string         `json:"drafts_folder,omitempty"`
	// DraftsReported is how many of Drafts have been shown already - with a
	// question, usually - so the finishing message does not repeat them.
	DraftsReported int `json:"drafts_reported,omitempty"`

	ID         string `json:"id"`
	Agent      string `json:"agent"`
	Project    string `json:"project"`
	Title      string `json:"title"`
	Details    string `json:"details"`
	Recurrence string `json:"recurrence,omitempty"`
	Status     string `json:"status"`
	Created    string `json:"created"`
	Source     string `json:"source"`
	Workspace  string `json:"workspace,omitempty"`
	Updated    string `json:"updated,omitempty"`
	Steps      int    `json:"steps,omitempty"`
	// Asking is what the agent stopped to ask, when Status is "waiting on you".
	Asking string `json:"asking,omitempty"`
	// Options are the answers the agent offered with that question, and PickMany
	// says several of them can be chosen at once. They live beside Asking rather
	// than only in the conversation, because the job panel asks the task what it
	// wants to know - and with nothing here it had to guess the choices back out
	// of the question's prose, which only worked for numbered lines.
	//
	// Cleared with Asking, always: options left behind on a question that has
	// been answered are a list of buttons for a decision already made.
	Options  []string `json:"options,omitempty"`
	PickMany bool     `json:"pick_many,omitempty"`
	// WantsWords says the answer to this question is prose, so a surface offers
	// somewhere to type and no yes-or-no pair. Carried from the step's own
	// `wants_words` - see runner.Step for why the absence of options could not
	// carry it. Cleared with Asking by StoppedAsking.
	WantsWords bool `json:"wants_words,omitempty"`
	// Attach names the files this question carries, in the job's working copy
	// (runner.Attachment). Cleared with Asking: a file under a question already
	// answered is a draft for a decision already made.
	Attach []string `json:"attach,omitempty"`
	// Answered is what they said back, written down the moment it arrives and
	// before anything is run on it. Recording the answer used to be the last
	// thing a reply did, so a reply that failed threw the decision away with
	// it: t0061 was answered and was still sitting on the same question hours
	// later. The answer is kept here first and the question is left standing,
	// so a failed reply costs the reply and not the decision. Answer clears it
	// when the question is genuinely settled.
	Answered   string `json:"answered,omitempty"`
	AnsweredBy string `json:"answered_by,omitempty"`
	AnsweredAt string `json:"answered_at,omitempty"`
	// Repo is the registered codebase this job works in, when it works in one.
	// Its working copy is then a worktree of that repository on Branch, so the
	// job's diff is a change to code that already exists rather than a pile of
	// new files.
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
	// Proved is the last thing the repo's own check said about this job, and
	// Green whether it passed. Written by the harness after it runs the check,
	// never by the agent - an agent that graded its own work would be back to
	// the Call column it writes itself.
	Proved string `json:"proved,omitempty"`
	Green  bool   `json:"green,omitempty"`
	// HandedOff is where a finished, proven change was left for somebody to
	// pick up: the branch, and the note describing it.
	HandedOff string `json:"handed_off,omitempty"`
	// Decides names the thing this question settles, when the answer is worth
	// keeping as a decision rather than only as a line in the brief. An agent
	// puts a finding's reference here; the answer then lands in Decisions,
	// where something else can check it before acting.
	Decides string `json:"decides,omitempty"`
	// AskedAt is when the question was actually put to them.
	//
	// It is what makes holding mean "two questions must not arrive in the same
	// breath" rather than "one question at a time, for ever". A question from
	// this morning that nobody has answered is not a collision waiting to
	// happen - it has been seen and left - so it must not gag the next one.
	AskedAt string `json:"asked_at,omitempty"`
	// About is the thing this job was approved to do, as the approval named it.
	// Kept so the agent can settle that same reference rather than inventing a
	// second name for it: a decision recorded under "01 Findings.md Round 4 4.8"
	// answers nothing that was approved under "round4/4.8".
	About string `json:"about,omitempty"`
	// Held is a question that has been written down but not yet put to them.
	//
	// One agent can finish two jobs minutes apart and ask about both, and two
	// live questions in one thread is how an answer lands on the wrong job -
	// which is exactly what happened to t0060 and t0063. So the second question
	// waits its turn: the job is genuinely parked and the question is real, it
	// simply is not said out loud until the first one is settled.
	Held bool `json:"held,omitempty"`
	// HeldSince is when it started waiting its turn, so the wait can end.
	// Without it, holding is not a queue but a gag: three questions left
	// unanswered this morning silenced every question the agent had for the
	// rest of the day, because "is anything else open" was the only condition
	// on letting the next one through.
	HeldSince string `json:"held_since,omitempty"`
	// Note carries why a task is paused or how it failed.
	Note string `json:"note,omitempty"`
	// NoteBy names the code that wrote Note - a short reason code chosen by
	// the caller, not derived from the wording. A note read on its own cannot
	// say which of several places produced it, and the lines move on every
	// refresh, so the writer stamps itself rather than anybody matching text
	// afterwards. Always written with Note, never apart from it: see SetNote.
	NoteBy string `json:"note_by,omitempty"`
	// TimedOut and Retried count steps killed for running past their budget
	// and steps carried on from afterwards. "one budget, nothing kept" and
	// "38 minutes, nothing kept" read identically off a note alone.
	TimedOut int `json:"timed_out,omitempty"`
	Retried  int `json:"retried,omitempty"`
	// Workflow, Step and Round say where in a recipe this job is. Empty
	// Workflow means a free-text brief, which still works.
	Workflow string `json:"workflow,omitempty"`
	Step     string `json:"step,omitempty"`
	Round    int    `json:"round,omitempty"`
	// Command is the work itself, when the work needs no judgement. A task
	// with one is run, not briefed: no model, no steps, no cost. Everything
	// else about it is an ordinary task - it belongs to an agent, it has an
	// id, it knocks, and it can be replied to.
	Command string `json:"command,omitempty"`
	// Place is where Command runs, in the probe's terms: "[user@]host:/path"
	// or a bare "/path" for this machine.
	Place string `json:"place,omitempty"`
	// SnoozedUntil holds a knock back without losing it. "Not now" has to mean
	// something, or it means the job sits unanswered forever.
	SnoozedUntil string `json:"snoozed_until,omitempty"`
	// SkipGates lets a job finish without stopping at its checkpoints. Set
	// deliberately, per job, never by default.
	SkipGates bool `json:"skip_gates,omitempty"`
	// Parent is the job this one was re-run from.
	Parent string `json:"parent,omitempty"`
	// ApprovedStep is the workflow step you have explicitly allowed. A step
	// marked approval:required will not run until its own id appears here -
	// an instruction in a prompt is a request, and this is the answer.
	ApprovedStep string `json:"approved_step,omitempty"`
	// Closed is when you finished with it. Distinct from how it ended: a job
	// can be done, failed or cancelled and still be waiting to be looked at.
	// Closing says somebody has, which is the part worth recording.
	Closed string `json:"closed,omitempty"`
}

// PausedAgents is the set of agents told to stop taking work. Stored with the
// tasks so the CLI and the service see the same thing.
type Meta struct {
	PausedAgents []string `json:"paused_agents,omitempty"`
}

type State struct {
	Agents    []Agent    `json:"agents"`
	Tasks     []Task     `json:"tasks"`
	Decisions []Decision `json:"decisions,omitempty"`
	Meta      Meta       `json:"meta,omitempty"`
}

// Decision is one thing that was decided, kept where code can read it.
//
// Findings used to be approved in prose, in a Call column in a Markdown file in
// the vault - and on 2026-09-25 that column held three different phrasings of
// "approved", every one of them written by the agent whose work was being
// approved. A decision recorded in prose in a synced file is a note. It cannot
// gate anything: there is nothing to check, and nothing stops the asker writing
// the answer it wanted.
//
// So the question is asked the way every other question is asked - buttons in
// the app, buttons in Telegram - and the tap lands here. The Markdown stays the
// readable history and stops being the thing code depends on.
type Decision struct {
	// About is what was decided, named by whoever asked: a finding, a row, a
	// proposal. Free-form, because KnockBot does not know what a finding is -
	// it only has to hand the same string back to whoever asks.
	About string `json:"about"`
	// Asked is the question, kept so the answer can still be read in a year
	// when the thing that asked it is gone.
	Asked  string `json:"asked"`
	Answer string `json:"answer"`
	// Yes is whether the answer was one. An option like "Leave it for now" is a
	// real answer and not an approval, and the difference is the whole point of
	// writing this down.
	Yes  bool   `json:"yes"`
	By   string `json:"by"`
	When string `json:"when"`
	Job  string `json:"job,omitempty"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	state State
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if err := ReadJSON(path, &s.state); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.state = Seed()
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Snapshot returns a copy. Callers must not be handed the live slices.
// refresh re-reads from disk. Every read goes through it, because the service
// and the CLI both hold this file. Missing it on one reader is not a small bug:
// Claimable() without a refresh meant the runner never saw a job added from the
// command line, and the job sat "waiting" forever with nothing in the log.
//
// Caller must hold the write lock.
func (s *Store) refresh() {
	var fresh State
	if err := ReadJSON(s.path, &fresh); err == nil {
		s.state = fresh
	}
}

func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	out := State{
		Agents: append([]Agent(nil), s.state.Agents...),
		Tasks:  append([]Task(nil), s.state.Tasks...),
	}
	return out
}

func (s *Store) Agent(id string) (Agent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	for _, a := range s.state.Agents {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}

func (s *Store) AgentIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	ids := make([]string, 0, len(s.state.Agents))
	for _, a := range s.state.Agents {
		ids = append(ids, a.ID)
	}
	return ids
}

// WaitingFor counts what is on one agent's list.
func (s *Store) WaitingFor(agentID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	n := 0
	for _, t := range s.state.Tasks {
		if t.Agent == agentID && t.Status == "waiting" {
			n++
		}
	}
	return n
}

// AddTask appends a task and returns it with its assigned id.
func (s *Store) AddTask(t Task) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t.ID = fmt.Sprintf("t%04d", len(s.state.Tasks)+1)
	if t.Created == "" {
		t.Created = time.Now().Format("2006-01-02T15:04:05")
	}
	if t.Status == "" {
		// Creation, not a return: a task that has never existed cannot be
		// carrying a side effect that has already happened. BackOnTheList owns
		// the other case, and TestOnlyOneThingReturnsATaskToTheList knows this
		// one is here.
		t.Status = StatusWaiting
	}
	s.state.Tasks = append(s.state.Tasks, t)
	return t, s.save()
}

// SetTaskWorkspace records where a job's working copy landed.
func (s *Store) SetTaskWorkspace(id, dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate(func() error {
		for i := range s.state.Tasks {
			if s.state.Tasks[i].ID == id {
				s.state.Tasks[i].Workspace = dir
				return nil
			}
		}
		return fmt.Errorf("no task %q", id)
	})
}

func (s *Store) save() error { return WriteJSON(s.path, s.state) }

// mutate reloads from disk, applies fn, and writes - all while holding the
// file lock. Reloading matters as much as the lock: another process may have
// changed something since we last read, and writing our stale copy would undo
// their work without saying so.
func (s *Store) mutate(fn func() error) error {
	return WithLock(s.path, func() error {
		var fresh State
		if err := ReadJSON(s.path, &fresh); err == nil {
			s.state = fresh
		}
		if err := fn(); err != nil {
			return err
		}
		return s.save()
	})
}

// ---------------------------------------------------------------- helpers

func ReadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// WriteJSON writes atomically: temp file, then rename. A rename is atomic on
// the same filesystem, so a reader never sees half a file.
func WriteJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func Seed() State {
	return State{Agents: []Agent{
		{ID: "ledger", Name: "Ledger", Job: "Bookkeeping and invoice chasing",
			Operates: "Reconcile against the bank export. Flag anything unmatched. Never send an email without approval.",
			Project:  "Boxwood",
			Grants:   []string{"bank-export", "reconcile-invoices", "draft-email", "gmail"}},
		{ID: "inbox", Name: "Inbox", Job: "Email triage and drafting",
			Operates: "Sort incoming mail, draft replies, hold every draft for approval. Never send.",
			Project:  "Boxwood",
			Grants:   []string{"gmail", "draft-email", "telegram"}},
		{ID: "analytics", Name: "Analytics", Job: "Traffic and performance reporting",
			Operates: "Read-only. Summarise weekly numbers with links to the source. Separate facts from guesses.",
			Project:  "vela",
			Grants:   []string{"ga4", "weekly-traffic-summary", "publish-post"}},
	}, Tasks: []Task{}}
}

// ReplaceAgents swaps the agent list wholesale. Used when grants change.
func (s *Store) ReplaceAgents(agents []Agent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate(func() error {
		s.state.Agents = agents
		return nil
	})
}

// Task states. A task is only ever in one of these.
const (
	StatusWaiting   = "waiting"        // on an agent's list, nobody has it
	StatusRunning   = "running"        // an agent has claimed it
	StatusAsking    = "waiting on you" // parked at the approval gate
	StatusPaused    = "paused"         // out of credit, or stopped by hand
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// A command task is never returned to an agent's list by anything.
//
// This is the one invariant a command routine rests on. A model job that was
// interrupted can safely go back on the list: it has a working copy, every
// completed step is committed to it, and the worst a re-run costs is repeating
// the step that was cut short. A command task has neither steps nor a working
// copy. There is nothing to resume - only a side effect to repeat, and for the
// first user of this that side effect is a second run of posts to a client's
// live calendar. A command whose result is unknown is reported, never repeated.
//
// BackOnTheList is a choke point, not a predicate each caller remembers to ask,
// because the predicate shape is exactly what let one through. Eight functions
// return an existing job to the list - Answer, Approve, Revise, Snooze, Resume,
// the runner's recover, and Telegram's Note and Skip-gates buttons - and a
// guarded sweep of four of them still left Approve wide open: the viewer and
// MCP both call it with an arbitrary job id and no gate precondition, which on
// a running command task un-claims the agent's only running job and lets Claim
// succeed a second time. Snooze and Revise were closed by accident rather than
// on purpose. Accidents stop counting when there is one door.
//
// TestOnlyOneThingReturnsATaskToTheList reads the source and fails if a ninth
// appears that does not come through here.
func (t Task) CanGoBackOnTheList() bool { return t.Command == "" }

// BackOnTheList returns t to its agent's list if it may, and reports whether it
// did. The only thing anywhere that sets StatusWaiting on a task that already
// exists.
// StoppedAsking clears everything that described the question, in one place.
//
// This was the same four-field tuple assignment written out at ten call sites,
// and WantsWords would have been an eleventh name to remember at each of them.
// Two places that must agree stop agreeing; ten is not a list anybody keeps in
// step by hand, and the field that gets forgotten is the one nothing tells you
// about - a question already answered would keep drawing a reply box, or lose
// one it should have had.
//
// Held is deliberately NOT cleared here. Some callers clear it and some must
// not, and folding a decision into a function named for clearing fields is how
// a caller silently gets behaviour it did not ask for. The callers that unpark
// a held question still say so themselves.
func (t *Task) StoppedAsking() {
	// Written out here on purpose, and this is the one place it may be. A bulk
	// replace of this exact line across the repo is how the method was first
	// written, and it rewrote its own body into a call to itself: infinite
	// recursion, a stack overflow in `go test ./...`, caught by the suite
	// before it was caught by me.
	t.Asking = ""
	t.Options = nil
	t.PickMany = false
	t.Decides = ""
	t.WantsWords = false
	t.Attach = nil
}

func (t *Task) BackOnTheList() bool {
	if !t.CanGoBackOnTheList() {
		return false
	}
	t.Status = StatusWaiting
	return true
}

// CanBePutAside says whether this task may be moved to paused - out of credit,
// or its agent stopped by hand.
//
// Same answer as CanGoBackOnTheList, for the same reason, one step earlier: a
// paused command task would have to be un-paused, and un-pausing is returning
// it to the list, which is refused - so it is never parked in the first place
// and Resume never has to tell a started one from a waiting one. Nothing is
// lost by leaving it: a paused agent's jobs are filtered out of Claimable by
// agent, and out-of-credit stops the dispatch loop before it looks at a task
// at all. A command task spends no Claude credit either way.
func (t Task) CanBePutAside() bool { return t.CanGoBackOnTheList() }

// UpdateTask applies a change to one task and saves.
func (s *Store) UpdateTask(id string, fn func(*Task)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate(func() error {
		for i := range s.state.Tasks {
			if s.state.Tasks[i].ID == id {
				fn(&s.state.Tasks[i])
				s.state.Tasks[i].Updated = time.Now().Format("2006-01-02T15:04:05")
				return nil
			}
		}
		return fmt.Errorf("no task %q", id)
	})
}

// Claim moves a waiting task to running, but only if nothing else has it and
// the agent is free. Returns false if it was already taken - that check and the
// write happen under one lock, which is what makes the claim a claim.
func (s *Store) Claim(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := false
	_ = s.mutate(func() error {
		ok = s.claimLocked(id)
		return nil
	})
	return ok
}

func (s *Store) claimLocked(id string) bool {
	var task *Task
	for i := range s.state.Tasks {
		if s.state.Tasks[i].ID == id {
			task = &s.state.Tasks[i]
		}
	}
	if task == nil || task.Status != StatusWaiting {
		return false
	}
	// One job at a time per agent.
	for _, t := range s.state.Tasks {
		if t.Agent == task.Agent && t.Status == StatusRunning {
			return false
		}
	}
	task.Status = StatusRunning
	task.Updated = time.Now().Format("2006-01-02T15:04:05")
	return true
}

// PauseAgent stops one agent taking new work, leaving the rest running.
//
// It does not reach into a step already running - that is a subprocess with a
// job half done. The running job is parked instead, so it stops after the
// current step rather than being abandoned mid-write.
func (s *Store) PauseAgent(id string, paused bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate(func() error {
		out := s.state.Meta.PausedAgents[:0]
		for _, a := range s.state.Meta.PausedAgents {
			if a != id {
				out = append(out, a)
			}
		}
		if paused {
			out = append(out, id)
		}
		s.state.Meta.PausedAgents = out
		if paused {
			for i := range s.state.Tasks {
				if !s.state.Tasks[i].CanBePutAside() {
					continue
				}
				if s.state.Tasks[i].Agent == id && s.state.Tasks[i].Status == StatusRunning {
					s.state.Tasks[i].Status = StatusPaused
					s.state.Tasks[i].SetNote("agent-paused", "agent paused")
				}
			}
		}
		return nil
	})
}

func (s *Store) AgentPaused(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	for _, a := range s.state.Meta.PausedAgents {
		if a == id {
			return true
		}
	}
	return false
}

// Snooze holds a job back until a time, without losing it.
func (s *Store) Snooze(id string, until time.Time) error {
	return s.UpdateTask(id, func(t *Task) {
		t.SnoozedUntil = until.Format("2006-01-02T15:04:05")
		t.BackOnTheList()
		t.StoppedAsking()
		t.Held, t.HeldSince = false, ""
		t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
	})
}

// Claimable lists waiting tasks whose agent is currently free, oldest first.
func (s *Store) Claimable() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	busy := map[string]bool{}
	for _, t := range s.state.Tasks {
		if t.Status == StatusRunning {
			busy[t.Agent] = true
		}
	}
	paused := map[string]bool{}
	for _, a := range s.state.Meta.PausedAgents {
		paused[a] = true
	}
	now := time.Now()
	var out []Task
	for _, t := range s.state.Tasks {
		if t.Status != StatusWaiting || busy[t.Agent] || paused[t.Agent] {
			continue
		}
		if t.SnoozedUntil != "" {
			if until, err := time.ParseInLocation("2006-01-02T15:04:05",
				t.SnoozedUntil, now.Location()); err == nil && until.After(now) {
				continue
			}
		}
		out = append(out, t)
		busy[t.Agent] = true // only one per agent per pass
	}
	return out
}

// ParkAll moves everything in flight to paused, with a reason. Used when the
// subscription limit is hit: nothing is half-done, and nothing dies silently.
func (s *Store) ParkAll(reason string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	_ = s.mutate(func() error {
		for i := range s.state.Tasks {
			if !s.state.Tasks[i].CanBePutAside() {
				continue
			}
			if s.state.Tasks[i].Status == StatusRunning || s.state.Tasks[i].Status == StatusWaiting {
				s.state.Tasks[i].Status = StatusPaused
				s.state.Tasks[i].SetNote("park-all", reason)
				n++
			}
		}
		return nil
	})
	return n
}

// Resume puts paused tasks back on their agents' lists.
func (s *Store) Resume() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	_ = s.mutate(func() error {
		for i := range s.state.Tasks {
			if s.state.Tasks[i].Status != StatusPaused {
				continue
			}
			if !s.state.Tasks[i].BackOnTheList() {
				continue
			}
			s.state.Tasks[i].SetNote("", "")
			n++
		}
		return nil
	})
	return n
}

// Approve allows one named step to run. Named rather than a boolean, so an
// approval cannot be carried forward to a later step that nobody agreed to.
//
// It takes whatever id it is given: the viewer's /api/do and MCP's job.act both
// reach it with no gate or step precondition, so it is not a route that can
// assume the job it is handed is at a gate. BackOnTheList is what makes that
// safe - see CanGoBackOnTheList.
func (s *Store) Approve(id, step string) error {
	return s.UpdateTask(id, func(t *Task) {
		t.ApprovedStep = step
		t.BackOnTheList()
		t.StoppedAsking()
		t.Held, t.HeldSince = false, ""
		t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
	})
}

// Revise sends a gated job back to an earlier step with a note. It is the
// third answer at a gate, and the usual one: not "do it" and not "abandon it",
// but "not like that". Without it, asking for a change means another question,
// and the decision you already made gets asked again.
func (s *Store) Revise(id, step, note string) error {
	return s.UpdateTask(id, func(t *Task) {
		t.Details += "\n\n[changes asked for] " + note
		t.Step = step
		t.Round++
		t.ApprovedStep = ""
		t.StoppedAsking()
		t.Held, t.HeldSince = false, ""
		t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
		t.BackOnTheList()
	})
}

// Close marks a finished job as seen. Stop ends a job where it is; Close says
// you have read the result and are done with it.
// Close puts a job away, and a job that is away is not asking anything.
//
// This used to set the timestamp and nothing else, so a job closed while parked
// on a question kept the question, its options, and the status "waiting on you"
// for ever. t0066 was approved, went green and was merged, and the rail still
// counted it as needing an answer after it was closed - the badge said 2 with one
// job open. Every Go-side reader filters closed jobs, which is what made this look
// harmless; the viewer's own badge did not, and the status field was wrong
// regardless of who read it.
//
// The status only moves when it is not already a finished one: `close --finished`
// closes jobs that are done, failed or cancelled, and those keep the ending they
// had. Anything else was still in flight, so closing it by hand is the same act
// the viewer calls "closed while open" and it gets the same words.
func (s *Store) Close(id string) error {
	return s.UpdateTask(id, func(t *Task) {
		t.Closed = time.Now().Format("2006-01-02T15:04:05")
		t.StoppedAsking()
		t.Held, t.HeldSince = false, ""
		t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
		if !Finished(t.Status) {
			t.Status = StatusDone
			if t.Note == "" {
				t.SetNote("closed-open", "closed while open — you said it was done")
			}
		}
	})
}

// SetNote writes why a job stopped together with the code that wrote it. The
// two are set in one call so they cannot drift: a note whose NoteBy belongs to
// an earlier failure is worse than no code at all, because it is believed.
// An empty why clears both.
func (t *Task) SetNote(code, why string) {
	if why == "" {
		t.Note, t.NoteBy = "", ""
		return
	}
	t.Note, t.NoteBy = why, code
}

// Finished is a job that has stopped running, whichever way it ended.
func Finished(status string) bool {
	switch status {
	case StatusDone, StatusFailed, StatusCancelled:
		return true
	}
	return false
}

// Task returns one task by id.
func (s *Store) Task(id string) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	for _, t := range s.state.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return Task{}, false
}

// Heard records a reply against the question it answers, without settling it.
//
// The answer exists the moment they say it; everything after that - the model
// call that writes the reply, the decision it records - can fail. So it is
// written down first and the question is deliberately left standing: the job
// stays on the question and knocks again, rather than losing the answer and
// asking as though nothing had been said.
func (s *Store) Heard(id, reply, by string) error {
	return s.UpdateTask(id, func(t *Task) {
		t.Answered, t.AnsweredBy = reply, by
		t.AnsweredAt = time.Now().Format("2006-01-02T15:04:05")
	})
}

// Answer settles a question and, when the question said what it decides,
// records that decision where code can read it.
//
// One function for every route in - the app, Telegram, the chat and the command
// line each used to write the same four lines, which is four chances for them
// to disagree about what answering means.
func (s *Store) Answer(id, reply, by string) (Decision, bool, error) {
	var d Decision
	var recorded bool
	err := s.UpdateTask(id, func(t *Task) {
		if t.Decides != "" {
			d = Decision{
				About: t.Decides, Asked: t.Asking, Answer: reply,
				Yes: SaysYes(reply, t.Options), By: by,
				When: time.Now().Format("2006-01-02T15:04:05"), Job: t.ID,
			}
			recorded = true
		}
		// "Dale", not "you": the prompt calls the agent "you", so an answer
		// filed under that word read as the agent's own - Sentry was answered
		// four times on t0128 and reported the question unanswered each time.
		t.Details += "\n\n[" + Answerer(by) + " answered: " + t.Asking + " -> " + reply + "]"
		t.StoppedAsking()
		t.Held, t.HeldSince = false, ""
		t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
		// A command task never asked a question, in any state - it only
		// knocked - so there is nothing here to reopen, and BackOnTheList
		// refuses to make it claimable again.
		//
		// The guard here used to be "command AND finished", which covered only
		// the done/failed/cancelled case. A reply naming a command task that
		// was still running set it to waiting, and Claim then succeeded,
		// because the task it had just un-claimed was the agent's only running
		// job - so the command ran twice, at once. Answer has no "is it
		// actually asking?" precondition, so any reply naming the id gets here.
		//
		// Runner.ReplyTo is where a reply to a command task's knock is meant
		// to be handled: it starts a fresh job for the same agent before this
		// is ever reached. This is defence in depth for the route someone adds
		// tomorrow and forgets that.
		t.BackOnTheList()
	})
	if err != nil || !recorded {
		return Decision{}, false, err
	}
	return d, true, s.record(d)
}

func (s *Store) record(d Decision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mutate(func() error {
		// Decided again: the latest answer is the one that counts, and the old
		// one is not worth keeping as a second row that contradicts it.
		for i := range s.state.Decisions {
			if s.state.Decisions[i].About == d.About {
				s.state.Decisions[i] = d
				return nil
			}
		}
		s.state.Decisions = append(s.state.Decisions, d)
		return nil
	})
}

// Decide records a decision nobody was asked for.
//
// The gate exists so that an approval is not a sentence the agent wrote about
// its own work. It was never meant to stop Dale deciding something on his own:
// he reads a list of findings and says yes to one, and no job asked him anything.
// Without this the only way to approve something was for an agent to ask first,
// which made the whole thing unusable on the day it shipped.
//
// By is who: it goes on the record, because "who decided this" is the question
// an approval exists to answer.
// DecideAsked records a decision that was actually asked for, keeping the question
// beside the answer.
//
// Decide exists for the other case: somebody reading a list and saying yes, where
// there was no question to keep. A finding does have one, and keeping it is what
// makes the answer readable in a year when the document it was asked in is gone.
func (s *Store) DecideAsked(about, asked, answer, by string, yes bool) (Decision, error) {
	about = strings.TrimSpace(about)
	if about == "" {
		return Decision{}, fmt.Errorf("a decision has to be about something - " +
			"the reference of the thing you are deciding")
	}
	d := Decision{
		About: about, Asked: asked, Answer: answer, Yes: yes, By: by,
		When: time.Now().Format("2006-01-02T15:04:05"),
	}
	return d, s.record(d)
}

func (s *Store) Decide(about, answer, by string, yes bool) (Decision, error) {
	about = strings.TrimSpace(about)
	if about == "" {
		return Decision{}, fmt.Errorf("a decision has to be about something - " +
			"the reference of the thing you are deciding")
	}
	d := Decision{
		About: about, Asked: "(decided without being asked)",
		Answer: answer, Yes: yes, By: by,
		When: time.Now().Format("2006-01-02T15:04:05"),
	}
	return d, s.record(d)
}

// Decided is what was said about one thing, if anything was.
func (s *Store) Decided(about string) (Decision, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	for _, d := range s.state.Decisions {
		if d.About == about {
			return d, true
		}
	}
	return Decision{}, false
}

// Decisions is everything decided, newest last.
func (s *Store) Decisions() []Decision {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	return append([]Decision(nil), s.state.Decisions...)
}

// SaysYes reads an answer as approval or not.
//
// Deliberately conservative: an answer is a yes when it is plainly one, and
// everything else is not. "Leave the two new ones for now" is a real answer and
// an obvious no, and an approval gate that treats every answer as approval is
// not a gate - it is a delay.
func SaysYes(answer string, options []string) bool {
	// A pick-many answer arrives as its choices joined with "; ", and the first
	// version of this compared the whole string against each single option. So
	// every multiple choice Dale ever made was filed as NOT approved: "Find
	// out why the failure log is empty; Hold 4.3 until the log records again;
	// Give the Sentry a real mute" is three things he asked for, recorded as a
	// refusal. A codebase job gated on it would have been told by the gate that
	// the work was not approved, about a decision he had just made.
	var picked, refused bool
	for _, part := range strings.Split(answer, ";") {
		switch verdict(part, options) {
		case yesVerdict:
			picked = true
		case noVerdict:
			refused = true
		}
	}
	// Mixed is not a clean yes. Picking a thing to do and "leave it for now" in
	// the same breath is a conversation, not an approval, and a gate that unlocks
	// on it is reading what it hoped for.
	return picked && !refused
}

type verdictKind int

const (
	unsure verdictKind = iota
	yesVerdict
	noVerdict
)

// verdict reads one answer, or one ticked box.
func verdict(answer string, options []string) verdictKind {
	answer = unnumber(answer)
	a := strings.ToLower(strings.TrimSpace(answer))
	if a == "" {
		return unsure
	}
	// Deferrals are refusals. An option list for a findings round offers both
	// "do this one" and "put it down for now", and the rule below - any offered
	// option is a yes - read the second as approval. On 2026-09-25 "Park 4.2 and
	// take 4.6 next" went on the record as an approval OF 4.2: the one answer
	// that says leave it alone, filed as permission to build it. A gate reading
	// that would start work he had just asked nobody to do, and cite his own
	// decision for it.
	//
	// So the deferral words are checked BEFORE the option list, and they are the
	// words these lists actually use rather than a guess: park, hold, defer,
	// postpone, keep it open.
	for _, no := range []string{"no", "stop", "not now", "leave it", "leave the",
		"don't", "do not", "cancel", "skip", "later", "hold off", "never mind",
		"nothing new", "park", "defer", "postpone", "hold", "keep it open",
		"keep them open", "wait"} {
		if opensWith(a, no) {
			return noVerdict
		}
	}
	for _, yes := range []string{"yes", "go ahead", "approve", "do it", "ok", "okay",
		"sure", "please do", "start"} {
		if opensWith(a, yes) {
			return yesVerdict
		}
	}
	// One of the choices it offered, and not one of the refusals above: picking
	// an option off a list is choosing to have it done.
	for _, o := range options {
		if strings.EqualFold(strings.TrimSpace(o), strings.TrimSpace(answer)) {
			return yesVerdict
		}
	}
	return unsure
}

// opensWith is HasPrefix that stops at a word boundary.
//
// A bare prefix match reads the start of a longer word as the word itself, and
// every entry in the two lists above is a word. "skip" matched "Skipper on the
// roster" and "no" matches "Note the failure and carry on" - both of them things
// to do, both filed as refusals by the letters they happen to begin with. The
// answers these lists read are options an agent wrote in prose, so a word that
// merely starts another one will keep turning up.
func opensWith(answer, word string) bool {
	if !strings.HasPrefix(answer, word) {
		return false
	}
	rest := answer[len(word):]
	if rest == "" {
		return true
	}
	c := rest[0]
	letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	return !letter
}

// unnumber drops a "1) " or "2. " that a surface added for display.
//
// Belt to the viewer's brace. The list an agent offers is numbered on screen and
// the numbering is presentation, but every surface writes its own and one of them
// sent the number along with the answer - so the answer matched no option and was
// filed as a refusal. Stripping it here means a numbered answer from anywhere,
// now or later, still reads as the choice it is.
func unnumber(answer string) string {
	t := strings.TrimSpace(answer)
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	if i == 0 || i > 2 || i >= len(t) {
		return answer
	}
	if t[i] != ')' && t[i] != '.' && t[i] != ':' {
		return answer
	}
	// A space has to follow, or this eats the reference it is looking at:
	// "4.2 is ready to build" is not item 4 of a list, and stripping it leaves
	// "2 is ready to build". Found by the test, not by thinking about it.
	if i+1 < len(t) && t[i+1] != ' ' {
		return answer
	}
	return strings.TrimSpace(t[i+1:])
}

// Answerer is the person an answer is filed under in a brief: whoever the route
// says answered, without the channel it came through. Devon answering on the Vela
// Desk was filed as Dale while this was a constant (t0151, 2026-10-07). The
// terminal and an unnamed caller are the owner at a keyboard.
func Answerer(by string) string {
	name := strings.TrimSpace(by)
	if i := strings.Index(name, " ("); i >= 0 {
		name = strings.TrimSpace(name[:i])
	}
	if name == "" || name == "the command line" {
		return "Dale"
	}
	return name
}
