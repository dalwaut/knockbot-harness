package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// wroteFindings is a working copy with a findings file in it, as an agent leaves one.
func wroteFindings(t *testing.T, fs ...finding.Finding) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(fs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, finding.File), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func decidable() finding.Finding {
	return finding.Finding{
		Breaks:     "A bot can see a connection and cannot use it.",
		Costs:      "Tasker said the connector was attached and the query was not permitted.",
		Choice:     "Should chat use a connection that needs no approval?",
		Options:    []string{"Yes, if it needs no approval", "No, chat stays read-only"},
		Confidence: finding.Certain,
		Evidence:   "15:46:36 · internal/runner/talk.go:141-145",
	}
}

func runnerWithBook(t *testing.T) (*Runner, *finding.Book) {
	t.Helper()
	b, err := finding.Open(filepath.Join(t.TempDir(), "findings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var logged []string
	return &Runner{Findings: b, Log: func(s string) { logged = append(logged, s) }}, b
}

// A finding an agent wrote is kept, with a reference to decide against.
func TestAFindingReachesTheBook(t *testing.T) {
	r, book := runnerWithBook(t)
	dir := wroteFindings(t, decidable())

	notes := r.takeFindings(dir, store.Task{ID: "t1", Project: "Boxwood"},
		store.Agent{ID: "overwatch", Project: "Boxwood"})

	open := book.Open("")
	if len(open) != 1 {
		t.Fatalf("%d findings in the book, want 1", len(open))
	}
	if open[0].Ref == "" {
		t.Error("the finding has no reference, so nothing can be decided about it")
	}
	// The agent is told its reference, because it refers to one out loud later.
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), open[0].Ref) {
		t.Errorf("the agent was not told the reference: %v", notes)
	}
}

// A finding that cannot be decided on is told back to the agent, with what is
// missing, and is not stored.
//
// A rule an agent cannot see is a rule it breaks again on every run, and a finding
// it spent a step producing that vanished on a missing field is worse than an
// error. The same reasoning as a refused handoff.
func TestAnUndecidableFindingIsToldBackToTheAgent(t *testing.T) {
	r, book := runnerWithBook(t)
	bad := decidable()
	bad.Options = nil
	dir := wroteFindings(t, bad)

	notes := r.takeFindings(dir, store.Task{ID: "t1", Project: "Boxwood"},
		store.Agent{ID: "overwatch", Project: "Boxwood"})

	if len(book.All()) != 0 {
		t.Error("an undecidable finding was stored")
	}
	joined := strings.Join(notes, " ")
	if !strings.Contains(joined, "options") {
		t.Errorf("the agent was not told which field was missing: %v", notes)
	}
}

// One bad finding does not take the good ones with it.
func TestAGoodFindingSurvivesABadOneBesideIt(t *testing.T) {
	r, book := runnerWithBook(t)
	bad := decidable()
	bad.Evidence = ""
	dir := wroteFindings(t, decidable(), bad)

	r.takeFindings(dir, store.Task{ID: "t1", Project: "Boxwood"},
		store.Agent{ID: "overwatch", Project: "Boxwood"})

	if n := len(book.All()); n != 1 {
		t.Errorf("%d findings stored, want the one that was decidable", n)
	}
}

// No file is the normal case: most steps find nothing worth reporting.
func TestNoFindingsFileSaysNothing(t *testing.T) {
	r, book := runnerWithBook(t)
	if notes := r.takeFindings(t.TempDir(), store.Task{ID: "t1"}, store.Agent{ID: "overwatch"}); len(notes) != 0 {
		t.Errorf("an absent findings file produced notes: %v", notes)
	}
	if len(book.All()) != 0 {
		t.Error("something was stored from nothing")
	}
}

// A harness with no book does not lose the finding silently. It says so, which is
// the difference between a feature that is off and a feature that is broken.
func TestNoBookIsReportedNotSwallowed(t *testing.T) {
	r := &Runner{Log: func(string) {}}
	dir := wroteFindings(t, decidable())
	notes := r.takeFindings(dir, store.Task{ID: "t1"}, store.Agent{ID: "overwatch"})
	if len(notes) == 0 {
		t.Error("a finding was dropped without the agent being told")
	}
}
