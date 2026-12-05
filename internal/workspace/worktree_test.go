package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a small repository with one commit on main, standing in for KnockBot itself.
func aRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "T"},
	} {
		if out, err := git(dir, args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(dir, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(dir, "commit", "-q", "-m", "first"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A job on a codebase starts from the codebase. Everything already built then
// reads correctly against it: a step commits, SinceStart is the change, and the
// branch is left in the repository where a person can fetch it.
func TestAJobOnACodebaseStartsFromIt(t *testing.T) {
	m := New(t.TempDir())
	src := aRepo(t)

	dir, err := m.Worktree("boxwood", "t0099", src, "main", "fix/t0099")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal("the codebase is not in the working copy:", err)
	}
	// Reopening gives the same copy rather than failing or making a second.
	again, err := m.Worktree("boxwood", "t0099", src, "main", "fix/t0099")
	if err != nil || again != dir {
		t.Fatalf("reopened to %q, err %v", again, err)
	}

	// The harness's scratch space must never become part of the change. In a
	// real repository it cannot be hidden with .gitignore - that file belongs
	// to the project, and editing it would be a change nobody asked for.
	if err := os.WriteFile(filepath.Join(dir, ".knockbot", "step.json"),
		[]byte(`{"state":"continue"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Snapshot(dir, "t0099 step 1: wrote main"); err != nil {
		t.Fatal(err)
	}
	files, err := git(dir, "show", "--name-only", "--format=", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(files, ".knockbot") {
		t.Errorf("the harness's scratch space reached a commit:\n%s", files)
	}
	if !strings.Contains(files, "main.go") {
		t.Errorf("the actual change did not:\n%s", files)
	}

	// The branch is in the repository, not only in this folder.
	branches, err := git(src, "branch", "--list", "fix/t0099")
	if err != nil || strings.TrimSpace(branches) == "" {
		t.Errorf("the branch was not left where a person can fetch it: %q", branches)
	}
}

// The harness runs the check, not the agent - which is why an agent working on
// code still needs no shell.
func TestTheHarnessRunsTheCheckAndReportsWhatItSaid(t *testing.T) {
	m := New(t.TempDir())
	dir := t.TempDir()

	ok, out := m.Prove(dir, "echo everything passed", 20*time.Second)
	if !ok || !strings.Contains(out, "everything passed") {
		t.Errorf("green run: ok=%v out=%q", ok, out)
	}

	// A red run has to carry what it printed, or the next step is told only
	// that something failed - which is the least useful thing to be told.
	ok, out = m.Prove(dir, "echo 'FAIL  go vet ./...' && exit 1", 20*time.Second)
	if ok {
		t.Error("a failing check reported green")
	}
	if !strings.Contains(out, "go vet") {
		t.Errorf("the failure did not carry its output: %q", out)
	}

	if ok, out := m.Prove(dir, "", 20*time.Second); ok || !strings.Contains(out, "no check") {
		t.Errorf("a repo with no check cannot prove anything: ok=%v out=%q", ok, out)
	}

	// A check that hangs must end the job, not the service.
	start := time.Now()
	if ok, out := m.Prove(dir, "sleep 30", 1*time.Second); ok || !strings.Contains(out, "stopped") {
		t.Errorf("a hanging check: ok=%v out=%q", ok, out)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the timeout did not stop it")
	}
}
