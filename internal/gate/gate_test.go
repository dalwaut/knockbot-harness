package gate

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/routine"
)

func g(t *testing.T) Gate { return Gate{Probe: probe.Runner{ConfigDir: t.TempDir()}} }

func write(t *testing.T, path, body string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The case this was built for: suggestion folders stay after they are handled,
// so "is there a folder" is always yes. The real question is "is there one not
// marked closed".
func TestOpenSuggestionsOnly(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a", "suggestion.md"), "# one\n- status: closed 2026-09-10\n")
	write(t, filepath.Join(dir, "b", "suggestion.md"), "# two\n- status: closed 2026-09-11\n")
	c := routine.Check{Kind: "contains", Place: dir, Include: "suggestion.md",
		Match: "^- status: closed", Invert: true}

	v, err := g(t).Check(context.Background(), c, "")
	if err != nil || v.Work {
		t.Fatalf("all closed should mean no work: %+v %v", v, err)
	}
	write(t, filepath.Join(dir, "c", "suggestion.md"), "# three\n- status: open\n")
	v, err = g(t).Check(context.Background(), c, "")
	if err != nil || !v.Work {
		t.Fatalf("an open suggestion should mean work: %+v %v", v, err)
	}
}

func TestChangedComparesWithLastTime(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "x.txt"), "one")
	c := routine.Check{Kind: "changed", Place: dir}
	first, _ := g(t).Check(context.Background(), c, "")
	same, _ := g(t).Check(context.Background(), c, first.Fingerprint)
	if same.Work {
		t.Error("nothing changed, but it said there was work")
	}
	write(t, filepath.Join(dir, "y.txt"), "two")
	moved, _ := g(t).Check(context.Background(), c, first.Fingerprint)
	if !moved.Work {
		t.Error("a new file should count as a change")
	}
}

func TestNewLines(t *testing.T) {
	f := filepath.Join(t.TempDir(), "log.txt")
	write(t, f, "a\nb\n")
	c := routine.Check{Kind: "new-lines", Place: f}
	v, _ := g(t).Check(context.Background(), c, "")
	if v.Work {
		t.Error("the first count is a baseline, not new work")
	}
	write(t, f, "a\nb\nc\n")
	v2, _ := g(t).Check(context.Background(), c, v.Fingerprint)
	if !v2.Work {
		t.Error("a new line should be work")
	}
}

func TestCommandExitDecides(t *testing.T) {
	dir := t.TempDir()
	yes, err := g(t).Check(context.Background(), routine.Check{Kind: "command", Place: dir, Command: "true"}, "")
	if err != nil || !yes.Work {
		t.Errorf("exit 0 should be work: %+v %v", yes, err)
	}
	no, err := g(t).Check(context.Background(), routine.Check{Kind: "command", Place: dir, Command: "exit 1"}, "")
	if err != nil || no.Work {
		t.Errorf("exit 1 should be no work: %+v %v", no, err)
	}
}

// A place that is not there must never read as "no work".
func TestAMissingPlaceIsAnErrorNotAnAnswer(t *testing.T) {
	for _, kind := range []string{"not-empty", "changed", "contains", "new-lines"} {
		c := routine.Check{Kind: kind, Place: "/definitely/not/here", Match: "x"}
		if _, err := g(t).Check(context.Background(), c, ""); err == nil {
			t.Errorf("%s: a missing place came back as an answer", kind)
		}
	}
}
