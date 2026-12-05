package store

import (
	"path/filepath"
	"strings"
	"testing"
)

// The service and the CLI both hold this file. A reader that does not re-read
// is how a job added from the command line sat "waiting" forever with nothing
// in the log - the runner's Claimable() never saw it.
func TestEveryReaderSeesAnotherProcessesWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")

	service, err := Open(path) // pretend this one is long-running
	if err != nil {
		t.Fatal(err)
	}
	cli, err := Open(path) // and this one is a command
	if err != nil {
		t.Fatal(err)
	}

	// The CLI adds an agent and a job.
	agents := append(cli.Snapshot().Agents, Agent{ID: "scribe", Name: "Scribe", Project: "bb"})
	if err := cli.ReplaceAgents(agents); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.AddTask(Task{Agent: "scribe", Project: "bb", Title: "Write something"}); err != nil {
		t.Fatal(err)
	}

	// The service must see both, through every reader.
	if _, ok := service.Agent("scribe"); !ok {
		t.Error("Agent() did not see an agent added by another process")
	}
	if got := service.Claimable(); len(got) != 1 || got[0].Agent != "scribe" {
		t.Errorf("Claimable() did not see the new job: %v", got)
	}
	if got := service.WaitingFor("scribe"); got != 1 {
		t.Errorf("WaitingFor() = %d, want 1", got)
	}
	found := false
	for _, id := range service.AgentIDs() {
		if id == "scribe" {
			found = true
		}
	}
	if !found {
		t.Error("AgentIDs() did not see the new agent")
	}
}

func TestClaimIsExclusiveAcrossProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	a, _ := Open(path)
	b, _ := Open(path)
	agents := append(a.Snapshot().Agents, Agent{ID: "scribe", Project: "bb"})
	_ = a.ReplaceAgents(agents)
	task, _ := a.AddTask(Task{Agent: "scribe", Project: "bb", Title: "x"})

	if !a.Claim(task.ID) {
		t.Fatal("first claim failed")
	}
	if b.Claim(task.ID) {
		t.Error("a second process claimed a job that was already taken")
	}
}

// See runner's TestAnAnswerInTheBriefIsDaleesNotTheAgents: "you" in a prompt
// is the agent, so an answer cannot be filed under it.
func TestAnAnswerIsFiledAsDalees(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	tk, _ := s.AddTask(Task{Agent: "sentry", Project: "we", Title: "x", Details: "brief"})
	_ = s.UpdateTask(tk.ID, func(x *Task) { x.Status = "waiting on you"; x.Asking = "Which?" })
	if _, _, err := s.Answer(tk.ID, "W3TC", "Dale"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(tk.ID)
	if !strings.Contains(got.Details, "[Dale answered: Which? -> W3TC]") {
		t.Fatalf("details: %q", got.Details)
	}
}

// Devon answered t0151 through the Vela Desk on 2026-10-07 and the brief the bot
// then read said "[Dale answered: ...]" - the label was a constant. Who answered
// is passed in on every route; the brief names that person, without the channel.
func TestTheBriefNamesWhoActuallyAnswered(t *testing.T) {
	for _, c := range []struct{ by, want string }{
		{"Devon", "[Devon answered: Which? -> W3TC]"},
		{"Dale (Telegram)", "[Dale answered: Which? -> W3TC]"},
		{"the command line", "[Dale answered: Which? -> W3TC]"},
		{"", "[Dale answered: Which? -> W3TC]"},
	} {
		s, err := Open(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		tk, _ := s.AddTask(Task{Agent: "sentry", Project: "we", Title: "x", Details: "brief"})
		_ = s.UpdateTask(tk.ID, func(x *Task) { x.Status = "waiting on you"; x.Asking = "Which?" })
		if _, _, err := s.Answer(tk.ID, "W3TC", c.by); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Task(tk.ID)
		if !strings.Contains(got.Details, c.want) {
			t.Errorf("by %q: details %q, want %q", c.by, got.Details, c.want)
		}
	}
}
