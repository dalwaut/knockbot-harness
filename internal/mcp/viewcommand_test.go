package mcp

import (
	"strings"
	"testing"
)

// The viewer never runs a struct-literal copy for a routine - it decodes the
// JSON the app layer hands it straight into viewRoutine by field name. That
// means a field missing from viewRoutine is not a compile error and not a
// decode error: it is a silent zero value. This proves command and place
// actually reach a real MCP snapshot, not just the struct definition.
func TestAViewedRoutineCarriesItsCommand(t *testing.T) {
	h := &Handler{View: func() []byte {
		return []byte(`{"businesses":[{"name":"scout","agents":[{"id":"scout","routines":[
			{"id":"r013","title":"Event search","schedule":"every day at 09:00","enabled":true,
			 "command":"vela-scout daily","place":"ops@homeserver:/home/ops/vela-scout"}
		]}]}]}`)
	}}
	v, err := h.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	ag, _ := v.agent("scout")
	if ag == nil || len(ag.Routines) != 1 {
		t.Fatalf("routine not found in the snapshot: %+v", v)
	}
	got := ag.Routines[0]
	if got.Command != "vela-scout daily" {
		t.Errorf("command not carried through to the viewer: %q", got.Command)
	}
	if got.Place != "ops@homeserver:/home/ops/vela-scout" {
		t.Errorf("place not carried through to the viewer: %q", got.Place)
	}
}

// A command routine shows its command where a briefed routine shows its
// workflow, and a routine with neither shows neither - the same rule the CLI
// follows in routineList.
func TestListRoutinesShowsACommandWhereABriefedRoutineShowsAWorkflow(t *testing.T) {
	h := &Handler{View: func() []byte {
		return []byte(`{"businesses":[{"name":"scout","agents":[{"id":"scout","routines":[
			{"id":"r013","title":"Event search","schedule":"every day at 09:00","enabled":true,
			 "command":"vela-scout daily","place":"ops@homeserver:/home/ops/vela-scout"},
			{"id":"r1","title":"weekly post","schedule":"every Mon 09:00","enabled":true,
			 "workflow":"monthly-close"},
			{"id":"r2","title":"plain","schedule":"every day at 09:00","enabled":true}
		]}]}]}`)
	}}
	got, isErr := h.call("knockbot_list", []byte(`{"what":"routines"}`))
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	has(t, got, "command: vela-scout daily", "at ops@homeserver:/home/ops/vela-scout", "workflow: monthly-close")

	rows := strings.Split(got, "\n- ")
	for _, row := range rows {
		if !strings.Contains(row, "r2") {
			continue
		}
		if strings.Contains(row, "workflow:") || strings.Contains(row, "command:") {
			t.Errorf("a routine with neither a command nor a workflow should show neither:\n%s", row)
		}
	}
}
