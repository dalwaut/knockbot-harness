package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/server"
)

// Several things the store keeps are copied field by field into a server.*
// twin by hand, for the viewer to draw. Twice now a field has been added at
// both ends and not in the middle: "options" and "pick_many" reached the chat
// store and the viewer knew how to draw them, so every question the agent
// offered choices for arrived as a bare "Yes, go ahead / No, stop it"; and a
// proposal's "started" was recorded when the job was created but never sent,
// so the offer kept both its buttons after the work had begun. A routine's
// Command and Place are the same shape again: a command routine's own task
// (Task 7) found the copy for Routine had never been proved either.
//
// None of these showed up as a failure anywhere. The data was right, the
// drawing code was right, and the copy in the middle silently dropped the
// field. So the copy is what gets asserted: every field a subject keeps has
// somewhere to land.
func TestEveryStoredFieldReachesTheViewer(t *testing.T) {
	// Agent is how the viewer groups conversations in the first place, so it is
	// already known by the time a line is drawn and is not repeated on it.
	assertCarried(t, "Line", chat.Line{}, server.Line{}, "agent")
	assertCarried(t, "Proposal", chat.Proposal{}, server.Proposal{})
	assertCarried(t, "Stage", chat.Stage{}, server.Stage{})
	// agent and project are known from the agent a routine is grouped under,
	// created is not shown, and fingerprint is a "changed since last time"
	// check's own bookkeeping - none of the four are the viewer's business.
	assertCarried(t, "Routine", routine.Routine{}, server.Routine{}, "agent", "project", "created", "fingerprint")
}

func assertCarried(t *testing.T, what string, from, to any, except ...string) {
	t.Helper()
	skip := map[string]bool{}
	for _, e := range except {
		skip[e] = true
	}
	have := tags(reflect.TypeOf(to))
	for f := range tags(reflect.TypeOf(from)) {
		if skip[f] || have[f] {
			continue
		}
		t.Errorf("%s: the store keeps %q and the viewer is never sent it — "+
			"add it to server.%s and copy it in viewerState", what, f, what)
	}
}

func tags(rt reflect.Type) map[string]bool {
	out := map[string]bool{}
	for i := range rt.NumField() {
		name, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}
