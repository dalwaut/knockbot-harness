package runner

import (
	"fmt"

	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// takeFindings acts on what an agent reported, and returns what to tell it next
// time round.
//
// Shaped like handOver, and for the same reason: a refusal told only to the log is
// a rule the agent cannot see, so it breaks it again on every run, and the person
// reading the job has no idea why nothing happened.
//
// A finding is refused when it cannot be decided on, which is the whole point of
// the shape. The rounds before it were written to a format described in prose in
// the document beside them, and the agent followed the format it was given
// faithfully - so nothing refusing anything is exactly how an unreadable shape
// survived four rounds.
func (r *Runner) takeFindings(dir string, task store.Task, agent store.Agent) []string {
	if dir == "" {
		return nil
	}
	found, err := finding.Read(dir)
	if err != nil {
		r.Log("!!! " + task.ID + ": " + err.Error())
		return []string{"Your findings file could not be read: " + err.Error()}
	}
	if len(found) == 0 {
		return nil
	}
	// Said rather than swallowed. A harness with nowhere to put a finding has a
	// feature that is off; one that drops it quietly has a feature that is
	// broken, and the agent cannot tell the difference without being told.
	if r.Findings == nil {
		r.Log(fmt.Sprintf("!!! %s: %d finding(s) reported and nothing here keeps them",
			task.ID, len(found)))
		return []string{fmt.Sprintf("You reported %d finding(s) and this harness has "+
			"nowhere to keep them, so they were not recorded. Say so in your summary.",
			len(found))}
	}

	business := firstNonEmpty(task.Project, agent.Project)
	var notes []string
	for _, f := range found {
		rec, err := r.Findings.Add(agent.ID, business, f)
		if err != nil {
			r.Log(fmt.Sprintf("    %s: finding refused - %s", task.ID, err.Error()))
			notes = append(notes, "One of your findings was not recorded: "+err.Error()+
				" Report it again with that filled in.")
			continue
		}
		r.Log(fmt.Sprintf("*** %s reported %s: %s", agent.ID, rec.Ref, rec.Breaks))
		// The reference, because the agent refers to a finding out loud afterwards
		// and because a codebase job is started against one.
		notes = append(notes, fmt.Sprintf("Your finding %q is recorded as %s. "+
			"Nobody has answered it: nothing happens until they pick one of the "+
			"answers you offered.", rec.Breaks, rec.Ref))
	}
	return notes
}
