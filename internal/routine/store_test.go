package routine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func book(t *testing.T) *Book {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAddRefusesAnUnreadableSchedule(t *testing.T) {
	b := book(t)
	if _, err := b.Add(Routine{Agent: "ledger", Schedule: "whenever"}); err == nil {
		t.Error("a schedule nobody can read was accepted - it would look set up and never fire")
	}
	if len(b.All()) != 0 {
		t.Error("the bad routine was stored anyway")
	}
}

func TestDueFiresOnceAndOnlyOnce(t *testing.T) {
	b := book(t)
	r, err := b.Add(Routine{Agent: "ledger", Title: "Morning briefing",
		Schedule: "every day at 08:00"})
	if err != nil {
		t.Fatal(err)
	}

	next, _ := time.ParseInLocation(stamp, r.NextRun, time.Local)
	justAfter := next.Add(time.Minute)

	if got := b.Due(justAfter); len(got) != 1 {
		t.Fatalf("routine did not fire: %v", got)
	}
	// A second tick a moment later must not fire it again.
	if got := b.Due(justAfter.Add(time.Second)); len(got) != 0 {
		t.Errorf("routine fired twice: %v", got)
	}
	if got := b.All()[0]; got.Runs != 1 || got.LastRun == "" {
		t.Errorf("firing was not recorded: %+v", got)
	}
}

// Missed while the machine was off: fire once, late. Not once per missed slot.
func TestAMissedRoutineFiresOnceNotOncePerSlot(t *testing.T) {
	b := book(t)
	r, _ := b.Add(Routine{Agent: "ledger", Title: "Briefing", Schedule: "every day at 08:00"})
	next, _ := time.ParseInLocation(stamp, r.NextRun, time.Local)

	fourDaysLate := next.AddDate(0, 0, 4)
	if got := b.Due(fourDaysLate); len(got) != 1 {
		t.Fatalf("expected one late firing, got %d", len(got))
	}
	if got := b.Due(fourDaysLate.Add(time.Second)); len(got) != 0 {
		t.Errorf("it kept firing to catch up: %v", got)
	}
	after, _ := time.ParseInLocation(stamp, b.All()[0].NextRun, time.Local)
	if !after.After(fourDaysLate) {
		t.Errorf("next run was not moved forward: %s", after)
	}
}

func TestPausedRoutinesDoNotFire(t *testing.T) {
	b := book(t)
	r, _ := b.Add(Routine{Agent: "ledger", Title: "x", Schedule: "every day at 08:00"})
	if err := b.SetEnabled(r.ID, false); err != nil {
		t.Fatal(err)
	}
	next, _ := time.ParseInLocation(stamp, r.NextRun, time.Local)
	if got := b.Due(next.Add(time.Hour)); len(got) != 0 {
		t.Error("a paused routine fired")
	}
	if b.All()[0].State() != "paused" {
		t.Error("paused is not shown as a state")
	}
}

func TestRoutinesSurviveAReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "routines.json")
	b1, _ := Open(path)
	if _, err := b1.Add(Routine{Agent: "ledger", Title: "x", Schedule: "every day at 08:00"}); err != nil {
		t.Fatal(err)
	}
	b2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b2.All()) != 1 {
		t.Error("routines did not survive a restart - a scheduler that forgets is not a scheduler")
	}
}

// A routine number is never handed out twice.
//
// The next id used to be one past the highest routine still present, so removing
// the newest gave its number to the next one added. That is not cosmetic: a job
// records the routine it came from, and r007 was Scout's "Daily event report"
// while r009 is the Overseer's "Watch the harness" - so jobs t0053 and t0055,
// Scout's, are on the record as having come from the Overseer's routine, and the
// routine that really ran them cannot be found under Routines at all.
func TestARoutineNumberIsNeverReused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "routines.json")
	b, _ := Open(path)
	first, err := b.Add(Routine{Agent: "scout", Title: "Daily event report",
		Schedule: "every day at 07:10"})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	next, err := b.Add(Routine{Agent: "overseer", Title: "Watch the harness",
		Schedule: "every day at 17:40"})
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == first.ID {
		t.Errorf("%s was handed out twice - every job recorded against the first one now names the second", first.ID)
	}

	// And the mark survives a restart, or the very next process reuses it.
	if err := b.Remove(next.ID); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	third, err := reopened.Add(Routine{Agent: "sentry", Title: "Fleet watch",
		Schedule: "every day at 06:00"})
	if err != nil {
		t.Fatal(err)
	}
	for _, used := range []string{first.ID, next.ID} {
		if third.ID == used {
			t.Errorf("%s came back after a reopen - the high-water mark was not saved", used)
		}
	}
}

// The agent rule has one meaning, so it must be enforced at both doors a
// routine can be shaped through, not just the one that creates it.
func TestUpdateRefusesToBlankTheAgent(t *testing.T) {
	b := book(t)
	r, err := b.Add(Routine{Agent: "ledger", Title: "x", Schedule: "every day at 08:00"})
	if err != nil {
		t.Fatal(err)
	}
	err = b.Update(r.ID, func(rt *Routine) { rt.Agent = "" })
	if err == nil {
		t.Fatal("Update accepted a mutation that blanked the agent")
	}
	if !strings.Contains(err.Error(), "agent") {
		t.Errorf("the refusal should name the agent: %v", err)
	}
	if got := b.All()[0].Agent; got != "ledger" {
		t.Errorf("agent was changed to %q despite the refusal", got)
	}
}

func TestUpdateStillWorksForAnOrdinaryChange(t *testing.T) {
	b := book(t)
	r, err := b.Add(Routine{Agent: "ledger", Title: "x", Schedule: "every day at 08:00"})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Update(r.ID, func(rt *Routine) { rt.Title = "y" }); err != nil {
		t.Fatal(err)
	}
	if got := b.All()[0].Title; got != "y" {
		t.Errorf("title was not updated: %q", got)
	}
}

// An entry hand-edited into routines.json, or written before the agent rule
// existed, comes in through reload rather than through Add. Such a routine used
// to fire, run its command, and then be unable to knock - there is no agent to
// route the message on - so the side effect happened and the report did not.
func TestAnAgentlessRoutineOnDiskNeverFires(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routines.json")
	if err := os.WriteFile(path, []byte(`{"routines":[
      {"id":"r013","agent":"","project":"vela","title":"Event search",
       "schedule":"every day at 09:00","command":"vela-scout daily",
       "enabled":true,"next_run":"2020-01-01T09:00:00"},
      {"id":"r014","agent":"scout","project":"vela","title":"Event report",
       "schedule":"every day at 09:00","command":"vela-scout report",
       "enabled":true,"next_run":"2020-01-01T09:00:00"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	book, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	book.SetLog(func(line string) { said = append(said, line) })

	due := book.Due(time.Now())

	for _, r := range due {
		if r.ID == "r013" {
			t.Error("an agentless routine fired — it will run its command and " +
				"then have nobody to knock")
		}
	}
	// And the one beside it, which does have an agent, still fires.
	if len(due) != 1 || due[0].ID != "r014" {
		t.Errorf("the routine with an agent did not fire: %+v", due)
	}
	if len(said) == 0 || !strings.Contains(strings.Join(said, "\n"), "r013") {
		t.Errorf("the refusal was silent: %v", said)
	}
}

// Due runs off the dispatch loop every few seconds, so a refusal that logged
// every time would be roughly 17,000 lines a day per bad routine on a live
// box - which buries the log the line was written to be found in. The refusal
// is every tick; the complaint is once per process.
func TestTheAgentlessComplaintIsMadeOncePerProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routines.json")
	if err := os.WriteFile(path, []byte(`{"routines":[
      {"id":"r013","agent":"","title":"Event search",
       "schedule":"every day at 09:00","command":"vela-scout daily",
       "enabled":true,"next_run":"2020-01-01T09:00:00"},
      {"id":"r014","agent":"","title":"Event report",
       "schedule":"every day at 09:00","command":"vela-scout report",
       "enabled":true,"next_run":"2020-01-01T09:00:00"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	book, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	book.SetLog(func(line string) { said = append(said, line) })

	// A minute of polling at the default five-second tick.
	for range 12 {
		if due := book.Due(time.Now()); len(due) != 0 {
			t.Fatalf("an agentless routine fired: %+v", due)
		}
	}

	if len(said) != 2 {
		t.Errorf("two bad routines produced %d log lines over twelve ticks, want 2:\n%s",
			len(said), strings.Join(said, "\n"))
	}
	// Both of them, though: a second bad routine must still be heard about.
	joined := strings.Join(said, "\n")
	if !strings.Contains(joined, "r013") || !strings.Contains(joined, "r014") {
		t.Errorf("one of the two was never mentioned: %v", said)
	}
}

// And it stays refused: a routine that never fires must not have its slot
// moved on either, or "it has not run" and "it is not due" become the same
// unreadable state.
func TestAnAgentlessRoutineIsRefusedEveryTick(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routines.json")
	if err := os.WriteFile(path, []byte(`{"routines":[
      {"id":"r013","agent":"","title":"Event search",
       "schedule":"every day at 09:00","command":"vela-scout daily",
       "enabled":true,"next_run":"2020-01-01T09:00:00"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	book, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 3 {
		if due := book.Due(time.Now()); len(due) != 0 {
			t.Fatalf("tick %d fired an agentless routine: %+v", i, due)
		}
	}
	if got := book.All()[0].Runs; got != 0 {
		t.Errorf("an agentless routine is counted as having run %d time(s)", got)
	}
}
