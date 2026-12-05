package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A brain that writes a handoff as well as its step - what an agent granted the
// skill actually does.
type handingBrain struct {
	fakeBrain
	hand []Handoff
	done bool
}

func (h *handingBrain) Step(ctx context.Context, dir, prompt string) (Result, error) {
	h.fakeBrain.prompts = append(h.fakeBrain.prompts, prompt)
	if !h.done && len(h.hand) > 0 {
		b, _ := json.Marshal(h.hand)
		_ = os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, handoffFile), b, 0o644)
		h.done = true
	}
	// fakeBrain records its own prompt; take it back off so it is not doubled.
	h.fakeBrain.prompts = h.fakeBrain.prompts[:len(h.fakeBrain.prompts)-1]
	return h.fakeBrain.Step(ctx, dir, prompt)
}

func twoAgents(t *testing.T, brain Brain, hand *store.Handoff) (*Runner, *store.Store) {
	t.Helper()
	r, st := harness(t, brain)
	// hand-off is a built-in: it is in the registry the moment one is opened.
	if r.Registry.Find("hand-off") == nil {
		t.Fatal("hand-off is not a built-in capability any more")
	}
	if err := r.Store.ReplaceAgents([]store.Agent{
		{ID: "watcher", Name: "Watcher", Project: "bb", Job: "watches", Grants: []string{"hand-off"}, Handoff: hand},
		{ID: "writer", Name: "Writer", Project: "bb", Job: "writes"},
		{ID: "outsider", Name: "Outsider", Project: "other", Job: "elsewhere"},
	}); err != nil {
		t.Fatal(err)
	}
	return r, st
}

func watcherJob(t *testing.T, st *store.Store) store.Task {
	t.Helper()
	tk, err := st.AddTask(store.Task{Agent: "watcher", Project: "bb", Title: "Look at the site"})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// Told to start on its own, a handoff becomes a job on the other agent's list,
// recording who asked for it.
func TestHandedWorkBecomesTheOtherAgentsJob(t *testing.T) {
	brain := &handingBrain{fakeBrain: fakeBrain{steps: []Step{{State: StateDone, Summary: "looked"}}},
		hand: []Handoff{{To: "writer", Title: "Rewrite the services page", Brief: "It still says 2024.", Why: "you write the pages"}}}
	r, st := twoAgents(t, brain, &store.Handoff{To: []string{"writer"}, Start: true})

	r.work(context.Background(), watcherJob(t, st))

	var made *store.Task
	for _, tk := range st.Snapshot().Tasks {
		if tk.Agent == "writer" {
			made = &tk
		}
	}
	if made == nil {
		t.Fatal("no job was made for the writer")
	}
	if made.Title != "Rewrite the services page" || made.Project != "bb" {
		t.Errorf("job made wrong: %+v", made)
	}
	if made.Source != HandoffSource("watcher") {
		t.Errorf("the job does not record who asked for it: %q", made.Source)
	}
	if !strings.Contains(made.Details, "you write the pages") || !strings.Contains(made.Details, "Watcher") {
		t.Errorf("the brief lost the reason or the sender: %q", made.Details)
	}
}

// Told to ask first, the same handoff is an offer somebody presses - and no job
// exists until they do.
func TestAHandoffCanBeAnOfferInstead(t *testing.T) {
	brain := &handingBrain{fakeBrain: fakeBrain{steps: []Step{{State: StateDone, Summary: "looked"}}},
		hand: []Handoff{{To: "writer", Title: "Rewrite the services page", Brief: "It still says 2024."}}}
	r, st := twoAgents(t, brain, &store.Handoff{To: []string{"writer"}, Start: false})
	offered := 0
	r.Offer = func(to, from store.Agent, title, brief string) error {
		offered++
		if to.ID != "writer" || from.ID != "watcher" || title == "" {
			t.Errorf("offer made wrong: to=%s from=%s title=%q", to.ID, from.ID, title)
		}
		return nil
	}

	r.work(context.Background(), watcherJob(t, st))

	if offered != 1 {
		t.Errorf("offers made: %d, want 1", offered)
	}
	for _, tk := range st.Snapshot().Tasks {
		if tk.Agent == "writer" {
			t.Error("a job was started behind the person's back")
		}
	}
}

// Every bound, and each refusal told back to the agent rather than only logged:
// a rule it cannot see is a rule it breaks on every run.
func TestTheBoundsOnHandingWorkOver(t *testing.T) {
	cases := []struct {
		name  string
		hand  Handoff
		bound *store.Handoff
		says  string
	}{
		{"somebody it was not given", Handoff{To: "outsider", Title: "x"},
			&store.Handoff{To: []string{"writer"}, Start: true}, "and nobody else"},
		{"itself", Handoff{To: "watcher", Title: "x"},
			&store.Handoff{To: []string{"watcher", "writer"}, Start: true}, "itself"},
		{"nobody at all", Handoff{To: "writer", Title: "x"},
			&store.Handoff{To: nil, Start: true}, "not been given anybody"},
		{"an agent that does not exist", Handoff{To: "ghost", Title: "x"},
			&store.Handoff{To: []string{"ghost"}, Start: true}, "does not exist"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			brain := &handingBrain{fakeBrain: fakeBrain{steps: []Step{{State: StateDone, Summary: "looked"}}},
				hand: []Handoff{c.hand}}
			r, st := twoAgents(t, brain, c.bound)
			r.work(context.Background(), watcherJob(t, st))
			for _, tk := range st.Snapshot().Tasks {
				if tk.Agent != "watcher" {
					t.Errorf("a job was made anyway: %+v", tk)
				}
			}
			ag, _ := st.Agent("watcher")
			if why := r.Refused(ag, c.hand); !strings.Contains(why, c.says) {
				t.Errorf("refusal was %q, wanted it to mention %q", why, c.says)
			}
		})
	}
}

// An agent without the skill hands nothing over, whatever it writes.
func TestWithoutTheSkillNothingIsHandedOver(t *testing.T) {
	brain := &handingBrain{fakeBrain: fakeBrain{steps: []Step{{State: StateDone, Summary: "looked"}}},
		hand: []Handoff{{To: "writer", Title: "x"}}}
	r, st := twoAgents(t, brain, &store.Handoff{To: []string{"writer"}, Start: true})
	// Take the grant away, leave the bounds.
	agents := st.Snapshot().Agents
	for i := range agents {
		if agents[i].ID == "watcher" {
			agents[i].Grants = nil
		}
	}
	if err := st.ReplaceAgents(agents); err != nil {
		t.Fatal(err)
	}

	r.work(context.Background(), watcherJob(t, st))
	for _, tk := range st.Snapshot().Tasks {
		if tk.Agent == "writer" {
			t.Error("an agent without the skill handed work over")
		}
	}
	// And it is told why, so it does not keep writing the file.
	ag, _ := st.Agent("watcher")
	if why := r.Refused(ag, Handoff{To: "writer", Title: "x"}); !strings.Contains(why, "not been given the skill") {
		t.Errorf("refusal was %q", why)
	}
}

// The cap is what stops a loop being a bill.
func TestADailyCapStopsAnAgentHandingForever(t *testing.T) {
	brain := &handingBrain{fakeBrain: fakeBrain{steps: []Step{{State: StateDone, Summary: "looked"}}}}
	r, st := twoAgents(t, brain, &store.Handoff{To: []string{"writer"}, Start: true, Max: 2})
	for i := 0; i < 2; i++ {
		if _, err := st.AddTask(store.Task{Agent: "writer", Project: "bb", Title: "earlier",
			Source: HandoffSource("watcher")}); err != nil {
			t.Fatal(err)
		}
	}
	ag, _ := st.Agent("watcher")
	why := r.Refused(ag, Handoff{To: "writer", Title: "one more"})
	if !strings.Contains(why, "limit") {
		t.Errorf("the third was allowed: %q", why)
	}
}

// An agent is told what it may do - and an agent that may do nothing is not
// told about a skill it has not got.
func TestTheAgentIsToldWhoItMayHandTo(t *testing.T) {
	r, st := twoAgents(t, &fakeBrain{}, &store.Handoff{To: []string{"writer"}, Start: false, Max: 3})
	ag, _ := st.Agent("watcher")
	prompt := r.HandoffPrompt(ag)
	for _, want := range []string{"writer", handoffFile, "3 a day", "decides whether it starts"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not mention %q:\n%s", want, prompt)
		}
	}
	other, _ := st.Agent("writer")
	if got := r.HandoffPrompt(other); got != "" {
		t.Errorf("an agent without the skill was told about it:\n%s", got)
	}
}

// No limit is a choice somebody made on purpose, and the agent is told it is
// now its own judgement rather than being given a number.
func TestNoLimitMeansNoCap(t *testing.T) {
	r, st := twoAgents(t, &fakeBrain{}, &store.Handoff{To: []string{"writer"}, Start: true, Max: store.NoLimit})
	for i := 0; i < store.HandoffDefaultMax+5; i++ {
		if _, err := st.AddTask(store.Task{Agent: "writer", Project: "bb", Title: "earlier",
			Source: HandoffSource("watcher")}); err != nil {
			t.Fatal(err)
		}
	}
	ag, _ := st.Agent("watcher")
	if why := r.Refused(ag, Handoff{To: "writer", Title: "one more"}); why != "" {
		t.Errorf("no limit still refused: %q", why)
	}
	if p := r.HandoffPrompt(ag); !strings.Contains(p, "no daily limit") || strings.Contains(p, "a day.") {
		t.Errorf("the agent was not told there is no limit:\n%s", p)
	}
}
