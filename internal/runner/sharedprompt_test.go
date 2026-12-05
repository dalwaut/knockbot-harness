package runner

import (
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/prompt"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// bothPrompts is the job prompt and the conversation prompt for one agent, so a
// rule that must hold in both can be asserted in both.
func bothPrompts(t *testing.T, caps registry.Summary) (job, chat string) {
	t.Helper()
	a := agentWith()
	job = Prompt(a, store.Task{ID: "t1", Title: "look", Project: "vela"}, caps, 1, nil, nil, "/desk", time.Minute, nil, nil)
	chat = TalkPrompt(a, caps, nil, nil, "how is it going?", "", "/desk", nil, Amendable{})
	return job, chat
}

// The formatting rule is built once and used twice.
//
// It was five lines written out verbatim in step.go and talk.go. Being identical
// is not the same as being one rule: the next edit lands on one of them, which is
// how the two then disagreed about whether a bot may use a bullet list.
func TestOneFormattingRule(t *testing.T) {
	job, chat := bothPrompts(t, registry.Summary{})
	rule := prompt.Formatting()
	if !strings.Contains(job, rule) {
		t.Error("the job prompt does not carry the shared formatting rule")
	}
	if !strings.Contains(chat, rule) {
		t.Error("the conversation prompt does not carry the shared formatting rule")
	}
}

// Lists are allowed in conversation.
//
// talk.go used to say "no headings, no bullet lists unless they asked for a list"
// while step.go permitted them freely, so the same bot was told opposite things
// depending on which half of the harness was asking. Chat is where people read,
// and chat had the wrong rule.
func TestConversationDoesNotForbidLists(t *testing.T) {
	_, chat := bothPrompts(t, registry.Summary{})
	for _, banned := range []string{"no bullet lists", "no bullet list"} {
		if strings.Contains(chat, banned) {
			t.Errorf("the conversation prompt still forbids lists: it says %q", banned)
		}
	}
}

// One rule about offering choices, in both paths.
//
// There were two hand-written copies and they had already diverged: the job one
// carried the clause about not prefacing a question with what has not been done,
// the chat one did not.
func TestOneChoicesRule(t *testing.T) {
	job, chat := bothPrompts(t, registry.Summary{})
	for _, must := range []string{
		"never number them yourself",
		"reply with a number",
		"pick_many",
	} {
		if !strings.Contains(job, must) {
			t.Errorf("the job prompt does not say %q", must)
		}
		if !strings.Contains(chat, must) {
			t.Errorf("the conversation prompt does not say %q", must)
		}
	}
}

// A conversation is told the brain wins, the same as a job is.
//
// wiki/06-memory-and-teamwork.md says a bot granted a brain is told "in every job
// and every conversation" that the brain is the source of truth and beats its own
// notes. step.go did it; talk.go had no brain paragraph at all and was never even
// handed the capability summary. So in chat a bot could prefer its own stale note
// over the brain, which that same page calls the exact failure the brain exists to
// remove. Vela is the first business with one, so this was live.
func TestAConversationIsToldTheBrainWins(t *testing.T) {
	_, chat := bothPrompts(t, registry.Summary{Knowledge: []string{"VelaTours"}})
	if !strings.Contains(chat, "VelaTours") {
		t.Fatalf("the conversation was never told the business has a brain:\n%s", chat)
	}
	for _, must := range []string{"source of truth", "stale"} {
		if !strings.Contains(chat, must) {
			t.Errorf("the conversation prompt does not say %q, so precedence is unstated", must)
		}
	}
}

// And an agent without one hears nothing about it, in either path. Boilerplate
// that does not apply is how a prompt stops being read.
func TestNoBrainMeansNoBrainParagraphInEitherPath(t *testing.T) {
	job, chat := bothPrompts(t, registry.Summary{Skills: []string{"web-search"}})
	for _, where := range []struct{ name, text string }{{"job", job}, {"conversation", chat}} {
		for _, word := range []string{"business brain", "source of truth"} {
			if strings.Contains(where.text, word) {
				t.Errorf("the %s prompt told an agent with no brain about %q", where.name, word)
			}
		}
	}
}

// A job is told to read its own desk, not only to write to it.
//
// Overwatch 4.16: an agent told to change how it reports wrote the correction down, on
// its own desk, in the file the brief calls the thing that survives the job - and the
// next run never saw it. The step prompt had seven lines about writing there and not one
// about reading it, so a settled rule degraded into a note the agent wrote to nobody. It
// then failed the identical way and apologised, "which reads to Dale as an agent that
// will not learn rather than a harness that cannot carry a correction forward".
//
// The conversation prompt has always said to read it. Only the job path did not, which is
// the path that does the work.
func TestAJobIsToldToReadItsDesk(t *testing.T) {
	job, chat := bothPrompts(t, registry.Summary{})
	for _, where := range []struct{ name, text string }{{"job", job}, {"conversation", chat}} {
		low := strings.ToLower(where.text)
		if !strings.Contains(low, "read") {
			t.Errorf("the %s prompt never tells the agent to read anything", where.name)
			continue
		}
		// Specifically: read the desk, before starting, for what was settled before.
		if !strings.Contains(low, "read it before") && !strings.Contains(low, "read what is there") {
			t.Errorf("the %s prompt does not tell the agent to read its desk:\n%s",
				where.name, where.text)
		}
	}
}

// And it says why, because an agent told to read a folder with no reason reads it once.
func TestTheJobSaysWhyTheDeskIsWorthReading(t *testing.T) {
	job, _ := bothPrompts(t, registry.Summary{})
	low := strings.ToLower(job)
	for _, must := range []string{"corrected", "again"} {
		if !strings.Contains(low, must) {
			t.Errorf("the job prompt does not say why reading the desk matters (%q):\n%s",
				must, job)
		}
	}
}
