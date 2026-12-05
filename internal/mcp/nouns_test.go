package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// A KnockBot with two businesses, three agents and enough hanging off them to
// exercise every list.
const fixture = `{
  "businesses": [
    {"name":"boxwood","label":"Boxwood","chat_id":-100,"bot":"boxwoodbot","routines":1,
     "profile":{"notes":"a software shop","website":"https://boxwood.example"},
     "agents":[
       {"id":"poster","name":"Poster","job":"writes the posts","operates":"never publishes",
        "project":"boxwood","grants":["voice"],"spent_week":1.5,
        "jobs":[{"id":"j1","title":"write the launch post","status":"running","step":"draft"},
                {"id":"j0","title":"old one","status":"done","closed":"3 Sep"}],
        "routines":[{"id":"r1","title":"weekly post","schedule":"every Mon 09:00","enabled":true}]},
       {"id":"ledger","name":"Ledger","job":"does the books","operates":"asks before paying",
        "project":"boxwood","paused":true,
        "jobs":[{"id":"j2","title":"reconcile","status":"waiting on you","asking":"which account?"}]}
     ]},
    {"name":"dchome","agents":[
       {"id":"cook","name":"Cook","job":"plans meals","project":"dchome"}]}
  ],
  "capabilities": [
    {"id":"voice","kind":"skill","name":"Voice","summary":"writes as Dale","enabled":true,
     "approval":"none","reach":"local","projects":["boxwood"],"held_by":["poster"]},
    {"id":"stripe","kind":"connection","name":"Stripe","enabled":false,"needs_key":true,
     "has_key":false,"projects":[],"held_by":[]}
  ],
  "workflows": [
    {"id":"monthly-close","name":"Monthly close","summary":"shut the books","steps":4,
     "project":"boxwood","gates":1}
  ]
}`

// harness records what the viewer was asked to do and answers as told.
type harness struct {
	h     *Handler
	calls []string
	fail  string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	hv := &harness{}
	hv.h = &Handler{
		View: func() []byte { return []byte(fixture) },
		Do: func(action, id, arg string) string {
			hv.calls = append(hv.calls, action+"|"+id+"|"+arg)
			return hv.fail
		},
		Read: func(action, id, arg string) (string, string) { return "{\"id\":\"" + id + "\"}", "" },
	}
	return hv
}

func (hv *harness) call(t *testing.T, tool string, args map[string]any) (string, bool) {
	t.Helper()
	b, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return hv.h.call(tool, b)
}

func (hv *harness) did(sub string) bool {
	for _, c := range hv.calls {
		if strings.Contains(c, sub) {
			return true
		}
	}
	return false
}

func has(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("answer does not mention %q\n--- got ---\n%s", w, got)
		}
	}
}

// ---------------------------------------------------------------- reading

func TestListsReadTheWholeTree(t *testing.T) {
	hv := newHarness(t)
	for _, tc := range []struct {
		what string
		want []string
	}{
		{"businesses", []string{"boxwood", "dchome", "Telegram connected", "2 business(es)"}},
		{"agents", []string{"poster", "ledger", "cook", "PAUSED", "never publishes"}},
		{"jobs", []string{"j1", "j2", "ASKING YOU: which account?"}},
		{"workflows", []string{"monthly-close", "4 step(s)", "1 checkpoint(s)"}},
		{"skills", []string{"voice", "stripe", "key: MISSING", "held by: poster"}},
		{"routines", []string{"r1", "every Mon 09:00"}},
	} {
		got, isErr := hv.call(t, "knockbot_list", map[string]any{"what": tc.what})
		if isErr {
			t.Fatalf("%s: unexpected error: %s", tc.what, got)
		}
		has(t, got, tc.want...)
	}
}

func TestClosedJobsAreLeftOutUnlessAskedFor(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_list", map[string]any{"what": "jobs"})
	if strings.Contains(got, "j0") {
		t.Error("a closed job showed up in the default list")
	}
	got, _ = hv.call(t, "knockbot_list", map[string]any{"what": "jobs", "include_closed": true})
	has(t, got, "j0")
}

func TestListFiltersByBusinessAndAgent(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_list", map[string]any{"what": "agents", "of": "dchome"})
	has(t, got, "cook")
	if strings.Contains(got, "poster") {
		t.Error("filtering by dchome still returned boxwood's agents")
	}
	got, _ = hv.call(t, "knockbot_list", map[string]any{"what": "jobs", "of": "ledger"})
	has(t, got, "j2")
	if strings.Contains(got, "j1") {
		t.Error("filtering jobs by agent returned another agent's job")
	}
}

// An unknown list says what it does keep, rather than "no".
func TestAnUnknownListSaysWhatThereIs(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_list", map[string]any{"what": "invoices"})
	if !isErr {
		t.Error("asking for a list that does not exist should be an error")
	}
	has(t, got, "businesses", "agents", "jobs")
}

// ---------------------------------------------------------------- writing

func TestCreateBusinessAlsoWritesItsDescription(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_businesses", map[string]any{
		"action": "create", "name": "newco", "label": "NewCo", "notes": "a test",
	})
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	if !hv.did("business-add|newco|NewCo") {
		t.Errorf("business was not created: %v", hv.calls)
	}
	if !hv.did("business-profile|newco|") {
		t.Errorf("the description was not saved in the same breath: %v", hv.calls)
	}
}

// The reason this tool exists: changing one field of a business that already
// has a description must not wipe the rest of it.
//
// Written against "offers" and "about" when a business had six description fields.
// Four were retired on 2026-10-05; the rule is unchanged and this is now about the
// two that stay.
func TestUpdatingOneFieldKeepsTheOthers(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_businesses", map[string]any{
		"action": "update", "name": "boxwood", "website": "https://boxwood.example/new",
	})
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	var sent map[string]string
	for _, c := range hv.calls {
		if strings.HasPrefix(c, "business-profile|") {
			_ = json.Unmarshal([]byte(c[strings.LastIndex(c, "|")+1:]), &sent)
		}
	}
	if sent["website"] != "https://boxwood.example/new" {
		t.Errorf("the new field did not arrive: %v", sent)
	}
	if sent["notes"] != "a software shop" {
		t.Errorf("an edit of one field wiped the others: %v", sent)
	}
}

// A retired field a client still sends is ignored, not refused and not stored.
//
// A connector's tool definitions are frozen when it is approved, so ChatGPT can go
// on sending "about" long after the schema stopped offering it. Refusing the call
// would break a working connector over a field nothing reads.
func TestARetiredFieldFromAnOldClientIsIgnored(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_businesses", map[string]any{
		"action": "update", "name": "boxwood",
		"about": "should be ignored", "offers": "so should this",
		"notes": "this should land",
	})
	if isErr {
		t.Fatalf("an old client's extra field broke the call: %s", got)
	}
	var sent map[string]string
	for _, c := range hv.calls {
		if strings.HasPrefix(c, "business-profile|") {
			_ = json.Unmarshal([]byte(c[strings.LastIndex(c, "|")+1:]), &sent)
		}
	}
	if sent["notes"] != "this should land" {
		t.Errorf("the kept field did not arrive: %v", sent)
	}
	for _, gone := range []string{"about", "offers", "audience", "voice"} {
		if sent[gone] != "" {
			t.Errorf("a retired field was written: %s = %q", gone, sent[gone])
		}
	}
}

func TestADashClearsOneFieldWithoutTouchingTheRest(t *testing.T) {
	hv := newHarness(t)
	hv.call(t, "knockbot_businesses", map[string]any{
		"action": "update", "name": "boxwood", "website": "-",
	})
	var sent map[string]string
	for _, c := range hv.calls {
		if strings.HasPrefix(c, "business-profile|") {
			_ = json.Unmarshal([]byte(c[strings.LastIndex(c, "|")+1:]), &sent)
		}
	}
	if _, still := sent["website"]; still {
		t.Errorf("a dash should clear the field: %v", sent)
	}
	if sent["notes"] != "a software shop" {
		t.Errorf("clearing one field wiped another: %v", sent)
	}
}

func TestNamingABusinessThatDoesNotExistListsTheOnesThatDo(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_businesses", map[string]any{"action": "update", "name": "nope"})
	if !isErr {
		t.Error("expected an error")
	}
	has(t, got, "boxwood", "dchome")
	if len(hv.calls) != 0 {
		t.Errorf("nothing should have been written: %v", hv.calls)
	}
}

// An agent with no rules is an agent with no limits, so it is refused here
// rather than defaulted - and refused before anything is written.
func TestAnAgentWithoutRulesIsRefused(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_agents", map[string]any{
		"action": "create", "business": "boxwood", "id": "scribe", "job": "writes",
	})
	if !isErr {
		t.Fatal("an agent with no operates should be refused")
	}
	has(t, got, "operates")
	if len(hv.calls) != 0 {
		t.Errorf("nothing should have been written: %v", hv.calls)
	}
}

func TestCreateAgentSendsTheWholeForm(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_agents", map[string]any{
		"action": "create", "business": "boxwood", "id": "scribe",
		"name": "Scribe", "job": "writes", "operates": "never sends",
	})
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	if !hv.did("agent-new|boxwood|") {
		t.Fatalf("agent not created: %v", hv.calls)
	}
	var form map[string]string
	_ = json.Unmarshal([]byte(hv.calls[0][strings.LastIndex(hv.calls[0], "|")+1:]), &form)
	if form["operates"] != "never sends" || form["job"] != "writes" || form["id"] != "scribe" {
		t.Errorf("the form lost something: %v", form)
	}
}

func TestUpdateAgentOnlySendsWhatChanged(t *testing.T) {
	hv := newHarness(t)
	hv.call(t, "knockbot_agents", map[string]any{"action": "update", "id": "poster", "job": "writes better"})
	if len(hv.calls) != 1 || !hv.did("job|poster|writes better") {
		t.Errorf("expected exactly one write: %v", hv.calls)
	}
}

func TestPauseAndResumeAreNotAToggle(t *testing.T) {
	hv := newHarness(t)
	hv.call(t, "knockbot_agents", map[string]any{"action": "pause", "id": "poster"})
	hv.call(t, "knockbot_agents", map[string]any{"action": "resume", "id": "poster"})
	if !hv.did("pause|poster|on") || !hv.did("pause|poster|off") {
		t.Errorf("pause/resume did not send on/off: %v", hv.calls)
	}
}

func TestAssignGoesToTheAgentWithTheWholeBrief(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_jobs", map[string]any{
		"action": "assign", "agent": "poster", "title": "write it", "brief": "the long version",
		"every": "every Monday",
	})
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	if !hv.did("job-new|poster|") {
		t.Fatalf("job not assigned: %v", hv.calls)
	}
	has(t, got, "Poster", "repeating: every Monday")
}

func TestGrantNeedsBothHalvesAndSaysWhatIsMissing(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_skills", map[string]any{"action": "grant", "agent": "poster"})
	if !isErr {
		t.Error("granting nothing should be an error")
	}
	has(t, got, "voice", "stripe")

	got, isErr = hv.call(t, "knockbot_skills", map[string]any{
		"action": "grant", "agent": "poster", "id": "stripe"})
	if isErr {
		t.Fatalf("unexpected error: %s", got)
	}
	if !hv.did("grant|poster|stripe") {
		t.Errorf("grant did not go through: %v", hv.calls)
	}
}

// cap-toggle flips, so "enable" on something already on would turn it off.
func TestEnableOnSomethingAlreadyOnDoesNothing(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_skills", map[string]any{"action": "enable", "id": "voice"})
	has(t, got, "already")
	if len(hv.calls) != 0 {
		t.Errorf("it should not have been toggled: %v", hv.calls)
	}
	hv.call(t, "knockbot_skills", map[string]any{"action": "enable", "id": "stripe"})
	if !hv.did("cap-toggle|stripe|") {
		t.Errorf("a disabled one should have been toggled on: %v", hv.calls)
	}
}

func TestAKeyIsNeverAcceptedHere(t *testing.T) {
	for _, tool := range Tools {
		schema, _ := tool["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		for name := range props {
			switch name {
			case "key", "token", "secret", "password", "api_key":
				t.Errorf("%s takes a %q - a secret must never travel through a chat",
					tool["name"], name)
			}
		}
	}
}

func TestWorkflowSaveAcceptsBothWaysIn(t *testing.T) {
	hv := newHarness(t)
	hv.call(t, "knockbot_workflows", map[string]any{
		"action": "save", "id": "tidy", "name": "Tidy", "business": "boxwood",
		"result": "the thing is tidy",
		"steps":  []map[string]any{{"id": "one", "instruction": "do it"}},
	})
	if !hv.did("workflow-save||") {
		t.Fatalf("the built form did not save: %v", hv.calls)
	}
	// The aliases a model reaches for are translated, not refused, and the
	// result requirement is where KnockBot's validator looks for it.
	sent := hv.calls[0][strings.Index(hv.calls[0], "{"):]
	if !strings.Contains(sent, `"do":"do it"`) {
		t.Errorf(`"instruction" was not translated to "do": %s`, sent)
	}
	if strings.Contains(sent, "instruction") {
		t.Errorf("the alias was passed through as well: %s", sent)
	}
	if !strings.Contains(sent, `"requirement":"the thing is tidy"`) {
		t.Errorf("the result requirement did not arrive: %s", sent)
	}
	hv.calls = nil
	hv.call(t, "knockbot_workflows", map[string]any{
		"action": "save", "json": `{"id":"raw","name":"Raw","steps":[]}`})
	if !hv.did(`"id":"raw"`) {
		t.Errorf("a whole document was not passed through: %v", hv.calls)
	}
}

// The probe hit this for real: a workflow with steps but no result is refused
// by KnockBot's validator, and the answer has to name the field to fix.
func TestAWorkflowWithNoFinishLineIsRefusedBeforeItIsSent(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_workflows", map[string]any{
		"action": "save", "id": "tidy", "name": "Tidy",
		"steps": []map[string]any{{"id": "one", "do": "do it"}},
	})
	if !isErr {
		t.Error("expected a refusal")
	}
	has(t, got, "result")
	if len(hv.calls) != 0 {
		t.Errorf("it should not have been sent: %v", hv.calls)
	}
}

func TestSavingAWorkflowForAMissingBusinessIsRefused(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_workflows", map[string]any{
		"action": "save", "id": "tidy", "name": "Tidy", "business": "nope",
		"result": "done", "steps": []map[string]any{{"id": "one"}},
	})
	if !isErr {
		t.Error("expected a refusal")
	}
	has(t, got, "boxwood")
	if len(hv.calls) != 0 {
		t.Errorf("nothing should have been written: %v", hv.calls)
	}
}

// ---------------------------------------------------------------- confirming

func confirmToken(t *testing.T, s string) string {
	t.Helper()
	i := strings.Index(s, `confirm:"`)
	if i < 0 {
		t.Fatalf("no token in:\n%s", s)
	}
	rest := s[i+len(`confirm:"`):]
	return rest[:strings.Index(rest, `"`)]
}

func TestDeletingAsksFirstAndSaysWhatWouldBeLost(t *testing.T) {
	hv := newHarness(t)
	got, isErr := hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster"})
	if isErr {
		t.Fatalf("the first call is not an error, it is a question: %s", got)
	}
	has(t, got, "Not done yet", "Poster", "boxwood", "cannot be undone")
	if len(hv.calls) != 0 {
		t.Fatalf("NOTHING may be written before the yes: %v", hv.calls)
	}

	tok := confirmToken(t, got)
	got, isErr = hv.call(t, "knockbot_agents", map[string]any{
		"action": "delete", "id": "poster", "confirm": tok})
	if isErr {
		t.Fatalf("the confirmed call failed: %s", got)
	}
	if !hv.did("agent-delete|poster|") {
		t.Errorf("it was not deleted after the yes: %v", hv.calls)
	}
}

func TestAConfirmationWorksOnce(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster"})
	tok := confirmToken(t, got)
	hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster", "confirm": tok})
	hv.calls = nil
	got, _ = hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster", "confirm": tok})
	has(t, got, "already been used")
	if len(hv.calls) != 0 {
		t.Errorf("a spent token deleted something: %v", hv.calls)
	}
}

// The one mistake a confirmation step exists to prevent: a yes to a small
// thing replayed against a big one.
func TestAConfirmationCannotBeMovedToAnotherTarget(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster"})
	tok := confirmToken(t, got)

	got, _ = hv.call(t, "knockbot_agents", map[string]any{
		"action": "delete", "id": "ledger", "confirm": tok})
	has(t, got, "different thing")

	got, _ = hv.call(t, "knockbot_businesses", map[string]any{
		"action": "remove", "name": "boxwood", "confirm": tok})
	has(t, got, "different thing")

	if len(hv.calls) != 0 {
		t.Errorf("a token was moved to another target: %v", hv.calls)
	}
	// And the yes the person actually gave is still good.
	if got, isErr := hv.call(t, "knockbot_agents", map[string]any{
		"action": "delete", "id": "poster", "confirm": tok}); isErr {
		t.Fatalf("a wrong-target call burned a confirmation that was still valid: %s", got)
	}
	if !hv.did("agent-delete|poster|") {
		t.Errorf("the real delete did not happen: %v", hv.calls)
	}
}

// The probe hit this for real: KnockBot refuses to delete an agent that still
// has an open job, and that refusal used to arrive after the token was spent -
// so closing the job and trying again asked the person a second time.
func TestARefusalAfterTheYesDoesNotCostTheYes(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster"})
	tok := confirmToken(t, got)

	hv.fail = "Poster still has 1 job(s) open - close or stop them first"
	got, isErr := hv.call(t, "knockbot_agents", map[string]any{
		"action": "delete", "id": "poster", "confirm": tok})
	if !isErr {
		t.Error("the refusal should come back as an error")
	}
	has(t, got, "still has 1 job", "confirmation still stands")

	// Blocker cleared, same token, and it goes through without asking again.
	hv.fail = ""
	hv.calls = nil
	if got, isErr := hv.call(t, "knockbot_agents", map[string]any{
		"action": "delete", "id": "poster", "confirm": tok}); isErr {
		t.Fatalf("the second attempt should have worked: %s", got)
	}
	if !hv.did("agent-delete|poster|") {
		t.Errorf("it was not deleted: %v", hv.calls)
	}
}

// An agent with an open job is told so while it is still a question, not after.
func TestTheAskSaysAnOpenJobWillBlockIt(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_agents", map[string]any{"action": "delete", "id": "poster"})
	has(t, got, "1 open job", "will not delete", "knockbot_jobs action=close")
}

func TestMadeUpTokensDoNothing(t *testing.T) {
	hv := newHarness(t)
	got, _ := hv.call(t, "knockbot_businesses", map[string]any{
		"action": "remove", "name": "boxwood", "confirm": "abc123"})
	has(t, got, "not one I gave out")
	if len(hv.calls) != 0 {
		t.Errorf("a made-up token removed a business: %v", hv.calls)
	}
}

func TestEverythingDestructiveAsksFirst(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"knockbot_businesses", map[string]any{"action": "remove", "name": "boxwood"}},
		{"knockbot_agents", map[string]any{"action": "delete", "id": "poster"}},
		{"knockbot_workflows", map[string]any{"action": "delete", "id": "monthly-close"}},
		{"knockbot_skills", map[string]any{"action": "delete", "id": "voice"}},
	} {
		hv := newHarness(t)
		got, _ := hv.call(t, tc.tool, tc.args)
		if !strings.Contains(got, "Not done yet") {
			t.Errorf("%s %v acted without asking:\n%s", tc.tool, tc.args["action"], got)
		}
		if len(hv.calls) != 0 {
			t.Errorf("%s wrote before the yes: %v", tc.tool, hv.calls)
		}
	}
}

// ---------------------------------------------------------------- the surface

func TestTheToolSurfaceIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range Tools {
		name, _ := tool["name"].(string)
		if name == "" {
			t.Fatal("a tool with no name")
		}
		if seen[name] {
			t.Errorf("two tools called %s", name)
		}
		seen[name] = true
		if tool["description"] == "" || tool["description"] == nil {
			t.Errorf("%s has no description - the client has nothing to go on", name)
		}
		schema, ok := tool["inputSchema"].(map[string]any)
		if !ok {
			t.Fatalf("%s has no inputSchema", name)
		}
		props, _ := schema["properties"].(map[string]any)
		for _, r := range schema["required"].([]string) {
			if _, there := props[r]; !there {
				t.Errorf("%s requires %q, which is not one of its properties", name, r)
			}
		}
		if _, err := json.Marshal(tool); err != nil {
			t.Errorf("%s does not marshal: %v", name, err)
		}
	}
	// The two the live ChatGPT connector was approved against.
	for _, keep := range []string{"list_agents", "assign_task"} {
		if !seen[keep] {
			t.Errorf("%s is gone - that breaks the approved connector", keep)
		}
	}
	for _, want := range []string{"knockbot_list", "knockbot_businesses", "knockbot_agents",
		"knockbot_jobs", "knockbot_workflows", "knockbot_skills"} {
		if !seen[want] {
			t.Errorf("%s is missing from the surface", want)
		}
	}
}

// Every tool named in the surface must actually answer, or a client will be
// shown a verb that does nothing.
func TestEveryAdvertisedToolAnswers(t *testing.T) {
	hv := newHarness(t)
	for _, tool := range Tools {
		name := tool["name"].(string)
		// list_agents and assign_task read the store directly rather than the
		// viewer's state, and this harness has no store. They are covered by
		// the tests that came with them.
		if !strings.HasPrefix(name, "knockbot_") {
			continue
		}
		got, _ := hv.h.call(name, []byte(`{}`))
		if strings.HasPrefix(got, "Unknown tool") {
			t.Errorf("%s is advertised but not handled", name)
		}
	}
}

// Without the hooks the tools say so rather than panicking, which is what a
// build with the read side unwired would otherwise do on the first call.
func TestAnUnwiredHandlerExplainsItself(t *testing.T) {
	h := &Handler{}
	got, isErr := h.call("knockbot_list", []byte(`{"what":"agents"}`))
	if !isErr {
		t.Error("expected an error")
	}
	has(t, got, "read side")
}
