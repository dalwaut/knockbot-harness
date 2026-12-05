package registry

import (
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A folder every agent holds opens that agent's own business's folder, never
// the one above it that holds every business.
func TestADefaultFolderOpensOnlyTheAgentsBusiness(t *testing.T) {
	c := Capability{ID: "job-history", Kind: KindConnection, Enabled: true, Approval: ApprovalNone, Default: true,
		Credential: "dir:/w/workspaces/{project}"}
	if got, ok := c.FolderFor("vela"); !ok || got != "/w/workspaces/vela" {
		t.Errorf("FolderFor(vela) = %q, %v", got, ok)
	}
	if got, ok := c.FolderFor(""); ok {
		t.Errorf("an agent with no business was given %q", got)
	}
	if c.CrossesBusinesses() {
		t.Error("a per-business folder was called cross-business")
	}
}

// The shape job-history and job-transcripts had: a default, unscoped folder that
// is the same folder for everybody. It must come back blocked, saying why.
func TestADefaultFolderSharedByEveryBusinessIsBlocked(t *testing.T) {
	r, err := Open(t.TempDir() + "/registry.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Capability{
		{ID: "all-jobs", Kind: KindConnection, Enabled: true, Approval: ApprovalNone, Default: true, Credential: "dir:/w/workspaces"},
		{ID: "own-jobs", Kind: KindConnection, Enabled: true, Approval: ApprovalNone, Default: true, Credential: "dir:/w/workspaces/{project}"},
		// Granted on purpose to one business's agent: a decision, not a default.
		{ID: "every-job", Kind: KindConnection, Enabled: true, Approval: ApprovalNone, Credential: "dir:/w/workspaces", Projects: []string{"boxwood"}},
	} {
		if err := r.Add(c); err != nil {
			t.Fatal(err)
		}
	}
	usable, blocked := r.Effective(store.Agent{ID: "a", Project: "boxwood",
		Grants: []string{"all-jobs", "own-jobs", "every-job"}})
	ids := map[string]bool{}
	for _, c := range usable {
		ids[c.ID] = true
	}
	if ids["all-jobs"] || len(blocked) != 1 || blocked[0].ID != "all-jobs" {
		t.Errorf("usable %v, blocked %v: the shared default folder should be the one blocked", ids, blocked)
	}
	if !ids["own-jobs"] || !ids["every-job"] {
		t.Errorf("usable %v: the per-business and the deliberately scoped folders should both work", ids)
	}
}
