package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/server"
)

// Every people action the viewer can dispatch must be owner-only.
//
// The gate and the dispatch are in two packages and nothing links them, so a
// sixth people action added to the switch would be a member's to take until
// somebody remembered the map in server.go. This reads the dispatch itself, so
// forgetting is a failing test rather than a hole.
func TestEveryPeopleActionIsOwnerOnly(t *testing.T) {
	src, err := os.ReadFile("viewerstate.go")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`case "(people-[a-z-]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(found) < 5 {
		t.Fatalf("found %d people actions in the dispatch, expected at least the five "+
			"that manage accounts - has the switch moved?", len(found))
	}
	for _, m := range found {
		if !server.OwnerOnly(m[1]) {
			t.Errorf("%q is dispatched but is not owner-only: a member could take it. "+
				"Add it to ownerOnly in internal/server/server.go", m[1])
		}
	}
}

// And a member is refused a second time at the action layer, by may(). Two gates
// because they fail differently: the door is about which actions exist, may() is
// about whose things they touch, and neither is a reason to skip the other.
func TestMayRefusesAMemberEveryPeopleAction(t *testing.T) {
	a := &app{}
	avery := server.Person{Name: "Avery", Email: "avery@x.test",
		Businesses: []string{"vela"}, SignedIn: true}
	for _, action := range []string{"people-add", "people-password",
		"people-businesses", "people-admin", "people-remove"} {
		if why := a.may(avery, action, "someone@x.test", "on"); why == "" {
			t.Errorf("may() allowed a member to %s", action)
		} else if !strings.Contains(why, action) && !strings.Contains(why, "owner") {
			t.Logf("%s refused: %s", action, why)
		}
	}
	dale := server.Person{Name: "Dale", Admin: true, SignedIn: true}
	if why := a.may(dale, "people-add", "", ""); why != "" {
		t.Errorf("may() refused the owner: %s", why)
	}
}
