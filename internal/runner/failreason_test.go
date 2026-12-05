package runner

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Four different causes had to be ruled out one at a time by reading a note
// that named none of them, because every failure in the runner wrote its note
// through the same two helpers and nothing recorded which line had called.
// So the caller now names itself, and this asserts it at the source rather
// than at a line number: the sites move on every refresh, the rule does not.
func TestEveryFailureSiteNamesItself(t *testing.T) {
	src := readSource(t, "runner.go")
	calls := regexp.MustCompile(`r\.(fail|park|failStep)\(([^\n]*)\)`)
	found := 0
	for _, m := range calls.FindAllStringIndex(src, -1) {
		sub := calls.FindStringSubmatch(src[m[0]:m[1]])
		// failStep hands on the code its own caller stamped, so the forward
		// inside it is not a failure site and has no name of its own to give.
		// Every other call is somewhere a job actually stops, and must.
		if enclosingFunc(src, m[0]) == "failStep" {
			continue
		}
		found++
		if !strings.Contains(sub[2], `"`) {
			t.Errorf("r.%s is called with no reason code: r.%s(%s)", sub[1], sub[1], sub[2])
		}
	}
	// If this drops to nothing the regexp has stopped matching and the test is
	// passing by looking at an empty list, which is worse than failing.
	if found < 10 {
		t.Fatalf("only %d failure sites matched — the check has stopped seeing them", found)
	}
}

// The regression this whole change exists for. A budget kill is the one
// failure a person acts on differently, and it used to arrive as whatever text
// the sentinel happened to carry, from whichever caller happened to write it.
// Classifying at the funnel means a caller that has never heard of the budget
// still produces the budget wording and the budget code.
func TestRawTimeoutSentinelIsClassifiedWhoeverWroteIt(t *testing.T) {
	code, why := classify("step-error", ErrStepTimeout.Error())
	if code != "budget" {
		t.Errorf("the raw sentinel was stamped %q, not budget", code)
	}
	if !strings.Contains(why, "two steps in a row") {
		t.Errorf("the budget wording was not applied: %q", why)
	}

	// Wrapped, which is how it actually arrives from a caller that added context.
	code, why = classify("agent-failed", "running the agent: "+ErrStepTimeout.Error())
	if code != "budget" || !strings.Contains(why, "two steps in a row") {
		t.Errorf("a wrapped sentinel escaped the funnel: %q / %q", code, why)
	}

	// And anything else is left exactly as the caller wrote it.
	code, why = classify("no-worktree", "no worktree for that repo")
	if code != "no-worktree" || why != "no worktree for that repo" {
		t.Errorf("an unrelated failure was rewritten: %q / %q", code, why)
	}
}

// The wording carries the budget when one is known and still reads as a
// sentence when it is not, because the funnel does not have the budget to hand.
func TestBudgetWordingAlwaysSaysTwoStepsInARow(t *testing.T) {
	for _, b := range []time.Duration{0, 5 * time.Minute} {
		if got := budgetWording(b); !strings.Contains(got, "two steps in a row") {
			t.Errorf("budget %s: %q", b, got)
		}
	}
	if got := budgetWording(5 * time.Minute); !strings.Contains(got, "5m0s") {
		t.Errorf("a known budget is not named: %q", got)
	}
}

// A budget kill that threw away the step's work was indistinguishable from one
// that kept it, so the commit is asserted to happen before the note is written.
func TestFailStepCommitsBeforeItWritesTheNote(t *testing.T) {
	src := readSource(t, "runner.go")
	body := between(t, src, "func (r *Runner) failStep(", "\n}\n")
	commit := strings.Index(body, "r.commit(")
	fail := strings.Index(body, "r.fail(")
	if commit < 0 || fail < 0 {
		t.Fatalf("failStep no longer both commits and fails:\n%s", body)
	}
	if commit > fail {
		t.Error("failStep writes the note before committing — a failure now loses " +
			"whatever the step had already written to disk")
	}
}

// "one budget, nothing kept" and "38 minutes across four tries, nothing kept"
// are different problems and read identically off a note, so the task counts.
func TestOverrunCountsAreRecordedOnTheTask(t *testing.T) {
	src := readSource(t, "runner.go")
	body := between(t, src, "if errors.Is(err, ErrStepTimeout) {", "\n\t\t\tr.fail(")
	if !strings.Contains(body, "t.TimedOut++") {
		t.Error("an overrun does not count itself on the task")
	}
	if !strings.Contains(body, "t.Retried++") {
		t.Error("carrying on after an overrun is not counted as a retry")
	}
	// Every overrun counts; only the ones that carry on count as a retry, so
	// TimedOut has to be incremented outside the carry-on branch.
	if strings.Index(body, "t.TimedOut++") > strings.Index(body, "if overruns <") {
		t.Error("TimedOut is only counted when the job carries on, so the overrun " +
			"that actually stopped the job is never counted")
	}
}

// enclosingFunc names the function the byte at pos sits inside, so the rule can
// exempt a funnel by what it is rather than by the line it is on this week.
func enclosingFunc(src string, pos int) string {
	decl := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)\(`)
	name := ""
	for _, m := range decl.FindAllStringSubmatchIndex(src, -1) {
		if m[0] > pos {
			break
		}
		name = src[m[2]:m[3]]
	}
	return name
}

func readSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(b)
}

func between(t *testing.T, src, from, to string) string {
	t.Helper()
	i := strings.Index(src, from)
	if i < 0 {
		t.Fatalf("could not find %q in the source", from)
	}
	rest := src[i:]
	j := strings.Index(rest, to)
	if j < 0 {
		t.Fatalf("could not find %q after %q", to, from)
	}
	return rest[:j]
}
