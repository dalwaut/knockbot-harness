package store

import "testing"

// A job that has been put away is not asking anything.
//
// Close used to set the timestamp and nothing else. t0066 was approved, went
// green and was merged into main, and after `knockbot close t0066` it was still
// on the record as `waiting on you`, still carrying its question and its four
// options. The rail badge beside the agent then read 2 with exactly one job open.
func TestClosingAJobSettlesTheQuestionItWasParkedOn(t *testing.T) {
	s := open(t)
	task := asked(t, s, "01 Findings.md Round 4 4.8", "Mark it built", "Leave it open")
	if err := s.Heard(task.ID, "Mark it built", "Dale"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(task.ID); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Task(task.ID)
	if !ok {
		t.Fatal("the job went missing")
	}
	if got.Closed == "" {
		t.Error("it was not closed")
	}
	if got.Status == StatusAsking {
		t.Error(`a closed job still reads "waiting on you" - this is what the badge counted`)
	}
	if !Finished(got.Status) {
		t.Errorf("a closed job must have an ending, got %q", got.Status)
	}
	if got.Asking != "" || len(got.Options) != 0 || got.PickMany || got.Decides != "" {
		t.Errorf("the question survived being closed: asking %q, %d options, decides %q",
			got.Asking, len(got.Options), got.Decides)
	}
	if got.Answered != "" || got.AnsweredBy != "" || got.AnsweredAt != "" {
		t.Errorf("the pending answer survived being closed: %q by %q", got.Answered, got.AnsweredBy)
	}
	if got.Note == "" {
		t.Error("nothing says why it ended")
	}
}

// `close --finished` closes work that already ended, and how it ended is the
// part worth keeping. Closing must not rewrite a failure as a success.
func TestClosingKeepsAnEndingItAlreadyHad(t *testing.T) {
	for _, status := range []string{StatusFailed, StatusCancelled, StatusDone} {
		s := open(t)
		task := asked(t, s, "", "one", "two")
		if err := s.UpdateTask(task.ID, func(u *Task) { u.Status = status }); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(task.ID); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Task(task.ID)
		if got.Status != status {
			t.Errorf("a %s job was closed as %s - closing is not an outcome", status, got.Status)
		}
		// The question still goes, whichever way it ended.
		if got.Asking != "" || len(got.Options) != 0 {
			t.Errorf("%s kept its question after closing", status)
		}
	}
}
