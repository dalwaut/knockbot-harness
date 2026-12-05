package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/finding"
)

func appWithFinding(t *testing.T) (*app, finding.Record) {
	t.Helper()
	a := folderApp(t)
	b, err := finding.Open(filepath.Join(t.TempDir(), "findings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a.found = b
	rec, err := b.Add("overwatch", "bb", finding.Finding{
		Breaks:     "A bot can see a connection and cannot use it.",
		Costs:      "Tasker said it was attached and the query was not permitted.",
		Choice:     "Should chat use a connection that needs no approval?",
		Options:    []string{"Yes, if it needs no approval", "No, chat stays read-only"},
		Confidence: finding.Certain,
		Evidence:   "15:46:36 · internal/runner/talk.go:141-145",
	})
	if err != nil {
		t.Fatal(err)
	}
	return a, rec
}

// Answering by the number on the button, because that is what a person reads off
// the list and types.
func TestAFindingIsAnsweredByItsNumber(t *testing.T) {
	a, rec := appWithFinding(t)
	if why := a.answerFinding(rec.Ref, "2"); why != "" {
		t.Fatal(why)
	}
	got, _ := a.found.Find(rec.Ref)
	if got.Answer != "No, chat stays read-only" {
		t.Errorf("answered with %q, want the second option", got.Answer)
	}
}

// And by the words, because a button in Telegram sends those.
func TestAFindingIsAnsweredByItsWords(t *testing.T) {
	a, rec := appWithFinding(t)
	if why := a.answerFinding(rec.Ref, "Yes, if it needs no approval"); why != "" {
		t.Fatal(why)
	}
	got, _ := a.found.Find(rec.Ref)
	if got.Answer != "Yes, if it needs no approval" {
		t.Errorf("answered with %q", got.Answer)
	}
}

// Anything else is refused, and the refusal lists what was on offer.
//
// A finding answered with something nobody offered is the prose Call column again:
// free text that reads like a decision and gates nothing.
func TestAnInventedAnswerIsRefusedAndTheOptionsAreShown(t *testing.T) {
	a, rec := appWithFinding(t)
	why := a.answerFinding(rec.Ref, "do whatever you think")
	if why == "" {
		t.Fatal("an invented answer was accepted")
	}
	if !strings.Contains(why, "No, chat stays read-only") {
		t.Errorf("the refusal does not say what was on offer: %s", why)
	}
	if got, _ := a.found.Find(rec.Ref); got.Settled() {
		t.Error("the refused answer was recorded")
	}
}

// The answer is also a decision, so code can read it and it outlives the document
// it was asked in. Findings used to be approved in prose in a Markdown Call column,
// which cannot gate anything.
func TestAnsweringAFindingAlsoRecordsADecision(t *testing.T) {
	a, rec := appWithFinding(t)
	if why := a.answerFinding(rec.Ref, "1"); why != "" {
		t.Fatal(why)
	}
	d, ok := a.store.Decided(rec.Ref)
	if !ok {
		t.Fatalf("no decision recorded against %s", rec.Ref)
	}
	if d.Answer != "Yes, if it needs no approval" {
		t.Errorf("the decision says %q", d.Answer)
	}
	if d.Asked == "" {
		t.Error("the decision did not keep the question, so it cannot be read later")
	}
}

// A reference nothing knows about says so plainly.
func TestAnUnknownReferenceIsRefused(t *testing.T) {
	a, _ := appWithFinding(t)
	if why := a.answerFinding("overwatch/1999-01-01/9", "1"); why == "" {
		t.Error("an unknown reference was accepted")
	}
}

// The list shows what is open and says nothing is agreed by default.
func TestTheListShowsOpenFindings(t *testing.T) {
	a, rec := appWithFinding(t)
	out := a.findingsReport("", false)
	if !strings.Contains(out, rec.Ref) {
		t.Errorf("the open finding is not in the list:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "not answered") {
		t.Errorf("the list does not say it is unanswered:\n%s", out)
	}
	if why := a.answerFinding(rec.Ref, "1"); why != "" {
		t.Fatal(why)
	}
	if out := a.findingsReport("", false); strings.Contains(out, rec.Ref) {
		t.Errorf("an answered finding is still on the open list:\n%s", out)
	}
	if out := a.findingsReport("", true); !strings.Contains(out, rec.Ref) {
		t.Errorf("--all does not show the answered one:\n%s", out)
	}
}

// A reference that is plainly a finding's but names no finding says so, instead of
// falling through to the yes-or-no path and complaining about the answer.
//
// `knockbot decide overwatch/1999-01-01/7 1` answered "say yes or no, not \"1\"",
// which is true of the generic path and useless here: the problem is the reference,
// not the answer, and the person is now looking at the wrong half of what they
// typed.
func TestAMistypedFindingReferenceSaysTheFindingIsUnknown(t *testing.T) {
	a, _ := appWithFinding(t)
	why := a.whyNotAFinding("overwatch/1999-01-01/7", "1")
	if why == "" {
		t.Fatal("a mistyped finding reference was passed through to the yes-or-no path")
	}
	if !strings.Contains(why, "overwatch/1999-01-01/7") {
		t.Errorf("the message does not name what was typed: %s", why)
	}
	if !strings.Contains(why, "findings") {
		t.Errorf("the message does not say how to list them: %s", why)
	}
}

// A real yes-or-no decision about something that is not a finding still works. This
// must not start swallowing every reference.
func TestANonFindingReferenceStillTakesYesOrNo(t *testing.T) {
	a, _ := appWithFinding(t)
	if why := a.whyNotAFinding("round4/4.8", "yes"); why != "" {
		t.Errorf("a plain yes-or-no decision was refused: %s", why)
	}
	if why := a.whyNotAFinding("some-ticket-123", "no"); why != "" {
		t.Errorf("a plain yes-or-no decision was refused: %s", why)
	}
	// With its reason, which is the documented form and the one in the usage text:
	//   knockbot decide round4/4.8 yes "fix it, one row at a time"
	// The verdict is the second word; everything after it is why. Joining the lot
	// and testing that for yes-or-no broke exactly this, and the first version of
	// this test missed it by only ever passing a bare "yes".
	if why := a.whyNotAFinding("round4/4.8", "yes", "fix", "it"); why != "" {
		t.Errorf("a yes-or-no decision with its reason was refused: %s", why)
	}
}
