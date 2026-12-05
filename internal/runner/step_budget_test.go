package runner

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Three jobs in one day were killed mid-step having recorded nothing, each
// attempting in one step what had taken four. The prompt said "a couple of
// minutes, not an hour" - an adjective, which work cannot be budgeted against.
func TestPromptStatesTheBudgetAsANumber(t *testing.T) {
	p := Prompt(store.Agent{ID: "a", Name: "A", Job: "j"}, store.Task{ID: "t1", Title: "x", Project: "p"}, registry.Summary{}, 1, nil, nil, "/desk", 5*time.Minute, nil, nil)
	if !strings.Contains(p, "5m0s") {
		t.Errorf("the budget is not in the prompt as a number:\n%s", firstLines(p, 40))
	}
	for _, want := range []string{"hard limit", "continue"} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt does not say what to do when it will not fit (%q)", want)
		}
	}
}

// A step that runs out of time keeps whatever it wrote and can be carried on, so
// the runner has to be able to tell that failure from any other.
func TestStepTimeoutIsItsOwnError(t *testing.T) {
	if !errors.Is(ErrStepTimeout, ErrStepTimeout) {
		t.Fatal("sentinel does not match itself")
	}
	if errors.Is(errors.New("something else"), ErrStepTimeout) {
		t.Error("an unrelated error matched the timeout sentinel")
	}
	if !strings.Contains(ErrStepTimeout.Error(), "timed out") {
		t.Errorf("the message changed: %q", ErrStepTimeout.Error())
	}
}

// The default is named once, so the prompt and the kill cannot disagree.
func TestBudgetIsNamedOnce(t *testing.T) {
	if (Claude{}).StepBudget() != DefaultStepBudget {
		t.Error("an unset timeout should report the default budget")
	}
	if (Claude{Timeout: 90 * time.Second}).StepBudget() != 90*time.Second {
		t.Error("an explicit timeout should be what is reported")
	}
}

func firstLines(s string, n int) string {
	parts := strings.SplitN(s, "\n", n+1)
	if len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, "\n")
}
