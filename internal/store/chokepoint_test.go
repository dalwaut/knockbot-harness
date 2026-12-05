package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// assignsWaiting matches anything that puts an existing task into the waiting
// state, however it is spelled.
var assignsWaiting = regexp.MustCompile(
	`\.Status\s*(=|:)\s*(store\.)?(StatusWaiting|"waiting")|Status:\s*(store\.)?(StatusWaiting|"waiting")`)

// allowed is where setting waiting directly is the right thing, by name of the
// function it happens in. Everything else must go through BackOnTheList.
var allowed = map[string]bool{
	// The choke point itself.
	"BackOnTheList": true,
	// Creation: a task that has never existed cannot be carrying a side effect
	// that has already happened.
	"AddTask": true,
}

// Eight functions across three packages return an existing job to an agent's
// list, and a sweep that guarded four of them still left Approve wide open -
// the viewer's /api/do and MCP's job.act both reach it with an arbitrary job id
// and no gate precondition, which on a running command task un-claims the
// agent's only running job and lets Claim succeed a second time. Two of the
// others, Snooze and Revise, were closed only by accident: one is never offered
// unless the job is asking, the other arrives from a gate a command task never
// reaches.
//
// A predicate every caller must remember to ask is the shape that produced
// that. This is the choke point holding itself shut: a ninth door added
// anywhere in these packages fails here, by name and line, before it can reach
// a client's live site.
func TestOnlyOneThingReturnsATaskToTheList(t *testing.T) {
	checked := 0
	for _, dir := range []string{".", "../runner", "../../cmd/knockbot"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			checked++
			for i, line := range strings.Split(string(src), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "//") {
					continue
				}
				if !assignsWaiting.MatchString(line) {
					continue
				}
				fn := enclosingFuncName(string(src), i)
				if allowed[fn] {
					continue
				}
				t.Errorf("%s:%d (%s) puts a task back on the list by hand:\n\t%s\n"+
					"call store.Task.BackOnTheList instead — it is the one place that "+
					"decides whether a task may go back, and a command task never may",
					f, i+1, fn, strings.TrimSpace(line))
			}
		}
	}
	// If this stops reading files it passes by looking at nothing, which is
	// worse than failing.
	if checked < 10 {
		t.Fatalf("only read %d files — the sweep has stopped seeing the source", checked)
	}
	// And the choke point itself has to still be the thing that sets it, or
	// every caller above is calling something that does nothing.
	src, err := os.ReadFile("store.go")
	if err != nil {
		t.Fatal(err)
	}
	if !assignsWaiting.MatchString(inFunc(string(src), "BackOnTheList")) {
		t.Error("BackOnTheList no longer sets the waiting state — every caller " +
			"routed through it is now a no-op")
	}
}

// enclosingFuncName is the name of the func the given line sits in.
func enclosingFuncName(src string, line int) string {
	lines := strings.Split(src, "\n")
	decl := regexp.MustCompile(`^func (?:\([^)]*\) )?(\w+)`)
	for i := line; i >= 0; i-- {
		if m := decl.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return "(top level)"
}

// inFunc is the body of one named func, to the next top-level declaration.
func inFunc(src, name string) string {
	lines := strings.Split(src, "\n")
	decl := regexp.MustCompile(`^func (?:\([^)]*\) )?` + name + `\b`)
	for i, line := range lines {
		if !decl.MatchString(line) {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "func ") {
				return strings.Join(lines[i:j], "\n")
			}
		}
		return strings.Join(lines[i:], "\n")
	}
	return ""
}
