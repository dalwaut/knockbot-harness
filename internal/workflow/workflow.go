// Package workflow reads a recipe and says which step comes next.
//
// A workflow is not a script: the agent still thinks at every step. What the
// workflow removes is the agent re-deciding the *shape* of the job each time,
// and it makes the human checkpoints a property of the work rather than of the
// agent's mood.
package workflow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Loop struct {
	Show   string `json:"show"`
	Until  string `json:"until"`
	Revise string `json:"revise"`
	// MaxRounds is a pointer so "left out" and "deliberately none" are
	// different things. Missing is refused; 0 means no cap, which is allowed
	// but has to be written down on purpose.
	MaxRounds   *int   `json:"max_rounds"`
	OnExhausted string `json:"on_exhausted"`
}

// Cap is the round limit in force: the workflow's own, unless an override is
// set. 0 means no cap. A negative override means no cap anywhere.
func (l *Loop) Cap(override int) int {
	if override < 0 {
		return 0
	}
	if override > 0 {
		return override
	}
	if l.MaxRounds == nil {
		return 0
	}
	return *l.MaxRounds
}

type Step struct {
	ID         string `json:"id"`
	Skill      string `json:"skill,omitempty"`
	Do         string `json:"do,omitempty"`
	Decide     string `json:"decide,omitempty"`
	Checkpoint bool   `json:"checkpoint,omitempty"`
	Ask        string `json:"ask,omitempty"`
	Approval   string `json:"approval,omitempty"`
	Loop       *Loop  `json:"loop,omitempty"`
	// OnChanges is where the work goes back to when the answer at this step's
	// gate is "changes first". Without it a gate has two answers - do it, or
	// abandon it - and the middle one, which is the usual one, has nowhere to
	// go but a second question.
	OnChanges string `json:"on_changes,omitempty"`
	Report    string `json:"report,omitempty"`
	Next      string `json:"next,omitempty"`
}

type Result struct {
	Requirement string   `json:"requirement"`
	Examples    []string `json:"examples"`
}

type Workflow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Project is the business this recipe was written for. Empty means any -
	// a workflow about one company's blog has no business being offered for
	// another company's books.
	Project string `json:"project,omitempty"`
	// Tool marks a workflow that is not business work: an engine test, a
	// scratch recipe. Offered only when you ask for it.
	Tool     bool           `json:"tool,omitempty"`
	Bindings map[string]any `json:"bindings"`
	Result   Result         `json:"result"`
	Steps    []Step         `json:"steps"`
}

// Load reads one definition and checks it hangs together. A workflow with a
// step pointing at nothing is worse than no workflow: it looks complete and
// stops halfway.
func Load(path string) (*Workflow, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var w Workflow
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return &w, w.Validate()
}

// LoadDir reads every .json in a folder, skipping ones that do not parse but
// saying so rather than pretending they were not there.
func LoadDir(dir string) (map[string]*Workflow, []error) {
	out := map[string]*Workflow{}
	var errs []error
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, nil // no folder is not an error; it means no workflows
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		w, err := Load(filepath.Join(dir, e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out[w.ID] = w
	}
	return out, errs
}

func (w *Workflow) Validate() error {
	if w.ID == "" {
		return fmt.Errorf("workflow has no id")
	}
	if len(w.Steps) == 0 {
		return fmt.Errorf("%s: no steps", w.ID)
	}
	if w.Result.Requirement == "" {
		return fmt.Errorf("%s: no result requirement - state what done looks like", w.ID)
	}
	ids := map[string]bool{}
	for _, s := range w.Steps {
		if s.ID == "" {
			return fmt.Errorf("%s: a step has no id", w.ID)
		}
		if ids[s.ID] {
			return fmt.Errorf("%s: two steps called %q", w.ID, s.ID)
		}
		ids[s.ID] = true
	}
	for _, s := range w.Steps {
		if s.Next != "" && !ids[s.Next] {
			return fmt.Errorf("%s: step %q points at %q, which does not exist", w.ID, s.ID, s.Next)
		}
		if s.Loop != nil && s.Loop.Revise != "" && !ids[s.Loop.Revise] {
			return fmt.Errorf("%s: loop in %q revises %q, which does not exist", w.ID, s.ID, s.Loop.Revise)
		}
		if s.Loop != nil && s.Loop.MaxRounds == nil {
			return fmt.Errorf("%s: loop in %q has no max_rounds - set a number, or 0 "+
				"for no cap. A loop with no cap runs until the money is gone, so it "+
				"has to be a choice rather than an omission", w.ID, s.ID)
		}
	}
	return nil
}

func (w *Workflow) Step(id string) *Step {
	for i := range w.Steps {
		if w.Steps[i].ID == id {
			return &w.Steps[i]
		}
	}
	return nil
}

func (w *Workflow) First() *Step { return &w.Steps[0] }

// Fill substitutes {binding} placeholders. Anything with no binding is left
// alone rather than blanked - a visible {slug} in a prompt is a bug you can
// see, an empty string is one you cannot.
func (w *Workflow) Fill(text string) string {
	for k, v := range w.Bindings {
		text = strings.ReplaceAll(text, "{"+k+"}", fmt.Sprint(v))
	}
	return text
}
