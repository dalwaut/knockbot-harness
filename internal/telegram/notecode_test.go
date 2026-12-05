package telegram

import (
	"strings"
	"testing"
)

// A job that finished does not wear a reason code.
//
// Sentry's nightly watch ended `done` twenty-two times running and every one of them was
// shown as "<summary> (max-steps-done)", because the code set on a normal successful
// finish is called max-steps-done and the card appends whatever code is there. So a
// working routine reported a failure-shaped line every single night.
//
// LastBy's own documentation says it is "the code of whatever wrote Last, when it was a
// failure note". The display contradicted the contract.
func TestAFinishedJobShowsNoReasonCode(t *testing.T) {
	c := Card{ID: "t0134", Status: "done", Agent: "Sentry", Title: "Nightly watch",
		Last:   "Three problems tonight: CftP's connector push is still stuck.",
		LastBy: "max-steps-done"}
	body := c.Render()
	if strings.Contains(body, "max-steps-done") {
		t.Errorf("a finished job is tagged with a reason code:\n%s", body)
	}
	if !strings.Contains(body, "Three problems tonight") {
		t.Errorf("the summary is missing:\n%s", body)
	}
}

// A job that failed still says why, because that is the whole point of the code.
func TestAFailedJobStillShowsItsReasonCode(t *testing.T) {
	c := Card{ID: "t0074", Status: "failed", Agent: "Sentry", Title: "Nightly watch",
		Last: "two steps in a row ran past 5m0s.", LastBy: "budget"}
	if body := c.Render(); !strings.Contains(body, "budget") {
		t.Errorf("a failed job does not say what wrote the note:\n%s", body)
	}
}

// Cancelled counts as not-succeeded, so its code shows too.
func TestACancelledJobShowsItsReasonCode(t *testing.T) {
	c := Card{ID: "t0067", Status: "cancelled", Agent: "Sentry", Title: "x",
		Last: "stopped by hand", LastBy: "cancelled-by-hand"}
	if body := c.Render(); !strings.Contains(body, "cancelled-by-hand") {
		t.Errorf("a cancelled job does not say what wrote the note:\n%s", body)
	}
}

// A running job's progress note is not a failure either.
func TestARunningJobShowsNoReasonCode(t *testing.T) {
	c := Card{ID: "t0140", Status: "running", Agent: "Sentry", Title: "x",
		Last: "checked four sites so far", LastBy: "step"}
	if body := c.Render(); strings.Contains(body, "(step)") {
		t.Errorf("a running job is tagged with a reason code:\n%s", body)
	}
}
