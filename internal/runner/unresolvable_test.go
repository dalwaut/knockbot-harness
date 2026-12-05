package runner

import (
	"os"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A job whose agent holds a grant that reaches nothing fails before the agent starts,
// and the reason names the grant.
//
// Overwatch 4.2 and 4.14. Before this the grant was dropped from the summary and the
// agent ran with a tool list that silently lacked it; 4.14 is the case where that agent
// was the watcher, so a whole step of watching produced nothing and nothing said why.
func TestAJobStopsWhenAGrantReachesNothing(t *testing.T) {
	reg := &registry.Registry{Capabilities: []registry.Capability{
		{ID: "real", Kind: registry.KindSkill, Enabled: true},
	}}
	agent := store.Agent{ID: "scout", Name: "Scout", Project: "vela",
		Job: "events", Operates: "read only", Grants: []string{"real", "overseer-eyes"}}

	bad := reg.Unresolvable(agent)
	if len(bad) != 1 {
		t.Fatalf("unresolvable = %v", bad)
	}
	// The wording the job records. The whole point is that it names the grant, so a
	// person reading the failure knows which one to fix rather than which agent broke.
	reason := "this agent holds a grant that reaches nothing, so it would have run " +
		"without it and not known: " + strings.Join(bad, "; ")
	if !strings.Contains(reason, "overseer-eyes") {
		t.Errorf("the failure does not name the grant: %s", reason)
	}
	if strings.Contains(reason, "real") {
		t.Errorf("the failure names a grant that was fine: %s", reason)
	}
}

// And a job whose grants all resolve is not stopped.
func TestAJobWithGoodGrantsIsNotStopped(t *testing.T) {
	reg := &registry.Registry{Capabilities: []registry.Capability{
		{ID: "real", Kind: registry.KindSkill, Enabled: true},
		{ID: "off", Kind: registry.KindSkill, Enabled: false},
	}}
	agent := store.Agent{ID: "scout", Project: "vela", Grants: []string{"real", "off"}}
	if bad := reg.Unresolvable(agent); len(bad) != 0 {
		t.Errorf("a job was stopped for grants that resolve: %v", bad)
	}
}

// A job that finishes is not stamped with the code for running out of steps.
//
// The successful StateDone branch set "max-steps-done", which is the name of a different
// ending entirely: running out of steps is `max-steps`, set by r.fail at the bottom of the
// loop. So every clean finish carried the name of a failure it had not had, and Sentry's
// nightly watch wore it twenty-two times running.
//
// The display no longer shows a code on a job that succeeded, which fixes the jobs already
// on the record. This is so the ones written from now on are not lying in the first place.
func TestAFinishedJobIsNotStampedWithTheMaxStepsCode(t *testing.T) {
	src, err := os.ReadFile("runner.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if strings.Contains(s, `SetNote("max-steps-done"`) {
		t.Error(`a successful finish is still stamped "max-steps-done", which is the name ` +
			`of running out of steps`)
	}
	// And the two endings must still be tellable apart on the record.
	if !strings.Contains(s, `r.fail(task, "max-steps"`) {
		t.Error("the ran-out-of-steps failure no longer uses the max-steps code, so the " +
			"two endings can no longer be told apart")
	}
	if !strings.Contains(s, `SetNote("finished"`) {
		t.Error("a successful finish no longer records that it finished")
	}
}
