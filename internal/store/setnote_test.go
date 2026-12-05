package store

import "testing"

// A note and the code that wrote it are set together, because the failure this
// fixes was a note whose author was recorded somewhere else and drifted from it.
func TestSetNoteKeepsTheNoteAndItsAuthorTogether(t *testing.T) {
	var task Task
	task.SetNote("budget", "two steps in a row ran past 5m0s.")
	if task.Note == "" || task.NoteBy != "budget" {
		t.Errorf("note %q written by %q", task.Note, task.NoteBy)
	}

	// Clearing the note has to clear the author with it, or a resumed job keeps
	// the code of a failure it no longer has.
	task.SetNote("", "")
	if task.Note != "" || task.NoteBy != "" {
		t.Errorf("clearing left note %q by %q", task.Note, task.NoteBy)
	}
}

// Resume clears the note, so it must clear NoteBy too - otherwise a job that
// ran again still shows "(agent-paused)" beside nothing.
func TestResumeLeavesNoAuthorBehind(t *testing.T) {
	task := Task{Note: "agent paused", NoteBy: "agent-paused"}
	task.SetNote("agent-paused", "")
	if task.NoteBy != "" {
		t.Errorf("an empty note kept its author %q", task.NoteBy)
	}
}
