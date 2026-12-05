package registry

import (
	"strings"
	"testing"
)

// Granting was per agent with no way to say "all of them", so anything meant for
// everyone was granted by hand to whoever existed that day and missed on the next
// agent made. One agent ended up unable to read its own past work at all, and
// nothing noticed because nothing could.
func TestDefaultsAreListed(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "everywhere", Kind: KindConnection, Enabled: true, Default: true},
		{ID: "asked-for", Kind: KindConnection, Enabled: true},
		{ID: "switched-off", Kind: KindConnection, Enabled: false, Default: true},
		{ID: "test-material", Kind: KindConnection, Enabled: true, Default: true, Dev: true},
	}}
	got := r.DefaultsFor("boxwood")
	if len(got) != 1 || got[0] != "everywhere" {
		t.Fatalf("defaults = %v, want just [everywhere] — a disabled or dev "+
			"capability must not be handed to every agent", got)
	}
}

// A business's brain is the case this scoping exists for: it is the capability
// every agent in one business should hold and no agent outside it may ever see.
// A flat list of defaults would hand Vela's brain to Boxwood's agents.
func TestDefaultsAreScopedToTheirBusiness(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "web-search", Kind: KindSkill, Enabled: true, Default: true},
		{ID: "brain-vela", Kind: KindConnection, Enabled: true, Default: true,
			Projects: []string{"vela"}, Knowledge: "vela"},
		{ID: "brain-boxwood", Kind: KindConnection, Enabled: true, Default: true,
			Projects: []string{"boxwood"}, Knowledge: "boxwood"},
	}}

	for _, c := range []struct {
		business string
		want     []string
	}{
		{"vela", []string{"brain-vela", "web-search"}},
		{"boxwood", []string{"brain-boxwood", "web-search"}},
		{"somebody-else", []string{"web-search"}},
	} {
		got := r.DefaultsFor(c.business)
		if !sameSet(got, c.want) {
			t.Errorf("DefaultsFor(%q) = %v, want %v", c.business, got, c.want)
		}
	}
}

// An agent is created before anybody has said which business it belongs to in
// some paths, and "" must not quietly collect every scoped capability in the
// registry.
func TestDefaultsForNoBusinessAreOnlyTheUnscopedOnes(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "web-search", Kind: KindSkill, Enabled: true, Default: true},
		{ID: "brain-vela", Kind: KindConnection, Enabled: true, Default: true,
			Projects: []string{"vela"}},
	}}
	got := r.DefaultsFor("")
	if !sameSet(got, []string{"web-search"}) {
		t.Fatalf(`DefaultsFor("") = %v, want just [web-search]`, got)
	}
}

func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
	}
	for _, w := range want {
		if !seen[w] {
			return false
		}
	}
	return true
}

// The starter set, as docs/00-STANDARDS.md lists it. A change to that appendix is
// a change to this test, which is the point: the list lives in two places on
// purpose, and this is what stops them drifting.
func TestTheStarterSetIsWhatShipsWithEveryAgent(t *testing.T) {
	want := map[string]bool{
		"tidy-jobs":      true,
		"telegram":       true,
		"web-search":     true,
		"business-files": true,
		// Granting hand-off means nothing until Handoff.To is filled in on the
		// agent, so defaulting it would grant a thing that does nothing and
		// reads as broken.
		"hand-off": false,
		// Reporting faults in the harness is one agent's job, not every
		// agent's. A business bot that files findings about KnockBot instead
		// of doing the work is a worse bot.
		"report-findings": false,
		// Asking a colleague costs a model call on the other agent's side, so
		// it is a grant somebody makes rather than something every agent has.
		"ask-a-colleague": false,
		// Calling four colleagues is four thinks, paid when it is called.
		"call-a-group": false,
		// The business wall is what a bot per business is for. This is the
		// named exception to it, for a watcher, and never a default.
		"coordinator": false,
	}
	seen := map[string]bool{}
	for _, c := range BuiltIns() {
		seen[c.ID] = true
		should, named := want[c.ID]
		if !named {
			t.Errorf("built-in %q is in neither column of the starter set: add it "+
				"to docs/00-STANDARDS.md and to this test", c.ID)
			continue
		}
		if c.Default != should {
			t.Errorf("built-in %q has Default=%v, want %v", c.ID, c.Default, should)
		}
		if should && len(c.Projects) != 0 {
			t.Errorf("built-in %q is default and scoped to %v: a built-in belongs "+
				"to every business", c.ID, c.Projects)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("the starter set names %q and BuiltIns() does not have it", id)
		}
	}
}

// A registry that already exists has to pick up a change to the starter set.
//
// Whether a built-in is part of the starter set describes what the app provides,
// the same as its name and its summary, so ensureBuiltIns refreshes it. What it
// must not touch is a person's choices: whether the capability is on, what
// approval it needs, and which businesses it is scoped to.
//
// Without this, marking the four built-ins default reached a fresh install and
// nothing else: every registry already on disk, including the one the service
// actually runs on, would have kept Default: false for ever.
func TestAnExistingRegistryPicksUpTheStarterSet(t *testing.T) {
	// web-search deliberately, not telegram. The refresh condition includes
	// `c.Tools == nil`, which is true for every built-in that has no tools, so
	// those are rewritten on every load whatever else is wrong with them.
	// web-search is the one built-in carrying Tools, so it is the only one whose
	// stale fields are actually left alone, and the only honest test of this.
	var search Capability
	for _, b := range BuiltIns() {
		if b.ID == "web-search" {
			search = b
		}
	}
	if !search.Default || search.Tools == nil {
		t.Fatal("this test needs a default built-in that carries Tools")
	}

	stale := search
	stale.Default = false             // what an older registry has on disk
	stale.Enabled = false             // a person turned it off
	stale.Approval = ApprovalRequired // and made it ask
	stale.Projects = []string{"bb"}   // and scoped it

	r := &Registry{Capabilities: []Capability{stale}}
	if !r.ensureBuiltIns() {
		t.Fatal("ensureBuiltIns reported nothing to do for a stale starter set")
	}

	got := r.Find("web-search")
	if !got.Default {
		t.Error("an existing registry did not pick up the starter set")
	}
	if got.Enabled {
		t.Error("ensureBuiltIns turned a capability back on that somebody switched off")
	}
	if got.Approval != ApprovalRequired {
		t.Errorf("ensureBuiltIns reset approval to %q", got.Approval)
	}
	if len(got.Projects) != 1 || got.Projects[0] != "bb" {
		t.Errorf("ensureBuiltIns reset the scope to %v", got.Projects)
	}
}

// The starting registry teaches somebody what the fields are for. Examples belong
// to nobody, or they are not examples.
//
// Four of the twelve were scoped to `vela` and `boxwood`, two of Dale's own
// businesses, so a fresh install for anybody else got four rows invisible to every
// business they would ever create: granted, and blocked with "scoped to vela".
func TestTheSeedIsScopedToNobody(t *testing.T) {
	for _, c := range Seed() {
		if len(c.Projects) != 0 {
			t.Errorf("seed capability %q is scoped to %v; an example belongs to "+
				"every business or it teaches nobody", c.ID, c.Projects)
		}
	}
}

// The seed is read by people who are not the person it was built for. A summary
// that names somebody tells everybody else the example is not about them.
func TestTheSeedNamesNobody(t *testing.T) {
	for _, c := range Seed() {
		for _, name := range []string{"Dale"} {
			if strings.Contains(c.Summary, name) || strings.Contains(c.Name, name) {
				t.Errorf("%s names %s: %q", c.ID, name, c.Summary)
			}
		}
	}
}
