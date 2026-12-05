package routine

import (
	"path/filepath"
	"testing"
)

// bookWith adds each routine and hands back the ids the book issued, because Add
// numbers them itself and ignores whatever the caller put in ID.
func bookWith(t *testing.T, rs ...Routine) (*Book, []string) {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "routines.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range rs {
		made, err := b.Add(r)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, made.ID)
	}
	return b, ids
}

func weekly() Routine {
	return Routine{
		ID: "r004", Agent: "analytics", Project: "Boxwood",
		Title: "Weekly traffic summary", Details: "Everything, in detail.",
		Schedule: "every Monday 08:00", Enabled: true,
	}
}

// A bot may reword its own standing instruction. That is the thing it is for:
// "your weekly summary is too long, just the three numbers" is a change to how it
// works, not a job with a deliverable.
func TestABotRewordsItsOwnBrief(t *testing.T) {
	b, ids := bookWith(t, weekly())
	id := ids[0]
	before, _ := b.Find(id)

	if err := b.Reword(id, "analytics", "", "Sessions, leads and revenue. Nothing else."); err != nil {
		t.Fatal(err)
	}

	got, _ := b.Find(id)
	if got.Details != "Sessions, leads and revenue. Nothing else." {
		t.Errorf("the brief did not change: %q", got.Details)
	}
	// Everything that decides when it runs, whether it runs, and what it costs is
	// untouched - not by being checked, but because Reword cannot say it.
	if got.Schedule != before.Schedule {
		t.Errorf("the schedule changed: %q -> %q", before.Schedule, got.Schedule)
	}
	if got.Enabled != before.Enabled {
		t.Errorf("enabled changed: %v -> %v", before.Enabled, got.Enabled)
	}
	if got.Check != before.Check {
		t.Error("the check gate changed")
	}
	if got.Title != before.Title {
		t.Errorf("an empty title overwrote the real one: %q", got.Title)
	}
}

// Its own, and nobody else's. An agent that can reword another agent's standing
// instruction can change what that agent does on a schedule, without that agent or
// a person being any the wiser.
func TestABotCannotRewordAnotherAgentsRoutine(t *testing.T) {
	b, ids := bookWith(t, weekly())
	err := b.Reword(ids[0], "poster", "", "whatever I like")
	if err == nil {
		t.Fatal("one agent reworded another's routine")
	}
	if got, _ := b.Find(ids[0]); got.Details != "Everything, in detail." {
		t.Errorf("it changed anyway: %q", got.Details)
	}
}

// A brief of nothing is refused. A routine with no instruction still fires, on
// schedule, costing money, with nothing to do.
func TestAnEmptyBriefIsRefused(t *testing.T) {
	b, ids := bookWith(t, weekly())
	if err := b.Reword(ids[0], "analytics", "", "   "); err == nil {
		t.Error("a routine was left with no instruction")
	}
	if got, _ := b.Find(ids[0]); got.Details != "Everything, in detail." {
		t.Errorf("it changed anyway: %q", got.Details)
	}
}

// A command routine is not reworded. Its work is a command that runs, not a brief
// a model reads, so there is no brief to change and rewording one would silently
// do nothing.
func TestACommandRoutineIsNotReworded(t *testing.T) {
	r := weekly()
	r.Command, r.Details = "/home/ops/.local/bin/check-something", ""
	b, ids := bookWith(t, r)
	if err := b.Reword(ids[0], "analytics", "", "do it differently"); err == nil {
		t.Error("a command routine was reworded, which changes nothing it does")
	}
}

// The title can be changed on its own, leaving the brief alone.
func TestTheTitleCanChangeWithoutTheBrief(t *testing.T) {
	b, ids := bookWith(t, weekly())
	if err := b.Reword(ids[0], "analytics", "Weekly numbers", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := b.Find(ids[0])
	if got.Title != "Weekly numbers" {
		t.Errorf("title = %q", got.Title)
	}
	if got.Details != "Everything, in detail." {
		t.Errorf("an empty brief wiped the real one: %q", got.Details)
	}
}

// A routine nothing knows about says so.
func TestRewordingAnUnknownRoutineIsRefused(t *testing.T) {
	b, _ := bookWith(t, weekly())
	if err := b.Reword("r999", "analytics", "", "something"); err == nil {
		t.Error("an unknown routine was reworded")
	}
}
