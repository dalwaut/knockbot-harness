package store

import (
	"testing"
	"time"
)

// A command task is never returned to an agent's list, and is therefore never
// parked either - see store.Task.BackOnTheList and CanBePutAside. A command
// costs no Claude credit, has no step to stop after and nothing to resume, so
// parking it would only mean Resume handing dispatch a command to run a second
// time. These prove both parking routes leave one alone, and that the ordinary
// job beside it is parked exactly as before.
func TestParkAllLeavesARunningCommandTaskRunning(t *testing.T) {
	s := open(t)
	cmd, err := s.AddTask(Task{Agent: "scout", Project: "vela", Title: "Event decisions",
		Command: "vela-scout apply", Place: "/tmp", Status: StatusRunning})
	if err != nil {
		t.Fatal(err)
	}
	job, err := s.AddTask(Task{Agent: "ledger", Project: "boxwood",
		Title: "Chase invoices", Status: StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	s.ParkAll("out of credit")

	if got, _ := s.Task(cmd.ID); got.Status != StatusRunning {
		t.Errorf("the command task is %q, want running — parking it means Resume "+
			"runs the command again", got.Status)
	}
	if got, _ := s.Task(job.ID); got.Status != StatusPaused {
		t.Errorf("the ordinary job is %q, want paused — out of credit must still "+
			"park everything that spends it", got.Status)
	}

	// And Resume does not then put the command task on the list.
	s.Resume()
	if got, _ := s.Task(cmd.ID); got.Status != StatusRunning {
		t.Errorf("after Resume the command task is %q, want running", got.Status)
	}
	if got, _ := s.Task(job.ID); got.Status != StatusWaiting {
		t.Errorf("after Resume the ordinary job is %q, want waiting", got.Status)
	}
}

// A command task that has NOT started is not parked either, and nothing is
// lost by leaving it: out-of-credit stops the dispatch loop before it looks at
// a task at all, and a paused agent's jobs are filtered out of Claimable by
// agent. Leaving it alone is what lets Resume put paused jobs back without
// having to tell a started command from a waiting one - a distinction a paused
// task does not record.
func TestParkAllLeavesAWaitingCommandTaskAloneToo(t *testing.T) {
	s := open(t)
	cmd, err := s.AddTask(Task{Agent: "scout", Project: "vela", Title: "Event decisions",
		Command: "vela-scout apply", Place: "/tmp", Status: StatusWaiting})
	if err != nil {
		t.Fatal(err)
	}

	s.ParkAll("out of credit")
	if got, _ := s.Task(cmd.ID); got.Status != StatusWaiting {
		t.Errorf("a waiting command task is %q, want waiting", got.Status)
	}

	// And a paused agent still does not get it handed to them.
	if err := s.PauseAgent("scout", true); err != nil {
		t.Fatal(err)
	}
	for _, c := range s.Claimable() {
		if c.ID == cmd.ID {
			t.Error("a paused agent's command task is claimable")
		}
	}
}

// "⏸ Pause agent" tapped while a command is running is the same hazard by a
// different button.
func TestPausingAnAgentLeavesItsRunningCommandAlone(t *testing.T) {
	s := open(t)
	cmd, err := s.AddTask(Task{Agent: "scout", Project: "vela", Title: "Event decisions",
		Command: "vela-scout apply", Place: "/tmp", Status: StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PauseAgent("scout", true); err != nil {
		t.Fatal(err)
	}

	if got, _ := s.Task(cmd.ID); got.Status != StatusRunning {
		t.Errorf("the command task is %q, want running — it is left to finish "+
			"and report rather than parked where Resume would repeat it", got.Status)
	}
	if !s.AgentPaused("scout") {
		t.Error("the agent was not paused — pausing must still stop it taking new work")
	}
}

// The ordinary path is unmoved: pausing an agent still parks its running model
// job, which is what every other agent on this fleet depends on.
func TestPausingAnAgentStillParksItsRunningOrdinaryJob(t *testing.T) {
	s := open(t)
	job, err := s.AddTask(Task{Agent: "ledger", Project: "boxwood",
		Title: "Chase invoices", Status: StatusRunning})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PauseAgent("ledger", true); err != nil {
		t.Fatal(err)
	}

	got, _ := s.Task(job.ID)
	if got.Status != StatusPaused {
		t.Errorf("the ordinary job is %q, want paused", got.Status)
	}
	if got.Note == "" {
		t.Error("a parked job says why it was parked")
	}
}

// Approve is the door the first sweep missed. The viewer's /api/do and MCP's
// job.act both reach it with an arbitrary job id and no gate or step
// precondition, so "it is only called on a job at a gate" was never true. On a
// running command task it un-claims the agent's only running job, and Claim
// then succeeds - the command runs a second time, concurrently, which is C4's
// harm through a fifth door.
func TestApprovingACommandTaskDoesNotPutItBackOnTheList(t *testing.T) {
	for _, status := range []string{StatusRunning, StatusDone, StatusWaiting} {
		t.Run(status, func(t *testing.T) {
			s := open(t)
			cmd, err := s.AddTask(Task{Agent: "scout", Project: "vela",
				Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
				Status: status})
			if err != nil {
				t.Fatal(err)
			}

			if err := s.Approve(cmd.ID, "publish"); err != nil {
				t.Fatal(err)
			}

			if got, _ := s.Task(cmd.ID); got.Status != status {
				t.Errorf("status = %q, want %q — approving a command task must not "+
					"make it claimable", got.Status, status)
			}
			if status == StatusRunning && s.Claim(cmd.ID) {
				t.Error("an approved running command task is claimable — it would " +
					"run twice, at once")
			}
		})
	}
}

// The other doors the sweep found while it was in here. None of them is
// reachable on a command task by design; all of them take an arbitrary id.
func TestNoOtherDoorPutsACommandTaskBackOnTheList(t *testing.T) {
	for _, door := range []struct {
		name string
		open func(*Store, string) error
	}{
		{"Snooze", func(s *Store, id string) error { return s.Snooze(id, time.Now().Add(time.Hour)) }},
		{"Revise", func(s *Store, id string) error { return s.Revise(id, "draft", "not like that") }},
		{"Approve", func(s *Store, id string) error { return s.Approve(id, "publish") }},
		{"Answer", func(s *Store, id string) error { _, _, err := s.Answer(id, "yes", "Dale"); return err }},
	} {
		t.Run(door.name, func(t *testing.T) {
			s := open(t)
			cmd, err := s.AddTask(Task{Agent: "scout", Project: "vela",
				Title: "Event decisions", Command: "vela-scout apply", Place: "/tmp",
				Status: StatusRunning})
			if err != nil {
				t.Fatal(err)
			}

			if err := door.open(s, cmd.ID); err != nil {
				t.Fatal(err)
			}

			if got, _ := s.Task(cmd.ID); got.Status != StatusRunning {
				t.Errorf("%s left the command task %q, want running", door.name, got.Status)
			}
			if s.Claim(cmd.ID) {
				t.Errorf("%s made a running command task claimable", door.name)
			}
		})
	}
}

// And every one of those doors still works on an ordinary job, which is what
// every other agent on this fleet depends on.
func TestEveryDoorStillReopensAnOrdinaryJob(t *testing.T) {
	for _, door := range []struct {
		name string
		open func(*Store, string) error
	}{
		{"Snooze", func(s *Store, id string) error { return s.Snooze(id, time.Now().Add(time.Hour)) }},
		{"Revise", func(s *Store, id string) error { return s.Revise(id, "draft", "not like that") }},
		{"Approve", func(s *Store, id string) error { return s.Approve(id, "publish") }},
		{"Answer", func(s *Store, id string) error { _, _, err := s.Answer(id, "yes", "Dale"); return err }},
	} {
		t.Run(door.name, func(t *testing.T) {
			s := open(t)
			job, err := s.AddTask(Task{Agent: "ledger", Project: "boxwood",
				Title: "Chase invoices", Status: StatusAsking, Asking: "which one?",
				Step: "publish"})
			if err != nil {
				t.Fatal(err)
			}

			if err := door.open(s, job.ID); err != nil {
				t.Fatal(err)
			}

			got, _ := s.Task(job.ID)
			if got.Status != StatusWaiting {
				t.Errorf("%s left an ordinary job %q, want waiting", door.name, got.Status)
			}
			if got.Asking != "" {
				t.Errorf("%s left the question standing: %q", door.name, got.Asking)
			}
		})
	}
}
