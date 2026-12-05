package main

import (
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/routine"
)

// routineView used to be a struct literal typed out inline at viewerState's
// one call site - the shape that let a chat line's "options" and a
// proposal's "started" go missing before (see linecarry_test.go). Extracted
// to a named, pure function so it can be tested on its own: a routine's
// command and place must reach the viewer the same way its workflow does.
func TestARoutinesCommandReachesTheViewer(t *testing.T) {
	got := routineView(routine.Routine{
		ID: "r013", Agent: "scout", Title: "Event search",
		Schedule: "every day at 09:00", Enabled: true,
		Command: "vela-scout daily", Place: "ops@homeserver:/home/ops/vela-scout",
	})
	if got.Command != "vela-scout daily" {
		t.Errorf("command not copied through to the viewer: %q", got.Command)
	}
	if got.Place != "ops@homeserver:/home/ops/vela-scout" {
		t.Errorf("place not copied through to the viewer: %q", got.Place)
	}
}

// A briefed routine's viewer output is unchanged by this task: it still
// carries its workflow, and command/place stay empty.
func TestABriefedRoutineStillCarriesItsWorkflow(t *testing.T) {
	got := routineView(routine.Routine{
		ID: "r2", Title: "brief", Schedule: "every day at 09:00", Workflow: "monthly-close",
	})
	if got.Workflow != "monthly-close" {
		t.Errorf("workflow not copied through to the viewer: %q", got.Workflow)
	}
	if got.Command != "" || got.Place != "" {
		t.Errorf("a briefed routine should not carry a command: command=%q place=%q", got.Command, got.Place)
	}
}

// A routine with neither a workflow nor a command shows neither.
func TestARoutineWithNeitherShowsNeitherOnTheViewer(t *testing.T) {
	got := routineView(routine.Routine{ID: "r1", Title: "plain", Schedule: "every day at 09:00"})
	if got.Command != "" || got.Workflow != "" {
		t.Errorf("a routine with neither should show neither: command=%q workflow=%q", got.Command, got.Workflow)
	}
}
