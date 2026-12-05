package main

import (
	"strings"
	"testing"
)

// A flag the table does not know is not merely ignored: `positional` drops the
// flag and keeps its VALUE, so it lands in whatever the command builds out of
// the positional words. Adding --check-command without adding it here put the
// check's own command into the routine's TITLE, and left the routine ungated -
// it fired on its first tick and ran the work unconditionally.
//
// This is the same shape as --command and --place, which needed the same entry.
func TestEveryRoutineFlagIsKnownToPositional(t *testing.T) {
	for _, flag := range []string{
		"--every", "--details", "--project", "--workflow",
		"--command", "--place", "--check-command", "--check-place",
	} {
		args := []string{"routine", "add", "scout", "My", "Routine", flag, "swallow-me"}
		got := positional(args)
		if len(got) == 0 {
			t.Fatalf("%s: positional returned nothing", flag)
		}
		title := strings.Join(got[3:], " ")
		if strings.Contains(title, "swallow-me") {
			t.Errorf("%s is not in positional's table: its value landed in the title %q",
				flag, title)
		}
		if title != "My Routine" {
			t.Errorf("%s: title is %q, want \"My Routine\"", flag, title)
		}
	}
}

// A gated routine made from the CLI must actually carry its gate. Until this
// change, `routine add` never set Check at all - only the viewer's API did -
// so the routine looked right in the listing and fired unconditionally on its
// first tick, running the work with nothing asked.
func TestAGateIsBuiltFromTheFlags(t *testing.T) {
	c, err := routineCheck([]string{
		"--command", "vela-scout apply", "--place", "/home/ops/vela-scout",
		"--check-command", "vela-scout pending"})
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		t.Fatal("no gate was built, so the routine would fire unconditionally")
	}
	if c.Kind != "command" || c.Command != "vela-scout pending" {
		t.Errorf("wrong gate: %+v", c)
	}
	if c.Place != "/home/ops/vela-scout" {
		t.Errorf("the gate falls back to --place when --check-place is absent, got %q", c.Place)
	}
	if c.Say == "" {
		t.Error("the gate has no plain-words description, so a listing cannot say what it waits for")
	}
}

func TestNoGateFlagMeansNoGate(t *testing.T) {
	c, err := routineCheck([]string{"--command", "x", "--place", "/tmp"})
	if err != nil || c != nil {
		t.Errorf("got %+v, %v - want no gate and no error", c, err)
	}
}

func TestAGateWithNowhereToRunIsRefused(t *testing.T) {
	if _, err := routineCheck([]string{"--check-command", "true"}); err == nil {
		t.Error("a gate with no place was accepted; it would fail at the first tick")
	}
}

func TestAnExplicitCheckPlaceWins(t *testing.T) {
	c, _ := routineCheck([]string{"--place", "/a", "--check-command", "t", "--check-place", "/b"})
	if c.Place != "/b" {
		t.Errorf("place is %q, want /b", c.Place)
	}
}
