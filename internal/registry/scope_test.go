package registry

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func scoped(t *testing.T) *Registry {
	t.Helper()
	r, err := Open(filepath.Join(t.TempDir(), "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Add(Capability{ID: "research-market", Kind: KindSkill,
		Name: "Research a market", Approval: ApprovalNone}); err != nil {
		t.Fatal(err)
	}
	return r
}

// A capability written for one business can be narrowed to it.
//
// research-market and model-break-even were marked as belonging to every business
// though they are Boxwood's, which meant the agent that holds them could not perfect
// their how-to: the shared-recipe rule says a capability every business holds is a
// person's to change, not one agent's. There was no command to correct it, only
// `cap add --projects` at creation, so the only route was hand-editing a registry the
// running service also writes.
func TestACapabilityCanBeNarrowedToOneBusiness(t *testing.T) {
	r := scoped(t)
	if err := r.SetScope("research-market", []string{"boxwood"}); err != nil {
		t.Fatal(err)
	}
	c := r.Find("research-market")
	if len(c.Projects) != 1 || c.Projects[0] != "boxwood" {
		t.Fatalf("projects = %v", c.Projects)
	}
	// Reopened from disk, because a change that is not saved is not a change.
	again, err := Open(r.path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Find("research-market"); len(got.Projects) != 1 {
		t.Errorf("the scope did not survive being written: %v", got.Projects)
	}
}

// And to more than one.
func TestACapabilityCanBeScopedToSeveral(t *testing.T) {
	r := scoped(t)
	if err := r.SetScope("research-market", []string{"boxwood", "vela"}); err != nil {
		t.Fatal(err)
	}
	if got := r.Find("research-market").Projects; len(got) != 2 {
		t.Errorf("projects = %v", got)
	}
}

// Widening it back to every business is possible and is a different act, so it takes an
// explicit empty list rather than being what happens when you pass nothing by mistake.
func TestWideningToEveryBusinessIsExplicit(t *testing.T) {
	r := scoped(t)
	if err := r.SetScope("research-market", []string{"boxwood"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetScope("research-market", []string{}); err != nil {
		t.Fatal(err)
	}
	if got := r.Find("research-market").Projects; len(got) != 0 {
		t.Errorf("it is still scoped to %v", got)
	}
	// nil is the same explicit thing as an empty list; both mean every business.
	if err := r.SetScope("research-market", nil); err != nil {
		t.Errorf("nil was refused: %v", err)
	}
}

// Blank and duplicate names are cleaned rather than stored, because a scope containing
// "" matches nothing and would silently block every agent.
func TestBlankAndDuplicateBusinessesAreCleaned(t *testing.T) {
	r := scoped(t)
	if err := r.SetScope("research-market", []string{" boxwood ", "", "boxwood", "  "}); err != nil {
		t.Fatal(err)
	}
	got := r.Find("research-market").Projects
	if len(got) != 1 || got[0] != "boxwood" {
		t.Fatalf("projects = %v, want just [boxwood]", got)
	}
}

// A capability nothing knows about says so.
func TestScopingAnUnknownCapabilityIsRefused(t *testing.T) {
	r := scoped(t)
	err := r.SetScope("nonesuch", []string{"boxwood"})
	if err == nil {
		t.Fatal("an unknown capability was scoped")
	}
	if !strings.Contains(err.Error(), "nonesuch") {
		t.Errorf("the error does not name it: %v", err)
	}
}

// Narrowing tells you who loses it, before anything is asked of them.
//
// An agent outside the new scope keeps the grant and is blocked on it, which Effective
// reports as "scoped to boxwood" the next time anybody looks. Saying so at the moment
// of the change is the difference between a decision and a surprise.
func TestNarrowingSaysWhoWouldLoseIt(t *testing.T) {
	r := scoped(t)
	lose := r.WouldLose("research-market", []string{"boxwood"}, []store.Agent{
		{ID: "prospector", Project: "boxwood", Grants: []string{"research-market"}},
		{ID: "scout", Project: "vela", Grants: []string{"research-market"}},
		{ID: "gladys", Project: "vela", Grants: []string{"brain-vela"}},
	})
	if len(lose) != 1 || lose[0] != "scout" {
		t.Errorf("WouldLose = %v, want just scout", lose)
	}
}
