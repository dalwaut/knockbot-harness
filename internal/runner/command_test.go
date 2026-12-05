package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// A command survives the round trip through routines.json. An in-memory-only
// field would work in every test here and be empty on the first real restart.
func TestARoutineRemembersItsCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routines.json")
	book, err := routine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Add(routine.Routine{
		Agent: "scout", Project: "vela", Title: "Event search",
		Schedule: "every day at 09:00",
		Command:  "vela-scout daily", Place: "ops@homeserver:/home/ops/vela-scout",
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := routine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.All()
	if len(got) != 1 {
		t.Fatalf("expected one routine, got %d", len(got))
	}
	if got[0].Command != "vela-scout daily" {
		t.Errorf("command lost: %q", got[0].Command)
	}
	if got[0].Place != "ops@homeserver:/home/ops/vela-scout" {
		t.Errorf("place lost: %q", got[0].Place)
	}
}

// The task is where the runner looks, so it has to carry them too.
//
// This is a real disk round trip, despite there being no second Open: the
// store's Snapshot calls refresh, which re-reads the file. An in-memory-only
// field would fail here.
func TestATaskRemembersItsCommand(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	made, err := st.AddTask(store.Task{
		Agent: "scout", Project: "vela", Title: "Event search",
		Command: "vela-scout daily", Place: "ops@homeserver:/home/ops/vela-scout",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range st.Snapshot().Tasks {
		if got.ID != made.ID {
			continue
		}
		if got.Command != "vela-scout daily" || got.Place == "" {
			t.Errorf("task lost its command: %+v", got)
		}
		return
	}
	t.Fatal("task not found")
}

// A due command routine turns into a task that carries the command, the
// place, the agent and where it came from - the same shape a briefed
// routine's task has, minus the brief. (The never-calls-the-model guarantee
// belongs to Task 5, where dispatch() runs against the branch that earns it.)
func TestACommandRoutineMakesACommandTaskAndNeverBriefsIt(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book

	rt, err := book.Add(routine.Routine{
		Agent: "scout", Project: "vela", Title: "Event search",
		Schedule: "every day at 09:00",
		Command:  "echo hello", Place: "/tmp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.RunNow(rt.ID); err != nil {
		t.Fatal(err)
	}

	r.fireDueRoutines()

	tasks := st.Snapshot().Tasks
	if len(tasks) != 1 {
		t.Fatalf("expected one job, got %d", len(tasks))
	}
	got := tasks[0]
	if got.Command != "echo hello" {
		t.Errorf("the task did not get the command: %q", got.Command)
	}
	if got.Place != "/tmp" {
		t.Errorf("the task did not get the place: %q", got.Place)
	}
	if got.Agent != "scout" {
		t.Errorf("a routine's job always belongs to its agent, got %q", got.Agent)
	}
	if got.Source != "routine "+rt.ID {
		t.Errorf("the job does not say where it came from: %q", got.Source)
	}
}

// Two mechanisms now decide whether work happens: the gate, and the command
// itself. A command that runs anyway when the check said no is the bug this
// exists to prevent.
func TestAGatedCommandRoutineDoesNotRunWhenTheCheckSaysNo(t *testing.T) {
	brain := &fakeBrain{}
	r, st := harness(t, brain)
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book

	marker := filepath.Join(t.TempDir(), "it-ran")
	rt, err := book.Add(routine.Routine{
		Agent: "scout", Project: "vela", Title: "Event decisions",
		Schedule: "every day at 08:00",
		Command:  "touch " + marker, Place: "/tmp",
		Check: &routine.Check{Kind: "command", Place: "/tmp", Command: "false"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.RunNow(rt.ID); err != nil {
		t.Fatal(err)
	}

	asked := false
	r.Gate = func(ctx context.Context, c routine.Check, prev string) (routine.Verdict, error) {
		asked = true
		return routine.Verdict{Why: "nothing decided since 08:00"}, nil
	}

	r.fireDueRoutines()
	waitForQuiet(t)

	if !asked {
		t.Fatal("the gate was never asked")
	}
	if n := len(st.Snapshot().Tasks); n != 0 {
		t.Errorf("%d task(s) created for a routine with nothing to do", n)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the command ran even though the check said no")
	}
}

func TestAGatedCommandRoutineRunsAndCarriesTheReason(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book

	rt, err := book.Add(routine.Routine{
		Agent: "scout", Project: "vela", Title: "Event decisions",
		Schedule: "every day at 08:00", Command: "echo done", Place: "/tmp",
		Check: &routine.Check{Kind: "command", Place: "/tmp", Command: "true"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.RunNow(rt.ID); err != nil {
		t.Fatal(err)
	}
	r.Gate = func(ctx context.Context, c routine.Check, prev string) (routine.Verdict, error) {
		return routine.Verdict{Work: true, Why: "4 approvals, 9 denials waiting"}, nil
	}

	r.fireDueRoutines()
	waitForQuiet(t)

	tasks := st.Snapshot().Tasks
	if len(tasks) != 1 {
		t.Fatalf("expected one task, got %d", len(tasks))
	}
	if !strings.Contains(tasks[0].Details, "4 approvals, 9 denials waiting") {
		t.Errorf("the check's reason did not reach the task: %q", tasks[0].Details)
	}
}

// gatedRoutine runs off the dispatch loop, so a test has to let it land.
func waitForQuiet(t *testing.T) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
}

// Output is the message. Not a summary of it, not a rewrite of it.
func TestOutputIsTheKnockByteForByte(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked []string
	r.Knock = func(task store.Task, message string) { knocked = append(knocked, message) }

	body := "Vela events: 3 posted, 1 held back.\n\nPosted: Harbor Lights Celebration 2026\nhttps://vela.example/event/harbor-lights"
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "printf '%s' " + shquote(body), Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if len(knocked) != 1 {
		t.Fatalf("expected one knock, got %d", len(knocked))
	}
	if knocked[0] != body {
		t.Errorf("the knock was altered.\nwant: %q\ngot:  %q", body, knocked[0])
	}
	if got := statusOf(t, st, task.ID); got != store.StatusDone {
		t.Errorf("status %q, want done", got)
	}
}

// Review Focus 1. A quiet success is not news.
func TestASilentSuccessKnocksNothing(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	knocks := 0
	r.Knock = func(task store.Task, message string) { knocks++ }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event search", Command: "true", Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocks != 0 {
		t.Errorf("a silent success sent %d message(s)", knocks)
	}
	if got := statusOf(t, st, task.ID); got != store.StatusDone {
		t.Errorf("status %q, want done", got)
	}
}

func TestANonZeroExitFailsTheTaskAndNamesTheCode(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "echo 'the sheet is unreachable' >&2; exit 3",
		Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if got := statusOf(t, st, task.ID); got != store.StatusFailed {
		t.Errorf("status %q, want failed", got)
	}
	if !strings.Contains(knocked, "exit 3") {
		t.Errorf("the knock does not name the exit code: %q", knocked)
	}
	if !strings.Contains(knocked, "the sheet is unreachable") {
		t.Errorf("the knock does not carry what it said: %q", knocked)
	}
}

// Review Focus 2. Could-not-run is not the same as failed, and must not read
// like it: one means fix your script, the other means the server is down.
func TestAPlaceThatCannotBeReachedSaysSo(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }
	r.Probe = stubProbe{err: errors.New("ssh: connect to host homeserver port 22: No route to host")}

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event search", Command: "vela-scout daily",
		Place: "ops@homeserver:/home/ops/vela-scout"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if got := statusOf(t, st, task.ID); got != store.StatusFailed {
		t.Errorf("status %q, want failed", got)
	}
	if !strings.Contains(knocked, "could not run") {
		t.Errorf("an unreachable place should say it could not run: %q", knocked)
	}
	if strings.Contains(knocked, "exit ") {
		t.Errorf("an unreachable place has no exit code to report: %q", knocked)
	}
}

// Review Focus 3. Scout's knock is URLs and plain text. Escaping happens in
// the telegram layer and must not be pre-empted here.
func TestMarkupInOutputIsNotTouched(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	body := "posted <b>3</b> & held 1 <draft>"
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "printf '%s' " + shquote(body), Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocked != body {
		t.Errorf("markup was altered.\nwant: %q\ngot:  %q", body, knocked)
	}
}

// The notice names a place the output has to actually be. A command task has
// no workspace by design, SetNote keeps 200 characters, and the knocker only
// ever logs what it was handed - so unless finishCommand writes the full text
// to the log before cutting it, "in the job's log" is a sentence pointing at
// nothing and the rest of the output is gone for good.
func TestOutputOverTheCapIsCutAndSaysSo(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }
	var logged []string
	r.Log = func(line string) { logged = append(logged, line) }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event search", Command: "printf 'x%.0s' $(seq 1 5000)", Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if len(knocked) > 3700 {
		t.Errorf("knock is %d bytes, over the cap plus its notice", len(knocked))
	}
	// Bytes, and it says bytes: it has always counted bytes while calling them
	// characters, which is only the same number for ASCII.
	if !strings.Contains(knocked, "1500 more bytes") {
		t.Errorf("the cut is not declared: %q", knocked[max(0, len(knocked)-120):])
	}
	if strings.Contains(knocked, "more characters") {
		t.Errorf("the notice still counts bytes and calls them characters: %q",
			knocked[max(0, len(knocked)-120):])
	}
	full := strings.Repeat("x", 5000)
	if !strings.Contains(strings.Join(logged, "\n"), full) {
		t.Error("the untruncated output is nowhere in the job's log — the notice " +
			"names a place the rest of the output does not exist")
	}
}

// A body under the cap is not logged twice: the knocker logs every knock as it
// goes out, and the full-output line is only there for what will not fit.
func TestOutputUnderTheCapIsNotLoggedTwice(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	r.Knock = func(store.Task, string) {}
	var logged []string
	r.Log = func(line string) { logged = append(logged, line) }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event search", Command: "echo 17 waiting", Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if strings.Contains(strings.Join(logged, "\n"), "full output") {
		t.Error("output that fits was logged as though it had been cut")
	}
}

// The runner and the telegram layer each cut, and each declares the cut in the
// same shape on purpose: the outer one recognises the inner one's notice and
// adds to its count rather than replacing it. Two notices that do not know
// about each other is how 1500 dropped bytes get reported as 300.
func TestTheTwoCutNoticesAreTheSameShape(t *testing.T) {
	mine := cutNotice(1500)
	if mine != telegram.CutNotice(1500) {
		t.Fatalf("the runner writes %q and the telegram layer writes %q",
			mine, telegram.CutNotice(1500))
	}
	k := telegram.Knock{TaskID: "t0091", Agent: "Scout", Title: "Event search",
		Body: strings.Repeat("&", 3500) + mine, Verbatim: true}
	got := k.Format()
	if !strings.Contains(got, "in the job's log)") {
		t.Fatalf("the telegram layer dropped the notice: %q", got[max(0, len(got)-160):])
	}
	if strings.Contains(got, "(1500 more bytes") {
		t.Error("the telegram layer cut further and still reported only the " +
			"runner's 1500 bytes")
	}
}

// A relative path inside the command (a script checked out under the place)
// must resolve against the place, not against wherever the service happens
// to be running.
func TestCommandRunsInThePlacesDirectory(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	dir := t.TempDir()
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Where am I", Command: "pwd", Place: dir})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocked != dir {
		t.Errorf("command ran in %q, want %q", knocked, dir)
	}
	if got := statusOf(t, st, task.ID); got != store.StatusDone {
		t.Errorf("status %q, want done", got)
	}
}

// A task with no place at all still has to run - wherever the service
// already is - rather than fail for lack of somewhere to cd to.
func TestCommandWithNoPlaceStillRuns(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "No place", Command: "echo still ran"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocked != "still ran" {
		t.Errorf("knocked %q, want %q", knocked, "still ran")
	}
	if got := statusOf(t, st, task.ID); got != store.StatusDone {
		t.Errorf("status %q, want done", got)
	}
}

// The 3500-byte cap must not split a multi-byte rune. Cutting mid-rune leaves
// a dangling byte that Telegram's JSON encoding silently turns into U+FFFD -
// invisible in a test built only from single-byte 'x', so this one is built
// so the cap lands inside a two-byte character.
func TestOutputOverTheCapDoesNotSplitARune(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	// knockCap (3500) lands one byte into the first "é": 3499 ASCII bytes,
	// then a run of two-byte runes past the cap.
	body := strings.Repeat("x", 3499) + strings.Repeat("é", 300)
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event search", Command: "printf '%s' " + shquote(body), Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if !utf8.ValidString(knocked) {
		t.Fatalf("knock is not valid UTF-8: %q", knocked)
	}
	if strings.ContainsRune(knocked, utf8.RuneError) {
		t.Errorf("knock contains a replacement character: %q", knocked)
	}
	if !strings.Contains(knocked, "more bytes") {
		t.Errorf("the cut is not declared: %q", knocked[max(0, len(knocked)-120):])
	}
}

// End to end through the real dispatch path: a due command routine runs
// without anyone calling runCommandTask by hand.
func TestTheLoopRunsACommandTaskWithoutAModel(t *testing.T) {
	// A brain with no scripted steps never increments its own calls counter
	// (fakeBrain.Step only counts a call it can answer from f.steps), so an
	// empty fakeBrain would make the brain.calls assertion below pass whether
	// or not the model was actually reached. Giving it one scripted step
	// means a call that does reach brain.Step is visible.
	brain := &fakeBrain{steps: []Step{{State: StateDone, Summary: "should never run"}}}
	r, st := harness(t, brain)
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	// The harness's store only seeds ledger, inbox and analytics. Without a
	// real "scout" agent, work() would fail the task on the agent lookup
	// before brain.Step was ever reached, and brain.calls == 0 would pass
	// for the wrong reason. Register scout the same way the CLI does it
	// (agentAdd in cmd/knockbot/cap.go): read the snapshot, append, replace.
	snap := st.Snapshot()
	snap.Agents = append(snap.Agents, store.Agent{
		ID: "scout", Name: "Scout", Job: "Event search", Project: "vela",
	})
	if err := st.ReplaceAgents(snap.Agents); err != nil {
		t.Fatal(err)
	}

	rt, err := book.Add(routine.Routine{
		Agent: "scout", Project: "vela", Title: "Event search",
		Schedule: "every day at 09:00", Command: "echo 17 waiting", Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.RunNow(rt.ID); err != nil {
		t.Fatal(err)
	}

	r.fireDueRoutines()
	r.dispatch(context.Background())
	waitForQuiet(t)

	if brain.calls != 0 {
		t.Errorf("the model was called %d time(s) for a command task", brain.calls)
	}
	if knocked != "17 waiting" {
		t.Errorf("knock was %q", knocked)
	}
	if got := statusOf(t, st, st.Snapshot().Tasks[0].ID); got != store.StatusDone {
		t.Errorf("status %q, want done", got)
	}
}

// Review Focus 4. The global rule has no exception, and the CLI is where it
// would be broken first.
func TestACommandRoutineStillNeedsAnAgent(t *testing.T) {
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = book.Add(routine.Routine{
		Project: "vela", Title: "Event search", Schedule: "every day at 09:00",
		Command: "vela-scout daily", Place: "/tmp"})
	if err == nil {
		t.Fatal("a routine with no agent was accepted")
	}
	if !strings.Contains(err.Error(), "agent") {
		t.Errorf("the refusal should name the agent: %v", err)
	}
}

// A command task is finished by the time anyone reads its knock. A reply to
// it is a new piece of work, and that work needs a model: swapping an image
// is a judgement, not a command. ReplyTo is the same funnel a tapped answer
// button and a typed line both go through - see cmd/knockbot/telegram.go's
// tgAnswer, the only caller today.
func TestAReplyToACommandTaskStartsAThinkingJob(t *testing.T) {
	r, st := harness(t, &fakeBrain{})

	done, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
		Status: store.StatusDone})
	if err != nil {
		t.Fatal(err)
	}

	newJobID, _, _, err := r.ReplyTo(done.ID, "Dale (Telegram)",
		"use https://vela.test/better.jpg for the fish tournament")
	if err != nil {
		t.Fatal(err)
	}
	if newJobID == "" {
		t.Fatal("the reply started nothing")
	}

	made, ok := st.Task(newJobID)
	if !ok {
		t.Fatalf("the new job %s was never stored", newJobID)
	}
	if made.Command != "" {
		t.Errorf("the reply became another command task: %q", made.Command)
	}
	if made.Agent != "scout" {
		t.Errorf("the new job left its agent behind: %q", made.Agent)
	}
	if !strings.Contains(made.Details, "better.jpg") {
		t.Errorf("the reply text did not reach the brief: %q", made.Details)
	}
	if !strings.Contains(made.Source, done.ID) {
		t.Errorf("the new job does not name the knock it answers: %q", made.Source)
	}
	if made.Status != store.StatusWaiting {
		t.Errorf("status %q, want waiting", made.Status)
	}
}

// A reply to an ordinary job is an answer to its question, not a new job, and
// that must not change: this is what every other agent on the fleet depends on.
func TestAReplyToAnAskingJobStillAnswersIt(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	asking, err := st.AddTask(store.Task{Agent: "ledger", Project: "Boxwood",
		Title: "Chase invoices", Status: store.StatusAsking, Asking: "which one?"})
	if err != nil {
		t.Fatal(err)
	}

	newJobID, _, _, err := r.ReplyTo(asking.ID, "Dale (Telegram)", "the second one")
	if err != nil {
		t.Fatal(err)
	}
	if newJobID != "" {
		t.Errorf("a reply to a question started a job (%s), want none", newJobID)
	}

	if n := len(st.Snapshot().Tasks); n != 1 {
		t.Fatalf("a reply to a question created %d task(s), want 0 new", n-1)
	}
	got, ok := st.Task(asking.ID)
	if !ok {
		t.Fatal("the asking task vanished")
	}
	if got.Status != store.StatusWaiting {
		t.Errorf("status %q, want waiting - the question should have been settled", got.Status)
	}
	if got.Asking != "" {
		t.Errorf("the question is still standing: %q", got.Asking)
	}
}

func statusOf(t *testing.T, st *store.Store, id string) string {
	t.Helper()
	for _, task := range st.Snapshot().Tasks {
		if task.ID == id {
			return task.Status
		}
	}
	t.Fatalf("no task %s", id)
	return ""
}

func shquote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// stubProbe stands in for a machine that cannot be reached.
type stubProbe struct {
	out string
	err error
}

func (p stubProbe) RunSplit(ctx context.Context, place probe.Place, command string) (string, string, error) {
	return p.out, "", p.err
}

// A restart mid-command must not run the command again. recover() puts every
// running task back on the list, and a command task's Command survives the
// restart, so dispatch would re-run it - for the first user of this, a second
// run of posts to a client's live calendar. Nothing about "every completed
// step is committed to the working copy" applies: a command task has no steps
// and no working copy. Its result is unknown, so it is reported as
// could-not-run. A command whose result is unknown must be reported, never
// repeated.
func TestARestartMidCommandReportsItRatherThanRunningItAgain(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked []string
	r.Knock = func(task store.Task, message string) { knocked = append(knocked, message) }

	cmd, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
		Status: store.StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	r.recover()

	got, _ := st.Task(cmd.ID)
	if got.Status == store.StatusWaiting {
		t.Fatal("the command task went back on the list — dispatch will run the " +
			"command a second time")
	}
	if got.Status != store.StatusFailed {
		t.Errorf("status %q, want failed — an interrupted command's result is "+
			"unknown and has to be said so", got.Status)
	}
	if st.Claim(cmd.ID) {
		t.Error("the interrupted command task is claimable again")
	}
	if len(knocked) != 1 {
		t.Fatalf("expected one knock saying what happened, got %d", len(knocked))
	}
	// Could-not-run shaped, not failed-command shaped: nothing here says the
	// script is broken, because nobody knows whether it even started.
	if !strings.Contains(knocked[0], "could not run") {
		t.Errorf("the knock is not could-not-run shaped: %q", knocked[0])
	}
	if !strings.Contains(knocked[0], "not re-run") {
		t.Errorf("the knock does not say it was left alone: %q", knocked[0])
	}
	if strings.Contains(knocked[0], "exit ") {
		t.Errorf("an interrupted command has no exit code to report: %q", knocked[0])
	}
}

// And the ordinary path is unmoved: a model job left running is still put back
// on the list, because it has a working copy with every completed step in it.
// This is what every other agent on this fleet depends on.
func TestARestartStillPutsAnOrdinaryJobBackOnTheList(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	said := 0
	r.Say = func(store.Task, string, []string, string) { said++ }

	job, err := st.AddTask(store.Task{Agent: "ledger", Project: "Boxwood",
		Title: "Chase invoices", Status: store.StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	r.recover()

	got, _ := st.Task(job.ID)
	if got.Status != store.StatusWaiting {
		t.Errorf("status %q, want waiting", got.Status)
	}
	if said != 1 {
		t.Errorf("the job said %d things about being resumed, want 1", said)
	}
}

// stdout is the message. stderr is not part of it, and must not be welded into
// it: the first user of this prints the human message on stdout and its JSON
// result on stderr, so a combined read sends the client's group a JSON blob
// stuck to the end of every successful run.
func TestStderrIsNotWeldedIntoTheMessage(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	msg := "Vela events: 3 posted, 1 held back."
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Place: "/tmp",
		Command: "printf '%s' " + shquote(msg) +
			`; echo '{"posted":3,"held":1}' >&2`})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocked != msg {
		t.Errorf("the message is not what stdout said.\nwant: %q\ngot:  %q", msg, knocked)
	}
	if strings.Contains(knocked, "posted") && strings.Contains(knocked, "{") {
		t.Error("the JSON result printed on stderr reached the client's group")
	}
}

// The failure path is the one place stderr belongs in the message: a failed
// command that says nothing useful is worse than a noisy one.
func TestAFailedCommandStillCarriesWhatItComplainedAbout(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Place: "/tmp",
		Command: "echo 'the sheet is unreachable' >&2; exit 3"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if !strings.Contains(knocked, "exit 3") {
		t.Errorf("the knock does not name the exit code: %q", knocked)
	}
	if !strings.Contains(knocked, "the sheet is unreachable") {
		t.Errorf("the knock lost what the command said on stderr: %q", knocked)
	}
}

// Leading whitespace is part of what was printed. TrimSpace on the way out of
// the probe ate it; only trailing-newline trimming is allowed.
func TestLeadingWhitespaceInTheOutputSurvives(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	body := "   indented first line\nand a second"
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "printf '%s' " + shquote(body), Place: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if knocked != body {
		t.Errorf("leading whitespace was stripped.\nwant: %q\ngot:  %q", body, knocked)
	}
}

// A place whose path is not there is could-not-run, not a failed command: with
// a plain "cd X && ...", the failing cd supplies the exit code and a mistyped
// path reads as "failed (exit 1)" - which says the script is broken when the
// folder is simply not there.
func TestAPlaceThatIsNotThereSaysSoRatherThanFailingTheCommand(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	missing := filepath.Join(t.TempDir(), "not-here")
	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "echo never", Place: missing})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if got := statusOf(t, st, task.ID); got != store.StatusFailed {
		t.Errorf("status %q, want failed", got)
	}
	if !strings.Contains(knocked, "could not run") {
		t.Errorf("a missing folder should say it could not run: %q", knocked)
	}
	if strings.Contains(knocked, "exit ") {
		t.Errorf("a missing folder has no exit code to report: %q", knocked)
	}
	if !strings.Contains(knocked, missing) {
		t.Errorf("the knock does not name the folder: %q", knocked)
	}
}

// With no Probe configured there is no ssh config dir, and a probe.Runner
// without one writes known_hosts into whatever directory the process is in.
// A remote place is refused rather than littering one.
func TestWithNoProbeARemotePlaceIsRefusedRatherThanLittering(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	r.Probe = nil
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	task, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "vela-scout daily",
		Place: "ops@homeserver:/home/ops/vela-scout"})
	if err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(task)

	if !strings.Contains(knocked, "could not run") {
		t.Errorf("a remote place with no ssh config should say it could not run: %q", knocked)
	}
	if _, err := os.Stat(filepath.Join(wd, "known_hosts")); err == nil {
		t.Error("known_hosts was written into the working directory")
	}
}

// Belt and braces on the agent rule: whatever reaches startRoutine, it will
// not start a job for a routine with no agent. Such a job could run its
// command and then never knock - the side effect happens and the report does
// not, which is the worst shape available.
func TestStartRoutineRefusesARoutineWithNoAgent(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var said []string
	r.Log = func(line string) { said = append(said, line) }

	r.startRoutine(routine.Routine{ID: "r013", Project: "vela",
		Title: "Event search", Schedule: "every day at 09:00",
		Command: "vela-scout daily", Place: "/tmp"})

	if n := len(st.Snapshot().Tasks); n != 0 {
		t.Errorf("an agentless routine created %d job(s)", n)
	}
	if len(said) == 0 || !strings.Contains(strings.Join(said, "\n"), "no agent") {
		t.Errorf("the refusal was silent: %v", said)
	}
}

// 97 is the wrapper's sentinel, not the command's, and the wrapper only writes
// it when there was a path to cd to. Without that guard, a task with no place
// that happened to exit 97 reported "there is no folder " with nothing after
// it, and a command at a place that legitimately returns 97 was reported as a
// missing folder rather than as the failure it was.
func TestTheMissingFolderSentinelOnlyAppliesWhereThereWasAFolder(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var knocked string
	r.Knock = func(task store.Task, message string) { knocked = message }

	noPlace, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "exit 97"})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(noPlace)

	if strings.Contains(knocked, "there is no folder") {
		t.Errorf("a task with no place was reported as a missing folder: %q", knocked)
	}
	if !strings.Contains(knocked, "exit 97") {
		t.Errorf("the knock does not report the exit code the command returned: %q", knocked)
	}

	// And a command at a real place that returns 97 of its own accord is a
	// failed command, not a missing folder.
	atAPlace, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "exit 97", Place: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	r.runCommandTask(atAPlace)

	if !strings.Contains(knocked, "exit 97") {
		t.Errorf("a command that returned 97 from a folder that exists was not "+
			"reported as a failure: %q", knocked)
	}
}
