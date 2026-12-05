package runner

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

func TestADueRoutineBecomesARealJob(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book

	rt, err := book.Add(routine.Routine{Agent: "ledger", Project: "boxwood",
		Title: "Morning briefing", Details: "Yesterday's numbers.",
		Schedule: "every day at 08:00"})
	if err != nil {
		t.Fatal(err)
	}
	// Bring its slot forward rather than reaching into the struct: the book
	// reloads from disk, so an in-memory poke would be discarded.
	if err := book.RunNow(rt.ID); err != nil {
		t.Fatal(err)
	}

	r.fireDueRoutines()

	tasks := st.Snapshot().Tasks
	if len(tasks) != 1 {
		t.Fatalf("expected one job, got %d", len(tasks))
	}
	got := tasks[0]
	if got.Title != "Morning briefing" || got.Agent != "ledger" {
		t.Errorf("wrong job: %+v", got)
	}
	if got.Source != "routine "+rt.ID {
		t.Errorf("the job does not say where it came from: %q", got.Source)
	}
	if got.Status != store.StatusWaiting {
		t.Errorf("routine job should land as waiting, got %q", got.Status)
	}
	if got.Workspace == "" {
		t.Error("routine job got no working copy")
	}

	// A second tick must not fire it again.
	r.fireDueRoutines()
	if n := len(st.Snapshot().Tasks); n != 1 {
		t.Errorf("routine fired twice: %d jobs", n)
	}
}

// Anything loaded once at service start goes stale. This was the fourth time
// that bit: a workflow added after the service started was invisible, so the
// job silently ran from its free-text brief instead - and looked like it worked.
func TestWorkflowsAreReReadNotCachedAtStartup(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	calls := 0
	r.LoadWorkflows = func() map[string]*workflow.Workflow {
		calls++
		return map[string]*workflow.Workflow{}
	}
	task, _ := st.AddTask(store.Task{Agent: "ledger", Project: "bb",
		Title: "x", Workflow: "added-later"})

	r.currentStep(task)
	r.currentStep(task)
	if calls < 2 {
		t.Errorf("workflows were loaded %d time(s) for two lookups - they are cached", calls)
	}
}

// A routine whose check says there is nothing to do starts no job, and says so.
func TestAGatedRoutineWithNoWorkStartsNothing(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	book, err := routine.Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Routines = book
	rt, err := book.Add(routine.Routine{Agent: "ledger", Project: "p", Title: "look",
		Schedule: "every day at 08:00", Check: &routine.Check{Kind: "not-empty", Place: "/tmp"}})
	if err != nil {
		t.Fatal(err)
	}
	asked := make(chan struct{}, 1)
	r.Gate = func(ctx context.Context, c routine.Check, prev string) (routine.Verdict, error) {
		asked <- struct{}{}
		return routine.Verdict{Why: "nothing in /tmp"}, nil
	}
	_ = book.RunNow(rt.ID)
	r.fireDueRoutines()
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the check was never asked")
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(st.Snapshot().Tasks); n != 0 {
		t.Fatalf("%d job(s) started for a routine with nothing to do", n)
	}
	got := book.All()[0]
	if got.LastVerdict != "nothing in /tmp" || got.Skipped != 1 {
		t.Fatalf("the skip was not recorded: %+v", got)
	}
}
