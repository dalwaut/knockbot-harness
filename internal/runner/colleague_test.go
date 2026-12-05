package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func asker(grants ...string) store.Agent {
	return store.Agent{ID: "poster", Name: "Poster", Project: "bb",
		Job: "writes", Operates: "never publish", Grants: grants}
}

func colleague() store.Agent {
	return store.Agent{ID: "analytics", Name: "Analytics", Project: "bb",
		Job: "numbers", Operates: "read only"}
}

func askRunner(t *testing.T, agents ...store.Agent) *Runner {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceAgents(agents); err != nil {
		t.Fatal(err)
	}
	return &Runner{Config: Config{Store: st, Log: func(string) {}}}
}

// Asking a colleague is a granted skill, like handing work over. An agent that has
// not been given it cannot spend money making another agent think.
func TestAskingNeedsTheSkill(t *testing.T) {
	r := askRunner(t, asker(), colleague())
	why := r.RefusedQuestion(asker(), Question{Agent: "analytics", Question: "what were the numbers?"})
	if why == "" {
		t.Fatal("an agent without the skill asked a colleague")
	}
	if !strings.Contains(why, "skill") {
		t.Errorf("the refusal does not say what is missing: %s", why)
	}
}

// With it, a colleague in the same business may be asked.
func TestAColleagueInTheSameBusinessMayBeAsked(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	if why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "analytics", Question: "what were the numbers?"}); why != "" {
		t.Fatalf("a colleague in the same business was refused: %s", why)
	}
}

// Not itself. A bot asking itself a question is a bot paying twice for one thought.
func TestABotCannotAskItself(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"))
	if why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "poster", Question: "well?"}); why == "" {
		t.Error("an agent asked itself")
	}
}

// Another business's agent is not a colleague. The group is the business, and that
// wall is the whole reason a bot per business exists.
func TestAnotherBusinessIsNotAColleague(t *testing.T) {
	theirs := store.Agent{ID: "scout", Name: "Scout", Project: "vela"}
	r := askRunner(t, asker("ask-a-colleague"), theirs)
	why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "scout", Question: "anything?"})
	if why == "" {
		t.Fatal("an agent asked across a business boundary")
	}
	if !strings.Contains(why, "another business") {
		t.Errorf("the refusal does not say why: %s", why)
	}
}

// Except a coordinator, which is the named exception: a watcher like Overwatch sits
// in one business deliberately and is the thing every business may ask.
func TestACoordinatorCanBeAskedFromAnyBusiness(t *testing.T) {
	watcher := store.Agent{ID: "overwatch", Name: "Overwatch", Project: "boxwood",
		Grants: []string{"coordinator"}}
	r := askRunner(t, asker("ask-a-colleague"), watcher)
	if why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "overwatch", Question: "is the harness in the way here?"}); why != "" {
		t.Fatalf("a coordinator was refused: %s", why)
	}
}

// An agent that does not exist says so, and says who does.
func TestAskingSomebodyWhoIsNotThere(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	why := r.RefusedQuestion(asker("ask-a-colleague"), Question{Agent: "nobody", Question: "hello?"})
	if why == "" {
		t.Fatal("an unknown agent was asked")
	}
	if !strings.Contains(why, "analytics") {
		t.Errorf("the refusal does not say who could be asked: %s", why)
	}
}

// A question with nothing in it is refused: it would cost a model call to answer
// "what?".
func TestAnEmptyQuestionIsRefused(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	if why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "analytics", Question: "   "}); why == "" {
		t.Error("an empty question was allowed")
	}
}

// There is a daily cap, and no way to turn it off.
//
// Two bots asking each other questions is a bill that arrives without anybody
// deciding to spend it, and unlike a handoff there is no person pressing anything.
func TestThereIsADailyCapOnAsking(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	r.AskedToday = func(string) int { return AskDefaultMax }
	why := r.RefusedQuestion(asker("ask-a-colleague"),
		Question{Agent: "analytics", Question: "again?"})
	if why == "" {
		t.Fatalf("the %dth question of the day was allowed", AskDefaultMax)
	}
	if !strings.Contains(why, "today") {
		t.Errorf("the refusal does not say it is a daily limit: %s", why)
	}
}

// Read and clear, the same as a handoff and a finding: yesterday's question read as
// today's is a whole class of bug.
func TestReadingQuestionsTakesTheFileAway(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]Question{{Agent: "analytics", Question: "numbers?"}})
	path := filepath.Join(dir, askFile)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadQuestions(dir)
	if err != nil || len(got) != 1 || got[0].Agent != "analytics" {
		t.Fatalf("read %v, %v", got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the file survived being read")
	}
}

// One question or a list of them, because an agent with two questions should not
// have to choose.
func TestOneQuestionOrSeveral(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, askFile),
		[]byte(`{"agent":"analytics","question":"numbers?"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadQuestions(dir)
	if err != nil || len(got) != 1 {
		t.Fatalf("a single question was not read: %v %v", got, err)
	}
}

// A colleague's answer comes back to the asker, and the exchange is on the record
// for both of them.
//
// Both, because the usage ledger charges the thinking to the agent that did it: an
// agent whose thread shows a cost and no reason for it is one nobody can audit.
func TestAnAnsweredQuestionIsOnBothRecords(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	r.Answerer = func(a store.Agent, question string) (string, error) {
		return "Sessions were up 12%, leads flat.", nil
	}
	var said []string
	r.Say = func(t store.Task, text string, files []string, kind string) {
		said = append(said, t.Agent+"/"+kind+": "+text)
	}

	notes := r.askAround(questionsIn(t, Question{Agent: "analytics", Question: "how was last week?"}),
		store.Task{ID: "t1", Agent: "poster", Project: "bb"}, asker("ask-a-colleague"))

	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "Sessions were up 12%") {
		t.Errorf("the answer did not come back to the asker: %v", notes)
	}
	joined := strings.Join(said, " | ")
	if !strings.Contains(joined, "poster/") {
		t.Errorf("the asker's thread does not carry the exchange: %s", joined)
	}
	if !strings.Contains(joined, "analytics/") {
		t.Errorf("the answering agent's thread does not carry it, so its cost has no "+
			"explanation: %s", joined)
	}
}

// A refused question is told to the asker and costs nobody a think.
func TestARefusedQuestionIsNeverPut(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	asked := false
	r.Answerer = func(store.Agent, string) (string, error) { asked = true; return "x", nil }
	r.Say = func(store.Task, string, []string, string) {}

	notes := r.askAround(questionsIn(t, Question{Agent: "scout", Question: "hello?"}),
		store.Task{ID: "t1", Agent: "poster", Project: "bb"}, asker("ask-a-colleague"))

	if asked {
		t.Error("a refused question was put anyway")
	}
	if len(notes) == 0 {
		t.Error("the asker was not told it was refused")
	}
}

// An answer that fails is reported, not swallowed. A question that silently returned
// nothing would have the asking bot carry on as though it had been answered.
func TestAFailedAnswerIsReported(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	r.Answerer = func(store.Agent, string) (string, error) {
		return "", fmt.Errorf("the model timed out")
	}
	r.Say = func(store.Task, string, []string, string) {}

	notes := r.askAround(questionsIn(t, Question{Agent: "analytics", Question: "well?"}),
		store.Task{ID: "t1", Agent: "poster", Project: "bb"}, asker("ask-a-colleague"))

	if len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "timed out") {
		t.Errorf("the failure was not told to the asker: %v", notes)
	}
}

// A harness with nothing that can answer says so rather than dropping the question.
func TestNoAnswererIsReportedNotSwallowed(t *testing.T) {
	r := askRunner(t, asker("ask-a-colleague"), colleague())
	r.Say = func(store.Task, string, []string, string) {}
	notes := r.askAround(questionsIn(t, Question{Agent: "analytics", Question: "well?"}),
		store.Task{ID: "t1", Agent: "poster", Project: "bb"}, asker("ask-a-colleague"))
	if len(notes) == 0 {
		t.Error("the question vanished with nothing said about it")
	}
}

// questionsIn writes an ask file and gives back the folder holding it.
func questionsIn(t *testing.T, qs ...Question) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(qs)
	if err := os.WriteFile(filepath.Join(dir, askFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The list in the prompt and the rule that refuses a question come from one
// predicate. A list that offers somebody the rule then refuses teaches an agent the
// harness is arbitrary.
func TestTheListedColleaguesAreExactlyTheAskableOnes(t *testing.T) {
	watcher := store.Agent{ID: "overwatch", Name: "Overwatch", Project: "boxwood",
		Job: "watches the harness", Grants: []string{"coordinator"}}
	outsider := store.Agent{ID: "scout", Name: "Scout", Project: "vela", Job: "events"}
	me := asker("ask-a-colleague")
	r := askRunner(t, me, colleague(), watcher, outsider)

	listed := r.colleaguesFor(me)
	if len(listed) != 2 {
		t.Fatalf("listed %v, want analytics and overwatch", listed)
	}
	for _, line := range listed {
		id := strings.Fields(line)[0]
		if why := r.RefusedQuestion(me, Question{Agent: id, Question: "something?"}); why != "" {
			t.Errorf("%s is listed as askable and then refused: %s", id, why)
		}
	}
	// And the one that is not listed is refused.
	if why := r.RefusedQuestion(me, Question{Agent: "scout", Question: "something?"}); why == "" {
		t.Error("an agent that is not listed was allowed anyway")
	}
}

// An agent without the skill is told about nobody, so the clause never appears.
func TestWithoutTheSkillNobodyIsListed(t *testing.T) {
	me := asker()
	r := askRunner(t, me, colleague())
	if got := r.colleaguesFor(me); len(got) != 0 {
		t.Errorf("an agent without the skill was given a list: %v", got)
	}
}
