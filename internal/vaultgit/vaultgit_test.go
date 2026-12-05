package vaultgit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// A hub like the one on homeserver, a KnockBot clone of it, and a second
// clone standing in for another machine on the fleet.
func setup(t *testing.T) (w *Writer, hub, other string) {
	t.Helper()
	root := t.TempDir()
	hub = filepath.Join(root, "vault.git")
	run(t, root, "git", "init", "--bare", "--initial-branch=main", hub)

	seed := filepath.Join(root, "seed")
	run(t, root, "git", "clone", "--quiet", hub, seed)
	must(t, os.MkdirAll(filepath.Join(seed, "Vault", "Agents", "Boxwood"), 0o755))
	must(t, os.MkdirAll(filepath.Join(seed, "Vault", "Reference"), 0o755))
	write(t, filepath.Join(seed, "Vault", "Agents", "Boxwood", "Post Ideas.md"), "# Ideas\n")
	write(t, filepath.Join(seed, "Vault", "Reference", "Something.md"), "# Something\n")
	run(t, seed, "git", "add", "-A")
	run(t, seed, "git", "commit", "--quiet", "-m", "seed")
	run(t, seed, "git", "push", "--quiet", "origin", "main")

	tree := filepath.Join(root, "vault")
	run(t, root, "git", "clone", "--quiet", hub, tree)
	// The git dir lives outside the work tree, where no agent can reach it.
	gitDir := filepath.Join(root, "vault.git.knockbot")
	must(t, os.Rename(filepath.Join(tree, ".git"), gitDir))

	other = filepath.Join(root, "other")
	run(t, root, "git", "clone", "--quiet", hub, other)

	lines := []string{}
	w = &Writer{GitDir: gitDir, Tree: tree, Machine: "homeserver (knockbot)",
		Log: func(s string) { lines = append(lines, s) }}
	return w, hub, other
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(body), 0o644))
}

func hubHas(t *testing.T, hub, path string) string {
	t.Helper()
	cmd := exec.Command("git", "--git-dir", hub, "show", "main:"+path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return string(out)
}

// The ordinary run: refresh, the agent writes a note, it reaches the hub.
func TestANoteWrittenByAnAgentReachesTheHub(t *testing.T) {
	w, hub, _ := setup(t)
	granted := filepath.Join(w.Tree, "Vault", "Agents", "Boxwood")

	must(t, w.Before())
	write(t, filepath.Join(granted, "Post Ideas.md"), "# Ideas\n- the one about ports\n")

	changed, err := w.After([]string{granted}, Message("t0041", "poster", "Log the ports story"))
	if err != nil || !changed {
		t.Fatalf("After: changed=%v err=%v", changed, err)
	}
	if got := hubHas(t, hub, "Vault/Agents/Boxwood/Post Ideas.md"); !strings.Contains(got, "the one about ports") {
		t.Errorf("the hub does not have the note: %q", got)
	}
	if log := run(t, w.Tree, "git", "--git-dir", w.GitDir, "log", "-1", "--format=%B", "main"); !strings.Contains(log, "Machine: homeserver (knockbot)") {
		t.Errorf("the commit does not say which machine wrote it: %q", log)
	}
}

// A step commits the folders it was granted and nothing else. An agent that
// wrote somewhere it should not have does not get that made permanent.
func TestOnlyTheGrantedFolderIsCommitted(t *testing.T) {
	w, hub, _ := setup(t)
	granted := filepath.Join(w.Tree, "Vault", "Agents", "Boxwood")

	must(t, w.Before())
	write(t, filepath.Join(granted, "Post Ideas.md"), "# Ideas\n- allowed\n")
	write(t, filepath.Join(w.Tree, "Vault", "Reference", "Something.md"), "# Something\nnot allowed\n")

	if _, err := w.After([]string{granted}, "t1: a note"); err != nil {
		t.Fatal(err)
	}
	if got := hubHas(t, hub, "Vault/Reference/Something.md"); strings.Contains(got, "not allowed") {
		t.Error("a write outside the granted folder was pushed")
	}
	if got := hubHas(t, hub, "Vault/Agents/Boxwood/Post Ideas.md"); !strings.Contains(got, "allowed") {
		t.Error("the granted folder was not pushed")
	}
}

// Nothing written is not a commit.
func TestAStepThatWroteNothingCommitsNothing(t *testing.T) {
	w, _, _ := setup(t)
	must(t, w.Before())
	changed, err := w.After([]string{filepath.Join(w.Tree, "Vault", "Agents", "Boxwood")}, "t1: nothing")
	if err != nil || changed {
		t.Errorf("changed=%v err=%v", changed, err)
	}
}

// Somebody else's machine pushed the same file while the step was running.
// Git can replay that automatically, and does.
func TestAChangeElsewhereIsRebasedOver(t *testing.T) {
	w, hub, other := setup(t)
	granted := filepath.Join(w.Tree, "Vault", "Agents", "Boxwood")
	must(t, w.Before())
	write(t, filepath.Join(granted, "Post Ideas.md"), "# Ideas\n- ours\n")

	// A different file, changed on another machine, pushed first.
	write(t, filepath.Join(other, "Vault", "Reference", "Something.md"), "# Something\ntheirs\n")
	run(t, other, "git", "add", "-A")
	run(t, other, "git", "commit", "--quiet", "-m", "theirs")
	run(t, other, "git", "push", "--quiet", "origin", "main")

	if _, err := w.After([]string{granted}, "t1: ours"); err != nil {
		t.Fatalf("a change to a different file should just rebase: %v", err)
	}
	if got := hubHas(t, hub, "Vault/Agents/Boxwood/Post Ideas.md"); !strings.Contains(got, "ours") {
		t.Error("our note did not survive the rebase")
	}
	if got := hubHas(t, hub, "Vault/Reference/Something.md"); !strings.Contains(got, "theirs") {
		t.Error("the other machine's change was lost")
	}
}

// The same file, both ends. There is no right answer without a person, so the
// rebase is abandoned, the tree goes back to the hub's version, and the caller
// is told the work is gone - never a half-finished rebase left behind.
func TestTheSameFileBothEndsIsAConflictAndNothingIsLeftHalfDone(t *testing.T) {
	w, hub, other := setup(t)
	granted := filepath.Join(w.Tree, "Vault", "Agents", "Boxwood")
	must(t, w.Before())
	write(t, filepath.Join(granted, "Post Ideas.md"), "# Ideas\n- ours\n")

	write(t, filepath.Join(other, "Vault", "Agents", "Boxwood", "Post Ideas.md"), "# Ideas\n- theirs\n")
	run(t, other, "git", "add", "-A")
	run(t, other, "git", "commit", "--quiet", "-m", "theirs")
	run(t, other, "git", "push", "--quiet", "origin", "main")

	_, err := w.After([]string{granted}, "t1: ours")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected a conflict, got %v", err)
	}
	if got := hubHas(t, hub, "Vault/Agents/Boxwood/Post Ideas.md"); !strings.Contains(got, "theirs") {
		t.Error("the other machine's version was not what survived")
	}
	// No rebase in progress, and the tree matches the hub.
	if _, err := os.Stat(filepath.Join(w.GitDir, "rebase-merge")); !os.IsNotExist(err) {
		t.Error("a rebase was left in progress")
	}
	if out, _ := w.git("status", "--porcelain"); out != "" {
		t.Errorf("the tree was left dirty: %q", out)
	}
	body, _ := os.ReadFile(filepath.Join(granted, "Post Ideas.md"))
	if !strings.Contains(string(body), "theirs") {
		t.Errorf("the file on disk is not the hub's version: %q", body)
	}
}

// KnockBot is the clone's only writer. Anything already in the tree when a step
// starts is a fault, not something to fold into somebody's note.
func TestAnAlreadyDirtyTreeIsReportedNotMerged(t *testing.T) {
	w, _, _ := setup(t)
	write(t, filepath.Join(w.Tree, "Vault", "Reference", "Something.md"), "left behind\n")
	err := w.Before()
	if !errors.Is(err, ErrDirty) {
		t.Fatalf("expected the dirty tree to be reported, got %v", err)
	}
	if !strings.Contains(err.Error(), "Something.md") {
		t.Errorf("the message does not name the file: %v", err)
	}
}

// Holds is how the runner knows a step touches the vault without knowing what
// a vault is - and "/a/bc" must not count as inside "/a/b".
func TestHoldsRecognisesFoldersInsideTheCloneOnly(t *testing.T) {
	w := &Writer{Tree: "/srv/knockbot/vault"}
	in := w.Holds([]string{
		"/srv/knockbot/vault/Vault/Todo",
		"/srv/knockbot/vault-other/Vault",
		"/home/me/Vault",
	})
	if len(in) != 1 || in[0] != "/srv/knockbot/vault/Vault/Todo" {
		t.Errorf("Holds picked %v", in)
	}
	var none *Writer
	if got := none.Holds([]string{"/anything"}); got != nil {
		t.Errorf("a machine with no clone holds nothing, got %v", got)
	}
}
