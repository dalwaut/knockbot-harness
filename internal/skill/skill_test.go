package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dirWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A skill's body is how to use a tool and the ways it can be used.
//
// Dale, 2026-10-06: "an agent could have the email skill and use it in a workflow
// to check the emails and draft responses to certain clients, that skill can also be
// used to search the gmail for other emails and edit drafts or other things. bots are
// not locked down to only what the workflow and routine say."
//
// The registry holds the grant. This holds the know-how, which is the reusable part.
func TestASkillHasABodyToRead(t *testing.T) {
	dir := dirWith(t, map[string]string{
		"draft-email.md": "# Drafting email\n\nSearch before you write.\n",
	})
	body, ok := Read(dir, "draft-email")
	if !ok {
		t.Fatal("a skill with a body reported none")
	}
	if !strings.Contains(body, "Search before you write") {
		t.Errorf("the body is not what was written: %q", body)
	}
}

// A skill with no body is the normal case and not an error: most grants are a
// mechanism with nothing to explain.
func TestNoBodyIsNotAnError(t *testing.T) {
	if _, ok := Read(dirWith(t, nil), "web-search"); ok {
		t.Error("a skill with no file reported a body")
	}
}

// An id is a filename, and a filename is not a path. A skill called
// "../../etc/passwd" must not read one.
func TestAnIDCannotEscapeTheFolder(t *testing.T) {
	dir := dirWith(t, map[string]string{"ok.md": "fine"})
	outside := filepath.Join(filepath.Dir(dir), "secret.md")
	if err := os.WriteFile(outside, []byte("not yours"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../secret", "../../etc/passwd", "/etc/passwd", "a/b"} {
		if body, ok := Read(dir, bad); ok {
			t.Errorf("%q read something outside the folder: %q", bad, body)
		}
	}
}

// Which skills have a body, so a prompt can say where to look without guessing.
func TestHaveListsOnlyTheOnesWithABody(t *testing.T) {
	dir := dirWith(t, map[string]string{
		"draft-email.md":  "x",
		"publish-post.md": "y",
		"notes.txt":       "not a skill body",
		"README":          "nor this",
	})
	got := Have(dir)
	if len(got) != 2 || !got["draft-email"] || !got["publish-post"] {
		t.Errorf("Have = %v, want the two markdown files", got)
	}
}

// Writing keeps what it replaced, because a skill body is what an agent actually
// knows how to do: an edit that makes one worse should be a file copy from undone.
func TestWritingKeepsWhatItReplaced(t *testing.T) {
	dir := dirWith(t, map[string]string{"draft-email.md": "the old way\n"})
	if err := Write(dir, "draft-email", "the new way\n"); err != nil {
		t.Fatal(err)
	}
	body, _ := Read(dir, "draft-email")
	if !strings.Contains(body, "the new way") {
		t.Errorf("the body did not change: %q", body)
	}
	kept, err := os.ReadDir(filepath.Join(dir, ".history"))
	if err != nil || len(kept) == 0 {
		t.Fatalf("nothing was kept: %v %v", kept, err)
	}
	old, _ := os.ReadFile(filepath.Join(dir, ".history", kept[0].Name()))
	if !strings.Contains(string(old), "the old way") {
		t.Errorf("the kept copy is not what was replaced: %q", old)
	}
}

// A first body needs no history, and does not fail for the want of one.
func TestAFirstBodyNeedsNoHistory(t *testing.T) {
	dir := dirWith(t, nil)
	if err := Write(dir, "new-skill", "how to do it\n"); err != nil {
		t.Fatal(err)
	}
	if body, ok := Read(dir, "new-skill"); !ok || !strings.Contains(body, "how to do it") {
		t.Errorf("the first body did not land: %q %v", body, ok)
	}
}

// An empty body is refused. A skill file with nothing in it reads as know-how that
// was written and then lost, which is worse than no file.
func TestAnEmptyBodyIsRefused(t *testing.T) {
	dir := dirWith(t, map[string]string{"draft-email.md": "the old way\n"})
	if err := Write(dir, "draft-email", "   \n"); err == nil {
		t.Error("a skill body was emptied")
	}
	if body, _ := Read(dir, "draft-email"); !strings.Contains(body, "the old way") {
		t.Errorf("it was emptied anyway: %q", body)
	}
}

// And writing cannot escape the folder either.
func TestWritingCannotEscapeTheFolder(t *testing.T) {
	dir := dirWith(t, nil)
	if err := Write(dir, "../escaped", "nope"); err == nil {
		t.Error("a write escaped the skills folder")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escaped.md")); err == nil {
		t.Error("it wrote outside the folder")
	}
}
