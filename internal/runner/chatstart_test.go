package runner

import (
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Off by default, the agent describes the work and waits to be started. That is
// the safe shape and every agent begins there.
func TestByDefaultAChatOnlyOffersWork(t *testing.T) {
	p := TalkPrompt(store.Agent{ID: "poster", Name: "Poster", Job: "writes"}, registry.Summary{}, nil, nil, "write this week's post", "", "", nil, Amendable{})
	if !strings.Contains(p, "do not start it") {
		t.Error("an agent that has not been told to get on with it must not")
	}
}

// Told to get on with it, "yes, do that" is enough. A button labelled "Start it"
// under an answer that already agreed is the same yes asked for twice, and it is
// most of what made talking to an agent feel like filling in a form.
func TestAnAgentToldToGetOnWithItIsNotAskedTwice(t *testing.T) {
	p := TalkPrompt(store.Agent{ID: "poster", Name: "Poster", Job: "writes",
		ChatStart: true}, registry.Summary{}, nil, nil, "write this week's post", "", "", nil, Amendable{})
	if strings.Contains(p, "do not start it") {
		t.Error("still being told not to start")
	}
	for _, want := range []string{"goes on your list as you answer",
		"Do NOT start the work in this reply"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
}

// The prompt told agents for weeks to "write or update the file on your desk"
// while the conversation ran with no write tool at all - a promise the harness
// could not keep, which an agent then has to explain away. The change is asked
// for in a field now, and carried out by a pass that has nothing but the desk in
// front of it.
func TestADeskChangeIsAskedForRatherThanPromised(t *testing.T) {
	p := TalkPrompt(store.Agent{ID: "poster", Name: "Poster", Job: "writes"}, registry.Summary{}, nil, nil, "keep your replies shorter", "", "/desk/poster", nil, Amendable{})
	if strings.Contains(p, "Do it now, in this reply: write or update the file") {
		t.Error("still promising a write the conversation cannot do")
	}
	if !strings.Contains(p, `"desk"`) {
		t.Error("the reply has nowhere to put the change")
	}
	if !strings.Contains(p, `"desk": ""`) {
		t.Error("the field is missing from the JSON shape, so it will never be set")
	}
}

// An agent that has found a fault in software can offer to fix it, rather than
// only describing it for somebody else to apply.
//
// This is the gap the whole afternoon left open. Overwatch traced 4.8 to its
// exact line and its best option was still "write the five as exact changes for
// a coding agent" - because nothing let it ask for a working copy. It could see
// the fault, know the fix, and not reach the thing that would let it make one.
func TestAnAgentCanOfferToWorkOnACodebase(t *testing.T) {
	p := TalkPrompt(store.Agent{ID: "overseer", Name: "Overwatch", Job: "watches"}, registry.Summary{}, nil, nil, "fix 4.8", "", "", nil, Amendable{}, "knockbot — main, proved by ./verify.sh")
	for _, want := range []string{
		"knockbot — main, proved by ./verify.sh",
		`"repo"`, `"about"`,
		// Both gates named, so it does not offer what will be refused.
		"a name that is not one of the above is refused",
		"a reference nothing has been approved for",
		// And what pressing it means.
		"its own tests decide when you are finished",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt never says %q", want)
		}
	}
}

// With nothing registered it is not mentioned at all. An agent told about a
// capability that does not exist here spends its reply explaining that it cannot
// use it - which is how "I have no write access to the KnockBot repo" came to be
// the first sentence of a status update.
func TestNoCodebasesMeansNoOffer(t *testing.T) {
	p := TalkPrompt(store.Agent{ID: "poster", Name: "Poster", Job: "writes"}, registry.Summary{}, nil, nil, "write the post", "", "", nil, Amendable{})
	if strings.Contains(p, "Codebases you may be given a job in") {
		t.Error("offered a codebase job with no codebase registered")
	}
}
