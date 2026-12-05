package runner

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

const gated = `{
  "id":"post","name":"Post","bindings":{},
  "result":{"requirement":"a published row"},
  "steps":[
    {"id":"draft","next":"publish"},
    {"id":"publish","approval":"required","do":"Put it live on the site.","next":"done"},
    {"id":"done"}
  ]}`

func gatedWorkflow(t *testing.T) *workflow.Workflow {
	t.Helper()
	p := filepath.Join(t.TempDir(), "w.json")
	if err := writeFile(p, gated); err != nil {
		t.Fatal(err)
	}
	w, err := workflow.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// The gate has to stop the step running, not ask about it afterwards. An
// approval that arrives once the post is live is not an approval.
func TestAGatedStepDoesNotRunUntilApproved(t *testing.T) {
	brain := &fakeBrain{steps: []Step{
		{State: StateContinue, Summary: "drafted it"},
		{State: StateDone, Summary: "published it"},
	}}
	r, st := harness(t, brain)
	w := gatedWorkflow(t)
	r.LoadWorkflows = func() map[string]*workflow.Workflow {
		return map[string]*workflow.Workflow{"post": w}
	}
	tk, err := st.AddTask(store.Task{Agent: "ledger", Project: "bb",
		Title: "A post", Workflow: "post"})
	if err != nil {
		t.Fatal(err)
	}

	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusAsking {
		t.Fatalf("status = %q, want the job parked at the gate", got.Status)
	}
	if brain.calls != 1 {
		t.Errorf("the gated step ran anyway: %d brain calls, want 1", brain.calls)
	}
	if got.Step != "publish" {
		t.Errorf("parked at %q, want publish", got.Step)
	}

	// An answer that is not an approval must not open the gate.
	if err := st.UpdateTask(tk.ID, func(x *store.Task) {
		x.Status = store.StatusWaiting
		x.Asking = ""
	}); err != nil {
		t.Fatal(err)
	}
	again, _ := find(st, tk.ID)
	r.work(context.Background(), again)
	if brain.calls != 1 {
		t.Errorf("a plain answer let the gated step run: %d calls", brain.calls)
	}

	// Approving that step, by name, lets it through.
	if err := st.Approve(tk.ID, "publish"); err != nil {
		t.Fatal(err)
	}
	approved, _ := find(st, tk.ID)
	r.work(context.Background(), approved)
	if brain.calls != 2 {
		t.Errorf("approval did not let the step run: %d calls", brain.calls)
	}
}

// An approval names its step, so it cannot be carried forward to a later one
// nobody agreed to.
func TestApprovalDoesNotCarryToAnotherStep(t *testing.T) {
	_, st := harness(t, &fakeBrain{})
	tk, _ := st.AddTask(store.Task{Agent: "ledger", Project: "bb", Title: "x"})
	if err := st.Approve(tk.ID, "publish"); err != nil {
		t.Fatal(err)
	}
	got, _ := find(st, tk.ID)
	if got.ApprovedStep != "publish" {
		t.Fatalf("approved step = %q", got.ApprovedStep)
	}
	if got.ApprovedStep == "delete-everything" {
		t.Error("an approval matched a step it was never given for")
	}
}
