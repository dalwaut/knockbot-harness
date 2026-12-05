package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// A reply to a finished command task used to reach a.store.Answer directly on
// every route in - the CLI, the chat and the viewer, same as Telegram once did
// - which reopens the task with its stale Command still on it: the next tick
// runs the command again, with the reply itself thrown away in Details, which
// a command task never reads. jobs.go's "knockbot answer" is that route from
// a terminal, and this is the same bug the featured-image flow depends on not
// having: replying to the knock must start a fresh job, not re-run the post.
func TestCLIAnswerToAFinishedCommandTaskStartsAJobInstead(t *testing.T) {
	a, done := replyRouteApp(t)

	a.answer([]string{done.ID, "use", "https://vela.test/better.jpg", "for", "the", "fish", "tournament"})

	after, ok := a.store.Task(done.ID)
	if !ok {
		t.Fatal("the command task vanished")
	}
	if after.Status != store.StatusDone {
		t.Errorf("status = %q, want done - the CLI must not put a finished "+
			"command task back on the list", after.Status)
	}
	if after.Command == "" {
		t.Error("the command itself was lost")
	}

	started := otherTask(a, done.ID)
	if started == nil {
		t.Fatal("the CLI reply started nothing")
	}
	if started.Command != "" {
		t.Errorf("the new job is itself a command task: %q", started.Command)
	}
	if started.Agent != "scout" {
		t.Errorf("the new job left its agent behind: %q", started.Agent)
	}
}

// replyRouteApp is an app wired the way open() wires one - store, workspace
// and the minimal Runner that gives every entry point Runner.ReplyTo - with
// one finished command task already on the list.
func replyRouteApp(t *testing.T) (*app, store.Task) {
	t.Helper()
	home := t.TempDir()
	state := filepath.Join(home, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	l := paths.Layout{Home: home, State: state, Workspaces: filepath.Join(home, "workspaces")}
	st, err := store.Open(l.StateFile())
	if err != nil {
		t.Fatal(err)
	}
	done, err := st.AddTask(store.Task{Agent: "scout", Project: "vela",
		Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
		Status: store.StatusDone})
	if err != nil {
		t.Fatal(err)
	}
	ws := workspace.New(l.Workspaces)
	rn := runner.New(runner.Config{Store: st, Workspace: ws, Log: func(string) {}})
	return &app{layout: l, store: st, ws: ws, runner: rn}, done
}

// otherTask finds the one task in the store that is not id, or nil if there
// is none.
func otherTask(a *app, id string) *store.Task {
	snap := a.store.Snapshot()
	for i := range snap.Tasks {
		if snap.Tasks[i].ID != id {
			return &snap.Tasks[i]
		}
	}
	return nil
}

// There is always a runner: open() builds a minimal one on every command,
// including --no-runner, and serve() swaps in the real one. Four hand-written
// "if a.runner != nil ... else answer directly" branches said otherwise, and
// the fallback they described would have settled a question a finished command
// task never asked - the exact thing ReplyTo exists to prevent. They are gone;
// this holds the premise they rested on.
func TestEveryAppHasARunnerToRouteARepliesThrough(t *testing.T) {
	t.Setenv("KNOCKBOT_HOME", t.TempDir())
	a, err := open()
	if err != nil {
		t.Fatal(err)
	}
	if a.runner == nil {
		t.Fatal("an app was built with no runner — a reply has nowhere to go " +
			"but store.Answer, which reopens what it is handed")
	}
}
