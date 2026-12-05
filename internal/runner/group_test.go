package runner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func three(t *testing.T) *Runner {
	t.Helper()
	return askRunner(t,
		asker("ask-a-colleague", "call-a-group"),
		colleague(),
		store.Agent{ID: "ledger", Name: "Ledger", Project: "bb", Job: "the books"},
	)
}

// The bot that called the group runs the job. That is the whole difference between a
// group and a handoff: a handoff moves the work, a group does not move anything.
//
// Dale, 2026-10-06: "the bot that calls the other bots for a question or reason
// runs the work/job."
func TestTheConvenerKeepsTheJob(t *testing.T) {
	r := three(t)
	r.Answerer = func(a store.Agent, q string) (string, error) { return a.ID + " says so", nil }
	r.Say = func(store.Task, string, []string, string) {}

	task := store.Task{ID: "t1", Agent: "poster", Project: "bb"}
	g := Group{Kind: Roundtable, With: []string{"analytics", "ledger"},
		About: "which of the three posts goes out first?"}

	round, why := r.hold(g, task, asker("ask-a-colleague", "call-a-group"))
	if why != "" {
		t.Fatal(why)
	}
	if round.Owner != "poster" {
		t.Errorf("the job changed hands: owner is %q", round.Owner)
	}
	if len(round.Said) != 2 {
		t.Fatalf("heard from %d of 2: %+v", len(round.Said), round.Said)
	}
}

// Every kind a group can be is one of three, chosen when it is called.
func TestAGroupMustBeOneOfTheThreeKinds(t *testing.T) {
	r := three(t)
	for _, kind := range []string{Thread, Led, Roundtable} {
		if why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
			Group{Kind: kind, With: []string{"analytics"}, About: "x", Lead: "poster"}); why != "" {
			t.Errorf("%q was refused: %s", kind, why)
		}
	}
	why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: "freeforall", With: []string{"analytics"}, About: "x"})
	if why == "" {
		t.Fatal("a group with an invented kind was allowed")
	}
	for _, named := range []string{Thread, Led, Roundtable} {
		if !strings.Contains(why, named) {
			t.Errorf("the refusal does not name %q as a choice: %s", named, why)
		}
	}
}

// A led group says who leads, because that is the only thing that makes it led.
func TestALedGroupNeedsALead(t *testing.T) {
	r := three(t)
	why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Led, With: []string{"analytics"}, About: "x"})
	if why == "" {
		t.Error("a led group with nobody leading was allowed")
	}
}

// A person can lead one. Dale: "delegated by a lead bot or me".
func TestAPersonCanLeadAGroup(t *testing.T) {
	r := three(t)
	if why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Led, With: []string{"analytics"}, About: "x", Lead: LeadIsAPerson}); why != "" {
		t.Errorf("a group led by a person was refused: %s", why)
	}
}

// Calling a group is its own grant. Asking one colleague is one think; calling four is
// four, and it is the asking bot that decides to spend them.
func TestCallingAGroupNeedsItsOwnSkill(t *testing.T) {
	r := three(t)
	why := r.RefusedGroup(asker("ask-a-colleague"),
		Group{Kind: Roundtable, With: []string{"analytics"}, About: "x"})
	if why == "" {
		t.Fatal("an agent without the skill called a group")
	}
	if !strings.Contains(why, "group") {
		t.Errorf("the refusal does not say what is missing: %s", why)
	}
}

// A group has a size limit, and it is small. Five bots on one question is five thinks
// paid for at once with nobody pressing anything.
func TestAGroupHasASizeLimit(t *testing.T) {
	r := three(t)
	var many []string
	for i := 0; i < GroupMax+1; i++ {
		many = append(many, fmt.Sprintf("agent%d", i))
	}
	why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Roundtable, With: many, About: "x"})
	if why == "" {
		t.Fatalf("a group of %d was allowed", len(many))
	}
	if !strings.Contains(why, fmt.Sprint(GroupMax)) {
		t.Errorf("the refusal does not say what the limit is: %s", why)
	}
}

// Everyone in it has to be somebody this agent could have asked on its own. A group is
// not a way round the business wall.
func TestAGroupIsNotAWayRoundTheBusinessWall(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague", "call-a-group"), colleague(),
		store.Agent{ID: "scout", Name: "Scout", Project: "vela"})
	why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Roundtable, With: []string{"analytics", "scout"}, About: "x"})
	if why == "" {
		t.Fatal("a group reached into another business")
	}
	if !strings.Contains(why, "scout") {
		t.Errorf("the refusal does not name who could not be in it: %s", why)
	}
}

// Itself is not a member: a bot does not pay to hear its own opinion.
func TestTheConvenerIsNotAMember(t *testing.T) {
	r := three(t)
	if why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Roundtable, With: []string{"poster", "analytics"}, About: "x"}); why == "" {
		t.Error("an agent put itself in its own group")
	}
}

// One member is not a group. A question to one bot is the thing that already exists,
// and doing it this way instead would be a second path to the same place.
func TestAGroupOfOneIsAQuestion(t *testing.T) {
	r := three(t)
	why := r.RefusedGroup(asker("ask-a-colleague", "call-a-group"),
		Group{Kind: Roundtable, With: []string{"analytics"}, About: "x"})
	if why != "" {
		// A group of one is allowed by the bounds; it is the prompt that should
		// steer away from it. This test records that choice rather than asserting
		// a refusal, so a later change to refuse it is a deliberate one.
		t.Logf("a group of one is refused: %s", why)
	}
}

// Every kind a group may be named is a kind that runs.
//
// This test used to assert the opposite: that a thread and a led group said "not built
// yet" rather than quietly doing something else. They are built now, so what is worth
// holding is that the two lists agree - the kinds RefusedGroup accepts as a name, and
// the kinds a prompt offers. While they differed, the difference was the honest state of
// the feature; now that they do not, a kind appearing in one and not the other is a bug.
//
// The one thing still answered rather than run is a group a person is leading, and that
// is about shape rather than work left to do: see
// TestAPersonLedGroupSendsTheAgentToAskThemDirectly.
func TestEveryNamedKindIsABuiltKind(t *testing.T) {
	r := three(t)
	r.Answerer = func(a store.Agent, q string) (string, error) { return a.ID + " said so", nil }
	r.Say = func(store.Task, string, []string, string) {}
	task := store.Task{ID: "t1", Agent: "poster", Project: "bb"}

	for _, kind := range kinds {
		if !oneOf(BuiltGroupKinds, kind) {
			t.Errorf("%q may be named and is not offered in a prompt", kind)
		}
		round, why := r.hold(Group{Kind: kind, With: []string{"analytics"}, About: "x",
			Lead: "analytics"}, task, asker("ask-a-colleague", "call-a-group"))
		if why != "" {
			t.Errorf("%q did not run: %s", kind, why)
		}
		if round.Owner != "poster" {
			t.Errorf("%q moved the job: owner %q", kind, round.Owner)
		}
	}
	for _, kind := range BuiltGroupKinds {
		if !oneOf(kinds, kind) {
			t.Errorf("%q is offered in a prompt and is not an accepted name", kind)
		}
	}
}

// A shared thread is two rounds: everybody says something, then everybody sees what the
// others said and may answer it.
//
// That is what makes it a thread rather than a roundtable. A roundtable is a round of
// views that never meet; a thread is them meeting.
func TestAThreadLetsThemSeeEachOther(t *testing.T) {
	r := three(t)
	var asked []string
	r.Answerer = func(a store.Agent, q string) (string, error) {
		asked = append(asked, a.ID+": "+q)
		return a.ID + "'s view", nil
	}
	r.Say = func(store.Task, string, []string, string) {}

	task := store.Task{ID: "t1", Agent: "poster", Project: "bb"}
	round, why := r.hold(Group{Kind: Thread, With: []string{"analytics", "ledger"},
		About: "which post goes first?"}, task, asker("ask-a-colleague", "call-a-group"))
	if why != "" {
		t.Fatal(why)
	}
	if round.Owner != "poster" {
		t.Errorf("a thread moved the job: owner %q", round.Owner)
	}
	// Two members, two rounds.
	if len(asked) != 4 {
		t.Fatalf("%d calls, want two each: %v", len(asked), asked)
	}
	// Nobody is shown anything in the first round.
	for _, q := range asked[:2] {
		if strings.Contains(q, "'s view") {
			t.Errorf("somebody saw another view in the first round: %s", q)
		}
	}
	// Everybody is shown the others in the second.
	second := strings.Join(asked[2:], " | ")
	for _, who := range []string{"analytics's view", "ledger's view"} {
		if !strings.Contains(second, who) {
			t.Errorf("the second round does not carry %q: %s", who, second)
		}
	}
}

// A thread costs members times rounds, and says so where the cost is decided.
func TestAThreadIsBoundedByRounds(t *testing.T) {
	if ThreadRounds < 2 {
		t.Fatal("a thread with fewer than two rounds is a roundtable")
	}
	if ThreadRounds > 2 {
		t.Errorf("ThreadRounds is %d: every extra round is one think per member, and "+
			"nobody pressed anything", ThreadRounds)
	}
}

// A led group asks the lead who to ask what, then asks them that.
func TestALeadDirectsWhoIsAskedWhat(t *testing.T) {
	r := three(t)
	var asked []string
	r.Answerer = func(a store.Agent, q string) (string, error) {
		asked = append(asked, a.ID)
		if a.ID == "analytics" {
			return "ask ledger about the invoice, and nobody else", nil
		}
		return a.ID + " answered", nil
	}
	r.Say = func(store.Task, string, []string, string) {}

	task := store.Task{ID: "t1", Agent: "poster", Project: "bb"}
	round, why := r.hold(Group{Kind: Led, Lead: "analytics",
		With: []string{"analytics", "ledger"}, About: "what is holding the post up?"},
		task, asker("ask-a-colleague", "call-a-group"))
	if why != "" {
		t.Fatal(why)
	}
	if round.Owner != "poster" {
		t.Errorf("a led group moved the job: owner %q", round.Owner)
	}
	// The lead is asked first.
	if len(asked) == 0 || asked[0] != "analytics" {
		t.Fatalf("the lead was not asked first: %v", asked)
	}
	if len(round.Said) == 0 {
		t.Fatal("nothing came back")
	}
	// What the lead said is on the record, marked as the lead's direction.
	if round.Said[0].Agent != "analytics" {
		t.Errorf("the lead's direction is not first on the record: %+v", round.Said)
	}
}

// A group a person is leading is not run by the harness. Asking a person something is a
// thing the agent already knows how to do, and it parks the job until they answer: a
// group that parks is a different shape from one that returns views on the next step.
func TestAPersonLedGroupSendsTheAgentToAskThemDirectly(t *testing.T) {
	r := three(t)
	r.Answerer = func(store.Agent, string) (string, error) {
		t.Error("a person-led group called somebody in anyway")
		return "", nil
	}
	r.Say = func(store.Task, string, []string, string) {}

	_, why := r.hold(Group{Kind: Led, Lead: LeadIsAPerson, With: []string{"analytics", "ledger"},
		About: "who should take this?"}, store.Task{ID: "t1", Agent: "poster", Project: "bb"},
		asker("ask-a-colleague", "call-a-group"))
	if why == "" {
		t.Fatal("a person-led group ran")
	}
	low := strings.ToLower(why)
	if !strings.Contains(low, "ask") || !strings.Contains(low, "options") {
		t.Errorf("the agent was not told how to put it to them: %s", why)
	}
}
