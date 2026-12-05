package routine

import (
	"fmt"
	"strings"
)

// Find is one routine, if it is there.
func (b *Book) Find(id string) (Routine, bool) {
	for _, r := range b.All() {
		if r.ID == id {
			return r, true
		}
	}
	return Routine{}, false
}

// Reword changes what a routine tells its agent to do, and nothing else.
//
// This is how a bot perfects its own standing instruction from a conversation:
// "your weekly summary is too long, just the three numbers" is a change to how it
// works, not a job with a deliverable. Settled 2026-10-06: a change that cannot
// weaken a gate and cannot cost more lands as the bot answers, and the reply says
// what changed.
//
// The bounds are the signature, not a check inside it. There is no parameter for
// the schedule, for the check gate, or for whether the routine is on, so a bot
// cannot ask for any of them: the thing that decides when a routine runs, whether
// it runs, and what it costs stays a person's. A validated field is a field
// somebody eventually validates wrongly; an absent one cannot be set at all. See
// docs/00-STANDARDS.md sections 4 and 7.
//
// agent is checked because a routine belongs to one. An agent that could reword
// another's standing instruction could change what that agent does on a schedule,
// with neither that agent nor a person any the wiser.
func (b *Book) Reword(id, agent, title, brief string) error {
	title, brief = strings.TrimSpace(title), strings.TrimSpace(brief)
	if title == "" && brief == "" {
		return fmt.Errorf("nothing to change: pass a title, a brief, or both")
	}
	r, ok := b.Find(id)
	if !ok {
		return fmt.Errorf("no routine %q", id)
	}
	if r.Agent != agent {
		return fmt.Errorf("%s belongs to %s, not to you", id, r.Agent)
	}
	// A command routine's work is a command that runs, not a brief a model reads.
	// Rewording one would change nothing it does, so saying so beats appearing to
	// have worked.
	if strings.TrimSpace(r.Command) != "" {
		return fmt.Errorf("%s runs a command, so it has no brief to change. "+
			"Its command and its schedule are not yours to change", id)
	}
	if brief != "" && strings.TrimSpace(r.Details) != "" && brief == strings.TrimSpace(r.Details) {
		return fmt.Errorf("%s already says that", id)
	}
	return b.Update(id, func(r *Routine) {
		if title != "" {
			r.Title = title
		}
		if brief != "" {
			r.Details = brief
		}
	})
}
