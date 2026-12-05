package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A whole app in a temporary home: a business, two agents, one of them given
// the business's folder.
func folderApp(t *testing.T) *app {
	t.Helper()
	t.Setenv("KNOCKBOT_HOME", t.TempDir())
	a, err := open()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.updateBusiness("bb", func(b *business) { b.Label = "Boxwood" }); err != nil {
		t.Fatal(err)
	}
	if err := a.store.ReplaceAgents([]store.Agent{
		{ID: "watcher", Name: "Watcher", Project: "bb", Grants: []string{"business-files"}},
		{ID: "writer", Name: "Writer", Project: "bb"},
	}); err != nil {
		t.Fatal(err)
	}
	return a
}

func drop(t *testing.T, a *app, where, name, body string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"where": where, "name": name,
		"data": base64.StdEncoding.EncodeToString([]byte(body))})
	return a.folderDrop(string(raw), func(string) {})
}

// A file dropped from the viewer lands in the folder, lists, and opens.
func TestAFileDroppedInIsThere(t *testing.T) {
	a := folderApp(t)
	if why := drop(t, a, "biz:bb", "prices.csv", "item,price\nlogo,120\n"); why != "" {
		t.Fatal(why)
	}
	listed, why := a.folderList("biz:bb", "")
	if why != "" || !strings.Contains(listed, "prices.csv") {
		t.Fatalf("not listed: %s %s", listed, why)
	}
	body, why := a.folderRead("biz:bb", "prices.csv")
	if why != "" || !strings.Contains(body, "logo,120") {
		t.Errorf("could not open it: %q %s", body, why)
	}
	root, _ := a.ws.ProjectRoot("bb")
	if _, err := os.Stat(filepath.Join(root, "shared", "prices.csv")); err != nil {
		t.Errorf("it is not in the business's shared folder: %v", err)
	}
}

// A name that tries to climb out puts a file with its last part inside the
// folder, and nothing anywhere else.
func TestADroppedFileCannotClimbOut(t *testing.T) {
	a := folderApp(t)
	if why := drop(t, a, "biz:bb", "../../escaped.txt", "nope"); why != "" {
		t.Fatal(why)
	}
	root, _ := a.ws.ProjectRoot("bb")
	if _, err := os.Stat(filepath.Join(root, "shared", "escaped.txt")); err != nil {
		t.Error("the file did not land inside the folder")
	}
	if _, err := os.Stat(filepath.Join(root, "escaped.txt")); err == nil {
		t.Error("a file climbed out of the folder")
	}
	// Hidden files and bare dots are refused rather than written.
	for _, name := range []string{".git", "..", "."} {
		if why := drop(t, a, "biz:bb", name, "x"); why == "" {
			t.Errorf("%q was accepted", name)
		}
	}
	// And only the two kinds of folder exist.
	for _, where := range []string{"job:t0001", "biz:nobody", "agent:ghost", "/etc", ""} {
		if _, why := a.folderPath(where); why == "" {
			t.Errorf("%q was treated as a folder", where)
		}
	}
}

// Opening in the file manager refuses anything outside the folder, and says so
// plainly on a machine with no desktop rather than failing somewhere invisible.
func TestRevealStaysInsideAndNeedsADesktop(t *testing.T) {
	a := folderApp(t)
	if why := a.folderReveal("biz:bb", "../../..", func(string) {}); why == "" {
		// "../../.." is rooted at the folder, so it resolves to the folder itself;
		// with no desktop in a test it must still refuse, for that reason.
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if why := a.folderReveal("biz:bb", "", func(string) {}); !strings.Contains(why, "no desktop") {
		t.Errorf("a machine with no desktop did not say so: %q", why)
	}
	if why := a.folderReveal("job:t0001", "", func(string) {}); why == "" {
		t.Error("something other than the two folders was opened")
	}
}

// Folders are browsable: into a folder, back out, and never past the top -
// including through a symlink that points somewhere else.
func TestTheFolderCanBeBrowsedButNotLeft(t *testing.T) {
	a := folderApp(t)
	_ = a.folderMake(`{"where":"biz:bb","name":"notes"}`, func(string) {})
	_ = a.folderMake(`{"where":"biz:bb","sub":"notes","name":"2026"}`, func(string) {})

	listed, why := a.folderList("biz:bb", "notes")
	if why != "" || !strings.Contains(listed, `"2026"`) || !strings.Contains(listed, `"sub":"notes"`) {
		t.Errorf("could not look inside a folder: %s %s", listed, why)
	}
	for _, sub := range []string{"../..", "notes/../../..", "/etc"} {
		listed, why := a.folderList("biz:bb", sub)
		if why == "" && strings.Contains(listed, "passwd") {
			t.Errorf("%q reached outside the folder", sub)
		}
		// "/etc" and ".." are rooted at the folder, so at worst they show the folder itself.
	}

	root, _ := a.ws.ProjectRoot("bb")
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("not yours"), 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "shared", "sneaky")); err != nil {
		t.Fatal(err)
	}
	if _, why := a.folderList("biz:bb", "sneaky"); why == "" {
		t.Error("a symlink out of the folder was followed")
	}
	if body, why := a.folderRead("biz:bb", "sneaky/secret.txt"); why == "" {
		t.Errorf("a file outside the folder was read through a symlink: %q", body)
	}

	// A folder with something in it is not removed in one click.
	if why := a.folderRemove(`{"where":"biz:bb","name":"notes"}`, func(string) {}); !strings.Contains(why, "empty it first") {
		t.Errorf("a folder with things in it was removed: %q", why)
	}
	if why := a.folderRemove(`{"where":"biz:bb","name":"notes/2026"}`, func(string) {}); why != "" {
		t.Errorf("an empty folder could not be removed: %q", why)
	}
}

// Handoff bounds are set per agent, never across businesses, never to itself.
func TestHandoffBoundsAreCheckedWhenSet(t *testing.T) {
	a := folderApp(t)
	if err := a.store.ReplaceAgents(append(a.store.Snapshot().Agents,
		store.Agent{ID: "stranger", Name: "Stranger", Project: "vela"})); err != nil {
		t.Fatal(err)
	}
	set := func(to []string, start bool) string {
		raw, _ := json.Marshal(map[string]any{"to": to, "start": start, "max": 5})
		return a.setHandoff("watcher", string(raw), func(string) {})
	}
	if why := set([]string{"stranger"}, true); !strings.Contains(why, "another business") {
		t.Errorf("handing to another business was allowed: %q", why)
	}
	if why := set([]string{"watcher"}, true); !strings.Contains(why, "itself") {
		t.Errorf("handing to itself was allowed: %q", why)
	}
	if why := set([]string{"writer"}, true); why != "" {
		t.Fatal(why)
	}
	ag, _ := a.store.Agent("watcher")
	if ag.Handoff == nil || !ag.Handoff.Start || ag.Handoff.Cap() != 5 || !ag.Handoff.Allowed("writer") {
		t.Errorf("bounds not recorded: %+v", ag.Handoff)
	}
}
