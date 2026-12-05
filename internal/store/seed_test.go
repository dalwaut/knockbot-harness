package store

import (
	"path/filepath"
	"testing"
)

// A fresh install starts with no agents. The old seed made three, each pointed at
// a business that only existed on the machine KnockBot was built on, so somebody
// else's first screen was full of agents working for nobody they knew.
// An agent belongs to a business, and a fresh install has none yet.
func TestAFreshInstallStartsWithNoAgents(t *testing.T) {
	if n := len(Seed().Agents); n != 0 {
		t.Fatalf("Seed() has %d agents, want none: a fresh install has no business for them to work for", n)
	}
	s, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.Snapshot().Agents); n != 0 {
		t.Fatalf("a new store opened with %d agents, want none", n)
	}
}
