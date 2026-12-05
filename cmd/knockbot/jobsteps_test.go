package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// A job speaks on one updating line now, so the latest summary is on screen and
// the four before it are not. That is the right default and the wrong thing to
// have no way back from - so the steps are read back out of the job's own git
// history, which is where they already were.
func TestTheStepsAreReadBackOutOfTheJobsOwnHistory(t *testing.T) {
	a := oneJob(t)
	a.ws = workspace.New(a.layout.Workspaces)
	dir, err := a.ws.Job("Boxwood", "t0060", "# Watch the harness\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.UpdateTask("t0060", func(u *store.Task) { u.Workspace = dir }); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"read the findings", "matched 9 of 11"} {
		if err := os.WriteFile(filepath.Join(dir, "work.md"), []byte(s+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := a.ws.Snapshot(dir, "t0060 step: "+s); err != nil {
			t.Fatal(err)
		}
	}
	got, why := a.jobSteps("t0060")
	if why != "" {
		t.Fatalf("could not read the steps: %s", why)
	}
	for _, want := range []string{"read the findings", "matched 9 of 11"} {
		if !strings.Contains(got, want) {
			t.Errorf("step %q is missing from:\n%s", want, got)
		}
	}
	// The task id is the thing you are already looking at.
	if strings.Contains(got, "t0060 step") {
		t.Errorf("the job id is repeated on every line:\n%s", got)
	}
}

// A job with no working copy has nothing to read back, and says so rather than
// showing an empty box that looks like a job which did nothing.
func TestAJobWithNoWorkingCopySaysSo(t *testing.T) {
	a := oneJob(t)
	a.ws = workspace.New(a.layout.Workspaces)
	if _, why := a.jobSteps("t0060"); why == "" {
		t.Error("expected a reason, got an empty step list")
	}
	if _, why := a.jobSteps("nope"); why != "no such job" {
		t.Errorf("why = %q, want \"no such job\"", why)
	}
}
