package main

import (
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The line that says whether anything needs you has to be able to say so.
//
// It counted the literal "waiting" and there are two waiting statuses: "waiting"
// is on an agent's list, "waiting on you" is parked on a question. So
// `knockbot status` printed `68 (0 waiting)` on a box where three jobs were
// sitting on questions nobody had answered - t0065, t0066 and t0067, all three
// of them stopped until Dale replied.
func TestStatusCountsTheJobsThatNeedYou(t *testing.T) {
	tasks := []store.Task{
		{ID: "t0065", Status: store.StatusAsking},
		{ID: "t0066", Status: store.StatusAsking},
		{ID: "t0067", Status: store.StatusAsking},
		{ID: "t0070", Status: store.StatusWaiting},
		{ID: "t0071", Status: store.StatusRunning},
		// Closed work is not a queue, whatever it says it was doing.
		{ID: "t0059", Status: store.StatusAsking, Closed: "2026-09-24T17:19:08"},
		{ID: "t0060", Status: store.StatusWaiting, Closed: "2026-09-24T18:00:00"},
		{ID: "t0045", Status: store.StatusDone},
		{ID: "t0068", Status: store.StatusFailed},
	}
	queued, needYou := openCounts(tasks)
	if needYou != 3 {
		t.Errorf("jobs waiting on you: got %d, want 3 - this is the number that read zero while three jobs were parked", needYou)
	}
	if queued != 1 {
		t.Errorf("jobs queued for an agent: got %d, want 1", queued)
	}

	// Nothing outstanding reads as nothing outstanding.
	queued, needYou = openCounts([]store.Task{{Status: store.StatusDone}})
	if queued != 0 || needYou != 0 {
		t.Errorf("a finished board is not a queue: got %d queued, %d needing you", queued, needYou)
	}
}
