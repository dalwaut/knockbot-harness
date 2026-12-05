package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/vaultgit"
)

// A hub, KnockBot's clone of it, and another machine's clone - the shape the
// server move puts KnockBot in.
func vaultHarness(t *testing.T, brain Brain) (*Runner, *store.Store, *vaultgit.Writer, string, string) {
	t.Helper()
	r, st := harness(t, brain)

	root := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	hub := filepath.Join(root, "vault.git")
	git(root, "init", "--bare", "--quiet", "--initial-branch=main", hub)
	seed := filepath.Join(root, "seed")
	git(root, "clone", "--quiet", hub, seed)
	if err := os.MkdirAll(filepath.Join(seed, "Vault", "Agents", "Boxwood"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, "Vault", "Agents", "Boxwood", "Ideas.md"), []byte("# Ideas\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(seed, "add", "-A")
	git(seed, "commit", "--quiet", "-m", "seed")
	git(seed, "push", "--quiet", "origin", "main")

	tree := filepath.Join(root, "vault")
	git(root, "clone", "--quiet", hub, tree)
	gitDir := filepath.Join(root, "vault.git.knockbot")
	if err := os.Rename(filepath.Join(tree, ".git"), gitDir); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other")
	git(root, "clone", "--quiet", hub, other)

	w := &vaultgit.Writer{GitDir: gitDir, Tree: tree, Machine: "homeserver (knockbot)"}
	r.Vault = w

	// The agent is granted the folder, the way a real one is: a connection
	// whose credential is a path inside the clone.
	granted := filepath.Join(tree, "Vault", "Agents", "Boxwood")
	if err := r.Registry.Add(registry.Capability{ID: "bb-ideas", Kind: registry.KindConnection,
		Name: "Boxwood post ideas", Enabled: true, Approval: registry.ApprovalNone, Credential: "dir:" + granted}); err != nil {
		t.Fatal(err)
	}
	agents := []store.Agent{{ID: "poster", Name: "Poster", Job: "writes", Project: "boxwood",
		Grants: []string{"bb-ideas"}}}
	if err := r.Store.ReplaceAgents(agents); err != nil {
		t.Fatal(err)
	}
	return r, st, w, hub, other
}

func vaultTask(t *testing.T, st *store.Store) store.Task {
	t.Helper()
	tk, err := st.AddTask(store.Task{Agent: "poster", Project: "boxwood",
		Title: "Log the ports story", Details: "One entry."})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func inHub(t *testing.T, hub, path string) string {
	t.Helper()
	out, err := exec.Command("git", "--git-dir", hub, "show", "main:"+path).CombinedOutput()
	if err != nil {
		return ""
	}
	return string(out)
}

// A brain that writes into the vault clone as well as its own working copy -
// what an agent granted a vault folder actually does.
type vaultBrain struct {
	fakeBrain
	file  string
	lines []string
	// before, if set, runs just before each step writes - the seam for another
	// machine pushing while this step is running.
	before func(call int)
}

func (v *vaultBrain) Step(ctx context.Context, dir, prompt string) (Result, error) {
	if v.before != nil {
		v.before(v.fakeBrain.calls)
	}
	if v.fakeBrain.calls < len(v.lines) {
		body, _ := os.ReadFile(v.file)
		_ = os.WriteFile(v.file, append(body, []byte(v.lines[v.fakeBrain.calls]+"\n")...), 0o644)
	}
	return v.fakeBrain.Step(ctx, dir, prompt)
}

// The ordinary case: what the agent wrote is in the hub when the step ends,
// and the commit says which machine and which job.
func TestWhatAnAgentWritesInTheVaultIsPushedWhenTheStepEnds(t *testing.T) {
	brain := &vaultBrain{fakeBrain: fakeBrain{steps: []Step{
		{State: StateDone, Summary: "entry added"},
	}}, lines: []string{"- the one about ports"}}
	r, st, w, hub, _ := vaultHarness(t, brain)
	brain.file = filepath.Join(w.Tree, "Vault", "Agents", "Boxwood", "Ideas.md")

	r.work(context.Background(), vaultTask(t, st))

	got := inHub(t, hub, "Vault/Agents/Boxwood/Ideas.md")
	if !strings.Contains(got, "the one about ports") {
		t.Errorf("the hub does not have what the agent wrote: %q", got)
	}
	log, _ := exec.Command("git", "--git-dir", hub, "log", "-1", "--format=%B", "main").Output()
	if !strings.Contains(string(log), "homeserver (knockbot)") || !strings.Contains(string(log), "poster") {
		t.Errorf("the commit does not say who wrote it: %q", log)
	}
}

// Somebody else edits the same note while the step is running. The step is done
// again against their version, once, and both changes end up in the hub.
func TestAStepIsDoneAgainWhenTheVaultMovedUnderneathIt(t *testing.T) {
	var r *Runner
	var other string
	brain := &vaultBrain{fakeBrain: fakeBrain{steps: []Step{
		{State: StateDone, Summary: "entry added"},
		{State: StateDone, Summary: "entry added again"},
	}}, lines: []string{"- ours", "- ours"}}
	brain.before = func(call int) {
		if call != 0 {
			return
		}
		// The other machine gets there first, on the same file.
		note := filepath.Join(other, "Vault", "Agents", "Boxwood", "Ideas.md")
		_ = os.WriteFile(note, []byte("# Ideas\n- theirs\n"), 0o644)
		for _, args := range [][]string{{"add", "-A"}, {"commit", "--quiet", "-m", "theirs"}, {"push", "--quiet", "origin", "main"}} {
			cmd := exec.Command("git", args...)
			cmd.Dir = other
			cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
				"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("other machine: %v\n%s", err, out)
			}
		}
	}
	var st *store.Store
	var w *vaultgit.Writer
	var hub string
	r, st, w, hub, other = vaultHarness(t, brain)
	brain.file = filepath.Join(w.Tree, "Vault", "Agents", "Boxwood", "Ideas.md")

	tk := vaultTask(t, st)
	r.work(context.Background(), tk)

	if brain.fakeBrain.calls != 2 {
		t.Errorf("the step ran %d time(s), want 2 - one redo", brain.fakeBrain.calls)
	}
	got := inHub(t, hub, "Vault/Agents/Boxwood/Ideas.md")
	if !strings.Contains(got, "theirs") || !strings.Contains(got, "ours") {
		t.Errorf("the hub should hold both changes, has: %q", got)
	}
	if now, ok := find(st, tk.ID); !ok || now.Status != store.StatusDone {
		t.Errorf("the job did not finish after the redo: %q", now.Status)
	}
}

// Losing the same race twice is two people writing the same note. It stops,
// leaves the vault exactly as the hub has it, and asks.
func TestLosingTheSameRaceTwiceParksTheJobAndAsks(t *testing.T) {
	var other string
	push := func(body string) func(int) {
		return func(int) {
			note := filepath.Join(other, "Vault", "Agents", "Boxwood", "Ideas.md")
			_ = os.WriteFile(note, []byte(body), 0o644)
			for _, args := range [][]string{{"add", "-A"}, {"commit", "--quiet", "-m", "theirs"}, {"push", "--quiet", "origin", "main"}} {
				cmd := exec.Command("git", args...)
				cmd.Dir = other
				cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
					"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
				_, _ = cmd.CombinedOutput()
			}
		}
	}
	brain := &vaultBrain{fakeBrain: fakeBrain{steps: []Step{
		{State: StateDone, Summary: "entry added"},
		{State: StateDone, Summary: "entry added again"},
	}}, lines: []string{"- ours", "- ours again"}}
	n := 0
	brain.before = func(call int) {
		n++
		push("# Ideas\n- theirs " + strings.Repeat("x", n) + "\n")(call)
	}
	r, st, w, hub, o := vaultHarness(t, brain)
	other = o
	brain.file = filepath.Join(w.Tree, "Vault", "Agents", "Boxwood", "Ideas.md")

	knocks := 0
	r.Knock = func(store.Task, string) { knocks++ }
	tk := vaultTask(t, st)
	r.work(context.Background(), tk)

	now, _ := find(st, tk.ID)
	if now.Status != store.StatusAsking {
		t.Errorf("status = %q, want it parked and asking", now.Status)
	}
	if knocks == 0 {
		t.Error("nobody was told the vault kept moving")
	}
	if got := inHub(t, hub, "Vault/Agents/Boxwood/Ideas.md"); strings.Contains(got, "ours") {
		t.Errorf("half-written work reached the hub: %q", got)
	}
	// Nothing left behind locally either.
	out, _ := exec.Command("git", "--git-dir", w.GitDir, "--work-tree", w.Tree, "status", "--porcelain").Output()
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("the clone was left dirty: %q", out)
	}
}

// A desktop has no clone, so no step is ever wrapped and nothing changes.
func TestWithNoCloneNothingIsWrapped(t *testing.T) {
	brain := &fakeBrain{steps: []Step{{State: StateDone, Summary: "done"}}}
	r, st := harness(t, brain)
	if r.Vault != nil {
		t.Fatal("a desktop should have no vault writer")
	}
	tk := task(t, st)
	r.work(context.Background(), tk)
	if now, _ := find(st, tk.ID); now.Status != store.StatusDone {
		t.Errorf("status = %q", now.Status)
	}
}
