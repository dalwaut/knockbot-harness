package workspace

import (
	"strings"
	"testing"
)

// The notice shows what changed and what it means. The headline is written for
// somebody who already knows the codebase; the paragraph under it is the one
// that says whether the update matters to you - which is the whole reason it is
// worth reading rather than closing.
//
// It comes out of the commit message, because this codebase writes that
// paragraph on purpose. Nothing summarises it: a summary of a sentence written
// to be read is only that sentence, further from the truth.
func TestThePlainDescriptionIsTheCommitsOwnParagraph(t *testing.T) {
	body := "It arrived in the middle of the screen behind a backdrop, with\n" +
		"nothing to do but close it.\n\n" +
		"It is a card in the bottom right now.\n\n" +
		"Co-Authored-By: Claude Opus 5 (1M context) <noreply@anthropic.com>\n"
	got := firstParagraph(body)
	want := "It arrived in the middle of the screen behind a backdrop, with nothing to do but close it."
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A one-paragraph commit is the common case, and its trailer is the line right
// after the paragraph. Taking "the first few lines" would show the trailer -
// "Co-Authored-By: Claude" is not a description of anything.
func TestATrailerIsNotADescription(t *testing.T) {
	got := firstParagraph("Options now reach the viewer.\nCo-Authored-By: Claude <x@y>\n")
	if got != "Options now reach the viewer." {
		t.Errorf("got %q", got)
	}
	if got := firstParagraph("Co-Authored-By: Claude <x@y>\n"); got != "" {
		t.Errorf("a message with nothing but a trailer should describe nothing, got %q", got)
	}
}

// Long enough to say what it means, short enough to read in the corner of a
// screen, and cut at a word rather than mid-syllable.
func TestALongParagraphIsCutAtAWord(t *testing.T) {
	long := ""
	for range 60 {
		long += "deliberately verbose wording "
	}
	got := firstParagraph(long)
	if len(got) > 280 {
		t.Errorf("still %d characters", len(got))
	}
	// HasSuffix, not a byte index: "…" is three bytes, so got[len(got)-1:] is
	// the last third of it and never equal to the character.
	if !strings.HasSuffix(got, "…") {
		t.Errorf("no sign it was cut: %q", got[max(0, len(got)-14):])
	}
	if strings.HasSuffix(strings.TrimSuffix(got, "…"), " ") {
		t.Error("cut left a dangling space")
	}
}

// A body that is only sentences, with no blank line and no trailer, is still a
// description.
func TestAPlainBodyWithNoBlankLineWorks(t *testing.T) {
	if got := firstParagraph("One thing.\nAnd another.\n"); got != "One thing. And another." {
		t.Errorf("got %q", got)
	}
}
