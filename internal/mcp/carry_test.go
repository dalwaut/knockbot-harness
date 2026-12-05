package mcp_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/mcp"
	"github.com/dalwaut/knockbot-harness/internal/server"
)

// server.Routine is copied into this package's viewRoutine by json tag, not by
// assignment, so a field added there and not here is not a compile error and
// not a decode error: it is a silent zero value. This is the surface where
// that hurts most - an MCP client reading a routine and being told it has no
// command, from a harness that knows perfectly well that it has one.
//
// Written as an exception list rather than a mirror list, so a new field over
// there fails here until somebody has decided whether a chat client needs it.
func TestEveryRoutineFieldTheViewerKeepsReachesMCP(t *testing.T) {
	assertCarried(t, "Routine", server.Routine{}, mcp.ViewRoutineForTest{},
		// This package is the viewer's state trimmed to what a chat client
		// needs, so some of it is left out on purpose:
		"dev",          // a test routine is hidden, not described
		"details",      // the brief is read on the job, not on the routine
		"understood",   // schedule, said back in words - the raw one is here
		"last_run",     // "when did it last run" is a jobs question
		"runs",         // ditto
		"skipped",      // ditto
		"last_check",   // the gate's own bookkeeping
		"last_verdict", // ditto
		"check",        // a nested shape no tool takes or returns
	)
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
		t.Errorf("%s: the viewer sends %q and internal/mcp never declares it — "+
			"add it to view%s, or name it above as deliberately left out",
			what, f, what)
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
