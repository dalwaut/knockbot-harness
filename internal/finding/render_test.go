package finding

import (
	"strings"
	"testing"
)

// The readable shape, drawn from the fields.
//
// The decision comes before the evidence, and the evidence is folded away. A file
// and a line number in front of the question is what sent somebody to a second AI
// session to have the finding explained before they could answer it.
func TestTheDecisionComesBeforeTheEvidence(t *testing.T) {
	f := good()
	f.Ref = "overwatch/2026-10-06/1"
	md := f.Markdown()

	decision := strings.Index(md, "Should a conversation be able to use")
	evidence := strings.Index(md, "talk.go:141-145")
	switch {
	case decision < 0:
		t.Fatalf("the question is not in the document:\n%s", md)
	case evidence < 0:
		t.Fatalf("the evidence is not in the document:\n%s", md)
	case evidence < decision:
		t.Errorf("the evidence comes before the question:\n%s", md)
	}
}

// Not a table. Table cells holding three hundred words each are unreadable however
// good the content is, which is the reason this shape exists at all.
func TestAFindingIsNotATable(t *testing.T) {
	md := good().Markdown()
	for _, line := range strings.Split(md, "\n") {
		if strings.Count(line, "|") >= 2 {
			t.Errorf("a finding was rendered as a table row: %q", line)
		}
	}
}

// The answers are listed where a reader can see what they are choosing between,
// numbered the way the surfaces number them.
func TestTheAnswersAreListed(t *testing.T) {
	md := good().Markdown()
	for i, want := range []string{"Yes, if it needs no approval", "No, chat stays read-only"} {
		if !strings.Contains(md, want) {
			t.Errorf("option %d is missing: %s", i+1, want)
		}
	}
}

// An unanswered finding says so, in those words, because the old document said a
// blank meant agreement and this one must not be read the same way.
func TestAnUnansweredFindingSaysNobodyHasAnswered(t *testing.T) {
	md := good().Markdown()
	if !strings.Contains(strings.ToLower(md), "not answered") {
		t.Errorf("an unanswered finding does not say so:\n%s", md)
	}
	f := good()
	f.Answer = "No, chat stays read-only"
	md = f.Markdown()
	if strings.Contains(strings.ToLower(md), "not answered") {
		t.Errorf("an answered finding still says nobody answered:\n%s", md)
	}
	if !strings.Contains(md, "No, chat stays read-only") {
		t.Errorf("the answer is not shown:\n%s", md)
	}
}

// How sure it is appears, so a hunch can be told from a fact at a glance.
func TestConfidenceIsShown(t *testing.T) {
	f := good()
	f.Confidence = Hunch
	if md := f.Markdown(); !strings.Contains(md, "a hunch") {
		t.Errorf("a hunch is not marked as one:\n%s", md)
	}
}

// A finding with no fix renders without an empty heading. Not knowing the cure is
// honest, and a blank "Fix:" reads as the agent having forgotten to fill it in.
func TestNoFixMeansNoFixLine(t *testing.T) {
	f := good()
	f.Fix = ""
	if md := f.Markdown(); strings.Contains(md, "Fix:") {
		t.Errorf("a finding with no fix rendered an empty fix line:\n%s", md)
	}
}
