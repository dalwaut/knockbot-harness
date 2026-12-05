package runner

import (
	"context"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

var gladysMay = Amendable{Routines: []string{"r019 — Visitor questions"}}

// The sentence Gladys sent on 2026-10-13, about a change nothing had made.
const gladysSaid = "I have changed two things.\n\n- **r019's brief** now says that an " +
	"empty queue is a finished run, not a failure."

func TestAClaimedChangeThatDidNotLandIsCorrected(t *testing.T) {
	notes := Unmade(gladysSaid, gladysMay, nil)
	if len(notes) != 1 || !strings.Contains(notes[0], "r019 was NOT changed") {
		t.Fatalf("the false claim went unchallenged: %v", notes)
	}
}

func TestAChangeThatLandedIsNotCorrected(t *testing.T) {
	if notes := Unmade(gladysSaid, gladysMay, map[string]bool{"r019": true}); len(notes) != 0 {
		t.Errorf("a real change was called false: %v", notes)
	}
}

func TestNamingARoutineIsNotClaimingAChange(t *testing.T) {
	if notes := Unmade("r019 runs at 10:00 and found nothing.", gladysMay, nil); len(notes) != 0 {
		t.Errorf("a mention was read as a claim: %v", notes)
	}
	// r0190 is not r019.
	if notes := Unmade("I updated r0190.", gladysMay, nil); len(notes) != 0 {
		t.Errorf("a longer id matched: %v", notes)
	}
}

// A step's amendments are made through the harness's hook, and what it says
// changed is checked against what landed.
func TestAJobCanKeepItselfRight(t *testing.T) {
	var got []Amendment
	r := &Runner{Config: Config{Log: func(string) {},
		Amend: func(_ store.Agent, am []Amendment) ([]string, map[string]bool) {
			got = am
			return []string{"I have changed r019."}, map[string]bool{"r019": true}
		}}}
	notes := r.keepRight(store.Agent{ID: "gladys"}, gladysMay, Step{
		Summary: "Done. I updated r019 so an empty queue finishes.",
		Amend:   []Amendment{{Routine: "r019", Brief: "new brief"}},
	})
	if len(got) != 1 || got[0].Routine != "r019" {
		t.Fatalf("the amendment did not reach the hook: %v", got)
	}
	if strings.Join(notes, " ") != "I have changed r019." {
		t.Errorf("notes = %v", notes)
	}
}

func TestAJobSummaryClaimingAnUnmadeChangeIsCorrected(t *testing.T) {
	r := &Runner{Config: Config{Log: func(string) {},
		Amend: func(store.Agent, []Amendment) ([]string, map[string]bool) { return nil, nil }}}
	notes := r.keepRight(store.Agent{ID: "gladys"}, gladysMay,
		Step{Summary: "Finished; r019 now says to stop on an empty queue."})
	if len(notes) != 1 || !strings.Contains(notes[0], "NOT changed") {
		t.Errorf("notes = %v", notes)
	}
}

func TestAHarnessThatCannotAmendSaysSo(t *testing.T) {
	r := &Runner{Config: Config{Log: func(string) {}}}
	notes := r.keepRight(store.Agent{}, Amendable{}, Step{Amend: []Amendment{{Routine: "r1", Brief: "x"}}})
	if len(notes) != 1 || !strings.Contains(notes[0], "not made") {
		t.Errorf("a dropped amendment was silent: %v", notes)
	}
}

func TestAConversationSeesTheAgentsLimitsAndCanAmend(t *testing.T) {
	p := TalkPrompt(store.Agent{Name: "Gladys", Job: "front desk",
		Operates: "Never send an email without approval."}, registry.Summary{}, nil, nil,
		"stop failing empty runs", "", "", nil, gladysMay)
	if !strings.Contains(p, "Never send an email without approval.") {
		t.Error("the conversation does not see the agent's limits")
	}
	if !strings.Contains(p, `"amend": []`) {
		t.Error("the reply format leaves out amend, so a bot told how to change itself is then told not to")
	}
}

// End to end through a real job: the step is offered its routine, its amendment
// reaches the hook, and what changed is said into the job.
func TestAJobStepAmendsThroughTheLoop(t *testing.T) {
	brain := &fakeBrain{steps: []Step{{State: StateDone, Summary: "finished, nothing to draft",
		Amend: []Amendment{{Routine: "r019", Brief: "an empty queue is a finished run"}}}}}
	r, st := harness(t, brain)
	if err := st.ReplaceAgents([]store.Agent{{ID: "gladys", Name: "Gladys", Project: "vela", Job: "front desk"}}); err != nil {
		t.Fatal(err)
	}
	var amended []Amendment
	var said []string
	r.Amendable = func(store.Agent) Amendable { return gladysMay }
	r.Amend = func(_ store.Agent, am []Amendment) ([]string, map[string]bool) {
		amended = append(amended, am...)
		return []string{"I have changed r019."}, map[string]bool{"r019": true}
	}
	r.Say = func(_ store.Task, text string, _ []string, _ string) { said = append(said, text) }
	tk, err := st.AddTask(store.Task{Agent: "gladys", Project: "vela", Title: "Visitor questions"})
	if err != nil {
		t.Fatal(err)
	}

	r.work(context.Background(), tk)

	if len(amended) != 1 || amended[0].Brief != "an empty queue is a finished run" {
		t.Fatalf("the step's amendment never reached the hook: %v", amended)
	}
	if len(brain.prompts) == 0 || !strings.Contains(brain.prompts[0], "Keeping yourself right") {
		t.Error("the job was not told it may keep itself right")
	}
	if !strings.Contains(strings.Join(said, "\n"), "I have changed r019.") {
		t.Errorf("what changed was not said into the job: %v", said)
	}
}
