package main

import (
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The order agents sit in the store is the order the rail draws them in, so
// these tests are about the list itself: nothing was added to the agent, and
// nothing new has to be copied into the viewer's structs for a reorder to show.

func ids(a *app) []string {
	var out []string
	for _, ag := range a.store.Snapshot().Agents {
		out = append(out, ag.ID+"@"+ag.Project)
	}
	return out
}

func orderApp(t *testing.T) *app {
	t.Helper()
	a := folderApp(t)
	// A second business, interleaved with the first on purpose. Which business
	// heading comes first is decided by where its first agent sits in this
	// slice, and a reorder that rebuilt the slice would swap the two headings.
	if err := a.updateBusiness("vela", func(b *business) { b.Label = "Vela" }); err != nil {
		t.Fatal(err)
	}
	if err := a.store.ReplaceAgents([]store.Agent{
		{ID: "watcher", Name: "Watcher", Project: "bb"},
		{ID: "scout", Name: "Scout", Project: "vela"},
		{ID: "writer", Name: "Writer", Project: "bb"},
		{ID: "poster", Name: "Poster", Project: "bb"},
	}); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnAgentStaysWhereItIsDropped(t *testing.T) {
	a := orderApp(t)
	if why := a.viewerAgentOrder("bb", "poster,watcher,writer", func(string) {}); why != "" {
		t.Fatal(why)
	}
	got := strings.Join(ids(a), " ")
	// bb's three slots are 0, 2 and 3 and they now hold the new order. vela's
	// agent has not moved, so the headings are in the same order as before.
	if want := "poster@bb scout@vela watcher@bb writer@bb"; got != want {
		t.Errorf("order after the drop:\n got %s\nwant %s", got, want)
	}
}

// An agent the viewer was never sent - a dev agent, with developer items off -
// cannot be named in the order, and must not be shuffled by one.
func TestAHiddenAgentKeepsItsPlace(t *testing.T) {
	a := orderApp(t)
	if err := a.store.ReplaceAgents([]store.Agent{
		{ID: "watcher", Project: "bb"},
		{ID: "probe", Project: "bb", Dev: true},
		{ID: "writer", Project: "bb"},
	}); err != nil {
		t.Fatal(err)
	}
	if why := a.viewerAgentOrder("bb", "writer,watcher", func(string) {}); why != "" {
		t.Fatal(why)
	}
	got := strings.Join(ids(a), " ")
	if want := "writer@bb probe@bb watcher@bb"; got != want {
		t.Errorf("a hidden agent was moved:\n got %s\nwant %s", got, want)
	}
}

// A list that names something this business does not have is refused whole. A
// half-applied order leaves the rail showing an arrangement nothing agrees with.
func TestAnOrderIsRefusedWholeOrNotAtAll(t *testing.T) {
	a := orderApp(t)
	before := strings.Join(ids(a), " ")
	for _, bad := range []struct{ list, says string }{
		{"writer,scout", "not an agent of bb"},
		{"writer,nobody", "not an agent of bb"},
		{"writer,writer", "named twice"},
		{"writer", "at least two"},
	} {
		why := a.viewerAgentOrder("bb", bad.list, func(string) {})
		if !strings.Contains(why, bad.says) {
			t.Errorf("%q was refused with %q, wanted %q", bad.list, why, bad.says)
		}
		if now := strings.Join(ids(a), " "); now != before {
			t.Fatalf("%q changed the order anyway: %s", bad.list, now)
		}
	}
	if why := a.viewerAgentOrder("nosuch", "writer,watcher", func(string) {}); why == "" {
		t.Error("a business that does not exist was reordered")
	}
}

// The action has to be reachable and has to be scoped to the business it names.
// Both lists that decide that live away from the handler, and an action missing
// from either is a feature that is written, drawn, tested and does nothing.
func TestReorderIsRoutedAndScoped(t *testing.T) {
	a := orderApp(t)
	if why := a.viewerDo(func(string) {})("agent-order", "bb", "writer,watcher,poster"); why != "" {
		t.Fatalf("/api/do would not run it: %s", why)
	}
	if got := strings.Join(ids(a), " "); !strings.HasPrefix(got, "writer@bb") {
		t.Errorf("the action did not reach the handler: %s", got)
	}
	member := avery() // a member of vela and nothing else
	if why := a.may(member, "agent-order", "bb", ""); why == "" {
		t.Error("a member reordered a business that is not theirs")
	}
	if why := a.may(member, "agent-order", "vela", ""); why != "" {
		t.Errorf("a member could not reorder their own business: %s", why)
	}
}
