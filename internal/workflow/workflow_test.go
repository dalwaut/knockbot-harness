package workflow

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, body string) *Workflow {
	t.Helper()
	p := filepath.Join(t.TempDir(), "w.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

const sample = `{
  "id":"post","name":"Post","bindings":{"site":"boxwood"},
  "result":{"requirement":"a staged post"},
  "steps":[
    {"id":"gather","next":"shortlist"},
    {"id":"shortlist","checkpoint":true,"ask":"which one for {site}?","next":"draft"},
    {"id":"draft","next":"review"},
    {"id":"review","loop":{"show":"the draft","until":"ready","revise":"draft","max_rounds":3},"next":"stage"},
    {"id":"stage"}
  ]}`

// A workflow with a step pointing at nothing looks complete and stops halfway.
func TestValidateCatchesBrokenWiring(t *testing.T) {
	for _, bad := range []string{
		`{"id":"x","result":{"requirement":"r"},"steps":[{"id":"a","next":"nowhere"}]}`,
		`{"id":"x","result":{"requirement":"r"},"steps":[{"id":"a"},{"id":"a"}]}`,
		`{"id":"x","steps":[{"id":"a"}]}`,
		`{"id":"x","result":{"requirement":"r"},"steps":[{"id":"a","loop":{"revise":"a"}}]}`,
	} {
		p := filepath.Join(t.TempDir(), "w.json")
		_ = os.WriteFile(p, []byte(bad), 0o644)
		if _, err := Load(p); err == nil {
			t.Errorf("accepted a broken workflow: %s", bad)
		}
	}
}

func TestPlainStepsMoveOn(t *testing.T) {
	w := load(t, sample)
	if got := w.Advance("gather", 0, StepReport{State: "continue"}); got.NextStep != "shortlist" {
		t.Errorf("got %+v", got)
	}
}

// A checkpoint stops even when the agent thought it could carry on. Where a
// human decides is a property of the work, not of the agent's mood.
func TestCheckpointAlwaysStops(t *testing.T) {
	w := load(t, sample)
	got := w.Advance("shortlist", 0, StepReport{State: "continue"})
	if got.Ask == "" {
		t.Fatal("checkpoint did not stop")
	}
	if got.Ask != "which one for boxwood?" {
		t.Errorf("bindings were not filled in: %q", got.Ask)
	}
	if got.NextStep != "draft" {
		t.Errorf("after the answer it should go to draft, got %q", got.NextStep)
	}
}

// Measured on the first engine-driven run: the job parked at "shortlist" with
// step still set to "shortlist", so answering would have re-run the shortlist
// instead of drafting. Asking AT a checkpoint is the step succeeding.
func TestAnswerAtACheckpointMovesTheWorkOn(t *testing.T) {
	w := load(t, sample)
	got := w.Advance("shortlist", 0, StepReport{State: "ask", Asking: "which one?"})
	if got.NextStep != "draft" {
		t.Errorf("after answering a checkpoint the work should move on, got %q", got.NextStep)
	}
	if got.Ask != "which one?" {
		t.Errorf("the agent's own question should be kept: %q", got.Ask)
	}
	// A question raised mid-step resumes that step, or answering it skips work.
	mid := w.Advance("draft", 0, StepReport{State: "ask", Asking: "which tone?"})
	if mid.NextStep != "draft" {
		t.Errorf("a mid-step question should resume the step, got %q", mid.NextStep)
	}
}

func TestLoopCountsRoundsAndHasAWayOut(t *testing.T) {
	w := load(t, sample)

	first := w.Advance("review", 0, StepReport{State: "continue"})
	if first.Round != 1 || first.NextStep != "draft" {
		t.Errorf("round 1 should revise: %+v", first)
	}
	if first.Ask == "" || !contains(first.Ask, "Round 1 of 3") {
		t.Errorf("the round should be visible in what it asks: %q", first.Ask)
	}

	// Satisfied means leave the loop by the stated way out.
	if got := w.Advance("review", 2, StepReport{State: "continue", Satisfied: true}); got.NextStep != "stage" {
		t.Errorf("satisfied should leave the loop: %+v", got)
	}
}

// A loop with no cap runs until the money is gone.
// Measured on the selftest run: the agent said "ask" at the review step - the
// natural thing to do when showing work - and the round counter never moved,
// so max_rounds was never enforced. Showing the work and waiting IS the round.
func TestAskAtALoopStepCountsAsARound(t *testing.T) {
	w := load(t, sample)
	got := w.Advance("review", 0, StepReport{State: "ask", Asking: "round 1, ok?"})
	if got.Round != 1 {
		t.Errorf("round = %d, want 1 - the cap cannot work if rounds are not counted", got.Round)
	}
	if got.NextStep != "draft" {
		t.Errorf("the answer should land on the revise step, got %q", got.NextStep)
	}
	if !contains(got.Ask, "Round 1 of 3") || !contains(got.Ask, "round 1, ok?") {
		t.Errorf("should carry both the count and the agent's own words: %q", got.Ask)
	}
	// And the cap still bites when the agent keeps asking.
	if last := w.Advance("review", 3, StepReport{State: "ask", Asking: "again?"}); last.Failed == "" {
		t.Error("the cap was not enforced when the agent asked rather than continued")
	}
}

func TestLoopStopsAtTheCap(t *testing.T) {
	w := load(t, sample)
	got := w.Advance("review", 3, StepReport{State: "continue"})
	if got.Failed == "" {
		t.Errorf("the cap was not enforced: %+v", got)
	}
}

func TestBlockedFailsAndLastStepFinishes(t *testing.T) {
	w := load(t, sample)
	if got := w.Advance("draft", 0, StepReport{State: "blocked", Why: "no data"}); got.Failed != "no data" {
		t.Errorf("blocked not carried: %+v", got)
	}
	if got := w.Advance("stage", 0, StepReport{State: "continue"}); !got.Done {
		t.Errorf("the last step should finish the job: %+v", got)
	}
	// "done" mid-workflow means the STEP is done, not the work.
	if got := w.Advance("gather", 0, StepReport{State: "done"}); got.Done {
		t.Error("an agent said done at step one and was believed")
	}
}

func contains(h, n string) bool {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return true
		}
	}
	return false
}

// The cap has to be a choice, not an omission - but "no cap" is a legitimate
// choice when you are paying and know it.
func TestCapIsAChoiceNotAnOmission(t *testing.T) {
	missing := `{"id":"x","result":{"requirement":"r"},"steps":[
		{"id":"a","loop":{"revise":"a"}}]}`
	p := filepath.Join(t.TempDir(), "w.json")
	_ = os.WriteFile(p, []byte(missing), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("a loop with no max_rounds at all was accepted")
	}

	uncapped := `{"id":"x","result":{"requirement":"r"},"steps":[
		{"id":"a","loop":{"revise":"a","max_rounds":0}}]}`
	p2 := filepath.Join(t.TempDir(), "w.json")
	_ = os.WriteFile(p2, []byte(uncapped), 0o644)
	w, err := Load(p2)
	if err != nil {
		t.Fatalf("max_rounds 0 should be allowed as a deliberate choice: %v", err)
	}
	got := w.AdvanceWithCap("a", 99, StepReport{State: "ask", Asking: "again?"}, 0)
	if got.Failed != "" {
		t.Errorf("an uncapped loop stopped anyway: %+v", got)
	}
	if !contains(got.Ask, "Round 100.") || contains(got.Ask, " of ") {
		t.Errorf("with no cap it should count rounds without a total: %q", got.Ask)
	}
}

func TestSettingsOverrideTheWorkflowsCap(t *testing.T) {
	w := load(t, sample) // max_rounds 3
	if got := w.AdvanceWithCap("review", 4, StepReport{State: "continue"}, 10); got.Failed != "" {
		t.Errorf("a higher override should raise the cap: %+v", got)
	}
	if got := w.AdvanceWithCap("review", 99, StepReport{State: "continue"}, -1); got.Failed != "" {
		t.Errorf("-1 should remove the cap entirely: %+v", got)
	}
	if got := w.AdvanceWithCap("review", 1, StepReport{State: "continue"}, 1); got.Failed == "" {
		t.Error("a lower override should tighten the cap")
	}
}
