package workflow

import (
	"strings"
	"testing"
)

func recipe() *Workflow {
	return &Workflow{
		ID: "post", Name: "Post", Project: "vela",
		Result: Result{Requirement: "a post live"},
		Steps: []Step{
			{ID: "draft", Do: "write it", Report: "the draft", Next: "publish"},
			{ID: "publish", Do: "put it live", Approval: "required",
				Checkpoint: true, OnChanges: "draft"},
		},
	}
}

// A bot may change what a step does. That is the thing it is for: a recipe it runs
// every week and knows is wrong in one step.
func TestABotRewordsWhatAStepDoes(t *testing.T) {
	w := recipe()
	if err := w.Reword("draft", "write it in Dale's voice, 400 words", ""); err != nil {
		t.Fatal(err)
	}
	if w.Steps[0].Do != "write it in Dale's voice, 400 words" {
		t.Errorf("the step did not change: %q", w.Steps[0].Do)
	}
	if w.Steps[0].Report != "the draft" {
		t.Errorf("an empty report wiped the real one: %q", w.Steps[0].Report)
	}
	if w.Steps[0].Next != "publish" {
		t.Errorf("the wiring changed: %q", w.Steps[0].Next)
	}
}

// And what it reports, on its own.
func TestABotRewordsWhatAStepReports(t *testing.T) {
	w := recipe()
	if err := w.Reword("draft", "", "the draft and the three headlines I rejected"); err != nil {
		t.Fatal(err)
	}
	if w.Steps[0].Report != "the draft and the three headlines I rejected" {
		t.Errorf("the report did not change: %q", w.Steps[0].Report)
	}
	if w.Steps[0].Do != "write it" {
		t.Errorf("an empty do wiped the real one: %q", w.Steps[0].Do)
	}
}

// The gate is untouched, and not by being checked: Reword has no parameter for it.
//
// Checkpoint, Approval and OnChanges live in the same struct as Do, so a bot
// editing its own workflow is a bot that could delete its own approval step. The
// thing that decides whether it is allowed to act is never its to change.
func TestRewordingCannotTouchTheGate(t *testing.T) {
	w := recipe()
	before := w.Steps[1]
	if err := w.Reword("publish", "put it live, and tell me the URL", "the URL"); err != nil {
		t.Fatal(err)
	}
	got := w.Steps[1]
	if got.Do != "put it live, and tell me the URL" {
		t.Errorf("the step did not change: %q", got.Do)
	}
	if got.Approval != before.Approval {
		t.Errorf("approval changed: %q -> %q", before.Approval, got.Approval)
	}
	if got.Checkpoint != before.Checkpoint {
		t.Errorf("the checkpoint changed: %v -> %v", before.Checkpoint, got.Checkpoint)
	}
	if got.OnChanges != before.OnChanges {
		t.Errorf("on_changes changed: %q -> %q", before.OnChanges, got.OnChanges)
	}
}

// A step that is not there says so, rather than quietly doing nothing.
func TestRewordingAnUnknownStepIsRefused(t *testing.T) {
	w := recipe()
	err := w.Reword("nonesuch", "something", "")
	if err == nil {
		t.Fatal("an unknown step was reworded")
	}
	if !strings.Contains(err.Error(), "nonesuch") {
		t.Errorf("the error does not name the step: %v", err)
	}
	// And it lists the steps there are, because the bot has just got the name
	// wrong and the next thing it needs is the right one.
	if !strings.Contains(err.Error(), "draft") {
		t.Errorf("the error does not say which steps exist: %v", err)
	}
}

// Nothing to change is refused, so a reply claiming a change always made one.
func TestRewordingNothingIsRefused(t *testing.T) {
	if err := recipe().Reword("draft", "  ", ""); err == nil {
		t.Error("a reword that changed nothing was accepted")
	}
}

// The workflow still hangs together afterwards. A recipe with a step pointing at
// nothing is worse than no recipe: it looks complete and stops halfway.
func TestARewordedWorkflowStillValidates(t *testing.T) {
	w := recipe()
	if err := w.Reword("draft", "write it properly", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.Validate(); err != nil {
		t.Errorf("rewording broke the recipe: %v", err)
	}
}

// A step whose work is a skill rather than an instruction has no "do" to change.
func TestASkillStepHasNoInstructionToReword(t *testing.T) {
	w := &Workflow{ID: "x", Name: "X", Result: Result{Requirement: "something"},
		Steps: []Step{{ID: "only", Skill: "publish-post"}}}
	if err := w.Reword("only", "do it differently", ""); err == nil {
		t.Error("a skill step was given an instruction, which nothing reads")
	}
}
