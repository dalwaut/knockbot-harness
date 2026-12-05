package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/drafts"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/usage"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// fakeBrain plays a scripted sequence of steps, writing the step file the way a
// real agent is told to. It never spends money and never needs a network.
type fakeBrain struct {
	steps   []Step
	cost    float64
	err     error
	calls   int
	prompts []string
}

func (f *fakeBrain) Step(_ context.Context, dir, prompt string) (Result, error) {
	f.prompts = append(f.prompts, prompt)
	if f.err != nil {
		return Result{}, f.err
	}
	if f.calls >= len(f.steps) {
		return Result{}, nil // writes nothing - the runner must notice
	}
	s := f.steps[f.calls]
	f.calls++
	_ = os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755)
	b, _ := json.Marshal(s)
	_ = os.WriteFile(filepath.Join(dir, stepFile), b, 0o644)
	// A real agent also does work; write something so there is a diff.
	_ = os.WriteFile(filepath.Join(dir, "work.md"), []byte(s.Summary+"\n"), 0o644)
	return Result{Output: "ok", Usage: usage.Entry{CostUSD: f.cost, InTok: 100, OutTok: 50}}, nil
}

func harness(t *testing.T, brain Brain) (*Runner, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	// A fresh install has no agents, so the jobs here need one of their own.
	if err := st.ReplaceAgents([]store.Agent{{ID: "ledger", Name: "Ledger",
		Job:      "Bookkeeping and invoice chasing",
		Operates: "Reconcile against the bank export. Flag anything unmatched. Never send an email without approval.",
		Project:  "boxwood",
		Grants:   []string{"bank-export", "reconcile-invoices", "draft-email", "gmail"}}}); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Open(filepath.Join(dir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{
		Store: st, Registry: reg,
		Workspace: workspace.New(filepath.Join(dir, "workspaces")),
		Brain:     brain,
		StateDir:  dir,
		Settings:  Settings{Poll: 10 * time.Millisecond},
		Log:       func(string) {},
	})
	return r, st
}

func task(t *testing.T, st *store.Store) store.Task {
	t.Helper()
	task, err := st.AddTask(store.Task{Agent: "ledger", Project: "boxwood",
		Title: "Chase invoices", Details: "Drafts only."})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestAJobRunsAsStepsAndFinishes(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateContinue, Summary: "read the bank export"},
		{State: StateContinue, Summary: "matched 9 of 11"},
		{State: StateDone, Summary: "two unmatched, drafts written"},
	}}
	r, st := harness(t, brain)
	tk := task(t, st)

	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusDone {
		t.Errorf("status = %q, want done (note: %q)", got.Status, got.Note)
	}
	if got.Steps != 3 {
		t.Errorf("steps = %d, want 3", got.Steps)
	}
	// Each step is committed, so a reboot resumes rather than restarts.
	hist, _ := r.Workspace.History(got.Workspace)
	for _, want := range []string{"step 1", "step 2", "step 3", "Job " + tk.ID + " opened"} {
		if !contains(hist, want) {
			t.Errorf("history missing %q:\n%s", want, hist)
		}
	}
}

func TestEachStepSeesWhatCameBefore(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateContinue, Summary: "first thing"},
		{State: StateDone, Summary: "second thing"},
	}}
	r, st := harness(t, brain)
	r.work(context.Background(), task(t, st))

	if len(brain.prompts) != 2 {
		t.Fatalf("expected 2 prompts, got %d", len(brain.prompts))
	}
	if contains(brain.prompts[0], "first thing") {
		t.Error("step 1 was told about work it had not done yet")
	}
	if !contains(brain.prompts[1], "first thing") {
		t.Error("step 2 was not told what step 1 did")
	}
	// The agent's own limits travel with every step.
	if !contains(brain.prompts[0], "Never send an email without approval") {
		t.Error("the agent's operating limits were not in the prompt")
	}
}

func TestAskParksTheJobWithTheQuestion(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateAsk, Summary: "drafted a reply", Asking: "Send this to the customer?"},
	}}
	r, st := harness(t, brain)
	var knocked string
	r.Knock = func(_ store.Task, m string) { knocked = m }
	tk := task(t, st)

	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusAsking {
		t.Errorf("status = %q, want %q", got.Status, store.StatusAsking)
	}
	if got.Asking != "Send this to the customer?" {
		t.Errorf("the question was not kept: %q", got.Asking)
	}
	if !contains(knocked, "Send this to the customer?") {
		t.Errorf("the knock did not carry the question: %q", knocked)
	}
	// The gate is shown a real diff, not a description.
	if !contains(knocked, "work.md") {
		t.Errorf("the knock did not carry the diff: %q", knocked)
	}
}

func TestOutOfCreditParksEverythingAndSaysSoOnce(t *testing.T) {
	r, st := harness(t, &fakeBrain{err: ErrOutOfCredit})
	knocks := 0
	r.Knock = func(store.Task, string) { knocks++ }
	tk := task(t, st)
	other, _ := st.AddTask(store.Task{Agent: "inbox", Project: "boxwood", Title: "Triage"})

	r.work(context.Background(), tk)

	for _, id := range []string{tk.ID, other.ID} {
		got, _ := find(st, id)
		if got.Status != store.StatusPaused {
			t.Errorf("%s = %q, want paused", id, got.Status)
		}
	}
	if knocks != 1 {
		t.Errorf("knocked %d times, want exactly 1 - one subscription, one message", knocks)
	}
	if !r.isPaused() {
		t.Error("the runner did not stop dispatching")
	}
	if n := r.Unpause(); n != 2 {
		t.Errorf("resume put back %d, want 2", n)
	}
}

// A step that writes no result has not happened. Treating a silent step as
// success is how a job "completes" having done nothing.
func TestAStepWithNoResultFails(t *testing.T) {
	r, st := harness(t, &fakeBrain{steps: nil})
	tk := task(t, st)
	r.work(context.Background(), tk)
	got, _ := find(st, tk.ID)
	if got.Status != store.StatusFailed {
		t.Errorf("status = %q, want failed", got.Status)
	}
	if !contains(got.Note, "step.json") {
		t.Errorf("the reason should name the missing file: %q", got.Note)
	}
}

func TestARunawayJobIsStopped(t *testing.T) {
	forever := make([]Step, 100)
	for i := range forever {
		forever[i] = Step{State: StateContinue, Summary: "still going"}
	}
	r, st := harness(t, &fakeBrain{steps: forever})
	r.Settings.MaxSteps = 5
	tk := task(t, st)
	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusFailed || !contains(got.Note, "gave up") {
		t.Errorf("a runaway was not stopped: %q / %q", got.Status, got.Note)
	}
}

// One job at a time per agent. The check and the write happen under one lock,
// which is what makes a claim a claim.
func TestAnAgentTakesOneJobAtATime(t *testing.T) {
	_, st := harness(t, &fakeBrain{})
	a := task(t, st)
	b := task(t, st)

	if !st.Claim(a.ID) {
		t.Fatal("first claim failed")
	}
	if st.Claim(b.ID) {
		t.Error("the same agent claimed a second job while busy")
	}
	if st.Claim(a.ID) {
		t.Error("an already-claimed job was claimed twice")
	}
	if got := st.Claimable(); len(got) != 0 {
		t.Errorf("a busy agent still offered work: %v", got)
	}
}

func find(st *store.Store, id string) (store.Task, bool) {
	for _, t := range st.Snapshot().Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return store.Task{}, false
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (len(needle) == 0 ||
		indexOf(haystack, needle) >= 0)
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

// Stopping a job while a step is running has to take effect. The step itself
// finishes - it is a subprocess with work half done - but nothing starts after.
func TestAJobStoppedMidStepDoesNotCarryOn(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateContinue, Summary: "first"},
		{State: StateContinue, Summary: "second"},
		{State: StateDone, Summary: "third"},
	}}
	r, st := harness(t, brain)
	tk := task(t, st)

	// Cancel as soon as the first step has run.
	go func() {
		for {
			if got, _ := find(st, tk.ID); got.Steps >= 1 {
				_ = st.UpdateTask(tk.ID, func(x *store.Task) {
					x.Status = store.StatusCancelled
				})
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()

	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusCancelled {
		t.Errorf("status = %q, want cancelled — the stop was overwritten", got.Status)
	}
	if brain.calls > 2 {
		t.Errorf("ran %d steps after being cancelled", brain.calls)
	}
}

// Pausing an agent parks the job it is working on, rather than only stopping
// the next one - "pause" that leaves something running is not a pause.
func TestPausingAnAgentParksItsRunningJob(t *testing.T) {
	_, st := harness(t, &fakeBrain{})
	tk := task(t, st)
	if !st.Claim(tk.ID) {
		t.Fatal("claim failed")
	}
	if err := st.PauseAgent("ledger", true); err != nil {
		t.Fatal(err)
	}
	got, _ := find(st, tk.ID)
	if got.Status != store.StatusPaused {
		t.Errorf("running job is %q after pausing its agent, want paused", got.Status)
	}
}

// A job marked running when the process died is nobody's job: the runner will
// not claim it, and nothing else clears the flag, so it sits there for ever
// looking busy. Restarting the service has to put it back on the list.
func TestAJobLeftRunningIsPutBack(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	job := task(t, st)
	if err := st.UpdateTask(job.ID, func(u *store.Task) { u.Status = store.StatusRunning }); err != nil {
		t.Fatal(err)
	}
	r.recover()
	got, _ := st.Task(job.ID)
	if got.Status != store.StatusWaiting {
		t.Fatalf("left as %q; a job nobody is working must go back on the list", got.Status)
	}
}

// ...but a job that has finished, failed or been closed is not restarted by a
// reboot. Recovery is for work that was interrupted, not for everything.
func TestRecoveryLeavesFinishedWorkAlone(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	job := task(t, st)
	if err := st.UpdateTask(job.ID, func(u *store.Task) { u.Status = store.StatusDone }); err != nil {
		t.Fatal(err)
	}
	r.recover()
	got, _ := st.Task(job.ID)
	if got.Status != store.StatusDone {
		t.Fatalf("a finished job came back as %q", got.Status)
	}
}

// A drafting bot reports every email it touched, with links, in the message that
// says it finished - which is what reaches both the desk and Telegram. Drafts are
// gathered across steps, because a job drafts over several of them.
func TestAFinishedJobListsTheDraftsItMade(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateContinue, Summary: "drafted two", DraftsFolder: "https://mail.example/#drafts",
			Drafts: []drafts.Draft{
				{To: "Marsha", Decision: "drafted", Why: "renewal due", Link: "https://mail.example/a"},
				{To: "Shady Pines", Decision: "skipped", Why: "vendor", Link: "https://mail.example/b"}}},
		{State: StateDone, Summary: "chases done",
			Drafts: []drafts.Draft{{To: "Lou", Decision: "drafted", Why: "new enquiry", Link: "https://mail.example/c"}}},
	}}
	r, st := harness(t, brain)
	var knocked string
	r.Knock = func(_ store.Task, m string) { knocked = m }
	var said string
	r.Say = func(_ store.Task, text string, _ []string, kind string) {
		if kind == "done" {
			said = text
		}
	}
	r.work(context.Background(), task(t, st))

	for _, surface := range []struct{ name, text string }{{"knock", knocked}, {"desk", said}} {
		for _, want := range []string{"chases done", "open the drafts](https://mail.example/#drafts)",
			"**Marsha**", "**Shady Pines**", "**Lou**", "[email](https://mail.example/c)"} {
			if !contains(surface.text, want) {
				t.Errorf("%s is missing %q:\n%s", surface.name, want, surface.text)
			}
		}
	}
}

func TestEveryStepIsToldHowToReportDrafts(t *testing.T) {
	brain := &fakeBrain{steps: []Step{{State: StateDone, Summary: "x"}}}
	r, st := harness(t, brain)
	r.work(context.Background(), task(t, st))
	if !contains(brain.prompts[0], `"drafts_folder"`) || !contains(brain.prompts[0], "skipped ones too") {
		t.Error("the step prompt does not ask for the drafts report")
	}
}

// adman's chases end in a question - approve and send this draft? - not in a
// finish, so a report kept for the finishing message reached nobody at the moment
// of the decision, and the chases it skipped were invisible. The report goes with
// the question, and what it said is not said again when the job finishes.
func TestDraftsAreReportedWithTheQuestionAndNotTwice(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateAsk, Summary: "drafted Marsha", Asking: "Approve and send?",
			Options: []string{"Approve and send", "Do not send"},
			DraftsFolder: "https://mail.example/#drafts",
			Drafts: []drafts.Draft{
				{To: "Marsha", Decision: "drafted", Why: "renewal due", Link: "https://mail.example/a"},
				{To: "Shady Pines", Decision: "skipped", Why: "vendor", Link: "https://mail.example/b"}}},
	}}
	r, st := harness(t, brain)
	var knocks []string
	r.Knock = func(_ store.Task, m string) { knocks = append(knocks, m) }
	var lines []string
	r.Say = func(_ store.Task, text string, _ []string, kind string) { lines = append(lines, kind+": "+text) }
	tk := task(t, st)
	r.work(context.Background(), tk)

	if len(knocks) == 0 || !contains(knocks[len(knocks)-1], "Approve and send?") ||
		!contains(knocks[len(knocks)-1], "[email](https://mail.example/b)") ||
		!contains(knocks[len(knocks)-1], "open the drafts](https://mail.example/#drafts)") {
		t.Errorf("the question's knock does not carry the drafts:\n%v", knocks)
	}
	desk := strings.Join(lines, "\n")
	if !contains(desk, "**Shady Pines** - skipped: vendor") {
		t.Errorf("the desk did not get the drafts with the question:\n%s", desk)
	}

	// Answered, and finished with nothing new: the finishing message must not
	// repeat the list.
	got, _ := find(st, tk.ID)
	if got.DraftsReported != 2 {
		t.Fatalf("DraftsReported = %d, want 2", got.DraftsReported)
	}
	if fin := r.withDrafts(tk.ID, "sent it"); fin != "sent it" {
		t.Errorf("finished message repeated drafts already reported:\n%s", fin)
	}
}
