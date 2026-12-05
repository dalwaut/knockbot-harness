package server

import (
	"reflect"
	"strings"
	"testing"
)

// internal/mcp mirrors part of this package's State as its own trimmed structs,
// because server imports mcp and the import cannot go back the other way. The
// join between them is json tags, so a rename here compiles fine and goes quiet
// over there: the MCP tools would start answering ChatGPT with empty fields and
// nothing would fail.
//
// This is that join, written down. Renaming a tag now breaks this test, which
// is the point - fix internal/mcp/view.go at the same time.
func TestTheShapeMCPMirrorsIsStillHere(t *testing.T) {
	for _, tc := range []struct {
		what any
		tags []string
	}{
		{State{}, []string{"businesses", "capabilities", "workflows"}},
		{Business{}, []string{"name", "label", "agents", "bot", "chat_id", "report", "profile", "routines"}},
		{Agent{}, []string{"id", "name", "job", "operates", "paused", "voice", "grants",
			"project", "jobs", "routines", "spent_week"}},
		{Job{}, []string{"id", "title", "status", "brief", "asking", "step", "workflow",
			"spent", "created", "closed"}},
		{Routine{}, []string{"id", "title", "schedule", "enabled", "next_run", "workflow",
			"command", "place"}},
		{Capability{}, []string{"id", "kind", "name", "summary", "enabled", "approval",
			"reach", "has_key", "needs_key", "projects", "held_by", "built_in"}},
		{Workflow{}, []string{"id", "name", "summary", "steps", "project", "gates"}},
	} {
		typ := reflect.TypeOf(tc.what)
		have := map[string]bool{}
		for i := 0; i < typ.NumField(); i++ {
			tag, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			have[tag] = true
		}
		for _, tag := range tc.tags {
			if !have[tag] {
				t.Errorf("%s has no %q field any more - internal/mcp/view.go mirrors it "+
					"by that name and will silently read nothing", typ.Name(), tag)
			}
		}
	}
}
