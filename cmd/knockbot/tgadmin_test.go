package main

import "testing"

// The first line is the title and the rest is the brief. Keeping the whole
// message as the brief repeats the title inside it, which reads as though the
// job was told the same thing twice.
func TestSplitTitle(t *testing.T) {
	title, brief := splitTitle("Boxwood Post 2\nReview the ideas file and suggest topics.")
	if title != "Boxwood Post 2" {
		t.Errorf("title = %q", title)
	}
	if brief != "Review the ideas file and suggest topics." {
		t.Errorf("brief = %q — the title should not be repeated inside it", brief)
	}
	// One line is both, because it is all there is.
	title, brief = splitTitle("Just the one line")
	if title != "Just the one line" || brief != "Just the one line" {
		t.Errorf("single line: %q / %q", title, brief)
	}
}
