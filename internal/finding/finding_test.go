package finding

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// good is a finding as it should arrive: Overwatch's real 2.4, in the shape.
func good() Finding {
	return Finding{
		Breaks: "A bot can see a connection and cannot use it.",
		Costs: "Tasker told you the ClickUp connector was attached and the query " +
			"\"wasn't permitted\". Both halves were true, which is the worst version.",
		Choice: "Should a conversation be able to use a connection that needs no approval?",
		Options: []string{"Yes, if it needs no approval", "No, chat stays read-only",
			"Per connection, I decide each"},
		Confidence: "certain",
		Evidence:   "15:46:36 · internal/runner/talk.go:141-145 · quick.MCPServers = nil",
		Fix:        "Keep servers whose approval is `none`, strip the rest.",
	}
}

// Every field a decision needs is required.
//
// The format was written in prose in 00 Session.md, with the reason spelled out:
// table cells holding three hundred words each are unreadable however good the
// content is. The findings file next to it was then a table of three-hundred-word
// cells. A shape stated in prose beside the thing that ignores it is not a shape.
func TestAFindingWithoutADecisionIsRefused(t *testing.T) {
	for _, c := range []struct {
		missing string
		break_  func(*Finding)
	}{
		{"breaks", func(f *Finding) { f.Breaks = "" }},
		{"costs", func(f *Finding) { f.Costs = "" }},
		{"choice", func(f *Finding) { f.Choice = "" }},
		{"options", func(f *Finding) { f.Options = nil }},
		{"confidence", func(f *Finding) { f.Confidence = "" }},
		{"evidence", func(f *Finding) { f.Evidence = "" }},
	} {
		f := good()
		c.break_(&f)
		if err := f.Check(); err == nil {
			t.Errorf("a finding with no %s was accepted", c.missing)
		} else if !strings.Contains(err.Error(), c.missing) {
			t.Errorf("the error for a missing %s does not name it: %v", c.missing, err)
		}
	}
	if err := good().Check(); err != nil {
		t.Errorf("a complete finding was refused: %v", err)
	}
}

// One answer is not a choice. A question with a single option is a statement with
// a button on it, and the person reading it has nothing to decide.
func TestOneOptionIsNotAChoice(t *testing.T) {
	f := good()
	f.Options = []string{"Yes"}
	if err := f.Check(); err == nil {
		t.Error("a finding offering one answer was accepted as a choice")
	}
}

// How sure it is comes from a fixed set, so it can be filtered and sorted. Its own
// words read better and cannot be counted, and a hunch phrased confidently reads
// as a fact.
func TestConfidenceComesFromTheFixedSet(t *testing.T) {
	for _, ok := range []string{"certain", "likely", "a hunch"} {
		f := good()
		f.Confidence = ok
		if err := f.Check(); err != nil {
			t.Errorf("%q was refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"pretty sure", "very confident", "maybe", "CERTAIN-ish"} {
		f := good()
		f.Confidence = bad
		if err := f.Check(); err == nil {
			t.Errorf("%q was accepted; confidence must be one of the three", bad)
		}
	}
}

// Nobody answering is not agreement.
//
// The old findings page said a blank Call column meant the stated verdict was
// accepted, so not reading a finding approved whatever Overwatch had proposed for
// it. Overwatch writes both the finding and the fix, so that is it approving its
// own work by somebody being busy. It graded its own homework once already.
func TestAnUnansweredFindingIsNotAgreed(t *testing.T) {
	f := good()
	if f.Settled() {
		t.Error("a finding nobody has answered reports itself as settled")
	}
	f.Answer = "No, chat stays read-only"
	if !f.Settled() {
		t.Error("an answered finding does not report itself as settled")
	}
}

// Read and clear, the same as a handoff: yesterday's answer read as today's is a
// whole class of bug.
func TestReadingTakesTheFileAway(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, File)
	body := `[{"breaks":"a","costs":"b","choice":"c?","options":["x","y"],
	           "confidence":"likely","evidence":"e","fix":"f"}]`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Choice != "c?" {
		t.Fatalf("read %d findings: %+v", len(got), got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the findings file survived being read")
	}
	again, err := Read(dir)
	if err != nil || len(again) != 0 {
		t.Errorf("a second read returned %d findings and %v", len(again), err)
	}
}

// A file that is not there is the normal case, not an error: most steps find
// nothing worth reporting.
func TestNoFileIsNotAnError(t *testing.T) {
	if got, err := Read(t.TempDir()); err != nil || got != nil {
		t.Errorf("an absent findings file gave %v and %v", got, err)
	}
}

// A broken one says so rather than being silently dropped. A finding an agent
// spent a step producing and that vanished on a comma is worse than an error.
func TestBrokenJSONIsReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, File), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir); err == nil {
		t.Error("a findings file that is not JSON was dropped quietly")
	}
}
