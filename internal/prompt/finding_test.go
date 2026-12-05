package prompt_test

import (
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/prompt"
)

// The clause has to name the exact field names the harness reads, and the exact
// confidence words it accepts. A prompt that teaches a field name the reader does
// not parse is two places that must agree, stated in prose.
func TestTheClauseNamesTheRealFields(t *testing.T) {
	got := prompt.Finding(finding.File)
	for _, field := range []string{"breaks", "costs", "choice", "options",
		"confidence", "evidence", "fix", "pick_many"} {
		if !strings.Contains(got, field) {
			t.Errorf("the clause does not name the %q field", field)
		}
	}
	if !strings.Contains(got, finding.File) {
		t.Errorf("the clause does not say where to write it")
	}
	for _, word := range []string{finding.Certain, finding.Likely, finding.Hunch} {
		if !strings.Contains(got, word) {
			t.Errorf("the clause does not offer %q, which Check accepts", word)
		}
	}
}

// And it must not teach a confidence word the harness refuses.
func TestTheClauseOffersNoConfidenceCheckWouldRefuse(t *testing.T) {
	got := prompt.Finding(finding.File)
	line := ""
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "confidence") && strings.Contains(l, ":") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("the clause does not say what confidence may be")
	}
	for _, word := range []string{"sure", "probably", "maybe", "guess", "possible"} {
		if strings.Contains(strings.ToLower(line), word) {
			f := finding.Finding{Confidence: word}
			_ = f
			t.Errorf("the clause offers %q and Check would refuse it: %s", word, line)
		}
	}
}

// Decision before evidence, in the clause itself, because the order of the fields
// in the instruction is the order the agent writes them in.
func TestTheClauseAsksForTheDecisionBeforeTheEvidence(t *testing.T) {
	got := prompt.Finding(finding.File)
	choice := strings.Index(got, "choice     ")
	evidence := strings.Index(got, "evidence   ")
	if choice < 0 || evidence < 0 {
		t.Fatalf("the field descriptions are not there:\n%s", got)
	}
	if evidence < choice {
		t.Error("the clause describes the evidence before the decision")
	}
}

// It says that silence is not agreement, because an agent told to propose and then
// left unanswered will otherwise assume its recommendation stands.
func TestTheClauseSaysSilenceIsNotAgreement(t *testing.T) {
	got := strings.ToLower(prompt.Finding(finding.File))
	if !strings.Contains(got, "not agreement") && !strings.Contains(got, "waits") {
		t.Error("the clause does not tell the agent an unanswered finding is not a yes")
	}
}

// The amend clause names the fields the harness reads, and no field it refuses.
//
// A clause offering "schedule" would be an instruction to attempt something that is
// then refused, which teaches an agent the harness is arbitrary. What it may not
// change is absent, not forbidden: an instruction an agent can read as negotiable
// eventually gets negotiated.
func TestTheAmendClauseOffersNothingTheHarnessRefuses(t *testing.T) {
	got := prompt.Amend([]string{"r004 — Weekly post"}, []string{"post — Post, steps: draft, publish"}, nil)
	for _, field := range []string{"amend", "routine", "brief", "workflow", "step", `"do"`} {
		if !strings.Contains(got, field) {
			t.Errorf("the clause does not name %q", field)
		}
	}
	// The fields Reword has no parameter for must not be offered as ones to pass.
	for _, forbidden := range []string{`"schedule"`, `"approval"`, `"checkpoint"`, `"next"`, `"enabled"`} {
		if strings.Contains(got, forbidden) {
			t.Errorf("the clause offers %s, which cannot be changed", forbidden)
		}
	}
	// And it says so in words, because an agent asked for one will otherwise keep
	// asking.
	low := strings.ToLower(got)
	if !strings.Contains(low, "when it runs") || !strings.Contains(low, "gate") {
		t.Errorf("the clause does not say what is not the agent's to change:\n%s", got)
	}
}

// An agent with nothing to amend is told nothing about amending. Boilerplate that
// does not apply is how a prompt stops being read.
func TestNothingAmendableMeansNoClause(t *testing.T) {
	if got := prompt.Amend(nil, nil, nil); got != "" {
		t.Errorf("an agent with no routines and no recipes was told how to amend:\n%s", got)
	}
}

// And an agent with only routines hears only about routines.
func TestOnlyWhatIsAmendableIsDescribed(t *testing.T) {
	got := prompt.Amend([]string{"r004 — Weekly post"}, nil, nil)
	if !strings.Contains(got, "r004") {
		t.Error("its routine is not named")
	}
	if strings.Contains(got, `"workflow"`) {
		t.Errorf("an agent with no recipes was told how to change one:\n%s", got)
	}
}

// The colleagues clause names who may be asked, the file, and the cap, and appears
// only for an agent that has somebody to ask.
func TestTheColleaguesClauseOnlyAppearsWhenThereIsSomebodyToAsk(t *testing.T) {
	if got := prompt.Colleagues(".knockbot/ask.json", nil, 10); got != "" {
		t.Errorf("an agent with no colleagues was told how to ask one:\n%s", got)
	}
	got := prompt.Colleagues(".knockbot/ask.json", []string{"analytics — numbers"}, 10)
	for _, must := range []string{"analytics", ".knockbot/ask.json", "10", "read-only", "handoff"} {
		if !strings.Contains(got, must) {
			t.Errorf("the clause does not say %q:\n%s", must, got)
		}
	}
}

// It tells the agent not to stop and wait, because a step that stops on a question
// to a colleague is a step that has given up its own budget.
func TestTheColleaguesClauseSaysNotToStopAndWait(t *testing.T) {
	got := strings.ToLower(prompt.Colleagues(".knockbot/ask.json", []string{"analytics — numbers"}, 10))
	if !strings.Contains(got, "do not stop") {
		t.Errorf("the clause does not say to carry on:\n%s", got)
	}
}

// An agent is told what it can do, and where the know-how is rather than the
// know-how itself.
//
// Inlining bodies would put six pages in every step prompt, most irrelevant to the
// step in hand. It is told where to look, which is how its own desk already works.
func TestTheSkillsClauseSaysWhereTheKnowHowIsNotWhatItSays(t *testing.T) {
	got := prompt.Capabilities([]prompt.Skill{
		{ID: "draft-email", Name: "Draft an email", Summary: "Write a reply in his voice.",
			Body: "/home/x/skills/draft-email.md"},
		{ID: "web-search", Name: "Look things up on the web"},
	}, []prompt.Skill{{ID: "gmail", Name: "Gmail"}}, []string{"send-email"}, []string{"solve-captcha"})
	for _, must := range []string{"Draft an email", "Write a reply in his voice.",
		"/home/x/skills/draft-email.md", "Look things up on the web"} {
		if !strings.Contains(got, must) {
			t.Errorf("the clause does not say %q:\n%s", must, got)
		}
	}
	// The skill with no body gets no dangling pointer to one.
	if strings.Count(got, "how to use it:") != 1 {
		t.Errorf("a skill with no body was given a how-to line:\n%s", got)
	}
}

// And it says a skill is more than what the step asks of it, which is the whole
// correction that produced this.
func TestTheSkillsClauseSaysABotIsNotLimitedToTheWorkflow(t *testing.T) {
	got := strings.ToLower(prompt.Capabilities([]prompt.Skill{{ID: "x", Name: "X"}}, nil, nil, nil))
	if !strings.Contains(got, "not limited to what the workflow") {
		t.Errorf("the clause does not say a bot is more than its workflow:\n%s", got)
	}
	// But it still says what the limits are, or it reads as a licence.
	if !strings.Contains(got, "granted") || !strings.Contains(got, "gates") {
		t.Errorf("the clause does not say what the real limits are:\n%s", got)
	}
}

// Nothing granted, nothing said.
// An agent with no skills is told so plainly, because a missing line reads as an
// oversight and "none" reads as a fact. The limits are still stated.
func TestNoSkillsSaysNoneRatherThanNothing(t *testing.T) {
	got := prompt.Capabilities(nil, nil, nil, nil)
	if !strings.Contains(got, "skills: none") {
		t.Errorf("an agent with no skills was told nothing about that:\n%s", got)
	}
	if !strings.Contains(got, "Anything not listed above, you do not have.") {
		t.Errorf("the limit was not stated:\n%s", got)
	}
	// And it is not told a skill is more than its workflow when it has none.
	if strings.Contains(got, "not limited to what the workflow") {
		t.Errorf("an agent with no skills was told about using them freely:\n%s", got)
	}
}

// The group clause leads with the rule an agent will get wrong: the job stays its own.
func TestTheGroupClauseSaysTheJobStaysWithTheCaller(t *testing.T) {
	got := prompt.Group(".knockbot/group.json",
		[]string{"analytics — numbers", "ledger — the books"}, 4, []string{"roundtable"})
	if got == "" {
		t.Fatal("a bot with two colleagues was told nothing about calling a group")
	}
	low := strings.ToLower(got)
	if !strings.Contains(low, "the job stays yours") {
		t.Errorf("the clause does not say the job stays with the caller:\n%s", got)
	}
	if !strings.Contains(low, "handoff") {
		t.Errorf("the clause does not say what to do when the work is somebody else's:\n%s", got)
	}
	if !strings.Contains(got, "4") {
		t.Errorf("the clause does not say the limit:\n%s", got)
	}
}

// Every kind it is given is offered, and a kind it is not given is not.
//
// This used to assert that a thread and a led group were absent, because they were not
// built. They are now. What it holds is the thing that does not change: the clause offers
// exactly the kinds it is handed, so a kind that stops running stops being offered in the
// same change.
func TestTheGroupClauseOffersExactlyTheKindsItIsGiven(t *testing.T) {
	got := prompt.Group(".knockbot/group.json",
		[]string{"a — x", "b — y"}, 4, []string{"roundtable", "thread"})
	for _, given := range []string{"roundtable", "thread"} {
		if !strings.Contains(got, given) {
			t.Errorf("%q was not offered", given)
		}
	}
	// On the line that lists the kinds, not anywhere in the text: "led" is a
	// substring of "called", and the first version of this test failed on that.
	kindLine := ""
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "kind:") {
			kindLine = l
		}
	}
	if kindLine == "" {
		t.Fatalf("the clause does not list the kinds:\n%s", got)
	}
	// On the line that lists the kinds, not anywhere in the text: "led" is a substring
	// of "called", and the first version of this test failed on that.
	if strings.Contains(kindLine, "led") {
		t.Errorf("a kind that was not given is offered: %s", kindLine)
	}
}

// One colleague is not a group, and the clause does not appear: asking one is the tool
// that already exists, and offering both is two paths to one place.
func TestOneColleagueIsNotAGroup(t *testing.T) {
	if got := prompt.Group(".knockbot/group.json", []string{"analytics — numbers"}, 4,
		[]string{"roundtable"}); got != "" {
		t.Errorf("a bot with one colleague was told how to call a group:\n%s", got)
	}
}

// A connection says what it serves, not just that it exists.
//
// Overwatch 4.18: herald's brief named two files by GitHub URL, the bb-newsletter-db
// server it was granted also served both from a local copy a refresh keeps current, and
// the job had no way to learn the second route existed. The MCP tools are deferred, so
// they are names an agent has to already suspect before it can see them. So a job with
// the files a few hundred milliseconds away stopped, wrote nothing, and spent one of
// Dale's decisions asking him to go and fetch them.
//
// A connection's how-to is the same file as a skill's, keyed by capability id, because a
// connection is a capability. What was missing was telling the agent it had one.
func TestAConnectionCanSayWhatItServes(t *testing.T) {
	got := prompt.Capabilities(
		[]prompt.Skill{{ID: "draft-email", Name: "Draft an email"}},
		[]prompt.Skill{{ID: "bb-newsletter-db", Name: "The newsletter database",
			Summary: "Serves the playbook and the voice spec.",
			Body:    "/home/x/skills/bb-newsletter-db.md"}},
		nil, nil)
	for _, must := range []string{"The newsletter database", "Serves the playbook",
		"/home/x/skills/bb-newsletter-db.md"} {
		if !strings.Contains(got, must) {
			t.Errorf("the clause does not say %q:\n%s", must, got)
		}
	}
}

// A connection with no how-to still appears, and gets no dangling pointer to one.
func TestAConnectionWithoutAHowToStillAppears(t *testing.T) {
	got := prompt.Capabilities(nil,
		[]prompt.Skill{{ID: "telegram", Name: "Telegram"}}, nil, nil)
	if !strings.Contains(got, "Telegram") {
		t.Errorf("the connection is missing:\n%s", got)
	}
	if strings.Contains(got, "how to use it:") {
		t.Errorf("a connection with no how-to was given one:\n%s", got)
	}
}
