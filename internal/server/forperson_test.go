package server

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func sample() State {
	return State{
		Local: true, Now: "now", Build: "b1", VaultViewer: "https://v.test",
		Spend: Spend{Day: 4, Week: 20, BudgetDay: 5, BudgetWk: 25},
		People: []PersonRow{
			{Email: "dale@x.test", Name: "Dale", Admin: true, CanSignIn: true},
			{Email: "avery@x.test", Name: "Avery", Businesses: []string{"vela"}},
		},
		Settings: Settings{MaxSteps: 40},
		Businesses: []Business{
			{Name: "vela", Agents: []Agent{{ID: "scout", Project: "vela"}}},
			{Name: "Boxwood", Agents: []Agent{
				{ID: "poster", Project: "Boxwood"},
				{ID: "overseer", Project: "Boxwood"},
			}},
		},
		Capabilities: []Capability{
			{ID: "telegram", BuiltIn: true, Projects: nil, HeldBy: []string{"scout", "poster"}},
			{ID: "vela-scout", Projects: []string{"vela"}, HeldBy: []string{"scout"}},
			{ID: "bb-supabase", Projects: []string{"Boxwood"}, HeldBy: []string{"poster"}},
			{ID: "shared-two", Projects: []string{"vela", "Boxwood"}, HeldBy: []string{"scout", "poster"}},
		},
		Workflows: []Workflow{
			{ID: "anywhere"},
			{ID: "vela-only", Project: "vela"},
			{ID: "bb-only", Project: "Boxwood"},
		},
	}
}

func seesOnly(names ...string) func(string) bool {
	return func(b string) bool {
		for _, n := range names {
			if n == b {
				return true
			}
		}
		return false
	}
}

func TestAMemberSeesOnlyTheirOwnBusiness(t *testing.T) {
	got := sample().ForPerson(seesOnly("vela"), false)

	if len(got.Businesses) != 1 || got.Businesses[0].Name != "vela" {
		t.Fatalf("businesses = %+v", got.Businesses)
	}

	var caps []string
	for _, c := range got.Capabilities {
		caps = append(caps, c.ID)
	}
	sort.Strings(caps)
	want := "shared-two telegram vela-scout"
	if strings.Join(caps, " ") != want {
		t.Errorf("capabilities = %q, want %q — a capability scoped to a business "+
			"they cannot see must not be listed", strings.Join(caps, " "), want)
	}

	// Another business's agent names must not arrive on a shared capability.
	for _, c := range got.Capabilities {
		for _, id := range c.HeldBy {
			if id == "poster" || id == "overseer" {
				t.Errorf("%s says it is held by %q, which is in a business they "+
					"cannot see — an agent's name is enough to leak one", c.ID, id)
			}
		}
	}

	var flows []string
	for _, w := range got.Workflows {
		flows = append(flows, w.ID)
	}
	sort.Strings(flows)
	if strings.Join(flows, " ") != "anywhere vela-only" {
		t.Errorf("workflows = %v", flows)
	}

	if !reflect.DeepEqual(got.Spend, Spend{}) {
		t.Errorf("spend = %+v — the totals are across every business and the "+
			"budget is the owner's", got.Spend)
	}
}

func TestAnAdminSeesEverythingUnchanged(t *testing.T) {
	in := sample()
	got := in.ForPerson(seesOnly(), true)
	if !reflect.DeepEqual(in, got) {
		t.Error("an admin's state was altered")
	}
}

func TestSomebodyWithNoBusinessesSeesNothing(t *testing.T) {
	got := sample().ForPerson(seesOnly(), false)
	if len(got.Businesses) != 0 {
		t.Errorf("businesses = %+v", got.Businesses)
	}
	// Shared things are still shared: they belong to no business, so there is
	// nothing to leak by showing them.
	for _, c := range got.Capabilities {
		if len(c.Projects) != 0 {
			t.Errorf("%s is scoped to %v and was shown to somebody with no "+
				"businesses", c.ID, c.Projects)
		}
		if len(c.HeldBy) != 0 {
			t.Errorf("%s names holders %v", c.ID, c.HeldBy)
		}
	}
}

// The guard that matters. Everything in State is either trimmed for a member or
// deliberately the same for everyone, and a new field is neither until somebody
// says which — so adding one to State fails here rather than quietly widening
// what a member can see.
func TestStateIsFilteredFieldByField(t *testing.T) {
	// Trimmed by ForPerson.
	filtered := map[string]bool{
		"Businesses":   true,
		"Capabilities": true,
		"Workflows":    true,
		"Spend":        true,
		"People":       true,
	}
	// The same for everybody, with the reason it is safe.
	fleetWide := map[string]string{
		"Local":       "whether the browser is on this machine",
		"Settings":    "how the harness runs: step and round limits, not business data",
		"Now":         "the clock",
		"Build":       "which build is serving, so the viewer can reload itself",
		"VaultViewer": "where a vault note can be read; the vault has its own gate",
		"You":         "who is reading it and whether they own the install - set per request by youFor, not by ForPerson, and about the reader rather than about anybody else",
	}

	var unaccounted []string
	rt := reflect.TypeOf(State{})
	for i := 0; i < rt.NumField(); i++ {
		name := rt.Field(i).Name
		if filtered[name] {
			continue
		}
		if _, ok := fleetWide[name]; ok {
			continue
		}
		unaccounted = append(unaccounted, name)
	}
	if len(unaccounted) > 0 {
		t.Fatalf("State has field(s) %s that ForPerson neither trims nor records as "+
			"safe for everyone.\nDecide which, and say so in this test: a field nobody "+
			"classified is how a whole business leaks to somebody who should not know "+
			"it exists.", strings.Join(unaccounted, ", "))
	}

	// And the filtered ones must actually differ for a member, or "filtered" is a
	// claim rather than a fact.
	in := sample()
	got := in.ForPerson(seesOnly("vela"), false)
	if reflect.DeepEqual(in.Businesses, got.Businesses) {
		t.Error("Businesses is listed as filtered and came back unchanged")
	}
	if reflect.DeepEqual(in.Capabilities, got.Capabilities) {
		t.Error("Capabilities is listed as filtered and came back unchanged")
	}
	if reflect.DeepEqual(in.Workflows, got.Workflows) {
		t.Error("Workflows is listed as filtered and came back unchanged")
	}
	if reflect.DeepEqual(in.Spend, got.Spend) {
		t.Error("Spend is listed as filtered and came back unchanged")
	}
	if len(got.People) != 0 {
		t.Error("a member was sent the list of who else uses this")
	}
}

// The empty case, which is the one that matters: with nobody added, the card that
// adds the first person is the only way in, and it is drawn on `state.people`
// being present. Nil serialises to null, the viewer reads that as "not for you",
// and the screen never appears - which is exactly what shipped and had to be
// found by somebody opening the app.
func TestAnOwnerIsSentThePeopleFieldEvenWhenItIsEmpty(t *testing.T) {
	st := sample()
	st.People = []PersonRow{} // an owner with nobody added yet
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	v, present := back["people"]
	if !present {
		t.Fatal(`"people" is missing from the JSON for an owner with no people. ` +
			`omitempty drops an empty slice, so the screen that adds the first ` +
			`person can never be reached.`)
	}
	if got, ok := v.([]any); !ok || len(got) != 0 {
		t.Fatalf(`"people" = %#v, want an empty array`, v)
	}

	// And a member still gets null, so the card stays hidden for them.
	member := st.ForPerson(seesOnly("vela"), false)
	raw, _ = json.Marshal(member)
	_ = json.Unmarshal(raw, &back)
	if back["people"] != nil {
		t.Errorf(`a member was sent people = %#v, want null`, back["people"])
	}
}
