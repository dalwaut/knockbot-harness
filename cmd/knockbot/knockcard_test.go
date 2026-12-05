package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// atAGate is the job as it really was on t0037: parked at a step marked
// approval:required, with the runner still holding the copy it had before it
// parked it.
func atAGate(t *testing.T) (*app, store.Task) {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	flows := filepath.Join(home, "workflows")
	for _, d := range []string{state, flows} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(flows, "post.json"), []byte(`{
      "id":"post","name":"Post","result":{"requirement":"a post live"},
      "steps":[{"id":"draft","do":"write it","next":"publish"},
               {"id":"publish","approval":"required","do":"put it live"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// What the store holds: parked, asking, not yet approved.
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte(`{
      "agents":[{"id":"poster","name":"Poster"}],
      "tasks":[{"id":"t0037","agent":"poster","project":"boxwood",
                "title":"Weekly Boxwood post","status":"waiting on you",
                "workflow":"post","step":"publish","asking":"put it live"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	// What the runner hands the knocker: the same job as it was before it was
	// parked. This is the copy the bug was built from.
	stale := store.Task{ID: "t0037", Agent: "poster", Project: "boxwood",
		Title: "Weekly Boxwood post", Status: store.StatusRunning,
		Workflow: "post", Step: "publish"}
	return &app{layout: l, store: st}, stale
}

func labels(rows telegram.Rows) string {
	var out []string
	for _, r := range rows {
		for _, b := range r {
			out = append(out, b.Label+"="+b.Data)
		}
	}
	return strings.Join(out, " | ")
}

// A knock is built from the job as it stands now, not as the runner held it.
// The runner parks the job and then knocks, so its own copy still says
// "running" with nothing being asked - and a card built from that carries no
// answer buttons at all.
func TestAKnockIsBuiltFromTheJobAsItStandsNow(t *testing.T) {
	a, stale := atAGate(t)
	fresh, k, card := a.knockCard(stale, "Needs your approval before it runs: put it live")
	if fresh.Status != store.StatusAsking {
		t.Errorf("the knock was built from a %q job, not the parked one", fresh.Status)
	}
	if !k.Asking {
		t.Error("the knock does not know it is a question, so it reads as news")
	}
	if card.Asking == "" {
		t.Error("the card carries no question, so it offers nothing to answer")
	}
}

// A gate is not a free-text question: "Go ahead" answers with words, and words
// do not open a gate. The knock must carry Approve, naming the step.
func TestAGateKnockCarriesApproveAndNotJustGoAhead(t *testing.T) {
	a, stale := atAGate(t)
	_, _, card := a.knockCard(stale, "Needs your approval before it runs: put it live")
	if card.GateStep != "publish" {
		t.Fatalf("gate step = %q, so the card does not know it is a gate", card.GateStep)
	}
	got := labels(card.Buttons())
	if !strings.Contains(got, telegram.VerbApprove+":t0037:publish") {
		t.Errorf("no Approve button on a gate knock: %s", got)
	}
	if strings.Contains(got, telegram.VerbAnswer+":t0037:yes, go ahead") {
		t.Errorf("a gate offered a worded answer, which cannot open it: %s", got)
	}
}

// Past the gate, the same step asking an ordinary question is an ordinary
// question: worded answers, no Approve.
func TestAnApprovedStepAsksAnOrdinaryQuestion(t *testing.T) {
	a, stale := atAGate(t)
	if err := a.store.Approve("t0037", "publish"); err != nil {
		t.Fatal(err)
	}
	if err := a.store.UpdateTask("t0037", func(x *store.Task) {
		x.Status = store.StatusAsking
		x.Asking = "Publish it now?"
	}); err != nil {
		t.Fatal(err)
	}
	_, _, card := a.knockCard(stale, "Publish it now?")
	if card.GateStep != "" {
		t.Errorf("an approved step still reads as a gate (%q)", card.GateStep)
	}
	got := labels(card.Buttons())
	if !strings.Contains(got, telegram.VerbAnswer+":t0037:yes, go ahead") {
		t.Errorf("no one-tap answer on an ordinary question: %s", got)
	}
}
