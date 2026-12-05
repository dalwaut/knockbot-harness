package runner

import (
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A business brain is the third kind of memory, and the only one the agent does
// not own: its own folder is what it remembers, the job's working copy is
// scratch, and the brain is what the owner of the business says is true. The
// tests here are about the prompt, because a grant an agent is never told about
// is a grant it does not use - which is the exact shape of the fault Equip
// exists to fix on the chat side.

func agentWith(grants ...string) store.Agent {
	return store.Agent{ID: "scout", Name: "Scout", Job: "events",
		Operates: "never publish", Project: "vela", Grants: grants}
}

func promptFor(t *testing.T, caps registry.Summary) string {
	t.Helper()
	return Prompt(agentWith(), store.Task{ID: "t1", Title: "look", Project: "vela"}, caps, 1, nil, nil, "/desk", time.Minute, nil, nil)
}

func TestNoBrainMeansNoParagraphAboutOne(t *testing.T) {
	// An agent with no brain must not be told about precedence between sources
	// it does not have. Boilerplate that does not apply is how a prompt stops
	// being read.
	got := promptFor(t, registry.Summary{Skills: []string{"web-search"}})
	for _, word := range []string{"business brain", "source of truth", "propose"} {
		if strings.Contains(got, word) {
			t.Fatalf("an agent with no brain was told about %q", word)
		}
	}
}

func TestTheBrainIsNamedAndRanksAboveItsOwnNotes(t *testing.T) {
	got := promptFor(t, registry.Summary{Knowledge: []string{"VelaTours"}})
	if !strings.Contains(got, "VelaTours keeps a business brain") {
		t.Fatalf("the brain was not named:\n%s", got)
	}
	// The load-bearing sentence. An agent that does not know which of two
	// sources wins picks whichever it read last.
	if !strings.Contains(got, "the brain is right and") {
		t.Fatalf("precedence between the brain and its own notes was not stated:\n%s", got)
	}
	if !strings.Contains(got, "cannot change anything in it") {
		t.Fatalf("the agent was not told it cannot write to the brain:\n%s", got)
	}
}

func TestTwoBrainsAreBothNamed(t *testing.T) {
	// Legitimate: a bot that prepares a packet for another business reads both.
	got := promptFor(t, registry.Summary{Knowledge: []string{"VelaTours", "Edge"}})
	if !strings.Contains(got, "VelaTours and Edge keeps") &&
		!strings.Contains(got, "VelaTours and Edge") {
		t.Fatalf("both brains should be named:\n%s", got)
	}
}

func TestOneBrainReachedByTwoCapabilitiesIsSaidOnce(t *testing.T) {
	// A brain is always two capabilities - reading at none, proposing at
	// required - so the de-duplication is the normal case, not an edge one.
	reg := &registry.Registry{Capabilities: []registry.Capability{
		{ID: "brain-vela", Kind: registry.KindConnection, Name: "Vela's brain", Enabled: true,
			Approval: registry.ApprovalNone, Knowledge: "VelaTours",
			Projects: []string{"vela"}},
		{ID: "brain-vela-propose", Kind: registry.KindConnection, Name: "Propose to Vela's brain",
			Enabled: true, Approval: registry.ApprovalRequired, Knowledge: "VelaTours",
			Projects: []string{"vela"}},
	}}
	s := reg.Summarise(agentWith("brain-vela", "brain-vela-propose"))
	if len(s.Knowledge) != 1 {
		t.Fatalf("one brain, two capabilities, should be named once: %v", s.Knowledge)
	}
	// And the gate is still per capability: reading is free, proposing is not.
	if len(s.NeedsApproval) != 1 || s.NeedsApproval[0] != "brain-vela-propose" {
		t.Fatalf("the proposal should be the only gated half: %v", s.NeedsApproval)
	}
}

func TestABrainScopedToAnotherBusinessIsNotNamed(t *testing.T) {
	// Isolation goes at the door. A Vela agent holding a grant to PorchNPantry's
	// brain by mistake must not be told PorchNPantry is its source of truth.
	reg := &registry.Registry{Capabilities: []registry.Capability{
		{ID: "brain-pp", Kind: registry.KindConnection, Name: "PP's brain", Enabled: true,
			Approval: registry.ApprovalNone, Knowledge: "PorchNPantry",
			Projects: []string{"porchnpantry"}},
	}}
	s := reg.Summarise(agentWith("brain-pp"))
	if len(s.Knowledge) != 0 {
		t.Fatalf("a brain scoped to another business leaked in: %v", s.Knowledge)
	}
}

func TestAGlobalKillSwitchTakesTheBrainOutOfThePrompt(t *testing.T) {
	// "A service broke. Cut every bot off it, now." has to take the sentence
	// about it with it, or an agent is told to trust a source it cannot reach.
	reg := &registry.Registry{Capabilities: []registry.Capability{
		{ID: "brain-vela", Kind: registry.KindConnection, Name: "Vela's brain", Enabled: false,
			Approval: registry.ApprovalNone, Knowledge: "VelaTours",
			Projects: []string{"vela"}},
	}}
	if s := reg.Summarise(agentWith("brain-vela")); len(s.Knowledge) != 0 {
		t.Fatalf("a disabled brain was still named: %v", s.Knowledge)
	}
}
