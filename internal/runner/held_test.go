package runner

import (
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/repo"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Two questions from one agent both get asked.
//
// For a day the second was written onto the job and kept out of the conversation
// until the first was settled, so an answer could not land on the wrong one. It
// cost three bugs and bought nothing: four stale questions gagged the overseer
// for a whole day; a held question drew a yes/no fallback onto an unrelated
// progress line; and the job panel showed a question with five choices that was
// nowhere in the thread. What it was built to prevent is prevented properly
// elsewhere - the reply path takes the last question actually asked out loud, and
// every button names its own job.
func TestTwoQuestionsFromOneAgentBothGetAsked(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var asked []string
	r.Say = func(tk store.Task, _ string, _ []string, kind string) {
		if kind == "ask" {
			asked = append(asked, tk.ID)
		}
	}
	r.Knock = func(store.Task, string) {}

	first, second := task(t, st), task(t, st)
	for _, id := range []string{first.ID, second.ID} {
		if err := st.UpdateTask(id, func(u *store.Task) {
			u.Status, u.Asking = store.StatusAsking, "which of these?"
			u.AskedAt = time.Now().Format("2006-01-02T15:04:05")
		}); err != nil {
			t.Fatal(err)
		}
		got, _ := st.Task(id)
		if got.Held {
			t.Fatalf("%s was held - nothing should hold a question any more", id)
		}
	}
	// Nothing drains, because nothing was held.
	r.sayAnythingHeldBack()
	if len(asked) != 0 {
		t.Errorf("the drain said something about a question nobody held: %v", asked)
	}
}

// A question an older build wrote down and never said out loud still has to be
// asked. t0065 was in exactly this state when holding was removed: parked on a
// real question with five options, and the only line about it in the conversation
// was a progress update. Deleting the hold without this loses the question for
// good - the job that wrote it returned long ago.
func TestAQuestionHeldByAnOlderBuildIsStillAsked(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var asked []string
	var carried []string
	r.SayWithOptions = func(tk store.Task, text string, options []string, many bool, kind string) {
		if kind == "ask" {
			asked = append(asked, tk.ID)
			carried = options
		}
	}
	r.Say = func(tk store.Task, _ string, _ []string, kind string) {
		if kind == "ask" {
			asked = append(asked, tk.ID)
		}
	}
	r.Knock = func(store.Task, string) {}

	stuck := task(t, st)
	if err := st.UpdateTask(stuck.ID, func(u *store.Task) {
		u.Status, u.Asking, u.Held = store.StatusAsking, "which should I take first?", true
		u.HeldSince = "2026-09-25T20:27:50"
		u.Options = []string{"put it in the source I can search", "leave it filed"}
		u.PickMany = true
	}); err != nil {
		t.Fatal(err)
	}

	r.sayAnythingHeldBack()
	if len(asked) != 1 || asked[0] != stuck.ID {
		t.Fatalf("the held question was never said: %v", asked)
	}
	// With its choices. A question said without them is the bare yes/no this
	// whole day began with.
	if len(carried) != 2 {
		t.Errorf("the choices did not come with it: %v", carried)
	}
	got, _ := st.Task(stuck.ID)
	if got.Held || got.HeldSince != "" {
		t.Errorf("still marked held: %+v", got)
	}
	if got.AskedAt == "" {
		t.Error("no record of when it was finally asked")
	}
	// And not again on the next tick.
	r.sayAnythingHeldBack()
	if len(asked) != 1 {
		t.Errorf("asked twice: %v", asked)
	}
}

// A question the runner asks must carry its choices into the conversation.
//
// The give-up branch wrote its two options onto the task and said the question
// with r.Say, which carries none - so the job panel had "Leave the branch and
// stop" and "Throw the change away", and the chat fell back to "Yes, go ahead /
// No, stop it". Under that question one of those buttons means nothing and the
// other stops the job. It is the fault the whole of 2026-09-25 began with,
// written again the same afternoon it was fixed, three lines from the helper that
// exists to prevent it.
func TestGivingUpOnACheckStillOffersItsRealChoices(t *testing.T) {
	r, st := harness(t, &fakeBrain{})
	var withOptions []string
	var plainAsks int
	r.SayWithOptions = func(_ store.Task, _ string, options []string, _ bool, kind string) {
		if kind == "ask" {
			withOptions = options
		}
	}
	r.Say = func(_ store.Task, _ string, _ []string, kind string) {
		if kind == "ask" {
			plainAsks++
		}
	}
	r.Knock = func(store.Task, string) {}
	r.Repos = func(string) (repo.Repo, bool) {
		return repo.Repo{Name: "knockbot", Check: "exit 1"}, true
	}

	job := task(t, st)
	if err := st.UpdateTask(job.ID, func(u *store.Task) {
		u.Repo, u.Branch, u.Round = "knockbot", "knockbot/t0066", 2
	}); err != nil {
		t.Fatal(err)
	}
	fresh, _ := st.Task(job.ID)
	done, again := r.proveOrSendBack(fresh, t.TempDir(), Step{State: StateDone, Summary: "done"}, 9)
	if done || again {
		t.Fatalf("a red check at the limit should stop: done=%v again=%v", done, again)
	}
	if plainAsks > 0 {
		t.Error("asked without its options, so the chat falls back to yes/no")
	}
	if len(withOptions) != 2 || withOptions[0] != "Leave the branch and stop" {
		t.Errorf("the real choices did not reach the conversation: %v", withOptions)
	}
	// And on the task too, for the panel.
	got, _ := st.Task(job.ID)
	if len(got.Options) != 2 || got.Status != store.StatusAsking {
		t.Errorf("task = %+v", got)
	}
}
