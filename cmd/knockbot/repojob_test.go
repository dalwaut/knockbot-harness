package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/repo"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// an app with one agent, an empty decision list, and a registered codebase.
func withRepo(t *testing.T) (*app, string) {
	t.Helper()
	a := oneJob(t)
	a.ws = workspace.New(a.layout.Workspaces)
	if err := a.updateAgent("overseer", func(ag *store.Agent) { ag.Project = "Boxwood" }); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "T")
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "first")

	b, err := repo.Open(filepath.Join(a.layout.State, "repos.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Add(repo.Repo{Name: "knockbot", Path: src, Check: "true"}); err != nil {
		t.Fatal(err)
	}
	a.repos = b
	return a, src
}

// Working on a codebase is the one kind of job that changes software, so it is
// the one kind that needs a yes on the record first - checked against the store,
// not against a sentence in a file. The Call column was prose, and the agent
// whose work it approved was the one writing it.
func TestAJobOnACodebaseNeedsAnApprovalOnTheRecord(t *testing.T) {
	a, _ := withRepo(t)
	ask := jobRequest{
		Title: "Fix finding 4.8", Repo: "knockbot", Decides: "round4/4.8",
		Brief: "record the answer on the task before anything runs on it",
	}

	_, why := a.addJob("overseer", ask, func(string) {})
	if !strings.Contains(why, "nothing has been decided") {
		t.Fatalf("unapproved work was allowed: %q", why)
	}

	// Asked, and refused.
	no := askAbout(t, a, "round4/4.8")
	if _, _, err := a.store.Answer(no.ID, "Leave it for now", "Dale"); err != nil {
		t.Fatal(err)
	}
	if _, why := a.addJob("overseer", ask, func(string) {}); !strings.Contains(why, "not approved") {
		t.Fatalf("refused work was allowed: %q", why)
	}

	// Asked, and approved.
	yes := askAbout(t, a, "round4/4.8")
	if _, _, err := a.store.Answer(yes.ID, "Yes, go ahead", "Dale"); err != nil {
		t.Fatal(err)
	}
	got, why := a.addJob("overseer", ask, func(string) {})
	if why != "" {
		t.Fatalf("approved work was refused: %q", why)
	}
	if got.Repo != "knockbot" || got.Branch == "" {
		t.Fatalf("no codebase on the job: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(got.Workspace, "main.go")); err != nil {
		t.Error("the working copy is not a copy of the codebase:", err)
	}
	// The brief must not be the first line of the diff.
	if _, err := os.Stat(filepath.Join(got.Workspace, "BRIEF.md")); err == nil {
		t.Error("BRIEF.md was written into somebody's repository")
	}
}

// An agent cannot name a path and be handed a worktree of it.
func TestAnAgentCannotInventACodebase(t *testing.T) {
	a, _ := withRepo(t)
	yes := askAbout(t, a, "round4/4.8")
	if _, _, err := a.store.Answer(yes.ID, "Yes, go ahead", "Dale"); err != nil {
		t.Fatal(err)
	}
	_, why := a.addJob("overseer", jobRequest{
		Title: "Fix it", Brief: "a brief long enough to pass the check",
		Repo: "/etc", Decides: "round4/4.8",
	}, func(string) {})
	if !strings.Contains(why, "no repo called") {
		t.Fatalf("a path was accepted as a codebase: %q", why)
	}
}

func askAbout(t *testing.T, a *app, about string) store.Task {
	t.Helper()
	task, err := a.store.AddTask(store.Task{Agent: "overseer", Project: "Boxwood", Title: "Watch"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.UpdateTask(task.ID, func(u *store.Task) {
		u.Status, u.Asking, u.Decides = store.StatusAsking, "Fix "+about+"?", about
	}); err != nil {
		t.Fatal(err)
	}
	return task
}

// The whole loop, from the command line: approve, assign into a codebase, get a
// worktree. This is the path Dale actually has - and until it existed the
// engine was complete and unreachable. Every surface accepted a Repo except the
// ones a person or an agent can use, so no job had ever worked in a codebase.
func TestAssigningIntoACodebaseFromTheCommandLine(t *testing.T) {
	a, src := withRepo(t)

	// Nothing approved yet: refused, and the refusal says what is missing.
	if _, why := a.addJob("overseer", jobRequest{
		Title: "Fix 4.8", Brief: "record the answer before acting on it",
		Repo: "knockbot", Decides: "round4/4.8",
	}, func(string) {}); why == "" {
		t.Fatal("unapproved work was allowed")
	}

	// Asked and approved, exactly as a tap in the app would record it.
	q := askAbout(t, a, "round4/4.8")
	d, recorded, err := a.store.Answer(q.ID, "Yes, go ahead", "Dale")
	if err != nil || !recorded || !d.Yes {
		t.Fatalf("the approval did not land: %+v recorded=%v err=%v", d, recorded, err)
	}

	got, why := a.addJob("overseer", jobRequest{
		Title: "Fix 4.8", Brief: "record the answer before acting on it",
		Repo: "knockbot", Decides: "round4/4.8",
	}, func(string) {})
	if why != "" {
		t.Fatalf("approved work was refused: %s", why)
	}
	if got.Branch == "" || got.Workspace == "" {
		t.Fatalf("no branch or working copy: %+v", got)
	}
	// The branch is in the repository, where a person can fetch it - not only in
	// a folder this process knows about.
	cmd := exec.Command("git", "branch", "--list", got.Branch)
	cmd.Dir = src
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		t.Errorf("the branch is not in the repository: %q %v", out, err)
	}
	// And the codebase is in front of the agent.
	if _, err := os.Stat(filepath.Join(got.Workspace, "main.go")); err != nil {
		t.Error("the working copy does not hold the codebase:", err)
	}
}
