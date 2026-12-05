package chat

import (
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func TestAnotherProcessWritingIsNotErased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.json")
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a.Say(Line{Agent: "poster", Who: You, Text: "morning"})

	// The CLI and the service hold their own handle on the same file. The one
	// that saves last must not lose what the other said.
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b.Say(Line{Agent: "poster", Who: Agent, Text: "morning - on the invoices"})
	a.Say(Line{Agent: "poster", Who: You, Text: "thanks"})

	if got := len(a.For("poster", 0)); got != 3 {
		t.Fatalf("kept %d lines, wanted all 3", got)
	}
}

func TestOnlyThatAgentsConversation(t *testing.T) {
	l, _ := Open(filepath.Join(t.TempDir(), "chat.json"))
	l.Say(Line{Agent: "poster", Who: You, Text: "a"})
	l.Say(Line{Agent: "ledger", Who: You, Text: "b"})
	if got := l.For("poster", 0); len(got) != 1 || got[0].Text != "a" {
		t.Errorf("crossed the streams: %+v", got)
	}
}

// A card that updates has to move with the conversation. Leaving it where it
// was first written means the news arrives ten messages above the bottom of the
// page, which reads as nothing having happened.
func TestAnUpdatedLineMovesToTheEnd(t *testing.T) {
	l, _ := Open(filepath.Join(t.TempDir(), "chat.json"))
	card := l.Say(Line{Agent: "poster", Job: "t1", Who: Agent, Kind: "progress", Text: "started"})
	l.Say(Line{Agent: "poster", Job: "t1", Who: Agent, Kind: "ask", Text: "which one?"})
	l.Say(Line{Agent: "poster", Job: "t1", Who: You, Text: "the second"})

	if !l.Update(card.ID, func(x *Line) { x.Text = "finished" }) {
		t.Fatal("nothing was updated")
	}
	lines := l.For("poster", 0)
	last := lines[len(lines)-1]
	if last.ID != card.ID || last.Text != "finished" {
		t.Fatalf("the card is at %q saying %q; it should be last, saying finished",
			last.ID, last.Text)
	}
	if len(lines) != 3 {
		t.Fatalf("moving the card changed the count to %d", len(lines))
	}
}

// An offer is settled where it was made. Update moves a line to the end because
// a progress card is news; a decision is not, and moving it would put "Declined"
// at the bottom of the conversation looking like the agent's latest word.
func TestAmendSettlesInPlace(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(filepath.Join(dir, "chat.json"))
	if err != nil {
		t.Fatal(err)
	}
	offer := l.Say(Line{Agent: "sentry", Who: Agent, Text: "Shall I?",
		Propose: &Proposal{Title: "Check the fleet", Brief: "look at every site"}})
	l.Say(Line{Agent: "sentry", Who: Agent, Text: "something later"})

	if !l.Amend(offer.ID, func(x *Line) { x.Propose.Declined = "2026-09-23T21:00:00" }) {
		t.Fatal("Amend did not find the line")
	}
	lines := l.For("sentry", 0)
	if lines[0].ID != offer.ID {
		t.Fatalf("the offer moved: got %s first, want %s", lines[0].ID, offer.ID)
	}
	if lines[0].Propose.Declined == "" {
		t.Fatal("the decision was not recorded")
	}

	// Update, by contrast, is meant to move.
	if !l.Update(offer.ID, func(x *Line) { x.Text = "changed" }) {
		t.Fatal("Update did not find the line")
	}
	lines = l.For("sentry", 0)
	if lines[len(lines)-1].ID != offer.ID {
		t.Fatal("Update should have moved the line to the end")
	}
}

// A full log must still hand out new ids. The id was len+1, and once the log
// reached Keep the trim held len at 400, so every line from then on was m0401 -
// and every reader that finds a line by id found the first of them. An answer
// was written onto the wrong line, the viewer drew one bubble for several, and
// the rail's "read up to" mark pointed at the oldest of the copies, so a
// conversation read on screen still counted as unread.
func TestIdsStayUniqueOnceTheLogIsFull(t *testing.T) {
	l, _ := Open(filepath.Join(t.TempDir(), "chat.json"))
	for i := 0; i < Keep+5; i++ {
		l.Say(Line{Agent: "poster", Who: Agent, Text: "x"})
	}
	seen := map[string]bool{}
	for _, x := range l.All() {
		if seen[x.ID] {
			t.Fatalf("id %s handed out twice", x.ID)
		}
		seen[x.ID] = true
	}
}

// A log already written with repeated ids is put right on the next write, not
// left broken for ever.
func TestRepeatedIdsAreRepaired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.json")
	l, _ := Open(path)
	l.Lines = []Line{{ID: "m0399", Text: "a"}, {ID: "m0401", Text: "b"}, {ID: "m0401", Text: "c"}}
	_ = store.WriteJSON(path, l)
	l.Say(Line{Agent: "poster", Who: Agent, Text: "d"})
	seen := map[string]bool{}
	for _, x := range l.All() {
		if seen[x.ID] {
			t.Fatalf("id %s still repeated: %+v", x.ID, l.All())
		}
		seen[x.ID] = true
	}
}

// An answered question is a record, not the job's living line. The next thing
// the job said used to overwrite it - its text, its options, its kind - so the
// question vanished the moment it was answered.
func TestAnAnsweredQuestionIsNotTheCard(t *testing.T) {
	l, _ := Open(filepath.Join(t.TempDir(), "chat.json"))
	ask := l.Say(Line{Agent: "poster", Job: "t1", Who: Agent, Kind: "ask", Text: "which?",
		Options: []string{"a", "b"}})
	if c, ok := l.Card("poster", "t1"); !ok || c.ID != ask.ID {
		t.Fatal("an open question should be the card")
	}
	l.Amend(ask.ID, func(x *Line) { x.Answer = "a" })
	if c, ok := l.Card("poster", "t1"); ok {
		t.Fatalf("picked answer: card is still %s", c.ID)
	}

	// Answered in words instead: the reply follows it, and that settles it too.
	ask2 := l.Say(Line{Agent: "poster", Job: "t2", Who: Agent, Kind: "ask", Text: "what now?"})
	l.Say(Line{Agent: "poster", Job: "t2", Who: You, Text: "publish it"})
	if c, ok := l.Card("poster", "t2"); ok {
		t.Fatalf("typed answer: card is still %s (question %s)", c.ID, ask2.ID)
	}
}
