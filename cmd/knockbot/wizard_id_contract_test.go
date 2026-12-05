package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// A connection's id is derived twice: here, when the capability is created, and
// in the viewer, when it is tested and when its key is saved. The two disagreed.
// The server took c.ID first and fell back to the name; the viewer took the name
// first. So any connection whose id was not simply its slugified name was tested
// under an id that had never existed - "no capability vault-todo-file" - and the
// key was saved to that same absent id, which is the worse half: saving looked
// like it had worked.
//
// The rule now lives in one order and this holds the viewer to it. It reads the
// source rather than trusting a comment, because a comment cannot go red.
func TestTheViewerDoesNotInventAConnectionID(t *testing.T) {
	src, err := os.ReadFile("../../web/wizard.js")
	if err != nil {
		t.Skipf("viewer source not readable: %v", err)
	}
	body := string(src)

	// The server's order, for the record: c.ID first.
	if got := slug(firstNonEmpty("vault-todo", "Vault todo file")); got != "vault-todo" {
		t.Fatalf("the server no longer prefers the id: %q", got)
	}

	// Anything deriving an id from a connection's NAME before its id is the bug.
	bad := regexp.MustCompile(`slugify\(\s*c\.name\s*\|\|`)
	if loc := bad.FindString(body); loc != "" {
		t.Errorf("web/wizard.js derives a connection id from its name first (%q). "+
			"The capability is created under c.id, so this tests and saves to an id "+
			"that may never have existed.", loc)
	}
	// And it must still derive one the right way round somewhere, or the test is
	// passing because the code vanished.
	if !strings.Contains(body, "slugify(c.id || c.name)") {
		t.Error("web/wizard.js no longer derives a connection id at all — check the fix is still there")
	}
}
