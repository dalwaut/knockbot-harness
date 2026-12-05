package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/server"
)

// Same trap as the chat line above: a job's failure note is copied out of
// store.Task field by field, by hand, in three separate places - the viewer's
// wire struct, the Telegram board and card, and the CLI list. The code that
// wrote the note is worth nothing if it is added at the store and at the screen
// and dropped in one of the copies, which is exactly how "options" and
// "pick_many" were lost. So every copy is asserted to mention it by name.
func TestTheCodeThatWroteAFailureNoteReachesEveryReader(t *testing.T) {
	if !tags(reflect.TypeOf(server.Job{}))["note_by"] {
		t.Error("server.Job does not carry note_by, so the viewer can never show " +
			"what wrote a failure note")
	}
	for _, f := range []string{"viewerstate.go", "telegram.go", "jobs.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}
		if !strings.Contains(string(b), "NoteBy") {
			t.Errorf("%s copies a job's note without its author — a failure there "+
				"arrives on screen with no sign of what wrote it", f)
		}
	}
}
