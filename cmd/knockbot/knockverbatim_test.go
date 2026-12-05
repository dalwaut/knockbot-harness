package main

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// withTasks is an app over a state file holding exactly these tasks.
func withTasks(t *testing.T, tasksJSON string) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"),
		[]byte(`{"agents":[{"id":"scout","name":"Scout"},{"id":"scribe","name":"Scribe"}],
                 "tasks":[`+tasksJSON+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	return &app{layout: l, store: st}
}

// The payload the spec says the first command routine will carry. The prose
// pipeline in the formatter changes both halves of it: it reflows the inline
// "1) … 2) …" onto separate lines, and wraps the .jpg in a code span, which
// splits the URL and kills its auto-link. The runner hands the body over
// untouched; this is the layer one hop further on that used to mangle it.
func TestACommandTasksKnockIsNotReformatted(t *testing.T) {
	a := withTasks(t, `{"id":"t0091","agent":"scout","project":"vela",
      "title":"Event decisions","status":"done","command":"vela-scout apply","place":"/tmp"}`)
	body := "Vela events: 3 posted, 1 held back.\n\n" +
		"Held back: Seafood Festival — 1) the date moved and 2) the flyer is old.\n" +
		"Image: https://vela.example/wp-content/uploads/2025/10/harbor-photo.jpg"

	task, _ := a.task("t0091")
	_, k, _ := a.knockCard(task, body)

	if !k.Verbatim {
		t.Fatal("a command task's knock is not marked verbatim — the formatter " +
			"will rewrite a payload that has to arrive exactly")
	}
	_, sent, ok := strings.Cut(k.Format(), "\n\n")
	if !ok {
		t.Fatalf("no body in the knock: %q", k.Format())
	}
	if got := html.UnescapeString(sent); got != body {
		t.Errorf("the body was rewritten.\nwant: %q\ngot:  %q", body, got)
	}
}

// An ordinary job's knock is still prose and is still tidied up, which is what
// every other agent on this fleet knocks with.
func TestAnOrdinaryKnockIsStillFormatted(t *testing.T) {
	a := withTasks(t, `{"id":"t0044","agent":"scribe","project":"Boxwood",
      "title":"Weekly post","status":"waiting on you","asking":"which draft?"}`)

	task, _ := a.task("t0044")
	_, k, _ := a.knockCard(task, "Which draft? 1) post-2-draft.md 2) post-3-draft.md")

	if k.Verbatim {
		t.Fatal("an ordinary job's knock was marked verbatim")
	}
	got := k.Format()
	if !strings.Contains(got, "\n1) ") || !strings.Contains(got, "<code>post-2-draft.md</code>") {
		t.Errorf("an ordinary knock stopped being tidied up: %q", got)
	}
}
