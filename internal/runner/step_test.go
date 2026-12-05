package runner

import (
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// The result requirement describes the finished job. Read as a to-do list it
// makes the agent do everything in step one and then walk the remaining steps
// confirming it - measured at four extra steps and two minutes on a real run.
func TestAStepPromptSaysToDoOnlyThatStep(t *testing.T) {
	w := &workflow.Workflow{
		ID: "x", Name: "X",
		Result: workflow.Result{Requirement: "a row published and two files updated"},
		Steps:  []workflow.Step{{ID: "draft", Do: "write it"}},
	}
	got := WorkflowPrompt(w, &w.Steps[0], 0, false)
	if !strings.Contains(got, "NOT a list to do now") {
		t.Error("the requirement is not marked as context")
	}
	if !strings.Contains(got, `Do ONLY step "draft"`) {
		t.Error("the prompt does not confine the agent to this step")
	}
}

// An approval already given must not be asked for again. The gate is the
// answer; a step that asks a second time parks the job on a question that is
// not a gate, so no surface can offer a button for it and the only way on is
// to type. Seen on t0037: approved at 00:48, asking again at 00:49.
func TestAnApprovedStepIsNotToldToAskAgain(t *testing.T) {
	w := &workflow.Workflow{
		ID: "x", Name: "X",
		Steps: []workflow.Step{{ID: "publish", Do: "put it live", Approval: "required"}},
	}
	waiting := WorkflowPrompt(w, &w.Steps[0], 0, false)
	if !strings.Contains(waiting, "NEEDS APPROVAL") {
		t.Error("an unapproved step was not told to ask")
	}
	approved := WorkflowPrompt(w, &w.Steps[0], 0, true)
	if strings.Contains(approved, "NEEDS APPROVAL") {
		t.Error("an approved step is still told to ask for approval")
	}
	if !strings.Contains(approved, "ALREADY APPROVED") {
		t.Error("an approved step is not told the approval is in hand")
	}
}
