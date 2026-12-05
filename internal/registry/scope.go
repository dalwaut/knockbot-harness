package registry

import (
	"fmt"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// SetScope changes which businesses a capability belongs to.
//
// Empty or nil means every business, which is what a capability starts as. A list means
// those businesses and nobody else.
//
// It exists because there was no way to correct a scope after the fact. `cap add` takes
// --projects at creation and nothing changed it afterwards, so a capability written for
// one business and marked as belonging to all of them could only be fixed by hand-editing
// a registry file the running service also writes. That is the same reason `cap where`
// exists for credentials, and the comment there says what hand-editing costs.
//
// It matters beyond tidiness: a capability every business holds is a person's to change
// and not one agent's, so a misscope is what stops an agent perfecting the how-to for its
// own skill. research-market and model-break-even were both in that state.
func (r *Registry) SetScope(id string, projects []string) error {
	r.reload()
	c := r.Find(id)
	if c == nil {
		return fmt.Errorf("no capability %q", id)
	}
	c.Projects = cleanBusinesses(projects)
	return r.Save()
}

// cleanBusinesses drops blanks and duplicates.
//
// A scope containing "" matches no business, so it would block every agent while looking
// like a scope. Trimmed and deduplicated rather than refused, because the usual way one
// arrives is a trailing comma in a typed list.
func cleanBusinesses(in []string) []string {
	out := []string{}
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || contains(out, p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// WouldLose is which of these agents hold the capability and fall outside a proposed
// scope, so narrowing one can say who it takes it from before it is done.
//
// They do not lose the grant: they keep it and are blocked on it, which Effective reports
// as "scoped to boxwood" the next time anybody looks. Saying so at the moment of the
// change is the difference between a decision and a surprise three days later.
func (r *Registry) WouldLose(id string, projects []string, agents []store.Agent) []string {
	want := cleanBusinesses(projects)
	if len(want) == 0 {
		return nil // every business: nobody is outside it
	}
	var out []string
	for _, a := range agents {
		if !contains(a.Grants, id) {
			continue
		}
		if !contains(want, a.Project) {
			out = append(out, a.ID)
		}
	}
	return out
}
