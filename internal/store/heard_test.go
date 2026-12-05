package store

import (
	"testing"
	"time"
)

// On 2026-09-24 t0061 was answered from the phone, the reply call timed out,
// and the answer went with it: the job was still sitting on the same question
// hours later, asking as though nothing had been said. Recording the answer was
// the last thing the reply did, so anything failing before that lost it.
//
// So Heard writes the answer down first and settles nothing. The question has to
// still be standing afterwards - that is what lets the job knock again - and the
// answer has to still be there to knock with.
func TestAnAnswerIsKeptBeforeAnythingRunsOnIt(t *testing.T) {
	s := open(t)
	task := asked(t, s, "", "Stay on the question and knock me about it", "Resume on it")

	if err := s.Heard(task.ID, "Stay on the question and knock me about it", "Dale"); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Task(task.ID)
	if !ok {
		t.Fatal("the job went missing")
	}
	if got.Answered != "Stay on the question and knock me about it" {
		t.Errorf("the answer was not kept: %q", got.Answered)
	}
	if got.AnsweredBy != "Dale" || got.AnsweredAt == "" {
		t.Errorf("who answered and when was not kept: %q at %q", got.AnsweredBy, got.AnsweredAt)
	}
	if got.Asking == "" || got.Status != StatusAsking {
		t.Errorf("the question was settled by being heard: asking %q, status %q",
			got.Asking, got.Status)
	}
	if len(got.Options) != 2 {
		t.Errorf("the buttons went with it: %v", got.Options)
	}
}

// And once the question is genuinely settled the answer goes, or a job carries a
// stale answer into the next question it asks.
func TestSettlingTheQuestionClearsTheAnswerItWasHeardOn(t *testing.T) {
	s := open(t)
	task := asked(t, s, "", "Stay on the question and knock me about it")

	if err := s.Heard(task.ID, "Stay on the question and knock me about it", "Dale"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Answer(task.ID, "Stay on the question and knock me about it", "Dale"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(task.ID)
	if got.Answered != "" || got.AnsweredBy != "" || got.AnsweredAt != "" {
		t.Errorf("a settled question kept its heard answer: %q by %q at %q",
			got.Answered, got.AnsweredBy, got.AnsweredAt)
	}
	if got.Asking != "" || got.Status != StatusWaiting {
		t.Errorf("Answer stopped settling the question: asking %q, status %q",
			got.Asking, got.Status)
	}
}

// Snooze, Approve and Revise each clear a standing question too, and each has to
// take the answer with it for the same reason.
func TestEveryWayAQuestionEndsTakesTheAnswerWithIt(t *testing.T) {
	for _, end := range []struct {
		name string
		do   func(*Store, string) error
	}{
		{"snooze", func(s *Store, id string) error { return s.Snooze(id, time.Now().Add(time.Hour)) }},
		{"approve", func(s *Store, id string) error { return s.Approve(id, "3") }},
		{"revise", func(s *Store, id string) error { return s.Revise(id, "2", "not like that") }},
	} {
		t.Run(end.name, func(t *testing.T) {
			s := open(t)
			task := asked(t, s, "", "yes")
			if err := s.Heard(task.ID, "yes", "Dale"); err != nil {
				t.Fatal(err)
			}
			if err := end.do(s, task.ID); err != nil {
				t.Fatal(err)
			}
			if got, _ := s.Task(task.ID); got.Answered != "" {
				t.Errorf("%s left a stale answer behind: %q", end.name, got.Answered)
			}
		})
	}
}
