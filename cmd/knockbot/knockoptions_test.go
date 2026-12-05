package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// askingWithOptions is a job parked on a question the agent gave answers for, in
// the shape the prompt asks for: the question in "asking", the choices in
// "options", and nothing numbered in the text.
func askingWithOptions(t *testing.T, pickMany bool) (*app, store.Task) {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	many := "false"
	if pickMany {
		many = "true"
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte(`{
      "agents":[{"id":"poster","name":"Poster"}],
      "tasks":[{"id":"t0042","agent":"poster","project":"boxwood",
                "title":"This week's post","status":"waiting on you",
                "asking":"Which should go out first?",
                "options":["the ad rate card","the events roundup","neither yet"],
                "pick_many":`+many+`}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	stale := store.Task{ID: "t0042", Agent: "poster", Project: "boxwood",
		Title: "This week's post", Status: store.StatusRunning}
	return &app{layout: l, store: st}, stale
}

// The knock that reaches a phone must offer the answers the agent listed.
//
// telegram.Card had no Options field, so the card scraped the question text and
// found nothing whenever an agent followed its own instructions: the prompt says
// put the choices in "options", never number them yourself, never write them into
// the question as prose. A bot that obeyed got "Go ahead / Stop" on a phone, which
// answers a different question from the one it asked.
func TestAKnockCarriesTheOptionsTheAgentListed(t *testing.T) {
	a, stale := askingWithOptions(t, false)
	_, _, card := a.knockCard(stale, "Which should go out first?")

	if len(card.Options) != 3 {
		t.Fatalf("the card carries %d options, want 3", len(card.Options))
	}
	got := labels(card.Buttons())
	for _, want := range []string{"the ad rate card", "the events roundup", "neither yet"} {
		if !strings.Contains(got, want) {
			t.Errorf("no button for %q in: %s", want, got)
		}
	}
}

// A pick-several question must not become one tap per answer, because the first
// tap would decide and the rest be thrown away.
func TestAPickManyKnockNumbersItsAnswersInstead(t *testing.T) {
	a, stale := askingWithOptions(t, true)
	_, _, card := a.knockCard(stale, "Which should go out first?")

	if !card.PickMany {
		t.Fatal("the card does not know several answers can be chosen")
	}
	if strings.Contains(labels(card.Buttons()), "the ad rate card") {
		t.Error("a pick-several question offered one tap per answer")
	}
	if body := card.Render(); !strings.Contains(body, "1) the ad rate card") {
		t.Errorf("the answers were not numbered for a typed reply:\n%s", body)
	}
}
