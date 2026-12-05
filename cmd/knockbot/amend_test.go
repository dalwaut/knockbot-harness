package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/skill"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// amendApp is an app with one routine and one workflow belonging to "writer".
func amendApp(t *testing.T) (*app, string) {
	t.Helper()
	a := folderApp(t)
	if err := a.store.ReplaceAgents(append(a.store.Snapshot().Agents,
		store.Agent{ID: "writer", Name: "Writer", Project: "bb",
			Job: "writes", Operates: "never publish"})); err != nil {
		t.Fatal(err)
	}
	made, err := a.book.Add(routine.Routine{
		Agent: "writer", Project: "bb", Title: "Weekly post",
		Details: "Everything, in detail.", Schedule: "every Monday 08:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := a.workflowDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"post","name":"Post","project":"bb","result":{"requirement":"a post live"},
	  "steps":[{"id":"draft","do":"write it","report":"the draft","next":"publish"},
	           {"id":"publish","do":"put it live","approval":"required","checkpoint":true,"on_changes":"draft"}]}`
	if err := os.WriteFile(filepath.Join(dir, "post.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return a, made.ID
}

func writer(a *app, t *testing.T) store.Agent {
	t.Helper()
	ag, ok := a.store.Agent("writer")
	if !ok {
		t.Fatal("no writer")
	}
	return ag
}

// A bot rewords its own routine, and the reply says what changed.
//
// Settled 2026-10-06: a change that cannot weaken a gate and cannot cost more lands
// as the bot answers. The reply naming what changed is the whole of the
// accountability, so a change nobody was told about is the failure here.
func TestAnAmendedRoutineLandsAndIsReported(t *testing.T) {
	a, id := amendApp(t)
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Routine: id, Brief: "Sessions, leads and revenue. Nothing else."},
	}, func(string) {})

	got, _ := a.book.Find(id)
	if got.Details != "Sessions, leads and revenue. Nothing else." {
		t.Errorf("the brief did not change: %q", got.Details)
	}
	if got.Schedule != "every Monday 08:00" {
		t.Errorf("the schedule changed: %q", got.Schedule)
	}
	joined := strings.Join(notes, " ")
	if !strings.Contains(joined, id) {
		t.Errorf("the reply does not name what changed: %v", notes)
	}
}

// A bot rewords a step of a workflow it runs, and the recipe still hangs together.
func TestAnAmendedWorkflowStepLandsAndStillValidates(t *testing.T) {
	a, _ := amendApp(t)
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Workflow: "post", Step: "draft", Do: "write it in his voice, 400 words"},
	}, func(string) {})

	wf, ok := a.workflows(nil)["post"]
	if !ok {
		t.Fatal("the workflow is gone")
	}
	if wf.Steps[0].Do != "write it in his voice, 400 words" {
		t.Errorf("the step did not change: %q", wf.Steps[0].Do)
	}
	if err := wf.Validate(); err != nil {
		t.Errorf("the saved recipe does not hang together: %v", err)
	}
	if !strings.Contains(strings.Join(notes, " "), "draft") {
		t.Errorf("the reply does not name the step: %v", notes)
	}
}

// The replaced version is kept, because an edit that breaks a recipe should be a
// file copy away from undone.
func TestAnAmendedWorkflowKeepsWhatItReplaced(t *testing.T) {
	a, _ := amendApp(t)
	a.applyAmendments(writer(a, t), []runner.Amendment{
		{Workflow: "post", Step: "draft", Do: "something else"},
	}, func(string) {})

	kept, err := os.ReadDir(filepath.Join(a.workflowDir(), ".history"))
	if err != nil || len(kept) == 0 {
		t.Fatalf("nothing was kept: %v %v", kept, err)
	}
	var old map[string]any
	raw, _ := os.ReadFile(filepath.Join(a.workflowDir(), ".history", kept[0].Name()))
	_ = json.Unmarshal(raw, &old)
	if !strings.Contains(string(raw), "write it") {
		t.Errorf("the kept copy is not the one that was replaced:\n%s", raw)
	}
}

// A gate is never a bot's to move, and the refusal is told back to it.
func TestABotCannotAmendAnotherAgentsRoutine(t *testing.T) {
	a, id := amendApp(t)
	other := store.Agent{ID: "poster", Name: "Poster", Project: "bb"}
	notes := a.applyAmendments(other, []runner.Amendment{
		{Routine: id, Brief: "mine now"},
	}, func(string) {})

	if got, _ := a.book.Find(id); got.Details != "Everything, in detail." {
		t.Errorf("one agent reworded another's routine: %q", got.Details)
	}
	if len(notes) == 0 || !strings.Contains(strings.ToLower(strings.Join(notes, " ")), "belongs to") {
		t.Errorf("the refusal was not told back: %v", notes)
	}
}

// An amendment naming neither a routine nor a workflow is refused rather than
// silently doing nothing.
func TestAnAmendmentAboutNothingIsRefused(t *testing.T) {
	a, _ := amendApp(t)
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{{Brief: "something"}}, func(string) {})
	if len(notes) == 0 {
		t.Error("an amendment naming nothing was accepted silently")
	}
}

// One bad amendment does not take a good one with it.
func TestAGoodAmendmentSurvivesABadOne(t *testing.T) {
	a, id := amendApp(t)
	a.applyAmendments(writer(a, t), []runner.Amendment{
		{Workflow: "nonesuch", Step: "x", Do: "y"},
		{Routine: id, Brief: "Just the numbers."},
	}, func(string) {})
	if got, _ := a.book.Find(id); got.Details != "Just the numbers." {
		t.Errorf("the good amendment did not land: %q", got.Details)
	}
}

// A workflow offered to every business is nobody's to change from a chat.
//
// Project is empty for a recipe any business may run, so one bot's wording fix would
// reach every business that runs it. That is a change for a person, and the bot is
// told so rather than left wondering why nothing happened.
func TestASharedWorkflowIsNotAmendedFromAChat(t *testing.T) {
	a, _ := amendApp(t)
	body := `{"id":"shared","name":"Shared","result":{"requirement":"something"},
	  "steps":[{"id":"only","do":"do it"}]}`
	if err := os.WriteFile(filepath.Join(a.workflowDir(), "shared.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Workflow: "shared", Step: "only", Do: "do it differently"},
	}, func(string) {})

	if wf := a.workflows(nil)["shared"]; wf.Steps[0].Do != "do it" {
		t.Errorf("a shared recipe was changed from a chat: %q", wf.Steps[0].Do)
	}
	joined := strings.ToLower(strings.Join(notes, " "))
	if !strings.Contains(joined, "every business") {
		t.Errorf("the bot was not told why: %v", notes)
	}
}

// And another business's recipe is not this agent's either.
func TestAnotherBusinessesWorkflowIsNotAmended(t *testing.T) {
	a, _ := amendApp(t)
	body := `{"id":"theirs","name":"Theirs","project":"vela","result":{"requirement":"x"},
	  "steps":[{"id":"only","do":"do it"}]}`
	if err := os.WriteFile(filepath.Join(a.workflowDir(), "theirs.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Workflow: "theirs", Step: "only", Do: "mine now"},
	}, func(string) {})

	if wf := a.workflows(nil)["theirs"]; wf.Steps[0].Do != "do it" {
		t.Errorf("another business's recipe was changed: %q", wf.Steps[0].Do)
	}
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "vela") {
		t.Errorf("the bot was not told whose it is: %v", notes)
	}
}

// A bot may perfect a skill's how-to for its own business.
//
// A skill is the reusable part: its how-to is where what has been learned about using
// a tool accumulates, so a bot that works out a better way should be able to write it
// down. The same rule as a workflow decides whether it may: scoped to this business,
// yes; offered to every business, no.
func TestABotPerfectsItsBusinessesSkillHowTo(t *testing.T) {
	a, _ := amendApp(t)
	// draft-email ships in the seed, unscoped. Scoped to this business here, which
	// is what makes it this agent's to perfect.
	if err := a.reg.Replace(registry.Capability{ID: "draft-email", Kind: registry.KindSkill,
		Name: "Draft an email", Summary: "Write a reply in his voice.",
		Approval: registry.ApprovalNone, Projects: []string{"bb"}}, true); err != nil {
		t.Fatal(err)
	}
	grant(t, a, "writer", "draft-email")
	if err := skill.Write(a.skillDir(), "draft-email", "Search first.\n"); err != nil {
		t.Fatal(err)
	}

	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Skill: "draft-email", Body: "Search first, and never send without a gate.\n"},
	}, func(string) {})

	body, _ := skill.Read(a.skillDir(), "draft-email")
	if !strings.Contains(body, "never send without a gate") {
		t.Errorf("the how-to did not change: %q", body)
	}
	if !strings.Contains(strings.Join(notes, " "), "draft-email") {
		t.Errorf("the reply does not name what changed: %v", notes)
	}
	// And what it replaced is kept.
	if kept, err := os.ReadDir(filepath.Join(a.skillDir(), ".history")); err != nil || len(kept) == 0 {
		t.Errorf("the replaced how-to was not kept: %v %v", kept, err)
	}
}

// A skill offered to every business is not one agent's to rewrite from a chat, for
// the same reason a shared recipe is not: one bot's change reaches every business
// that holds it.
func TestASharedSkillHowToIsNotRewrittenFromAChat(t *testing.T) {
	a, _ := amendApp(t)
	if err := a.reg.Add(registry.Capability{ID: "web-notes", Kind: registry.KindSkill,
		Name: "Web notes", Summary: "Shared.", Approval: registry.ApprovalNone}); err != nil {
		t.Fatal(err)
	}
	grant(t, a, "writer", "web-notes")
	if err := skill.Write(a.skillDir(), "web-notes", "the shared way\n"); err != nil {
		t.Fatal(err)
	}

	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Skill: "web-notes", Body: "my way now\n"},
	}, func(string) {})

	if body, _ := skill.Read(a.skillDir(), "web-notes"); !strings.Contains(body, "the shared way") {
		t.Errorf("a shared how-to was rewritten from a chat: %q", body)
	}
	if !strings.Contains(strings.ToLower(strings.Join(notes, " ")), "every business") {
		t.Errorf("the bot was not told why: %v", notes)
	}
}

// A skill it does not hold is not its to document.
func TestABotCannotRewriteAHowToForASkillItDoesNotHold(t *testing.T) {
	a, _ := amendApp(t)
	notes := a.applyAmendments(writer(a, t), []runner.Amendment{
		{Skill: "nonesuch", Body: "anything"},
	}, func(string) {})
	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "nonesuch") {
		t.Errorf("the refusal does not name it: %v", notes)
	}
}

// grant gives an agent a capability, so a test about what it may do with one is not
// also a test of whether it holds it.
func grant(t *testing.T, a *app, agent, cap string) {
	t.Helper()
	snap := a.store.Snapshot()
	for i := range snap.Agents {
		if snap.Agents[i].ID == agent {
			snap.Agents[i].Grants = append(snap.Agents[i].Grants, cap)
		}
	}
	if err := a.store.ReplaceAgents(snap.Agents); err != nil {
		t.Fatal(err)
	}
}

// What landed is read back from the store, not taken from the bot's word.
func TestAmendSaysWhatReallyLanded(t *testing.T) {
	a, id := amendApp(t)
	_, landed := a.amend(writer(a, t), []runner.Amendment{
		{Routine: id, Brief: "Three numbers."},
		{Routine: "r999", Brief: "nothing here"},
	}, func(string) {})
	if !landed[id] {
		t.Errorf("%s changed and was not counted as landed", id)
	}
	if landed["r999"] {
		t.Error("a routine that does not exist was counted as landed")
	}
}

// A job is offered the same changes a conversation is.
func TestAJobIsOfferedItsOwnRoutines(t *testing.T) {
	a, id := amendApp(t)
	may := a.amendableFor(writer(a, t))
	if len(may.Routines) != 1 || !strings.HasPrefix(may.Routines[0], id+" — ") {
		t.Errorf("routines offered = %v", may.Routines)
	}
	if len(may.Workflows) != 1 {
		t.Errorf("workflows offered = %v", may.Workflows)
	}
}
