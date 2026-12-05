package main

import (
	"strings"
	"testing"
)

// A chat line that numbered its choices in prose arrives with them split out, so
// the viewer never has to split them itself.
//
// There were two parsers for this, in two languages, and they did not match the
// same thing: the Go one accepted "1)" and "1.", the JavaScript one accepted "1)"
// only. A bot numbering its choices "1." got buttons on a phone and a wall of
// prose in the viewer. One parser, in Go, on the way out.
func TestAProseNumberedLineArrivesAlreadySplit(t *testing.T) {
	line := lineOptions(nil, "Ready to publish? 1. yes, publish it 2. no, hold it")
	if len(line) != 2 {
		t.Fatalf("options = %v, want the two the agent numbered", line)
	}
	if !strings.Contains(strings.Join(line, "|"), "publish it") {
		t.Errorf("the words were lost: %v", line)
	}
}

// The agent's own list is never second-guessed. A scrape is the shim for a bot
// that wrote prose anyway, not something that runs over a good list.
func TestAListedLineIsLeftAlone(t *testing.T) {
	given := []string{"publish it now", "hold it until Friday"}
	got := lineOptions(given, "Ready to publish? 1) yes 2) no")
	if len(got) != 2 || got[0] != "publish it now" {
		t.Errorf("the agent's own options were overwritten by a scrape: %v", got)
	}
}

// Prose with numbers in it is not a menu. Scraping it would offer answers nobody
// meant.
func TestOrdinaryProseIsNotTurnedIntoChoices(t *testing.T) {
	if got := lineOptions(nil, "I have drafted posts 1, 2 and 4 so far."); len(got) != 0 {
		t.Errorf("a sentence became a menu: %v", got)
	}
}

// When the choices were scraped out of the text, the text they came from must not
// be shown as well. The viewer renders the line's words and the buttons, so a line
// left whole would read "1. yes, publish it 2. no, hold it" above two buttons
// saying the same thing.
func TestAScrapedLineLosesTheProseItWasScrapedFrom(t *testing.T) {
	ask, opts := lineAsk(nil, "Ready to publish?\n1. yes, publish it\n2. no, hold it")
	if len(opts) != 2 {
		t.Fatalf("options = %v, want two", opts)
	}
	if strings.Contains(ask, "1.") || strings.Contains(ask, "hold it") {
		t.Errorf("the choices were left in the text as well: %q", ask)
	}
	if !strings.Contains(ask, "Ready to publish?") {
		t.Errorf("the question itself was lost: %q", ask)
	}
}

// A line the agent gave a proper list for is shown exactly as it was written. Its
// text is its own words, not something to edit.
func TestAListedLineKeepsItsTextWhole(t *testing.T) {
	want := "Ready to publish? I would hold it until Friday myself."
	ask, opts := lineAsk([]string{"publish now", "hold it"}, want)
	if ask != want {
		t.Errorf("a listed line had its text rewritten: %q", ask)
	}
	if len(opts) != 2 {
		t.Errorf("options = %v", opts)
	}
}
