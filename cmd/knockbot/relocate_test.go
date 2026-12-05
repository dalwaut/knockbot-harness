package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
)

// State copied from the desktop, with the three kinds of value that do not
// travel: job folders, a credential under the account's own config, and a
// place that stops being remote once KnockBot runs on it.
func fromTheDesktop(t *testing.T) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(state, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("state.json", `{"tasks":[
      {"id":"t0006","workspace":"/home/me/.local/share/knockbot/workspaces/boxwood/jobs/t0006"},
      {"id":"t0007","workspace":"/home/me/.local/share/knockbot/workspaces/vela/jobs/t0007"}]}`)
	write("registry.json", `{"capabilities":[
      {"id":"bb-supabase","credential":"file:/home/me/.config/knockbot/secrets/bb-supabase"},
      {"id":"bb-ideas","credential":"dir:/home/me/Vault/Agents/Boxwood"}]}`)
	write("places.json", `["ops@homeserver","me@laptop2"]`)

	return &app{layout: paths.Layout{Home: home, State: state,
		Workspaces: filepath.Join(home, "workspaces")}}
}

func stateText(t *testing.T, a *app, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(a.layout.State, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Where the state came from is read out of the state itself: the machine being
// moved from is not always around to ask.
func TestTheOldHomeIsReadOutOfTheJobFolders(t *testing.T) {
	a := fromTheDesktop(t)
	if got := guessOldHome(a.layout); got != "/home/me/.local/share/knockbot" {
		t.Errorf("guessed %q", got)
	}
}

func TestRelocateRewritesFoldersCredentialsAndPlaces(t *testing.T) {
	a := fromTheDesktop(t)
	a.doRelocate([]string{"--from", "/home/me/.local/share/knockbot",
		"--to", "/srv/knockbot/home", "--account", "/home/ops",
		"--this-host", "homeserver", "--apply"})

	state := stateText(t, a, "state.json")
	if strings.Contains(state, "/home/me") {
		t.Errorf("a job folder still points at the old machine:\n%s", state)
	}
	if !strings.Contains(state, "/srv/knockbot/home/workspaces/boxwood/jobs/t0006") {
		t.Errorf("the job folder was not rewritten:\n%s", state)
	}

	reg := stateText(t, a, "registry.json")
	if !strings.Contains(reg, "file:/home/ops/.config/knockbot/secrets/bb-supabase") {
		t.Errorf("the key's location was not moved to the new account:\n%s", reg)
	}
	if !strings.Contains(reg, "dir:/home/ops/Vault/Agents/Boxwood") {
		t.Errorf("a granted folder was not moved to the new account:\n%s", reg)
	}

	var places []string
	if err := json.Unmarshal([]byte(stateText(t, a, "places.json")), &places); err != nil {
		t.Fatalf("places.json is no longer a list: %v", err)
	}
	if len(places) != 1 || places[0] != "me@laptop2" {
		t.Errorf("places = %v, want the machine it now runs on dropped and the rest kept", places)
	}

	// Everything it touched is still JSON, and the previous version is beside it.
	for _, f := range []string{"state.json", "registry.json", "places.json"} {
		var any any
		if err := json.Unmarshal([]byte(stateText(t, a, f)), &any); err != nil {
			t.Errorf("%s no longer parses: %v", f, err)
		}
		if _, err := os.Stat(filepath.Join(a.layout.State, f+".before-relocate")); err != nil {
			t.Errorf("no copy of the old %s was kept", f)
		}
	}
}

// Without --apply nothing is written. A move is one of the few things here that
// cannot be undone by pressing something again.
func TestRelocateWithoutApplyChangesNothing(t *testing.T) {
	a := fromTheDesktop(t)
	before := stateText(t, a, "state.json")
	a.doRelocate([]string{"--from", "/home/me/.local/share/knockbot", "--to", "/srv/knockbot/home"})
	if stateText(t, a, "state.json") != before {
		t.Error("a dry run wrote to state.json")
	}
	if _, err := os.Stat(filepath.Join(a.layout.State, "state.json.before-relocate")); err == nil {
		t.Error("a dry run left a backup, so it did more than look")
	}
}

// `knockbot status` on a machine whose state came from somewhere else says so.
// Otherwise it surfaces as one failed job at a time, days later.
func TestStatusSaysWhenTheStatePointsAtAnotherMachine(t *testing.T) {
	a := fromTheDesktop(t)
	note := relocateWarning(a.layout)
	if !strings.Contains(note, "/home/me/.local/share/knockbot") || !strings.Contains(note, "knockbot relocate") {
		t.Errorf("the warning does not say what is wrong or how to fix it: %q", note)
	}
	// Once relocated, it says nothing.
	a.doRelocate([]string{"--from", "/home/me/.local/share/knockbot", "--to", a.layout.Home, "--apply"})
	if note := relocateWarning(a.layout); note != "" {
		t.Errorf("it still warns after being relocated: %q", note)
	}
}
