package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The routine form keeps a command in r.command whether or not the form is
// still showing it. Send that unconditionally and this sequence saves a
// command the form said had been discarded:
//
//	Set it up myself → Run a command → type a command
//	→ ✦ Describe it → Draft it → Create routine
//
// The chooser reads "Work from a brief", the command field is hidden, and a
// shell command runs twice a day on a client's live site. routineSave cannot
// catch it: workflow is empty, so its both-kinds refusal never fires, and an
// empty brief is exactly what a command routine normally has.
//
// The fix is to derive what is sent from the mode rather than to clear fields
// in whichever handler happens to abandon them - there are two such handlers
// already and the next one would forget. This holds the form to that, by
// reading the source, because a comment cannot go red.
func TestTheRoutineFormNeverSavesADiscardedCommand(t *testing.T) {
	src, err := os.ReadFile("../../web/routines.js")
	if err != nil {
		t.Skipf("viewer source not readable: %v", err)
	}
	body := string(src)

	payload := regexp.MustCompile(`(?s)const payload = \{.*?\};`).FindString(body)
	if payload == "" {
		t.Fatal("the routine form's save payload is not where this test looks for it — " +
			"find it and check the command is still derived from the mode")
	}

	// A bare r.command or r.place in the payload is the bug.
	for _, field := range []string{"command", "place"} {
		bare := regexp.MustCompile(field + `:\s*r\.` + field + `\s*[,}]`)
		if bare.MatchString(payload) {
			t.Errorf("web/routines.js sends %s straight off r:\n%s\n"+
				"derive it from ui.does, or a command typed and then abandoned is "+
				"still saved and still runs", field, payload)
		}
	}
	// And it must still be derived from the mode somewhere, or this is passing
	// because the field stopped being sent at all - which is its own bug: the
	// viewer would render a command routine it could not save.
	if !strings.Contains(payload, "runsCommand") {
		t.Error("web/routines.js no longer derives the command from the chooser's " +
			"mode — check the fix is still there, and that a command routine can " +
			"still be saved at all")
	}
	if !regexp.MustCompile(`const runsCommand = ui\.does === "__command"`).MatchString(body) {
		t.Error("the mode the payload is derived from is no longer read off ui.does")
	}
	// The Go side's sentinel-free contract: the two mode values are the form's
	// own and must not collide with a workflow id, which is why they are
	// prefixed. If they stop being prefixed a workflow called "command" is read
	// as the mode.
	for _, sentinel := range []string{`"__brief"`, `"__command"`} {
		if !strings.Contains(body, sentinel) {
			t.Errorf("the chooser's %s mode value is gone — an unprefixed one can "+
				"collide with a workflow id", sentinel)
		}
	}
}
