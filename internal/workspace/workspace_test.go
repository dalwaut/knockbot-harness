package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mgr(t *testing.T) *Manager {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "workspaces"))
}

func TestProjectTreeCreated(t *testing.T) {
	m := mgr(t)
	root, err := m.ProjectRoot("Boxwood")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"shared", "agents", "jobs"} {
		if fi, err := os.Stat(filepath.Join(root, d)); err != nil || !fi.IsDir() {
			t.Errorf("missing %s", d)
		}
	}
	home, err := m.AgentHome("Boxwood", "ledger")
	if err != nil || !strings.HasPrefix(home, root) {
		t.Errorf("agent home %q not inside %q (%v)", home, root, err)
	}
}

// A path that climbs out is refused, not clamped. Clamping would hide the fact
// that an agent tried to leave its workspace.
func TestResolveRefusesEscapes(t *testing.T) {
	m := mgr(t)
	if _, err := m.ProjectRoot("vela"); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Resolve("Boxwood", "shared/october.csv"); err != nil {
		t.Fatalf("normal path should resolve: %v", err)
	} else if !strings.Contains(got, "Boxwood") {
		t.Errorf("resolved outside the project: %s", got)
	}

	for _, bad := range []string{
		"../vela/shared/secret.csv", // another business
		"../../etc/passwd",         // out entirely
		"/etc/passwd",              // absolute
		"shared/../../vela/x",       // sneaking through a parent
	} {
		if _, err := m.Resolve("Boxwood", bad); err == nil {
			t.Errorf("%q was allowed", bad)
		}
	}
}

// A symlink must not smuggle a way out: resolution happens on the real path.
func TestResolveRefusesSymlinkEscape(t *testing.T) {
	m := mgr(t)
	root, err := m.ProjectRoot("Boxwood")
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "shared", "escape")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := m.Resolve("Boxwood", "shared/escape/loot.txt"); err == nil {
		t.Error("symlink escape was allowed")
	}
}

func TestJobIsAGitRepoWithTheBriefCommitted(t *testing.T) {
	m := mgr(t)
	job, err := m.Job("Boxwood", "t0001", "# Chase invoices\n\nDrafts only.\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(job, ".git")); err != nil {
		t.Fatal("not a git repo")
	}
	hist, _ := m.History(job)
	if !strings.Contains(hist, "Job t0001 opened") {
		t.Errorf("brief not committed: %q", hist)
	}
	if again, _ := m.Job("Boxwood", "t0001", ""); again != job {
		t.Error("reopening a job made a new copy")
	}
}

func TestChangesSnapshotDiscardRevert(t *testing.T) {
	m := mgr(t)
	job, err := m.Job("Boxwood", "t0002", "brief")
	if err != nil {
		t.Fatal(err)
	}
	draft := filepath.Join(job, "draft.md")
	write(t, draft, "Dear customer,\n")

	if got, _ := m.Changes(job); !strings.Contains(got, "draft.md") {
		t.Errorf("uncommitted work not shown as a diff: %q", got)
	}
	sha, err := m.Snapshot(job, "Agent drafted a reply")
	if err != nil || sha == "" {
		t.Fatalf("snapshot failed: %v %q", err, sha)
	}
	if again, _ := m.Snapshot(job, "nothing to do"); again != "" {
		t.Error("committed with nothing changed")
	}

	write(t, draft, "Dear customer,\n...oops\n")
	if err := m.Discard(job); err != nil {
		t.Fatal(err)
	}
	if read(t, draft) != "Dear customer,\n" {
		t.Error("discard did not throw away uncommitted work")
	}

	if err := m.RevertTo(job, "HEAD~1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(draft); err == nil {
		t.Error("revert did not undo the committed step")
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The harness's scratch directory must never be committed: the MCP config
// written for a step holds resolved credentials in plaintext, and the runner
// commits the job folder after every step.
func TestScratchIsNeverCommitted(t *testing.T) {
	m := mgr(t)
	job, err := m.Job("Boxwood", "t0001", "brief")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(job, ".knockbot"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(job, ".knockbot", "secret.json"), `{"token":"sbp_live"}`)
	write(t, filepath.Join(job, "real-work.md"), "the actual output\n")

	if _, err := m.Snapshot(job, "a step"); err != nil {
		t.Fatal(err)
	}
	out, _ := git(job, "ls-files")
	if strings.Contains(out, ".knockbot") {
		t.Errorf("the scratch directory was committed:\n%s", out)
	}
	if !strings.Contains(out, "real-work.md") {
		t.Errorf("the real work was not committed:\n%s", out)
	}
}
