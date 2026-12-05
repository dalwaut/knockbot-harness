package runner

import (
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The prompt calls the agent "you" from its first line. An answer kept in the
// brief as "[you answered: ...]" therefore reads as something the agent said
// itself - and Sentry, given the same pick-many answer four times on t0128,
// reported "the tick list has gone out four times unanswered" and asked again.
// Briefs written before the label changed are put right when the prompt is
// built, so a job already stuck in that loop is freed without editing its state.
func TestAnAnswerInTheBriefIsDaleesNotTheAgents(t *testing.T) {
	task := store.Task{ID: "t1", Title: "what is waiting", Project: "we",
		Details: "Run it.\n\n[you answered: Which? -> W3TC; Wordfence]"}
	got := Prompt(store.Agent{Name: "Sentry"}, task, registry.Summary{}, 2, nil, nil,
		"/desk", time.Minute, nil, nil)
	if strings.Contains(got, "you answered") {
		t.Fatal("the brief still says \"you answered\", which the agent reads as itself")
	}
	if !strings.Contains(got, "[Dale answered: Which? -> W3TC; Wordfence]") {
		t.Fatalf("the answer is not attributed to Dale:\n%s", got)
	}
}
