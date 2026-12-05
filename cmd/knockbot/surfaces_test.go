package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// withBook is an app with a routine book and a workspace manager, which is
// what the routine and re-run surfaces need.
func withBook(t *testing.T, tasksJSON string) *app {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"),
		[]byte(`{"agents":[{"id":"scout","name":"Scout","project":"vela"}],
                 "tasks":[`+tasksJSON+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	book, err := routine.Open(filepath.Join(state, "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &app{layout: l, store: st, book: book, ws: workspace.New(l.Workspaces)}
}

// "🔁 Again" is on every command knock's keyboard, in the viewer, and reachable
// over MCP. Neither copy carried Command or Place, so the new task was a model
// job holding the command routine's title and an empty brief, on an agent wired
// to a client's live site: a tap quietly swapped a deterministic command for a
// model asked to guess what the title meant.
func TestAgainOnACommandTaskIsStillACommandTask(t *testing.T) {
	a := withBook(t, `{"id":"t0091","agent":"scout","project":"vela",
      "title":"Event decisions","status":"done","command":"vela-scout apply",
      "place":"ops@homeserver:/home/ops/vela-scout"}`)

	old, fresh, err := a.again("t0091")
	if err != nil {
		t.Fatal(err)
	}

	if fresh.Command != "vela-scout apply" {
		t.Errorf("the re-run lost the command: %q — it is a model job now", fresh.Command)
	}
	if fresh.Place != "ops@homeserver:/home/ops/vela-scout" {
		t.Errorf("the re-run lost the place: %q", fresh.Place)
	}
	if fresh.Parent != old.ID || !strings.Contains(fresh.Source, old.ID) {
		t.Errorf("the re-run does not say what it is a copy of: %+v", fresh)
	}
	// A command task has no brief to read, so it gets no working copy - the
	// same rule a firing command routine follows.
	stored, _ := a.task(fresh.ID)
	if stored.Workspace != "" {
		t.Errorf("a re-run command task was given a working copy: %q", stored.Workspace)
	}
	// And a tap is never blind about what it is about to run.
	says := againSays(fresh)
	if !strings.Contains(says, "vela-scout apply") {
		t.Errorf("the confirmation does not name the command: %q", says)
	}
	if !strings.Contains(says, "homeserver") {
		t.Errorf("the confirmation does not name the place: %q", says)
	}
}

// An ordinary job's re-run is unchanged: it still gets a working copy with the
// brief in it, and says nothing about a command.
func TestAgainOnAnOrdinaryJobStillGetsAWorkingCopy(t *testing.T) {
	a := withBook(t, `{"id":"t0044","agent":"scout","project":"vela",
      "title":"Weekly post","status":"done","details":"Draft it, do not publish."}`)

	_, fresh, err := a.again("t0044")
	if err != nil {
		t.Fatal(err)
	}

	stored, _ := a.task(fresh.ID)
	if stored.Workspace == "" {
		t.Error("an ordinary re-run got no working copy")
	}
	brief, err := os.ReadFile(filepath.Join(stored.Workspace, "BRIEF.md"))
	if err != nil {
		t.Fatalf("an ordinary re-run's working copy has no brief in it: %v", err)
	}
	if !strings.Contains(string(brief), "do not publish") {
		t.Errorf("the brief did not reach the working copy: %q", brief)
	}
	if !strings.Contains(string(brief), "re-run of: t0044") {
		t.Errorf("the brief does not say what it is a re-run of: %q", brief)
	}
	if againSays(fresh) != "" {
		t.Errorf("an ordinary re-run claimed it would run a command: %q", againSays(fresh))
	}
}

// The viewer is the owner's main surface, and it could render a command
// routine while refusing to create or edit one: the guard demanded five words
// of brief unless a workflow was picked, and a command routine's brief is
// normally empty because the command IS the work.
func TestTheViewerCanSaveACommandRoutine(t *testing.T) {
	a := withBook(t, "")

	if why := a.routineSave("", `{"agent":"scout","title":"Event search",
      "schedule":"every day at 09:00","command":"vela-scout daily",
      "place":"ops@homeserver:/home/ops/vela-scout"}`, func(string) {}); why != "" {
		t.Fatalf("the viewer refused to create a command routine: %s", why)
	}

	rs := a.book.All()
	if len(rs) != 1 {
		t.Fatalf("expected one routine, got %d", len(rs))
	}
	if rs[0].Command != "vela-scout daily" {
		t.Errorf("the command did not reach the book: %q", rs[0].Command)
	}
	if rs[0].Place != "ops@homeserver:/home/ops/vela-scout" {
		t.Errorf("the place did not reach the book: %q", rs[0].Place)
	}

	// And editing one keeps it a command routine rather than emptying it.
	if why := a.routineSave(rs[0].ID, `{"agent":"scout","title":"Event search",
      "schedule":"every day at 09:00","command":"vela-scout daily --dry-run",
      "place":"ops@homeserver:/home/ops/vela-scout"}`, func(string) {}); why != "" {
		t.Fatalf("the viewer refused to edit a command routine: %s", why)
	}
	if got := a.book.All()[0].Command; got != "vela-scout daily --dry-run" {
		t.Errorf("the edited command is %q", got)
	}
}

// A briefed routine still needs a brief or a workflow, which is what stops a
// half-filled form becoming an agent told to do nothing in particular.
func TestTheViewerStillNeedsABriefOrAWorkflowOrACommand(t *testing.T) {
	a := withBook(t, "")

	why := a.routineSave("", `{"agent":"scout","title":"Event search",
      "schedule":"every day at 09:00","details":"do it"}`, func(string) {})
	if why == "" {
		t.Fatal("a routine with no brief, no workflow and no command was accepted")
	}
	if !strings.Contains(why, "command") {
		t.Errorf("the refusal does not mention the third option: %q", why)
	}
}

// internal/server's Routine has always said "a Workflow or a Command, never
// both" with nothing enforcing it. A routine carrying both is ambiguous at the
// one place it matters - startRoutine, which would hand the task both.
func TestARoutineCannotHaveAWorkflowAndACommand(t *testing.T) {
	a := withBook(t, "")

	why := a.routineSave("", `{"agent":"scout","title":"Event search",
      "schedule":"every day at 09:00","workflow":"monthly-close","command":"vela-scout daily"}`,
		func(string) {})
	if why == "" {
		t.Fatal("the viewer accepted a routine with both a workflow and a command")
	}

	if _, err := a.book.Add(routine.Routine{Agent: "scout", Title: "both",
		Schedule: "every day at 09:00", Workflow: "monthly-close",
		Command: "vela-scout daily"}); err == nil {
		t.Fatal("the book accepted a routine with both a workflow and a command")
	}

	rt, err := a.book.Add(routine.Routine{Agent: "scout", Title: "workflow only",
		Schedule: "every day at 09:00", Workflow: "monthly-close"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.book.Update(rt.ID, func(r *routine.Routine) { r.Command = "vela-scout daily" }); err == nil {
		t.Fatal("an edit was allowed to add a command to a workflow routine")
	}
}
