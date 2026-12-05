package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/prompt"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/repo"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/settings"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/usage"
	"github.com/dalwaut/knockbot-harness/internal/vaultgit"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
	"github.com/dalwaut/knockbot-harness/internal/workspace"

	"github.com/dalwaut/knockbot-harness/internal/drafts"
)

// Settings the runner reads. All have working defaults.
type Settings struct {
	// MaxConcurrent caps how many agents work at once. 0 means no cap, which
	// is the default: agents are cheap when idle, and the real limit is the
	// subscription they all share. The cap exists for when the bill says so.
	MaxConcurrent int
	// WaitAtGate makes an agent sit on a parked job instead of taking its next
	// one. Off by default; useful for a role where order matters.
	WaitAtGate bool
	// MaxSteps stops a job that will not finish. A runaway loop is a cost.
	MaxSteps int
	// MaxRounds overrides every workflow's review-loop cap. 0 leaves each
	// workflow's own; negative means no cap anywhere.
	MaxRounds int
	// Poll is how often the runner looks for claimable work.
	Poll time.Duration
}

func (s Settings) withDefaults() Settings {
	if s.MaxSteps == 0 {
		s.MaxSteps = 40
	}
	if s.Poll == 0 {
		s.Poll = 5 * time.Second
	}
	return s
}

// Config is everything a runner needs. Separate from Runner so it can be passed
// by value without dragging a mutex along with it.
type Config struct {
	Store     *store.Store
	Registry  *registry.Registry
	Workspace *workspace.Manager
	Routines  *routine.Book
	// LoadWorkflows is a function, not a map, on purpose. A map loaded once at
	// startup goes stale the moment a workflow is added or edited - which is
	// the same failure the store, the routine book and the usage ledger each
	// had. Anything read from disk gets re-read.
	LoadWorkflows func() map[string]*workflow.Workflow
	Usage         *usage.Ledger
	Brain         Brain
	Settings      Settings
	// StateDir is where the pause flag and settings live, shared with the CLI.
	StateDir string
	Log      func(string)
	// OnChange wakes anything watching - the viewer, today. Called after every
	// step and every state change rather than on a timer.
	OnChange func()
	// Knock is how the runner reaches a person. Telegram later; for now it is
	// a log line, but the seam exists so it never has to be retrofitted.
	Knock func(task store.Task, message string)
	// SaidSince is the conversation with this agent after a moment, oldest first.
	// A brief is frozen when a job starts and the talking carries on around it,
	// so a job without this asks what was answered a minute ago.
	SaidSince func(agent, after string) []string
	// Skills is the folder holding each skill's know-how, one markdown file per
	// capability id. Empty means no bodies have been written, which is the state of
	// a fresh install and not a fault: a grant with nothing to explain is normal.
	Skills string
	// Answerer puts one agent's question to another and returns what it said.
	//
	// A callback because the answering pass belongs to whatever owns the model: the
	// runner decides who may be asked and what it costs, and not how a colleague
	// thinks. It is a narrow read-only pass with the answerer's ungated
	// connections and no way to ask anybody back, so a question cannot start a
	// chain of them.
	Answerer func(to store.Agent, question string) (string, error)
	// AskedToday is how many questions an agent has already put to a colleague
	// today, so the cap can be counted without a ledger of its own: the exchange
	// is written into the conversation anyway, and the record is the counter. Nil
	// means nothing is counted, which is only ever the case in a test.
	AskedToday func(agent string) int
	// Findings is where a watching agent's findings are kept. Nil means this
	// harness does not keep them, which is said to the agent rather than letting
	// a finding vanish.
	Findings *finding.Book
	// SayWithOptions is a question and the answers worth a tap. Separate from Say
	// so every existing caller stays as it is.
	SayWithOptions func(task store.Task, text string, options []string, many bool, kind string)
	// Repos looks up a registered codebase. A function rather than the book
	// itself, so the runner cannot add one: it needs to know what a repo's
	// check is, never to decide which repos exist.
	Repos func(name string) (repo.Repo, bool)
	// ProveTimeout caps one run of a repo's check. Generous by default - a real
	// suite builds, starts servers and drives a browser - but finite, because a
	// check that hangs would otherwise hold an agent for ever.
	ProveTimeout time.Duration
	// Say is the agent talking. Every knock is a Say, but not every Say is a
	// knock: the running commentary - picked this up, finished that step - is
	// worth reading afterwards and not worth a notification at the time.
	Say func(task store.Task, text string, files []string, kind string)
	// About describes the business an agent works for, from what its owner
	// filled in. Empty when nothing was.
	About func(project string) string
	// Offer puts a handed job in front of a person instead of starting it: an
	// offer in the receiving agent's conversation, with a button. Nil means no
	// offer can be made, and a handoff that cannot be offered is refused rather
	// than quietly started.
	Offer func(to, from store.Agent, title, brief string) error
	// Vault is the clone this machine writes the vault through, when it is not
	// the machine that owns one. nil on a desktop, where an agent's folder is
	// the real vault and the fleet's own timer carries it away.
	Vault *vaultgit.Writer
	// Gate answers a routine's check before it may start a job. Nil means
	// routines with checks start regardless, which is only right in tests.
	Gate func(ctx context.Context, c routine.Check, previous string) (routine.Verdict, error)
	// Probe runs a command at a place. The same mechanism the gate uses, so a
	// command routine reaches the same machines a check already can.
	//
	// RunSplit rather than Run: a command routine's stdout is the message,
	// byte for byte, and a combined read would weld stderr into it.
	Probe interface {
		RunSplit(ctx context.Context, p probe.Place, command string) (stdout, stderr string, err error)
	}
	// Amendable is what an agent may change about how it works, and Amend makes
	// those changes and says which really landed. The same pair a conversation
	// uses, so a correction answered inside a job reaches the instruction that
	// starts the next run. Nil means a job is not offered the change at all,
	// rather than offered it and refused.
	Amendable func(agent store.Agent) Amendable
	Amend     func(agent store.Agent, amends []Amendment) (notes []string, landed map[string]bool)
}

type Runner struct {
	Config

	mu      sync.Mutex
	running map[string]bool // agent id -> busy
	paused  bool            // out of credit
}

func New(cfg Config) *Runner {
	cfg.Settings = cfg.Settings.withDefaults()
	if cfg.Log == nil {
		cfg.Log = func(string) {}
	}
	r := &Runner{Config: cfg, running: map[string]bool{}}
	if r.Say == nil {
		r.Say = func(store.Task, string, []string, string) {}
	}
	if r.Knock == nil {
		r.Knock = func(t store.Task, m string) { r.Log(fmt.Sprintf("*** KNOCK [%s] %s", t.ID, m)) }
	}
	return r
}

// recover puts back anything that was in the middle of a step when the service
// stopped. A job is marked running while an agent has it; if the process dies -
// a restart, an update, a reboot - nothing clears that, and the job sits marked
// running for ever with nobody working it. Every completed step is committed to
// the job's working copy, so the worst a re-run costs is repeating the step that
// was interrupted.
//
// The re-run reasoning above is about model jobs. A command task that was
// running when the service stopped is never put back on the list (see
// store.startedCommand): it has no steps and no working copy, so there is
// nothing to pick up from - only a shell command to run a second time, which
// for the first user of this is a second run of posts to a client's live
// calendar. Its result is unknown, so it is reported as could-not-run and
// failed. A command whose result is unknown must be reported, never repeated.
func (r *Runner) recover() {
	for _, t := range r.Store.Snapshot().Tasks {
		if t.Status != store.StatusRunning || t.Closed != "" {
			continue
		}
		if !t.CanGoBackOnTheList() {
			r.finishCommand(t, store.StatusFailed, "command-interrupted",
				"could not run "+t.Title+": the service restarted while this was "+
					"running; it was not re-run")
			continue
		}
		if err := r.Store.UpdateTask(t.ID, func(u *store.Task) {
			u.BackOnTheList()
		}); err != nil {
			r.Log("!!! could not put " + t.ID + " back on the list: " + err.Error())
			continue
		}
		r.Log("*** " + t.ID + " was left mid-step when the service stopped — back on the list")
		r.Say(t, "I was part way through this when the service restarted. "+
			"Picking it up from the last committed step.", nil, "resumed")
	}
}

// Run polls for claimable work until the context is cancelled.
func (r *Runner) Run(ctx context.Context) {
	r.Log("--- runner started ---")
	r.recover()
	tick := time.NewTicker(r.Settings.Poll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			r.Log("--- runner stopped ---")
			return
		case <-tick.C:
			r.dispatch(ctx)
		}
	}
}

// live re-reads the settings file, so a toggle from the command line lands on
// the next tick instead of at the next restart.
func (r *Runner) live() Settings {
	s := settings.Load(filepath.Join(r.StateDir, "settings.json"))
	return Settings{
		MaxConcurrent: s.MaxConcurrent,
		WaitAtGate:    s.WaitAtGate,
		MaxSteps:      s.MaxSteps,
		MaxRounds:     s.MaxRounds,
		Poll:          r.Settings.Poll,
	}.withDefaults()
}

// sayAnythingHeldBack puts a question that an older build wrote down and never
// said out loud.
//
// Holding is gone. For a day, a second question from the same agent was written
// onto the job and kept out of the conversation until the first was settled, so
// an answer could not land on the wrong one. It cost three bugs and bought
// nothing: four stale questions gagged the overseer for a whole day; a held
// question drew a yes/no fallback onto an unrelated progress line; and the job
// panel showed a question with five choices that was nowhere in the thread. The
// thing it was built to prevent is prevented properly elsewhere - the reply path
// takes the last question actually asked out loud, and every button names its own
// job.
//
// This remains because live jobs still carry the flag, and a question nobody ever
// says is a job parked for ever on something you were never asked. It becomes a
// no-op the moment the last one drains, and the Held field and its guards can
// come out then.
func (r *Runner) sayAnythingHeldBack() {
	for _, t := range r.Store.Snapshot().Tasks {
		if t.Closed != "" || t.Status != store.StatusAsking || !t.Held {
			continue
		}
		if err := r.Store.UpdateTask(t.ID, func(u *store.Task) {
			u.Held, u.HeldSince = false, ""
			u.AskedAt = time.Now().Format("2006-01-02T15:04:05")
		}); err != nil {
			continue
		}
		r.Log(fmt.Sprintf("*** ASKING %s (held by an older build): %s", t.ID, t.Asking))
		diff, _ := r.Workspace.SinceStart(t.Workspace)
		r.putTheQuestion(t, t.Asking, t.Options, t.PickMany, diff)
		r.changed()
	}
}

// putTheQuestion says it in the conversation and knocks. One place, so a
// question asked the moment it was written and one released later cannot end up
// arriving in different shapes.
func (r *Runner) putTheQuestion(task store.Task, asking string, options []string,
	many bool, diff string) {
	// The emails behind the question go with it. A chase that ends in "approve
	// and send?" is decided here, not at the finish, and the ones it skipped are
	// part of what is being decided.
	report := r.unreportedDrafts(task.ID)
	if report != "" {
		r.Say(task, report, nil, "drafts")
		diff = report + "\n\n" + diff
	}
	var attached []string
	if fresh, ok := r.Store.Task(task.ID); ok {
		attached = fresh.Attach
	}
	if len(options) > 0 && r.SayWithOptions != nil {
		r.SayWithOptions(task, asking, options, many, "ask")
	} else {
		r.Say(task, asking, attached, "ask")
	}
	// "(nothing changed yet)" under every question is a line of nothing on a
	// phone. Dale, 2026-10-13: shorter, so we are not sending a page.
	if diff == noChange {
		diff = ""
	}
	r.Knock(task, strings.TrimSpace(asking+"\n\n"+diff))
}

// noChange is what workspace.SinceStart says when a job has written nothing.
const noChange = "(nothing changed yet)"

func (r *Runner) dispatch(ctx context.Context) {
	// The pause flag is on disk so `knockbot resume` reaches a running service
	// without any IPC. If it has been paused a while, try one job anyway -
	// credit comes back on its own, and nobody should have to remember to
	// come and press resume.
	if p := readPause(r.StateDir); p.Paused {
		if !p.shouldProbe() {
			return
		}
		r.Log("--- probing whether credit came back ---")
		r.mu.Lock()
		r.paused = false
		r.mu.Unlock()
		_ = writePause(r.StateDir, pauseState{})
		r.Store.Resume()
	}
	if r.isPaused() {
		return
	}
	r.sayAnythingHeldBack()
	r.fireDueRoutines()
	for _, task := range r.Store.Claimable() {
		if !r.take(task.Agent) {
			continue
		}
		if !r.Store.Claim(task.ID) {
			r.release(task.Agent)
			continue
		}
		go func(t store.Task) {
			defer r.release(t.Agent)
			if t.Command != "" {
				r.runCommandTask(t)
				return
			}
			r.work(ctx, t)
		}(task)
	}
}

// fireDueRoutines turns standing instructions into real jobs. Due() marks them
// fired as it returns them, so a slow tick cannot fire the same one twice.
func (r *Runner) fireDueRoutines() {
	if r.Routines == nil {
		return
	}
	for _, rt := range r.Routines.Due(time.Now()) {
		if rt.Check != nil && r.Gate != nil {
			// Asked off the dispatch loop: a check over ssh can take seconds,
			// and Due has already moved the next slot on, so it cannot fire twice.
			go r.gatedRoutine(rt)
			continue
		}
		r.startRoutine(rt)
	}
}

// gatedRoutine asks the routine's check, and starts a job only if it says there
// is work. Every answer is recorded - a routine that has quietly skipped for a
// week should say so, and say why, on the page that lists it.
func (r *Runner) gatedRoutine(rt routine.Routine) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	v, err := r.Gate(ctx, *rt.Check, rt.Fingerprint)
	if err != nil {
		// Cannot tell is not "no work" and it is not "work": it is a skip that
		// says what went wrong.
		why := "could not check: " + err.Error()
		_ = r.Routines.Checked(rt.ID, routine.Verdict{Why: why}, false)
		r.Log(fmt.Sprintf("!!! ROUTINE %s skipped — %s", rt.ID, why))
		r.changed()
		return
	}
	if !v.Work {
		_ = r.Routines.Checked(rt.ID, v, false)
		r.Log(fmt.Sprintf("    ROUTINE %s skipped — %s", rt.ID, v.Why))
		r.changed()
		return
	}
	_ = r.Routines.Checked(rt.ID, v, true)
	r.Log(fmt.Sprintf("    ROUTINE %s check passed — %s", rt.ID, v.Why))
	rt.Details = strings.TrimSpace(rt.Details + "\n\nWhy this run started: " + v.Why)
	r.startRoutine(rt)
}

// startRoutine turns a due routine into a job.
//
// Belt and braces on the agent rule: routine.Book refuses an agentless routine
// on the way in and Due refuses to fire one, and this refuses to start one. A
// routine with no agent can run its command and then not knock - there is no
// agent to route the message on - so the side effect happens and the report
// does not. Three guards, because the one shape that must never happen is
// "it ran and nobody was told".
func (r *Runner) startRoutine(rt routine.Routine) {
	if strings.TrimSpace(rt.Agent) == "" {
		r.Log(fmt.Sprintf("!!! routine %s (%s) belongs to no agent — not started; "+
			"it could run but never report", rt.ID, rt.Title))
		return
	}
	{
		task, err := r.Store.AddTask(store.Task{
			Agent: rt.Agent, Project: rt.Project, Title: rt.Title,
			Details: rt.Details, Recurrence: rt.Schedule, Workflow: rt.Workflow,
			Command: rt.Command, Place: rt.Place,
			Source: "routine " + rt.ID,
		})
		if err != nil {
			r.Log(fmt.Sprintf("!!! routine %s could not create a task: %v", rt.ID, err))
			return
		}
		// A command task has no brief to read and nobody to read it. Giving it
		// a working copy would leave an empty folder per run, per day, forever.
		if task.Command == "" {
			brief := fmt.Sprintf("# %s\n\n- task: %s\n- agent: %s\n- project: %s\n"+
				"- routine: %s (%s)\n\n## Brief\n\n%s\n",
				task.Title, task.ID, task.Agent, task.Project, rt.ID, rt.Schedule,
				orNone2(task.Details))
			if dir, err := r.Workspace.Job(task.Project, task.ID, brief); err == nil {
				_ = r.Store.SetTaskWorkspace(task.ID, dir)
			}
		}
		r.Log(fmt.Sprintf("*** ROUTINE %s fired -> %s (%s)", rt.ID, task.ID, rt.Title))
	}
}

func orNone2(s string) string {
	if s == "" {
		return "(none given)"
	}
	return s
}

// take reserves an agent, respecting the concurrency cap if one is set.
func (r *Runner) take(agentID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[agentID] {
		return false
	}
	if c := r.live().MaxConcurrent; c > 0 && len(r.running) >= c {
		return false
	}
	r.running[agentID] = true
	return true
}

func (r *Runner) release(agentID string) {
	r.mu.Lock()
	delete(r.running, agentID)
	r.mu.Unlock()
}

func (r *Runner) isPaused() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.paused
}

// work runs one task as a series of short steps.
func (r *Runner) work(ctx context.Context, task store.Task) {
	agent, ok := r.Store.Agent(task.Agent)
	if !ok {
		r.fail(task, "no-agent", "the agent no longer exists")
		return
	}
	dir := task.Workspace
	if dir == "" {
		var err error
		dir, err = r.Workspace.Job(task.Project, task.ID, "")
		if err != nil {
			r.fail(task, "no-worktree", "no working copy: "+err.Error())
			return
		}
		_ = r.Store.SetTaskWorkspace(task.ID, dir)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		r.fail(task, "no-worktree", err.Error())
		return
	}

	// A grant that reaches nothing stops the job before the agent is started, with
	// the ids in the reason.
	//
	// Settled by Dale 2026-09-25 against Overwatch 4.2: an unresolvable grant "must
	// not be silently written into the prompt, must not be quietly dropped, and must
	// not be downgraded to a prose warning". Summarise builds its lists from the
	// usable capabilities and drops the blocked ones, so the agent was handed a tool
	// list with the grant missing from it and nothing said which.
	//
	// Overwatch 4.14 is the same fault one layer down and is why a missing server
	// counts: its own eyes were moved and the launch path never repointed, so it ran
	// a whole step blind. Silence from a watcher is indistinguishable from all clear.
	if bad := r.Registry.Unresolvable(agent); len(bad) > 0 {
		r.fail(task, "grant-unresolvable", "this agent holds a grant that reaches "+
			"nothing, so it would have run without it and not known: "+
			strings.Join(bad, "; "))
		return
	}

	caps := r.Registry.Summarise(agent)
	// An agent's own folder, which outlives any one job. It is where it keeps
	// what it needs to remember between jobs - which ideas it has already put
	// in front of somebody, say - and it is the only place outside this job's
	// working copy that it may write.
	home, err := r.Workspace.AgentHome(task.Project, agent.ID)
	if err != nil {
		home = ""
	}
	brain := r.Brain
	// Folders this agent was granted that live inside the vault clone. When
	// there are any, every step it takes is wrapped: refreshed from the hub
	// before, committed and pushed after.
	vaultDirs := r.Vault.Holds(r.readDirsFor(agent))
	if len(vaultDirs) > 0 {
		r.Log(fmt.Sprintf("    %s writes the vault through the clone: %s",
			agent.ID, strings.Join(vaultDirs, ", ")))
	}
	// The business's own folder: where anyone drops files for its agents, and
	// where an agent puts something every agent there should have. Granted like
	// anything else, so an agent nobody gave it to cannot read it.
	shared := ""
	if r.holdsCap(agent, "business-files") {
		if root, err := r.Workspace.ProjectRoot(task.Project); err == nil {
			shared = filepath.Join(root, "shared")
		}
	}
	// Everything it was granted, the same way the chat gives it. One rule, so a
	// capability cannot work on a job and be missing in conversation.
	var extraDirs []string
	if home != "" {
		extraDirs = append(extraDirs, home)
	}
	if shared != "" {
		extraDirs = append(extraDirs, shared)
	}
	brain, releaseCaps := Equip(brain, r.Registry, agent, extraDirs, r.Log)
	defer releaseCaps()
	desk := home
	var history []string
	// Consecutive steps killed for overrunning. Reset by any step that finishes,
	// because one slow step in a long job is not the same as a job that cannot
	// fit in a step at all.
	overruns := 0
	// One re-run per job when the vault moves underneath a step. Not per step:
	// a job that keeps losing races wants a person, not another attempt.
	vaultRedo := 0
	r.Log(fmt.Sprintf("*** START %s (%s) - %s", task.ID, agent.ID, task.Title))
	r.Say(task, "Picked up "+task.Title+".", nil, "start")
	r.changed()

	live := r.live()
	for step := task.Steps + 1; step <= live.MaxSteps; step++ {
		if ctx.Err() != nil {
			r.park(task, "runner-stopped", "the runner stopped")
			return
		}
		// Somebody may have stopped this, or paused the agent, while the last
		// step was running. Ask whether it was stopped rather than whether it
		// is still running: a job legitimately sits in other states, and a
		// stricter check would abandon work that was fine.
		if now, ok := r.Store.Task(task.ID); ok && stopped(now.Status) {
			r.Log(fmt.Sprintf("*** %s stopped between steps (%s)", task.ID, now.Status))
			return
		}

		wf, wstep := r.currentStep(task)

		// The gate, enforced rather than requested. A step marked
		// approval:required does not run until its own id has been approved -
		// before it runs, not after, because an approval that arrives once the
		// post is live is not an approval.
		if wstep != nil && wstep.Approval == "required" && task.ApprovedStep != wstep.ID {
			_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
				t.Status = store.StatusAsking
				t.Asking = wf.Fill(firstNonEmpty(wstep.Do,
					"This step needs your approval before it runs."))
			})
			diff, _ := r.Workspace.SinceStart(dir)
			r.Log(fmt.Sprintf("*** GATE %s at step %s — waiting for approval", task.ID, wstep.ID))
			// Everything in the working copy, because a gate is about all of
			// it: "publish this" means publish what is there, and you cannot
			// approve what you have not been shown.
			r.Say(task, "Before I do this I need your approval:\n\n"+wf.Fill(wstep.Do),
				filesIn(dir), "gate")
			r.Knock(task, "Needs your approval before it runs:\n\n"+
				wf.Fill(wstep.Do)+"\n\n"+diff)
			return
		}

		// The vault as the fleet has it right now, not as it was when this job
		// started. One step's worth of window, deliberately.
		if len(vaultDirs) > 0 {
			if err := r.Vault.Before(); err != nil {
				r.fail(task, "vault-unwritable", "the vault clone is not fit to write to: "+err.Error())
				return
			}
		}

		deskWas := deskSnapshot(desk)
		budget := DefaultStepBudget
		if b, ok := brain.(interface{ StepBudget() time.Duration }); ok {
			budget = b.StepBudget()
		}
		prompt := Prompt(agent, task, caps, step, history, r.saidSince(agent.ID, task),
			desk, budget, r.skillsFor(agent, caps), r.connectionsFor(agent, caps),
			r.colleaguesFor(agent)...)
		if r.About != nil {
			prompt += r.About(task.Project)
		}
		prompt += r.HandoffPrompt(agent)
		if shared != "" {
			prompt += "\nThe business's folder, shared with every agent here, is:\n  " + shared +
				"\nFiles anybody drops for you are there. Put something there when every agent " +
				"in this business should have it - not working notes, which belong in your own folder.\n"
		}
		if home != "" {
			prompt += "\nYour own folder, which outlives this job, is:\n  " + home +
				"\nAnything you need to remember between jobs goes there. Nothing else " +
				"outside this job's folder may be written.\n"
		}
		var may Amendable
		if r.Amendable != nil && r.Amend != nil {
			may = r.Amendable(agent)
			prompt += keepRightPrompt(may)
		}
		if wstep != nil {
			prompt += "\n" + WorkflowPrompt(wf, wstep, task.Round, task.ApprovedStep == wstep.ID)
		}
		out, err := brain.Step(ctx, dir, prompt)
		r.recordUsage(task, agent.ID, step, out)

		if errors.Is(err, ErrOutOfCredit) {
			r.Log(fmt.Sprintf("    %s step %d: the run reported a limit", task.ID, step))
			// Finish cleanly rather than leave a half-done step behind, then
			// park everything and say so once.
			r.commit(dir, fmt.Sprintf("%s step %d (stopped: out of credit)", task.ID, step))
			r.outOfCredit(task)
			return
		}
		if errors.Is(err, ErrStepTimeout) {
			// Bank it and go round again. The step is killed with whatever it
			// wrote still on disk, so throwing the job away loses work that
			// exists - and the next step is told what happened and can pick up
			// from it. Twice in a row means the work is not getting smaller by
			// itself, and a person should see that rather than watch it grind.
			overruns++
			r.commit(dir, fmt.Sprintf("%s step %d (ran out of time)", task.ID, step))
			_ = r.Store.UpdateTask(task.ID, func(t *store.Task) { t.TimedOut++ })
			if overruns < 2 && step < live.MaxSteps {
				_ = r.Store.UpdateTask(task.ID, func(t *store.Task) { t.Retried++ })
				r.Log(fmt.Sprintf("    %s step %d ran out of time (%s) — carrying on "+
					"from what it wrote", task.ID, step, budget))
				r.Say(task, fmt.Sprintf("That step ran past %s and was stopped. "+
					"Carrying on from what it had written.", budget),
					append(r.Workspace.FilesIn(dir, ""), deskFiles(desk, deskWas)...), "step")
				history = append(history, fmt.Sprintf("step %d ran out of time after %s "+
					"— do less this time, and write as you go", step, budget))
				continue
			}
			r.fail(task, "budget", budgetWording(budget))
			return
		}
		if err != nil {
			r.failStep(task, dir, step, "step-error", err.Error())
			return
		}

		res, err := ReadStep(dir)
		if err != nil {
			r.failStep(task, dir, step, "no-result", err.Error())
			return
		}

		overruns = 0
		sha, _ := r.Workspace.Snapshot(dir, fmt.Sprintf("%s step %d: %s", task.ID, step, res.Summary))
		r.Say(task, res.Summary, append(r.Workspace.FilesIn(dir, sha),
			deskFiles(desk, deskWas)...), "step")
		r.changed()
		history = append(history, res.Summary)
		_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
			t.Steps = step
			// Every email a step touched, kept for the finishing message.
			t.Drafts = append(t.Drafts, res.Drafts...)
			if res.DraftsFolder != "" {
				t.DraftsFolder = res.DraftsFolder
			}
		})
		r.Log(fmt.Sprintf("    %s step %d [%s] %s %s", task.ID, step, res.State, res.Summary, sha))

		// Changes to how it works, and a check on what it says it changed. Said
		// into the job as their own line, so the record shows the instruction
		// moved, and into history, so a later step does not make it twice.
		if notes := r.keepRight(agent, may, res); len(notes) > 0 {
			r.Say(task, strings.Join(notes, "\n"), nil, "step")
			history = append(history, notes...)
		}

		// What it wrote in the vault goes to the hub before anything else
		// happens, so a note is real the moment the step that wrote it ends.
		if len(vaultDirs) > 0 {
			switch _, err := r.Vault.After(vaultDirs, vaultgit.Message(task.ID, agent.ID, task.Title)); {
			case err == nil:
			case errors.Is(err, vaultgit.ErrConflict) && vaultRedo == 0:
				// Somebody else changed the same file while this step ran. The
				// work is gone and the file on disk is theirs now, so do the
				// step again against it - once. These edits are "add an entry",
				// "mark it published"; redoing one is safe, and looping is not.
				vaultRedo++
				r.Log(fmt.Sprintf("!!! %s step %d: the vault moved underneath it — doing that step again", task.ID, step))
				r.Say(task, "Someone else changed that note while I was writing it. "+
					"I have taken their version and I am doing that step again.", nil, "step")
				history = append(history, "That step was redone: the vault had changed underneath it.")
				continue
			case errors.Is(err, vaultgit.ErrConflict):
				// Twice is not a race, it is two people writing the same note.
				// Stop and ask rather than guess or keep trying.
				_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
					t.Status = store.StatusAsking
					t.Asking = "The vault keeps changing underneath this step. I have left it as the vault has it. Do you want me to try again, or leave it?"
				})
				r.Log(fmt.Sprintf("*** %s parked: the vault conflicted twice at step %d", task.ID, step))
				r.Say(task, "I could not write to the vault: it changed underneath me twice, "+
					"so I have left it exactly as the vault has it and stopped.\n\n"+
					"Folders I was writing: "+strings.Join(vaultDirs, ", "), nil, "ask")
				r.Knock(task, "The vault changed underneath "+task.ID+" twice, so it stopped without writing. "+
					"Folders: "+strings.Join(vaultDirs, ", "))
				return
			default:
				r.fail(task, "vault-write", "could not write the vault: "+err.Error())
				return
			}
		}

		// Work it found that belongs to somebody else.
		if notes := r.handOver(dir, task, agent); len(notes) > 0 {
			history = append(history, notes...)
		}

		// Faults it found in the harness itself.
		if notes := r.takeFindings(dir, task, agent); len(notes) > 0 {
			history = append(history, notes...)
		}

		// Questions it put to a colleague. Into history rather than its working
		// copy: a colleague's answer is something it was told, not a file it
		// produced, and the difference matters to whoever reads the job later.
		if notes := r.askAround(dir, task, agent); len(notes) > 0 {
			history = append(history, notes...)
		}

		// Groups it called in. The job stays its own throughout, which is the whole
		// difference between this and a handoff.
		if notes := r.callGroups(dir, task, agent); len(notes) > 0 {
			history = append(history, notes...)
		}

		// A workflow decides what happens next; a free-text brief lets the
		// agent decide. Both end up in the same three outcomes.
		if wf != nil && wstep != nil {
			out := wf.AdvanceWithCap(wstep.ID, task.Round, workflow.StepReport{
				State: res.State, Summary: res.Summary, Asking: res.Asking, Why: res.Why,
				Satisfied: strings.Contains(strings.ToUpper(res.Summary), "SATISFIED"),
			}, live.MaxRounds)
			task.Round = out.Round
			_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
				t.Round = out.Round
				if out.NextStep != "" {
					t.Step = out.NextStep
				}
			})
			switch {
			case out.Failed != "":
				r.fail(task, "agent-failed", out.Failed)
				return
			case out.Ask != "" && task.SkipGates:
				// Told to stop asking for this job: record what it would have
				// asked, and carry on. Deliberate, per job, never a default.
				r.Log(fmt.Sprintf("    %s gate skipped: %s", task.ID, truncateLine(out.Ask, 90)))
				_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
					t.Details += "\n\n[gate skipped] " + out.Ask
				})
				task.Step = out.NextStep
				continue
			case out.Ask != "":
				_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
					t.Status = store.StatusAsking
					t.Asking = out.Ask
				})
				diff, _ := r.Workspace.SinceStart(dir)
				r.Log(fmt.Sprintf("*** ASKING %s at step %s: %s", task.ID, wstep.ID, out.Ask))
				// Through the same helper as every other question, though a
				// workflow's ask offers no choices and so still draws yes-or-no.
				// One place asks: the bug this is guarding against is a second
				// place that says "ask" and forgets what a question carries.
				r.putTheQuestion(task, out.Ask, nil, false, diff)
				return
			case out.Done:
				_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
					t.Status = store.StatusDone
					t.SetNote("agent-done", res.Summary)
				})
				r.Log(fmt.Sprintf("*** DONE %s after %d step(s)", task.ID, step))
				finished := r.withDrafts(task.ID, res.Summary)
				r.Say(task, "Finished. "+finished, append(r.Workspace.FilesIn(dir, sha),
					deskFiles(desk, deskWas)...), "done")
				r.Knock(task, "finished: "+finished)
				return
			}
			task.Step = out.NextStep
			continue
		}

		switch res.State {
		case StateDone:
			// A job on a codebase is not finished because the agent says so.
			// The repository's own check decides, run by the harness, and a red
			// one sends the agent back to work with the output in front of it
			// rather than parking a broken change as done.
			//
			// This is the whole of "stop at green": nothing merges, nothing
			// deploys, and the agent never learns to call red finished.
			if done, again := r.proveOrSendBack(task, dir, res, step); !done {
				if again {
					history = append(history, "the check failed and you were sent back to it")
					continue
				}
				return
			}
			_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
				t.Status = store.StatusDone
				// "finished", not "max-steps-done". The old name was the name of a
				// different ending: running out of steps is the max-steps failure at
				// the bottom of this loop. So every clean finish carried the name of a
				// failure it had not had, and Sentry's nightly watch wore it
				// twenty-two times running.
				t.SetNote("finished", res.Summary)
			})
			r.Log(fmt.Sprintf("*** DONE %s after %d step(s)", task.ID, step))
			finished := r.withDrafts(task.ID, res.Summary)
			r.Say(task, "Finished. "+finished, append(r.Workspace.FilesIn(dir, sha),
				deskFiles(desk, deskWas)...), "done")
			r.Knock(task, "finished: "+finished)
			return

		case StateAsk:
			attached := writeAttachments(dir, res.Attach)
			_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
				t.Status = store.StatusAsking
				t.Asking = res.Asking
				// The choices belong to the question, so they are kept on the
				// task and not only on the line that announced it. The job
				// panel reads the task, and used to scrape the options back out
				// of the prose - which found them only when they happened to be
				// numbered.
				t.Options, t.PickMany = res.Options, res.PickMany
				// And whether the answer is words rather than a tap, from the
				// only place that knows: the agent that asked. Without it the
				// surface has to guess from the absence of options, and guessed
				// wrong for every question whose answer was a sentence.
				t.WantsWords = res.WantsWords
				t.Attach = attached
				// The reference this job was approved under wins. An agent
				// naming the same finding its own way records a decision that
				// answers nothing anybody approved.
				t.Decides = firstNonBlank(t.About, res.Decides)
				t.AskedAt = time.Now().Format("2006-01-02T15:04:05")
			})
			diff, _ := r.Workspace.SinceStart(dir)
			r.Log(fmt.Sprintf("*** ASKING %s: %s", task.ID, res.Asking))
			r.putTheQuestion(task, res.Asking, res.Options, res.PickMany, diff)
			// Parked, not held: the agent takes its next job unless told to wait.
			if live.WaitAtGate {
				r.Log(fmt.Sprintf("    %s holds %s (wait-at-gate is on)", agent.ID, task.ID))
			}
			return

		case StateBlocked:
			r.fail(task, "agent-blocked", res.Why)
			return
		}
	}

	r.fail(task, "max-steps", fmt.Sprintf("gave up after %d steps without finishing", live.MaxSteps))
}

// recordUsage tallies what the step cost and knocks if a budget threshold was
// crossed. A warning fires once per threshold per period, not on every step
// after it - a bar that shouts constantly stops being read.
func (r *Runner) recordUsage(task store.Task, agentID string, step int, out Result) {
	if r.Usage == nil {
		return
	}
	e := out.Usage
	e.Agent, e.Task, e.Step = agentID, task.ID, step
	if warning := r.Usage.Record(e); warning != "" {
		r.Log("!!! " + warning)
		r.Knock(task, warning)
	}
}

// readDirsFor turns granted connections of the form "dir:PATH" into folders the
// agent may read. Anything else is not a folder and is ignored.
func (r *Runner) readDirsFor(agent store.Agent) []string {
	return readDirs(r.Registry, agent)
}

// Equip gives a brain what an agent has been granted: the folders it may read,
// the servers it may reach, and the tools it may use.
//
// It exists because there are two places an agent thinks - a job, and the chat -
// and only the job was doing this. In chat an agent had a bare brain: no granted
// folder, no connection, no web search. Asked to read a file it had been given, it
// said it could only see its own working directory and was telling the truth,
// while the grant sat there in the registry looking correct. A capability that
// works in one and not the other is worse than one that does not exist, because
// nothing about the grant says which.
//
// The returned func must be called when the thinking is done: the MCP config it
// writes holds real credentials.
func Equip(brain Brain, reg *registry.Registry, agent store.Agent,
	extraDirs []string, log func(string)) (Brain, func()) {
	return equip(brain, reg, agent, extraDirs, log, false)
}

// EquipForTalk is Equip minus anything gated: a conversation may look things up
// and may not act. See registry.MCPForTalk.
func EquipForTalk(brain Brain, reg *registry.Registry, agent store.Agent,
	extraDirs []string, log func(string)) (Brain, func()) {
	return equip(brain, reg, agent, extraDirs, log, true)
}

func equip(brain Brain, reg *registry.Registry, agent store.Agent,
	extraDirs []string, log func(string), talking bool) (Brain, func()) {
	cleanup := func() {}
	if log == nil {
		log = func(string) {}
	}
	if extra := reg.ToolsFor(agent); len(extra) > 0 {
		if scoped, ok := brain.(interface{ WithTools([]string) Brain }); ok {
			brain = scoped.WithTools(extra)
			log(fmt.Sprintf("    %s may also use: %s", agent.ID, strings.Join(extra, ", ")))
		}
	}
	if scoped, ok := brain.(interface{ WithReadDirs([]string) Brain }); ok {
		dirs := append(readDirs(reg, agent), extraDirs...)
		if len(dirs) > 0 {
			brain = scoped.WithReadDirs(dirs)
			log(fmt.Sprintf("    %s may also read: %s", agent.ID, strings.Join(dirs, ", ")))
		}
	}
	servers := reg.MCPFor(agent)
	if talking {
		servers = reg.MCPForTalk(agent)
	}
	if len(servers) > 0 {
		if path, done, err := writeMCPConfig(servers); err == nil {
			cleanup = done
			if scoped, ok := brain.(interface {
				WithMCP(string, []string) Brain
			}); ok {
				names := keys(servers)
				brain = scoped.WithMCP(path, names)
				log(fmt.Sprintf("    %s may reach: %s", agent.ID, strings.Join(names, ", ")))
			}
		} else {
			log("!!! could not prepare connections: " + err.Error())
		}
	}
	if missing := reg.MissingCredentials(agent); len(missing) > 0 {
		log(fmt.Sprintf("!!! %s is granted %s but the credential does not resolve — "+
			"it will run without them", agent.ID, strings.Join(missing, ", ")))
	}
	return brain, cleanup
}

// saidSince is what has been said to this agent since its brief was written.
// Empty when nothing has, and empty when there is no reader wired - a job that
// cannot see the conversation is worse than one that knows it cannot.
func (r *Runner) saidSince(agentID string, task store.Task) []string {
	if r.SaidSince == nil {
		return nil
	}
	return r.SaidSince(agentID, task.Created)
}

// deskFiles is what changed in the agent's own folder while a step ran.
//
// FilesIn only sees the job's working copy, because that is a git repo and the
// desk is not. So anything an agent keeps - the thing most worth showing, since
// it outlives the job - was invisible: Tasker wrote a reply-format note it had
// been asked for and the person never saw it. Compared by name and mtime, which
// is enough to notice a file being written and cheap enough to do every step.
func deskFiles(dir string, before map[string]int64) []string {
	if dir == "" {
		return nil
	}
	var out []string
	for name, mod := range deskSnapshot(dir) {
		if was, seen := before[name]; !seen || was != mod {
			out = append(out, "agent:"+name)
		}
	}
	sort.Strings(out)
	return out
}

func deskSnapshot(dir string) map[string]int64 {
	out := map[string]int64{}
	if dir == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out[e.Name()] = fi.ModTime().UnixNano()
		}
	}
	return out
}

// readDirs is the folders a granted capability points at, with ~ expanded.
func readDirs(reg *registry.Registry, agent store.Agent) []string {
	var out []string
	for _, id := range reg.CredentialsForIDs(agent) {
		cap := reg.Find(id)
		if cap == nil {
			continue
		}
		if path, ok := cap.FolderFor(agent.Project); ok {
			out = append(out, expandHome(path))
		}
	}
	return out
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return h + p[1:]
		}
	}
	return p
}

// currentStep says where a job is in its recipe, if it has one.
func (r *Runner) currentStep(task store.Task) (*workflow.Workflow, *workflow.Step) {
	if task.Workflow == "" || r.LoadWorkflows == nil {
		return nil, nil
	}
	wf := r.LoadWorkflows()[task.Workflow]
	if wf == nil {
		r.Log(fmt.Sprintf("!!! %s names workflow %q, which is not loaded - "+
			"the job will run from its brief instead", task.ID, task.Workflow))
		return nil, nil
	}
	if task.Step == "" {
		return wf, wf.First()
	}
	return wf, wf.Step(task.Step)
}

// writeMCPConfig puts the granted servers where claude can read them.
//
// NOT inside the job folder. The job folder is a git repo and the runner
// commits it after every step, so a config written there is committed - and
// this file holds resolved credentials in plaintext. It goes to a private temp
// directory instead, mode 600, removed when the step ends.
func writeMCPConfig(servers map[string]registry.MCPServer) (string, func(), error) {
	cfg := map[string]any{"mcpServers": servers}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return "", func() {}, err
	}
	dir, err := os.MkdirTemp("", "knockbot-mcp-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(path, blob, 0o600); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}

func keys(m map[string]registry.MCPServer) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// stopped means a person intervened while a step was running.
func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func stopped(status string) bool {
	return status == store.StatusCancelled || status == store.StatusPaused
}

func truncateLine(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// filesIn is what is in the working copy now.
func filesIn(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, e.Name())
	}
	return out
}

// changed wakes the viewer. Cheap and frequent on purpose: the point of the
// viewer is that a long step does not look like a stalled one.
func (r *Runner) changed() {
	if r.OnChange != nil {
		r.OnChange()
	}
}

func (r *Runner) commit(dir, msg string) {
	if _, err := r.Workspace.Snapshot(dir, msg); err != nil {
		r.Log("    could not commit: " + err.Error())
	}
}

// budgetWording is the one sentence a budget kill is allowed to end with. It
// lives here rather than at the site that raises it because four different
// causes were ruled out by reading the note, and a note that varies by which
// line wrote it cannot be ruled out by anybody.
func budgetWording(budget time.Duration) string {
	tail := "What is left needs breaking up, or a tool that does it in fewer calls."
	if budget > 0 {
		return fmt.Sprintf("two steps in a row ran past %s. %s", budget, tail)
	}
	return "two steps in a row ran past their time budget. " + tail
}

// classify is the funnel. Whoever writes the raw ErrStepTimeout sentinel -
// today the step loop, tomorrow anything that wraps a brain - gets the budget
// code and the budget wording, without that caller having to know it should.
// Catching it here and not at the call sites is deliberate: the sites move on
// every refresh, and this does not.
func classify(code, why string) (string, string) {
	if strings.Contains(why, ErrStepTimeout.Error()) {
		return "budget", budgetWording(0)
	}
	return code, why
}

func (r *Runner) fail(task store.Task, code, why string) {
	code, why = classify(code, why)
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
		t.Status = store.StatusFailed
		t.SetNote(code, why)
	})
	r.Log(fmt.Sprintf("!!! FAILED %s (%s): %s", task.ID, code, why))
	r.Say(task, "I had to stop: "+why, nil, "failed")
	r.Knock(task, "stopped: "+why)
}

// failStep ends a job from inside the step loop. It commits what the step left
// on disk before it writes the note, so a failure never throws away work that
// exists - fail itself cannot do this because it is not given the directory.
func (r *Runner) failStep(task store.Task, dir string, step int, code, why string) {
	r.commit(dir, fmt.Sprintf("%s step %d (%s)", task.ID, step, code))
	r.fail(task, code, why)
}

func (r *Runner) park(task store.Task, code, why string) {
	code, why = classify(code, why)
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
		t.Status = store.StatusPaused
		t.SetNote(code, why)
	})
}

// outOfCredit parks everything at once. All agents share one subscription, so
// when it runs out they all stop - saying so once is better than each job
// failing separately with a different-looking error.
func (r *Runner) outOfCredit(task store.Task) {
	r.mu.Lock()
	already := r.paused
	r.paused = true
	r.mu.Unlock()

	n := r.Store.ParkAll("out of credit")
	_ = pauseForCredit(r.StateDir)
	if !already {
		r.Log(fmt.Sprintf("!!! OUT OF CREDIT - %d task(s) parked. Resume with: knockbot resume", n))
		r.Knock(task, fmt.Sprintf("Out of Claude credit. %d task(s) parked; nothing was lost.", n))
	}
}

// Unpause clears the out-of-credit flag and puts parked work back on the lists.
func (r *Runner) Unpause() int {
	r.mu.Lock()
	r.paused = false
	r.mu.Unlock()
	_ = writePause(r.StateDir, pauseState{})
	return r.Store.Resume()
}

// proveOrSendBack is what stands between an agent saying it is finished and a
// job on a codebase actually being finished.
//
// An ordinary job has nothing to prove and passes straight through. A job in a
// repository runs that repository's registered check - here, in the harness,
// never by the agent, which is why an agent working on code still needs no
// shell. Green and it is handed over. Red and the agent goes back to work with
// the output in front of it, because "it failed" is the least useful thing to
// be told.
//
// Returns (finished, tryAgain): finished is whether the job may now end, and
// tryAgain whether the step loop should carry on.
func (r *Runner) proveOrSendBack(task store.Task, dir string, res Step, step int) (bool, bool) {
	if task.Repo == "" || r.Repos == nil {
		return true, false
	}
	work, ok := r.Repos(task.Repo)
	if !ok {
		r.fail(task, "repo-gone", "this job works in "+task.Repo+
			", and no repo by that name is registered any more")
		return false, false
	}
	// Everything it wrote, committed before the check runs. A check that reads
	// the working copy is reading what is on disk either way; committing first
	// means the branch handed over is the thing that was proved.
	_, _ = r.Workspace.Snapshot(dir, fmt.Sprintf("%s step %d: %s", task.ID, step, res.Summary))

	r.Log(fmt.Sprintf("    %s proving against %s: %s", task.ID, work.Name, work.Check))
	r.Say(task, "Checking it against "+work.Name+"'s own tests before I call it done.", nil, "step")
	green, out := r.Workspace.Prove(dir, work.Check, r.proveTimeout())
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) { t.Proved, t.Green = out, green })

	if green {
		r.Log(fmt.Sprintf("*** %s is green against %s", task.ID, work.Name))
		r.handOff(task, dir, work)
		return true, false
	}

	// Red. Once, not for ever: an agent that cannot get a suite green in a few
	// goes is not going to on the fifth, and the bill is real.
	r.Log(fmt.Sprintf("!!! %s failed %s's check", task.ID, work.Name))
	if task.Round >= 2 {
		asking := "I could not get this green after three tries, so I have stopped " +
			"rather than keep spending on it.\n\nThe branch is `" + task.Branch +
			"`.\n\nThe last failure:\n\n```\n" + out + "\n```"
		options := []string{"Leave the branch and stop", "Throw the change away"}
		_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
			t.Status, t.Asking, t.Options = store.StatusAsking, asking, options
			t.AskedAt = time.Now().Format("2006-01-02T15:04:05")
		})
		// Through putTheQuestion, like every other question this runner asks.
		//
		// It said this one with r.Say, which carries no options - so the choices
		// were written onto the task, where the job panel found them, and never
		// onto the line, where the conversation needed them. The chat fell back to
		// "Yes, go ahead / No, stop it" under a question whose real answers were
		// "leave the branch" and "throw it away": one of those buttons means
		// nothing here and the other stops the job outright.
		//
		// This is the fault the whole day began with, written again by me the same
		// afternoon I fixed it, in new code, three lines from a helper that exists
		// to prevent it. One function asks; nothing else says "ask".
		r.putTheQuestion(task, asking, options, false, "")
		r.Knock(task, "could not get "+work.Name+" green: "+task.Branch)
		return false, false
	}
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) { t.Round++ })
	r.Say(task, "Not green yet. Going back to it.", nil, "step")
	r.deliverFailure(dir, work.Check, out)
	return false, true
}

// deliverFailure puts the check's output where the next step will read it.
// In the scratch folder rather than the prompt alone: a suite prints more than
// fits comfortably in a prompt, and a file can be read the parts of.
func (r *Runner) deliverFailure(dir, check, out string) {
	body := "# The check did not pass\n\nThis ran from the top of your working copy:\n\n" +
		"```\n" + check + "\n```\n\nand said:\n\n```\n" + out + "\n```\n\n" +
		"Fix what it is actually complaining about. Do not change the check to make " +
		"it pass, and do not work around a test rather than the thing the test found.\n"
	_ = os.WriteFile(filepath.Join(dir, ".knockbot", "CHECK-FAILED.md"), []byte(body), 0o644)
}

func (r *Runner) proveTimeout() time.Duration {
	if r.ProveTimeout > 0 {
		return r.ProveTimeout
	}
	return 15 * time.Minute
}

// handOff leaves a proven change where somebody can pick it up.
//
// This is the end of the road for an agent, on purpose. It has written the
// change and the repository's own check has passed on it; what happens next -
// reading the diff, merging, deploying - belongs to a person. The one thing
// that would make that convenient to skip is the one thing not built.
//
// It also cannot restart the harness it lives inside: the restart kills its own
// process, so it would die mid-sentence and never report. That is a fact about
// the shape of the thing, not a rule that could be relaxed.
func (r *Runner) handOff(task store.Task, dir string, work repo.Repo) {
	if work.Push == "" {
		r.Say(task, "It is green, but "+work.Name+" has nowhere registered to hand a "+
			"branch to, so the work is only in my own working copy. The branch here is `"+
			task.Branch+"`.", nil, "step")
		return
	}
	sha, err := r.Workspace.HandOff(dir, work.Push, task.Branch)
	if err != nil {
		r.Log("!!! " + task.ID + " could not hand over: " + err.Error())
		r.Say(task, "It is green, but I could not hand the branch over: "+err.Error(), nil, "step")
		return
	}
	stat, _ := r.Workspace.DiffAgainst(dir, work.BaseOr())
	// What it says it did not check is the part worth reading, so it goes in
	// the conversation rather than sitting in a file in a folder nobody opens.
	note, _ := os.ReadFile(filepath.Join(dir, ".knockbot", "HANDOFF.md"))
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
		t.HandedOff = task.Branch + " @ " + sha
	})
	r.Log(fmt.Sprintf("*** %s handed over %s @ %s", task.ID, task.Branch, sha))
	r.Say(task, "Green, and handed over.\n\n"+
		"**Branch** `"+task.Branch+"` at `"+sha+"`, pushed to "+work.Push+".\n\n"+
		"```\n"+stat+"\n```\n\n"+
		"I have not merged it and I have not deployed anything — that part is yours. "+
		"To look at it:\n\n```\ngit fetch "+work.Push+" "+task.Branch+
		"\ngit diff "+work.BaseOr()+"..."+task.Branch+"\n```"+
		orBlank(strings.TrimSpace(string(note)), "\n\n---\n\n"), nil, "step")
}

// orBlank puts a separator in front of something only when there is something.
func orBlank(s, sep string) string {
	if s == "" {
		return ""
	}
	return sep + s
}

func firstNonBlank(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// knockCap is how much of a command's output goes into the knock. Telegram's
// 4096 less room for the header and for the notice saying what was cut.
//
// It is not the last word on length, and must not be read as one: escaping in
// the telegram layer expands & to five bytes and </> to four, so a body that
// fits here can still be over that layer's own limit. telegram.Knock.Format is
// the authority - it cuts the body again if it has to, and absorbs the count
// this notice declared so the total stays honest. This cap is the one that
// decides what is worth sending at all; that one decides what will fit.
const knockCap = 3500

// runCommandTask does the work itself, with no model in the path.
//
// Its output is the message, unchanged. That is the whole point: a model asked
// to reproduce a fixed string paraphrases it, which three jobs proved, so the
// text that must arrive exactly is written by something that cannot rewrite it.
func (r *Runner) runCommandTask(task store.Task) {
	place, err := probe.Parse(task.Place)
	if err != nil && task.Place != "" {
		r.finishCommand(task, store.StatusFailed, "command-place",
			"could not run "+task.Title+": "+task.Place+" is not a place I can reach ("+err.Error()+")")
		return
	}

	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) { t.Status = store.StatusRunning })
	r.Log(fmt.Sprintf("*** COMMAND %s: %s", task.ID, task.Command))

	probeRunner := r.Probe
	if probeRunner == nil {
		// Only reached in a test: main.go always sets Probe, with the service's
		// own ssh config dir. A probe.Runner with no ConfigDir would write
		// known_hosts into whatever directory the process happens to be in, so
		// the fallback refuses a remote place rather than littering one.
		if place.Host != "" {
			r.finishCommand(task, store.StatusFailed, "command-unreachable",
				"could not run "+task.Title+": no ssh configuration to reach "+
					place.Host+" with")
			return
		}
		probeRunner = probe.Runner{Timeout: 30 * time.Minute}
	}

	// The exit code is carried out in the output, the way the gate does it, so
	// one read gets both and a non-zero exit is never mistaken for a transport
	// failure by the layer underneath. A place with a path runs the command
	// there, the same way gate.go's own "command" check does with cd - a
	// relative script path in the command is relative to the place, not to
	// wherever the service happens to be running. A task with no place (or no
	// path in its place) runs wherever the service already is.
	inner := "( " + task.Command + " )"
	if place.Path != "" {
		// A place that does not exist is not a failed command, and must not
		// read like one: a plain "cd X && ..." lets the failing cd supply the
		// exit code, so a mistyped path reported as "failed (exit 1)" - which
		// says the script is broken when the folder is simply not there. The
		// cd answers for itself, with a code no ordinary script returns.
		// The marker, not the exit code, is what says the folder was missing.
		// A code alone cannot: a command that returns the same number of its
		// own accord would be reported as a missing folder, and a command with
		// no place at all could return it too. Only the wrapper writes this.
		//
		// The subshell matters: exit inside it ends the subshell, so the echo
		// below still runs and the command itself is never reached.
		inner = "( cd " + quotePlacePath(place.Path) + " 2>/dev/null || " +
			"{ echo " + shQuote(noSuchPlaceMark) + "; exit 97; }; " + inner + " )"
	}
	wrapped := inner + `; echo "__exit=$?"`
	// context.Background(), deliberately, where the sibling r.work(ctx, t) gets
	// the dispatch context: shutdown does not cancel a command that has started.
	//
	// The side effect is already happening somewhere we do not control - a
	// script part way through posting to a live calendar. Cancelling it means
	// killing ssh mid-post and leaving the far end half done with nobody able
	// to say how far it got. Letting it finish means the worst case is the
	// process being killed under it, and recover() then reports it as
	// could-not-run on the next start rather than running it again. The probe's
	// own 30-minute timeout is the only bound, and that is the intended one.
	// RunSplit, not Run: stdout is the message and stderr is not part of it.
	// The first user of this prints the human message on stdout and its JSON
	// result on stderr, so a combined read would send the client's group a
	// JSON blob welded to the message, every successful run.
	out, errOut, err := probeRunner.RunSplit(context.Background(), place, wrapped)
	if err != nil {
		// Could not run is not a failed command. Conflating them reads as
		// "your script is broken" when the machine was simply down.
		r.finishCommand(task, store.StatusFailed, "command-unreachable",
			"could not run "+task.Title+": "+err.Error())
		return
	}

	code := "1"
	if i := strings.LastIndex(out, "__exit="); i >= 0 {
		code = strings.TrimSpace(out[i+len("__exit="):])
		out = out[:i]
	}
	// Trailing newlines only. TrimSpace would eat leading whitespace, and
	// leading whitespace is part of what the command printed.
	out = strings.TrimRight(out, "\n")

	if place.Path != "" && strings.Contains(out, noSuchPlaceMark) {
		r.finishCommand(task, store.StatusFailed, "command-place",
			"could not run "+task.Title+": there is no folder "+place.Path)
		return
	}

	if code != "0" {
		// The failure path is the one place stderr belongs in the message: a
		// failed command that says nothing useful is worse than a noisy one,
		// and whatever it complained about went to stderr.
		body := "failed: " + task.Title + " (exit " + code + ")"
		if tail := lastLines(firstNonEmptyOf(errOut, out), 20); tail != "" {
			body += "\n\n" + tail
		}
		r.finishCommand(task, store.StatusFailed, "command-exit", body)
		return
	}

	// A quiet success is not news. Nothing to say, so nothing is said. What
	// went to stderr on a successful run is not news either - it is the
	// script's own working, not the message.
	if strings.TrimSpace(out) == "" {
		r.finishCommand(task, store.StatusDone, "command-quiet", "")
		return
	}
	r.finishCommand(task, store.StatusDone, "command-done", out)
}

// noSuchPlaceMark is what the wrapper prints when the place itself is not
// there, so it can be told apart from anything the command returned. A marker
// rather than a reserved exit code: a code can be returned by the command too,
// and was - a command that exited 97 of its own accord was reported as a
// missing folder, and a command with no place at all reported a folder with no
// name. Only the wrapper ever writes this, and only when it had a path to try.
const noSuchPlaceMark = "__knockbot_no_such_place"

func firstNonEmptyOf(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// finishCommand writes the outcome once and knocks once. An empty body knocks
// nothing at all rather than sending a header with no message under it.
func (r *Runner) finishCommand(task store.Task, status, code, body string) {
	cut := ""
	if len(body) > knockCap {
		// The notice says the output is in the job's log, so it has to be:
		// a command task has no workspace by design, SetNote keeps 200
		// characters, and the knocker only ever logs what it was given. The
		// full text is written here, before anything is cut off it, and this
		// is the only copy of it that exists.
		r.Log(fmt.Sprintf("*** COMMAND %s full output (%d bytes):\n%s",
			task.ID, len(body), body))
		trimmed := trimToValidUTF8(body, knockCap)
		// Bytes dropped, and it says bytes: it has always counted bytes while
		// calling them characters, which is only the same number for ASCII -
		// and the multi-byte case is the one the cut exists to protect.
		cut = cutNotice(len(body) - len(trimmed))
		body = trimmed
	}
	note := body
	if note == "" {
		note = "ran, said nothing"
	}
	_ = r.Store.UpdateTask(task.ID, func(t *store.Task) {
		t.Status = status
		t.SetNote(code, firstLineOf(note))
	})
	r.Log(fmt.Sprintf("*** COMMAND %s %s", task.ID, status))
	if body != "" {
		r.Knock(task, body+cut)
	}
}

// ReplyTo is where every typed reply lands, whichever channel it arrived on -
// Telegram is the only caller today. It is the single funnel: a tapped answer
// button and a typed line both end up here, so there is exactly one place
// that decides what a reply means.
//
// A finished command task has no question standing to answer - it never asked
// one, it only knocked. This is the whole reason a command task keeps its id
// (knocker.go's Format: a knock without one "is one nobody can answer"). A
// reply to it is new work, and it belongs to the same agent, because a
// command routine cannot think and this is how it hands something that needs
// thinking back to one that can. newJobID is set only on this path.
//
// Every other reply - a live question on a waiting or asking job - still goes
// to the store's own Answer, unchanged: that settles the question and records
// whatever decision it names.
func (r *Runner) ReplyTo(id, by, text string) (newJobID string, d store.Decision, decided bool, err error) {
	if parent, ok := r.Store.Task(id); ok && parent.Command != "" && store.Finished(parent.Status) {
		brief := fmt.Sprintf("Answering the knock from %s (%s).\n\n%s",
			parent.ID, parent.Title, text)
		newTask, aerr := r.Store.AddTask(store.Task{
			Agent: parent.Agent, Project: parent.Project,
			Title:   "Reply: " + parent.Title,
			Details: brief,
			Source:  "reply to " + parent.ID,
		})
		if aerr != nil {
			r.Log(fmt.Sprintf("!!! could not start a job from a reply to %s: %v", parent.ID, aerr))
			return "", store.Decision{}, false, aerr
		}
		if dir, werr := r.Workspace.Job(newTask.Project, newTask.ID, brief); werr == nil {
			_ = r.Store.SetTaskWorkspace(newTask.ID, dir)
		}
		r.Log(fmt.Sprintf("*** REPLY %s -> %s", parent.ID, newTask.ID))
		return newTask.ID, store.Decision{}, false, nil
	}
	d, decided, err = r.Store.Answer(id, text, by)
	return "", d, decided, err
}

// cutNotice declares a cut: bytes, counted from the original, and named as
// bytes because that is what was counted.
//
// The same wording as telegram.CutNotice, duplicated rather than imported: the
// runner reaches a person through the Knock seam precisely so it does not
// depend on the channel. The shape is the contract - the telegram layer
// recognises a notice of this shape and absorbs its count when it has to cut
// further, so the two caps add up instead of each understating the loss.
// TestTheTwoCutNoticesAreTheSameShape holds them together.
func cutNotice(dropped int) string {
	return fmt.Sprintf("\n\n(%d more bytes, in the job's log)", dropped)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if len(line) > 200 {
		line = trimToValidUTF8(line, 199) + "…"
	}
	return line
}

// trimToValidUTF8 cuts s to at most n bytes, backing off byte by byte until
// the cut no longer splits a multi-byte rune. A byte-index slice that lands
// mid-rune leaves a dangling byte that json.Marshal silently turns into
// U+FFFD on the wire - invisible here, wrong in the Telegram message.
func trimToValidUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.ValidString(s[:cut]) {
		cut--
	}
	return s[:cut]
}

// shQuote quotes a word for a remote or local shell. The same recipe
// internal/gate uses, duplicated because gate's is unexported.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// quotePlacePath quotes a place's path for cd, keeping a leading ~ where the
// shell can expand it - the same recipe internal/gate uses for a check.
func quotePlacePath(p string) string {
	if strings.HasPrefix(p, "~/") {
		return "~/" + shQuote(p[2:])
	}
	if p == "~" {
		return "~"
	}
	return shQuote(p)
}

// withDrafts is the finishing message: the summary, and under it every email the
// job drafted, skipped or escalated, with links. The same text goes to the desk
// and to Telegram, so the two cannot report a job differently.
func (r *Runner) withDrafts(taskID, summary string) string {
	if rep := r.unreportedDrafts(taskID); rep != "" {
		return summary + "\n\n" + rep
	}
	return summary
}

// unreportedDrafts renders the emails not shown yet and marks them shown.
func (r *Runner) unreportedDrafts(taskID string) string {
	t, ok := r.Store.Task(taskID)
	if !ok || t.DraftsReported >= len(t.Drafts) {
		return ""
	}
	rep := drafts.Report(t.DraftsFolder, t.Drafts[t.DraftsReported:])
	_ = r.Store.UpdateTask(taskID, func(x *store.Task) { x.DraftsReported = len(x.Drafts) })
	return rep
}

// keepRight makes a step's changes to how its agent works, and corrects a summary
// that claims one which did not land.
func (r *Runner) keepRight(agent store.Agent, may Amendable, res Step) []string {
	var notes []string
	landed := map[string]bool{}
	if len(res.Amend) > 0 {
		if r.Amend == nil {
			return []string{"Correction from KnockBot: the changes this step asked to " +
				"make to how it works were not made. This harness cannot make them from a job."}
		}
		notes, landed = r.Amend(agent, res.Amend)
	}
	return append(notes, Unmade(res.Summary, may, landed)...)
}

func keepRightPrompt(may Amendable) string {
	return prompt.KeepRight(may.Routines, may.Workflows, may.Skills)
}
