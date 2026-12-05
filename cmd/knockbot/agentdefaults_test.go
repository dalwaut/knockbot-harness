package main

import (
	"encoding/json"
	"testing"
)

// markDefault turns a capability in the test app's registry into one every agent
// of its business should hold.
func markDefault(t *testing.T, a *app, id string, projects []string) {
	t.Helper()
	c := a.reg.Find(id)
	if c == nil {
		t.Fatalf("no capability %q in the test registry", id)
	}
	want := *c
	want.Default, want.Projects = true, projects
	if err := a.reg.Replace(want, true); err != nil {
		t.Fatalf("could not mark %s default: %v", id, err)
	}
}

// Every path that creates an agent goes through newAgent, so the starter set
// cannot be handed out by one of them and missed by the rest.
//
// `Default` was added because granting was per agent with no way to say "all of
// them", so anything meant for everyone was granted by hand to whoever existed
// that day and missed on the next agent made: `tasker` ended up unable to read
// its own past work at all, and nothing noticed because nothing could. The fix
// then landed in one creation path out of four, and the test covered the
// function rather than any caller.
func TestANewAgentHoldsTheStarterSet(t *testing.T) {
	a := folderApp(t)
	markDefault(t, a, "telegram", nil)

	got := a.newAgent("fresh", "Fresh", "do things", "never send email", "bb")

	if !hasString(got.Grants, "telegram") {
		t.Fatalf("a new agent's grants = %v, want the starter set in it", got.Grants)
	}
	if got.Project != "bb" || got.Operates != "never send email" {
		t.Errorf("newAgent lost a field: %+v", got)
	}
}

// A default scoped to one business belongs to that business's agents and to
// nobody else. This is what makes a brain defaultable: it is the capability
// every agent in one business should start out knowing, and that no agent
// outside it may ever see.
func TestAScopedDefaultStaysInItsBusiness(t *testing.T) {
	a := folderApp(t)
	markDefault(t, a, "telegram", []string{"vela"})

	mine := a.newAgent("vecwriter", "Vela Writer", "write", "ask first", "vela")
	if !hasString(mine.Grants, "telegram") {
		t.Errorf("vela's agent did not get vela's scoped default: %v", mine.Grants)
	}

	theirs := a.newAgent("bbwriter", "BB Writer", "write", "ask first", "bb")
	if hasString(theirs.Grants, "telegram") {
		t.Errorf("boxwood's agent was handed a capability scoped to vela: %v", theirs.Grants)
	}
}

// The viewer and the MCP connector share this path: `agent-new` dispatches to
// viewerAgentNew. It created agents with Grants: []string{} and nothing noticed.
func TestAnAgentMadeFromTheViewerHoldsTheStarterSet(t *testing.T) {
	a := folderApp(t)
	markDefault(t, a, "telegram", nil)

	raw, _ := json.Marshal(map[string]string{
		"id": "fromviewer", "name": "From Viewer",
		"job": "do things", "operates": "never send email without approval",
	})
	if why := a.viewerAgentNew("bb", string(raw), func(string) {}); why != "" {
		t.Fatalf("the viewer refused a valid agent: %s", why)
	}

	made, ok := a.store.Agent("fromviewer")
	if !ok {
		t.Fatal("the viewer reported success and created nothing")
	}
	if !hasString(made.Grants, "telegram") {
		t.Fatalf("an agent made from the viewer holds %v, want the starter set in it",
			made.Grants)
	}
}
