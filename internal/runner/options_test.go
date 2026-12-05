package runner

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// A question's choices used to have to be numbered into the question text and
// parsed back out, on both surfaces. An agent that wrote "A, B, or C?" - or put
// the choices in its summary rather than its question - lost them, and the person
// was offered "Yes, go ahead" and "No, stop it" to a question that asked which of
// three things to do first. Asking for a list removes the discipline and the
// parsing both.
func TestStepCarriesItsOptions(t *testing.T) {
	var s Step
	raw := `{"state":"ask","summary":"needs a decision",
	  "asking":"Which of these first?","options":["the timeout note","the search row","the sweep"]}`
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.State != StateAsk || s.Asking == "" {
		t.Fatalf("state/asking did not survive: %+v", s)
	}
	if len(s.Options) != 3 || s.Options[0] != "the timeout note" {
		t.Fatalf("options = %v", s.Options)
	}
}

// And the prompt has to ask for them that way, or nothing will send them.
func TestPromptAsksForOptionsAsAList(t *testing.T) {
	p := Prompt(store.Agent{ID: "a", Name: "A", Job: "j"}, store.Task{ID: "t1", Title: "x", Project: "p"}, registry.Summary{}, 1, nil, nil, "/desk", 5*time.Minute, nil, nil)
	for _, want := range []string{`"options"`, "never number them yourself"} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt does not ask for a list of choices (%q missing)", want)
		}
	}
	// And it must not still be telling an agent to number them into the question.
	if strings.Contains(p, `numbered \"1) \"`) {
		t.Error("the prompt still asks for numbered prose")
	}
}
