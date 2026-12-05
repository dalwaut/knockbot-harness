package registry

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func fresh(t *testing.T) *Registry {
	t.Helper()
	r, err := Open(filepath.Join(t.TempDir(), "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	// A capability belonging to one business, owned by these tests rather than
	// borrowed from the seed. They used to rely on the seed shipping something
	// scoped to "vela", and broke the day the seed stopped doing that - which is
	// the right thing to have happened, and the reason the fixture lives here
	// now. A test that depends on example data is a test about the examples.
	if err := r.Add(Capability{ID: "vela-only", Kind: KindSkill, Name: "Vela only",
		Summary:  "Scoped to one business, for the scoping test.",
		Approval: ApprovalNone, Projects: []string{"vela"}}); err != nil {
		t.Fatal(err)
	}
	return r
}

func ledger() store.Agent {
	return store.Agent{ID: "ledger", Name: "Ledger", Project: "Boxwood",
		Grants: []string{"bank-export", "gmail", "vela-only", "ghost-cap"}}
}

func TestEffectiveSaysWhichSwitchBlockedIt(t *testing.T) {
	r := fresh(t)
	usable, blocked := r.Effective(ledger())
	if len(usable) != 2 {
		t.Errorf("expected bank-export and gmail, got %v", ids(usable))
	}
	why := map[string]string{}
	for _, b := range blocked {
		why[b.ID] = b.Reason
	}
	if why["vela-only"] != "scoped to vela" {
		t.Errorf("cross-project capability not blocked: %q", why["vela-only"])
	}
	if why["ghost-cap"] != "not in the registry" {
		t.Errorf("grant of an unknown capability not reported: %q", why["ghost-cap"])
	}
}

func TestKillSwitchRemovesItFromEveryAgent(t *testing.T) {
	r := fresh(t)
	if err := r.SetEnabled("gmail", false); err != nil {
		t.Fatal(err)
	}
	usable, blocked := r.Effective(ledger())
	if got := ids(usable); len(got) != 1 || got[0] != "bank-export" {
		t.Errorf("kill switch did not take effect: %v", got)
	}
	found := false
	for _, b := range blocked {
		if b.ID == "gmail" && b.Reason == "globally disabled" {
			found = true
		}
	}
	if !found {
		t.Error("kill switch did not say why")
	}
}

func TestSameCapabilityUsableByAnAgentInItsProject(t *testing.T) {
	r := fresh(t)
	a := store.Agent{ID: "analytics", Project: "vela", Grants: []string{"ga4", "publish-post"}}
	usable, _ := r.Effective(a)
	if len(usable) != 2 {
		t.Errorf("project match should allow publish-post: %v", ids(usable))
	}
	s := r.Summarise(a)
	if len(s.Connections) != 1 || s.Connections[0] != "ga4" {
		t.Errorf("summary connections wrong: %v", s.Connections)
	}
	if len(s.NeedsApproval) != 1 || s.NeedsApproval[0] != "publish-post" {
		t.Errorf("summary should flag what needs approval: %v", s.NeedsApproval)
	}
}

func TestCredentialsAreScopedAndAreLocationsNotValues(t *testing.T) {
	r := fresh(t)
	a := store.Agent{ID: "analytics", Project: "vela", Grants: []string{"ga4", "publish-post"}}
	creds := r.CredentialsFor(a)
	if len(creds) != 1 || creds["ga4"] == "" {
		t.Fatalf("an agent should see only its own granted credentials: %v", creds)
	}
	if got := creds["ga4"]; got[:5] != "pass:" {
		t.Errorf("expected a location, got %q", got)
	}
	bare := store.Agent{ID: "nobody", Project: "vela"}
	if len(r.CredentialsFor(bare)) != 0 {
		t.Error("an agent with no grants got credentials")
	}
}

func TestResolveSecretAndRedact(t *testing.T) {
	t.Setenv("KNOCKBOT_TEST_SECRET", "hunter2")
	if got := ResolveSecret("env:KNOCKBOT_TEST_SECRET"); got != "hunter2" {
		t.Errorf("env: lookup failed: %q", got)
	}
	// Prose must never be mistaken for a secret.
	if got := ResolveSecret("local path, no credential"); got != "" {
		t.Errorf("prose resolved to %q", got)
	}
	if got := Redact("hunter2"); got != "<7 chars>" {
		t.Errorf("redact leaked or mangled: %q", got)
	}
}

func TestApprovalNeverSurvivesInTheSummary(t *testing.T) {
	r := fresh(t)
	a := store.Agent{ID: "x", Project: "any", Grants: []string{"solve-captcha"}}
	if s := r.Summarise(a); len(s.HumanOnly) != 1 {
		t.Errorf("approval:never must be reported as human-only: %+v", s)
	}
}

func ids(cs []Capability) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

// The sixth thing to need this. The service holds the registry in memory while
// the CLI writes to the same file: without re-reading, a capability created at
// the desk is invisible to the running service and the toggle list comes back
// empty with nothing to explain why.
func TestRegistryReReadsAnotherProcessesWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.json")

	service, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	cli, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	before := len(service.Sorted())

	if err := cli.Add(Capability{ID: "bb-supabase", Kind: KindConnection,
		Name: "Boxwood blog", Approval: ApprovalRequired,
		MCP: &MCPServer{Command: "npx"}}); err != nil {
		t.Fatal(err)
	}

	if service.Find("bb-supabase") == nil {
		t.Error("Find() did not see a capability added by another process")
	}
	if got := len(service.Sorted()); got != before+1 {
		t.Errorf("Sorted() showed %d, want %d — the toggle list would come back short", got, before+1)
	}
	agent := store.Agent{ID: "poster", Project: "Boxwood", Grants: []string{"bb-supabase"}}
	if usable, _ := service.Effective(agent); len(usable) != 1 {
		t.Error("Effective() did not see the new capability, so a grant would do nothing")
	}
}

// Nobody should be asked to buy a key for something the app already does. Web
// search comes with the Claude subscription, so it is a skill on the same list
// as everything else - granted, with nothing to fill in.
func TestWebSearchIsABuiltInSkillWithNoKey(t *testing.T) {
	dir := t.TempDir()
	r, err := Open(filepath.Join(dir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := r.Find("web-search")
	if c == nil {
		t.Fatal("no web search capability")
	}
	if c.Kind != KindSkill || !c.BuiltIn || c.Credential != "" || c.MCP != nil {
		t.Errorf("web search is not a plain built-in skill: %+v", c)
	}
	if len(c.Tools) == 0 {
		t.Error("it allows no tools, so granting it would do nothing")
	}

	// An agent granted it can search; one that is not, cannot.
	with := store.Agent{ID: "a", Grants: []string{"web-search"}}
	if got := r.ToolsFor(with); len(got) == 0 {
		t.Error("a granted agent got no extra tools")
	}
	if got := r.ToolsFor(store.Agent{ID: "b"}); len(got) != 0 {
		t.Errorf("an agent nobody granted it got %v", got)
	}
	// It is never reported as missing a credential, because it has none to miss.
	if missing := r.MissingCredentials(with); len(missing) != 0 {
		t.Errorf("reported as needing a key: %v", missing)
	}
}

// A built-in describes what the app can do, so it cannot be deleted - turning
// it off is what somebody actually wants, and that lasts across restarts.
func TestABuiltInIsTurnedOffNotRemoved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.json")
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetEnabled("web-search", false); err != nil {
		t.Fatal(err)
	}
	err = r.Remove("web-search")
	if err == nil {
		t.Fatal("a built-in was removed")
	}
	if !strings.Contains(err.Error(), "turn it off") {
		t.Errorf("the refusal does not say what to do instead: %v", err)
	}
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	c := again.Find("web-search")
	if c == nil {
		t.Fatal("the built-in is gone")
	}
	if c.Enabled {
		t.Error("it came back on after being turned off")
	}
	if got := again.ToolsFor(store.Agent{ID: "a", Grants: []string{"web-search"}}); len(got) != 0 {
		t.Errorf("a turned-off built-in still gave an agent %v", got)
	}
}
