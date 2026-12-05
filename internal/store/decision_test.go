package store

import (
	"path/filepath"
	"testing"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func asked(t *testing.T, s *Store, decides string, options ...string) Task {
	t.Helper()
	task, err := s.AddTask(Task{Agent: "overseer", Project: "boxwood", Title: "Watch"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(task.ID, func(u *Task) {
		u.Status, u.Asking, u.Options, u.Decides =
			StatusAsking, "Which of these should I fix first?", options, decides
	}); err != nil {
		t.Fatal(err)
	}
	return task
}

// A finding used to be approved in prose, in a Call column in a Markdown file
// in the vault. On 2026-09-25 that column held three different phrasings of
// "approved", every one written by the agent whose work was being approved -
// which is not a gate, because there is nothing to check and nothing stops the
// asker writing the answer it wanted.
func TestAnApprovalIsSomethingCodeCanCheck(t *testing.T) {
	s := open(t)
	task := asked(t, s, "agent-system-2026-09-24/4.8", "Record your answer before acting on it")

	if _, ok := s.Decided("agent-system-2026-09-24/4.8"); ok {
		t.Fatal("decided before anybody was asked")
	}
	d, recorded, err := s.Answer(task.ID, "Record your answer before acting on it", "Dale")
	if err != nil || !recorded {
		t.Fatalf("recorded=%v err=%v", recorded, err)
	}
	if !d.Yes {
		t.Error("picking one of the choices it offered is a yes")
	}
	got, ok := s.Decided("agent-system-2026-09-24/4.8")
	if !ok || !got.Yes || got.By != "Dale" {
		t.Fatalf("read back wrong: %+v (found=%v)", got, ok)
	}
	// And the question is settled like any other.
	after, _ := s.Task(task.ID)
	if after.Asking != "" || after.Decides != "" || after.Status != StatusWaiting {
		t.Errorf("the question outlived its answer: %+v", after)
	}
}

// An ordinary question decides nothing. Recording every answer as an approval
// would mean "how is it going" unlocking a change.
func TestAnOrdinaryQuestionDecidesNothing(t *testing.T) {
	s := open(t)
	task := asked(t, s, "")
	if _, recorded, err := s.Answer(task.ID, "the second one", "Dale"); recorded || err != nil {
		t.Fatalf("recorded=%v err=%v — nothing said this settled anything", recorded, err)
	}
	if len(s.Decisions()) != 0 {
		t.Error("a decision appeared from a question that decides nothing")
	}
}

// "Leave the two new ones for now" is a real answer and an obvious no. A gate
// that reads every answer as approval is not a gate, it is a delay.
func TestARefusalIsNotAnApproval(t *testing.T) {
	for _, answer := range []string{
		"No, stop it", "Leave the two new ones for now", "not now",
		"don't do that yet", "later", "skip it",
	} {
		s := open(t)
		task := asked(t, s, "row/4.8", "Fix it now", "Leave the two new ones for now")
		d, recorded, err := s.Answer(task.ID, answer, "Dale")
		if err != nil || !recorded {
			t.Fatalf("%q: recorded=%v err=%v", answer, recorded, err)
		}
		if d.Yes {
			t.Errorf("%q was read as approval", answer)
		}
	}
}

// Asked again and answered differently, the new answer is the one that counts -
// not a second row contradicting the first.
func TestDecidingAgainReplacesTheAnswer(t *testing.T) {
	s := open(t)
	first := asked(t, s, "row/4.8", "Fix it now")
	if _, _, err := s.Answer(first.ID, "Fix it now", "Dale"); err != nil {
		t.Fatal(err)
	}
	second := asked(t, s, "row/4.8", "Fix it now")
	if _, _, err := s.Answer(second.ID, "No, stop it", "Dale"); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Decisions()); n != 1 {
		t.Fatalf("%d decisions about one thing, want 1", n)
	}
	if d, _ := s.Decided("row/4.8"); d.Yes {
		t.Error("the old approval survived being reversed")
	}
}

// The plain yes-or-no buttons every surface offers have to read correctly, or
// the commonest answer of all is misfiled.
func TestTheYesAndNoButtonsReadRight(t *testing.T) {
	if !SaysYes("yes, go ahead", nil) {
		t.Error(`"yes, go ahead" is the app's own approve button`)
	}
	if SaysYes("", nil) {
		t.Error("silence is not approval")
	}
	if SaysYes("no, stop it", nil) {
		t.Error(`"no, stop it" is the refuse button`)
	}
}

// Ticking several boxes is still choosing to have them done.
//
// A pick-many answer arrives as its choices joined with "; ", and the first
// version compared the whole string against each single option - so every
// multiple choice Dale made was filed as NOT approved. These are his real
// answers from 2026-09-25, read back out of the store:
func TestATickedListIsAnApproval(t *testing.T) {
	offered := []string{
		"Put the overseer-eyes server in the source I can search",
		"Give me read access to the harness log file",
		"Make service_health say which file and window it reads",
		"Hand it to a coding agent on the registered codebase",
		"Leave it as filed and stop checking",
	}
	yes := "Put the overseer-eyes server in the source I can search; " +
		"Make service_health say which file and window it reads"
	if !SaysYes(yes, offered) {
		t.Error("two things he asked for, filed as a refusal")
	}
	if SaysYes("Leave it as filed and stop checking", offered) {
		t.Error("a refusal read as approval")
	}
	// Mixed is not a clean yes. Picking a thing to do and leaving it for now in
	// the same breath is a conversation, and a gate that unlocks on it is
	// reading what it hoped for.
	if SaysYes(offered[0]+"; "+offered[4], offered) {
		t.Error("a contradictory answer unlocked the gate")
	}
	// "Nothing new, keep watching" is the option that means carry on as you are.
	if SaysYes("Nothing new, keep watching", []string{"Nothing new, keep watching"}) {
		t.Error(`"nothing new" read as approval`)
	}
	// And a single pick still works.
	if !SaysYes(offered[0], offered) {
		t.Error("one ticked box stopped counting")
	}
}

// Putting something down is not permission to pick it up.
//
// The rule "any option offered is a yes" is true only while none of the options
// is a deferral, and a findings round always offers one. These are the real
// options 4.2 was answered from on 2026-09-25, and the real answer: "Park 4.2
// and take 4.6 next" was recorded as an approval OF 4.2, which is the single
// answer that means do not build it. The record then said Dale had approved
// work he had asked to be left alone, in his name.
func TestADeferralIsNotAnApproval(t *testing.T) {
	offered := []string{
		"Build 4.2 now",
		"Park 4.2 and take 4.6 next",
		"Hold 4.2 until the log records again",
		"Defer the whole round",
	}
	for _, no := range []string{
		"Park 4.2 and take 4.6 next",
		"Hold 4.2 until the log records again",
		"Defer the whole round",
		"2) Park 4.2 and take 4.6 next",
		"postpone it",
		"keep it open for now",
	} {
		if SaysYes(no, offered) {
			t.Errorf("%q unlocked the gate", no)
		}
	}
	// The one that does say build it still does.
	if !SaysYes("Build 4.2 now", offered) {
		t.Error("the option that asks for the work stopped counting")
	}
	// And a deferral ticked alongside a real choice is still not a clean yes.
	if SaysYes("Build 4.2 now; Park 4.2 and take 4.6 next", offered) {
		t.Error("a contradictory answer unlocked the gate")
	}
	// "hold" needs its space, or it eats every word that merely starts with it.
	// An option called "Holder rewrite" is a thing to do, not a deferral.
	if v := verdict("Holder rewrite", []string{"Holder rewrite"}); v != yesVerdict {
		t.Errorf(`"Holder rewrite" read as %v - "hold" matched a longer word`, v)
	}
	if v := verdict("Skipper on the roster", []string{"Skipper on the roster"}); v != yesVerdict {
		t.Errorf(`"Skipper on the roster" read as %v - "skip" matched a longer word`, v)
	}
	// This one was already broken before deferrals were added: an option that
	// begins with the letters of a refusal is not a refusal.
	if v := verdict("Note the failure and carry on",
		[]string{"Note the failure and carry on"}); v != yesVerdict {
		t.Errorf(`"Note the failure..." read as %v - "no" matched a longer word`, v)
	}
	if v := verdict("Waitlist the site", []string{"Waitlist the site"}); v != yesVerdict {
		t.Errorf(`"Waitlist the site" read as %v - "wait" matched a longer word`, v)
	}
}

// A number is how a choice is drawn, not what it says.
//
// The app numbered its buttons and sent the label - so "1) Fail the job and name
// the skill" arrived where the harness was matching against "Fail the job and
// name the skill". It matched nothing and was filed as a refusal. 4.2 is on the
// record as refused for exactly this, hours after Dale approved it, and
// pick-many had always sent bare text so the two surfaces disagreed.
func TestANumberedAnswerIsStillTheChoice(t *testing.T) {
	offered := []string{"Fail the job and name the skill", "Leave it as filed"}
	for _, given := range []string{
		"Fail the job and name the skill",
		"1) Fail the job and name the skill",
		"1. Fail the job and name the skill",
		"2: Fail the job and name the skill",
	} {
		if !SaysYes(given, offered) {
			t.Errorf("%q was read as a refusal", given)
		}
	}
	// A refusal keeps being one however it is numbered.
	if SaysYes("2) Leave it as filed", offered) {
		t.Error("a numbered refusal read as approval")
	}
	// And a number that is part of the answer is not a prefix to strip.
	if unnumber("4.2 is ready to build") != "4.2 is ready to build" {
		t.Errorf("mangled an answer that starts with a number: %q",
			unnumber("4.2 is ready to build"))
	}
}

// A finished command task never asked a question - it only knocked - so
// Answer must not put it back on the list. Doing so hands the dispatch loop a
// stale Command to run again, with whatever the reply actually said thrown
// away in Details, which a command task never reads: a duplicate run of
// whatever it does, with the correction silently lost. Runner.ReplyTo is
// where a reply to one is meant to be handled, starting a fresh job before
// Answer is ever reached - this guard is the fallback for the route that
// forgets that.
// The running case is the dangerous one and was not covered: the guard used to
// read "command AND finished", and Finished is done/failed/cancelled only. A
// reply naming a command task that was still running set it to waiting, and
// Claim then succeeded - the job it had just un-claimed was that agent's only
// running one - so the command ran a second time while the first was still
// going. Answer has no "is it actually asking?" precondition, so any reply
// naming the id gets here.
func TestAnsweringAFinishedCommandTaskDoesNotReopenIt(t *testing.T) {
	for _, status := range []string{StatusDone, StatusFailed, StatusCancelled,
		StatusRunning, StatusWaiting, StatusPaused, StatusAsking} {
		t.Run(status, func(t *testing.T) {
			s := open(t)
			task, err := s.AddTask(Task{Agent: "scout", Project: "vela",
				Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
				Status: status})
			if err != nil {
				t.Fatal(err)
			}

			if _, _, err := s.Answer(task.ID, "use the other image", "Dale"); err != nil {
				t.Fatal(err)
			}

			got, ok := s.Task(task.ID)
			if !ok {
				t.Fatal("the task vanished")
			}
			if got.Status != status {
				t.Errorf("status = %q, want %q - a reply must never move a command "+
					"task onto the list where dispatch can run it again", got.Status, status)
			}
			if got.Command == "" {
				t.Error("the command itself must survive too, or the guard is only cosmetic")
			}
		})
	}
}

// And the store will not hand a running command task out to be claimed again
// after a reply, which is the harm the guard exists to stop: Claim only refuses
// while that agent has something running, and answering used to be what cleared
// exactly that.
func TestAReplyCannotMakeARunningCommandTaskClaimable(t *testing.T) {
	s := open(t)
	task, err := s.AddTask(Task{Agent: "scout", Project: "vela", Title: "Event decisions",
		Command: "vela-scout apply", Place: "/tmp", Status: StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Answer(task.ID, "use the other image", "Dale"); err != nil {
		t.Fatal(err)
	}

	if s.Claim(task.ID) {
		t.Error("a reply made a running command task claimable — it would run twice, at once")
	}
	for _, c := range s.Claimable() {
		if c.ID == task.ID {
			t.Error("a running command task is on the claimable list after a reply")
		}
	}
}

// The guard is specific to a command task, not to "finished" in general: an
// ordinary job with no Command still reopens on a reply the way it always
// has - a ledger job closed and then answered on is not a loaded gun.
func TestAnsweringAFinishedOrdinaryJobStillReopensIt(t *testing.T) {
	s := open(t)
	task, err := s.AddTask(Task{Agent: "ledger", Project: "boxwood",
		Title: "Chase invoices", Status: StatusDone})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Answer(task.ID, "one more pass", "Dale"); err != nil {
		t.Fatal(err)
	}

	got, ok := s.Task(task.ID)
	if !ok {
		t.Fatal("the task vanished")
	}
	if got.Status != StatusWaiting {
		t.Errorf("status = %q, want waiting - an ordinary finished job "+
			"still reopens on a reply", got.Status)
	}
}
