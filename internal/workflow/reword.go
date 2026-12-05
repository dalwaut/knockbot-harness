package workflow

import (
	"fmt"
	"strings"
)

// Reword changes what one step does and what it reports, and nothing else.
//
// This is how a bot perfects a recipe it runs: it knows after the fourth Monday
// that one step asks for the wrong thing, and saying so should change the recipe
// rather than produce a note nobody reads.
//
// The bounds are the signature, not a check inside it. Checkpoint, Approval and
// OnChanges live in this same struct, right beside Do - so a bot editing its own
// workflow is a bot that could delete its own approval step. There is no parameter
// for any of them, and none for Next, so a bot cannot ask: the thing that decides
// whether it is allowed to act, and the wiring that decides what runs after what,
// stay a person's. A validated field is one somebody eventually validates wrongly;
// an absent one cannot be set at all.
//
// See docs/00-STANDARDS.md section 4.
func (w *Workflow) Reword(step, do, report string) error {
	do, report = strings.TrimSpace(do), strings.TrimSpace(report)
	if do == "" && report == "" {
		return fmt.Errorf("nothing to change: say what the step should do, " +
			"what it should report, or both")
	}
	for i := range w.Steps {
		s := &w.Steps[i]
		if s.ID != step {
			continue
		}
		// A skill step's work is the skill, not an instruction a model reads, so
		// an instruction here would change nothing. Saying so beats appearing to
		// have worked.
		if do != "" && strings.TrimSpace(s.Skill) != "" {
			return fmt.Errorf("step %q runs the skill %q, so it has no instruction "+
				"to change", step, s.Skill)
		}
		if do != "" {
			s.Do = do
		}
		if report != "" {
			s.Report = report
		}
		return nil
	}
	return fmt.Errorf("no step %q in %s. Its steps are: %s", step, w.ID, strings.Join(w.stepIDs(), ", "))
}

// stepIDs is what a bot that got the name wrong needs next.
func (w *Workflow) stepIDs() []string {
	var out []string
	for _, s := range w.Steps {
		out = append(out, s.ID)
	}
	return out
}
