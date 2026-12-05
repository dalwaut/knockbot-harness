package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// oneJob is an agent with a single free-brief job on its list, and an empty
// conversation. No workflow, so the line carries no plan - which is the common
// case and the one the fold has to look right in.
func oneJob(t *testing.T) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte(`{
      "agents":[{"id":"overseer","name":"Overwatch"}],
      "tasks":[{"id":"t0060","agent":"overseer","project":"boxwood",
                "title":"Watch the harness","status":"running"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	cl, err := chat.Open(filepath.Join(state, "chat.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &app{layout: l, store: st, chat: cl}
}

func said(a *app) []chat.Line { return a.chat.For("overseer", 0) }

// A job used to announce itself three times before it had anything to report.
// This is t0060 as it actually happened on 2026-09-25:
//
//	11:30:22  Picked up Watch the harness.
//	11:32:06  Recorded your approval against all six open Round 4 findings...
//	11:32:06  What should I do next with the six?
//
// Three bubbles, thirty seconds and one piece of work between them, and the
// first two are the agent talking to itself. Dale read that thread and said
// it was "not fluid ... talking about 2 different jobs" - because when two jobs
// are each doing this, six messages are interleaved and none of them says which
// job it belongs to in words a person would use.
func TestAJobSpeaksOnOneLine(t *testing.T) {
	a := oneJob(t)
	say := func(kind, text string, options ...string) {
		a.tell(chat.Line{Agent: "overseer", Job: "t0060", Who: chat.Agent,
			Kind: kind, Text: text, Options: options}, func(string) {})
	}
	say("start", "Picked up Watch the harness.")
	say("step", "Recorded your approval against all six open Round 4 findings.")
	say("ask", "What should I do next with the six?",
		"Write 4.8 as an exact change", "Do the same for all six")

	lines := said(a)
	if len(lines) != 1 {
		var got []string
		for _, l := range lines {
			got = append(got, l.Kind+":"+l.Text)
		}
		t.Fatalf("a job said %d things, want 1:\n  %s", len(lines), strings.Join(got, "\n  "))
	}
	l := lines[0]
	if l.Kind != "ask" {
		t.Errorf("kind = %q, want ask - the question is what the line is now", l.Kind)
	}
	// The step's summary is the sentence before the question, not a message of
	// its own. A colleague says "recorded your approval - what next?"; they do
	// not send those as two texts.
	if !strings.Contains(l.Text, "Recorded your approval") {
		t.Errorf("the summary was dropped: %q", l.Text)
	}
	if !strings.Contains(l.Text, "What should I do next") {
		t.Errorf("the question is missing: %q", l.Text)
	}
	if len(l.Options) != 2 {
		t.Errorf("the choices did not land on the line: %v", l.Options)
	}
}

// Answered, and back to work. The line goes back to being a running commentary
// and must not keep the buttons from the question that was settled.
func TestTheChoicesGoWhenTheQuestionDoes(t *testing.T) {
	a := oneJob(t)
	say := func(kind, text string, options ...string) {
		a.tell(chat.Line{Agent: "overseer", Job: "t0060", Who: chat.Agent,
			Kind: kind, Text: text, Options: options}, func(string) {})
	}
	say("start", "Picked up Watch the harness.")
	say("ask", "Which first?", "4.8", "4.6")
	say("step", "Started on 4.8.")

	lines := said(a)
	if len(lines) != 1 {
		t.Fatalf("said %d things, want 1", len(lines))
	}
	if lines[0].Kind != "progress" {
		t.Errorf("kind = %q, want progress - it is working again", lines[0].Kind)
	}
	if len(lines[0].Options) != 0 {
		t.Errorf("stale choices survived the answer: %v", lines[0].Options)
	}
}

// Two things do not fold, on purpose. A failure and an approval gate each stop
// everything, and a message that stops everything has earned its own place in
// the conversation rather than quietly replacing the last one.
func TestAFailureAndAGateKeepTheirOwnLine(t *testing.T) {
	a := oneJob(t)
	say := func(kind, text string) {
		a.tell(chat.Line{Agent: "overseer", Job: "t0060", Who: chat.Agent,
			Kind: kind, Text: text}, func(string) {})
	}
	say("start", "Picked up Watch the harness.")
	say("gate", "Before I do this I need your approval.")
	say("failed", "I had to stop: out of credit.")

	if n := len(said(a)); n != 3 {
		t.Fatalf("said %d things, want 3 - the gate and the failure stand alone", n)
	}
}

// A held question is cleared along with the question itself. Left behind, the
// job would sit holding a question that had already been answered and never be
// released again.
func TestAnsweringClearsTheHold(t *testing.T) {
	a := oneJob(t)
	if err := a.store.UpdateTask("t0060", func(u *store.Task) {
		u.Status, u.Asking, u.Held = store.StatusAsking, "which one?", true
		u.Options = []string{"a", "b"}
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Approve("t0060", "publish"); err != nil {
		t.Fatal(err)
	}
	got, _ := a.store.Task("t0060")
	if got.Asking != "" || got.Held || len(got.Options) != 0 {
		t.Fatalf("the question outlived its answer: asking=%q held=%v options=%v",
			got.Asking, got.Held, got.Options)
	}
}
