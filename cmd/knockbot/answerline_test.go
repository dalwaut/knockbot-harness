package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The mark has to land on the real line in the real log.
//
// Everything else about this change is provable without a store: whether a reply
// counts as a choice is a pure rule, and how a marked question draws is a browser
// check. What neither reaches is the join - finding the question this answer
// belongs to and amending it. That is the step that can silently do nothing: the
// wrong agent, the wrong kind, a line that was found but not written back.
func answerApp(t *testing.T) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte(`{
      "agents":[{"id":"overseer","name":"Overwatch"}],
      "tasks":[{"id":"t0080","agent":"overseer","project":"Boxwood",
                "title":"Watch the harness","status":"waiting on you",
                "asking":"What status does its row take?"}]}`), 0o600); err != nil {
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

func TestThePickedAnswerIsWrittenOntoTheQuestion(t *testing.T) {
	a := answerApp(t)
	options := []string{"Mark it built", "Leave it open", "Open a job for it"}
	ask := a.chat.Say(chat.Line{Agent: "overseer", Job: "t0080", Who: chat.Agent,
		Text: "The branch is green. What status does its row take?",
		Options: options, Kind: "ask"})
	// A later line about the same job, so the question is not simply the last one.
	a.chat.Say(chat.Line{Agent: "overseer", Job: "t0080", Who: chat.Agent,
		Text: "Still here.", Kind: "settled"})

	if !a.markAnswered("t0080", "Mark it built") {
		t.Fatal("an offered answer was not treated as a choice")
	}
	got, ok := a.chat.Latest("overseer", "t0080", "ask")
	if !ok {
		t.Fatal("the question went missing")
	}
	if got.ID != ask.ID {
		t.Errorf("marked the wrong line: %s, want %s", got.ID, ask.ID)
	}
	if got.Answer != "Mark it built" {
		t.Errorf("the choice did not land on the question: %q", got.Answer)
	}
	// The question survives being answered: it is what makes the record readable
	// later, and losing it is the fault this whole change is about.
	if got.Text == "" || len(got.Options) != 3 {
		t.Errorf("the question or its options were eaten: %q, %d options",
			got.Text, len(got.Options))
	}
	// Amended, not updated - a question that jumps to the bottom of the thread
	// appears after the answers to it, which is how it used to read.
	if got.When != ask.When {
		t.Errorf("the question moved in the thread: %q was %q", got.When, ask.When)
	}
}

func TestATypedReplyIsNotMarkedAsAChoice(t *testing.T) {
	a := answerApp(t)
	a.chat.Say(chat.Line{Agent: "overseer", Job: "t0080", Who: chat.Agent,
		Text: "What status does its row take?",
		Options: []string{"Mark it built", "Leave it open"}, Kind: "ask"})

	if a.markAnswered("t0080", "mark it built once you have told me why it went red") {
		t.Error("prose was swallowed as a choice - the message would have been deleted")
	}
	got, _ := a.chat.Latest("overseer", "t0080", "ask")
	if got.Answer != "" {
		t.Errorf("a typed reply was written on as a choice: %q", got.Answer)
	}
	// And a job nobody asked anything about has nothing to mark.
	if a.markAnswered("t0099", "Mark it built") {
		t.Error("a job that does not exist reported a marked question")
	}
}

// The drafts list reaches Telegram on the question's knock; the desk's copy of it
// must not be forwarded as well.
func TestTheDraftsLineIsNotForwardedTwice(t *testing.T) {
	if !knockKinds["drafts"] {
		t.Error("a drafts line would be sent to Telegram on top of the knock that carries it")
	}
}
