package server

// ForPerson is the state one person may see.
//
// This is the whole permission boundary and it is deliberately one function. The
// app was built for one user: State is assembled whole and handed to whoever
// asks, and every screen draws what it is given. So the leak to be afraid of is
// not a missing check on a button — it is one field of this struct that nobody
// remembered to trim, handing a whole business to somebody who should not know it
// exists.
//
// Businesses is the spine. An Agent carries its jobs, its chat and its routines,
// and lives inside a Business, so filtering that one list takes almost everything
// with it. What is left over is the things keyed on a business by name rather than
// by nesting: capabilities, workflows, and the spend.
//
// `sees` answers "may this person see that named business". Anything with no
// business at all is shared and stays — a built-in capability belongs to
// everybody — which is why sees("") is false and the empty case is handled here
// instead.
//
// TestStateIsFilteredFieldByField holds this honest: it reads State's own fields
// and fails on any new one that is not accounted for, so adding a field to State
// cannot quietly widen what a member sees.
func (st State) ForPerson(sees func(business string) bool, admin bool) State {
	if admin {
		return st
	}
	out := st

	mine := map[string]bool{}
	out.Businesses = nil
	for _, b := range st.Businesses {
		if !sees(b.Name) {
			continue
		}
		mine[b.Name] = true
		out.Businesses = append(out.Businesses, b)
	}

	// An agent's name is enough to leak one: "held by desk, scout, ledger" tells
	// you which agents exist elsewhere. So HeldBy is trimmed to agents in the
	// businesses this person can see.
	visible := map[string]bool{}
	for _, b := range out.Businesses {
		for _, ag := range b.Agents {
			visible[ag.ID] = true
		}
	}

	out.Capabilities = nil
	for _, c := range st.Capabilities {
		if !sharedOrMine(c.Projects, mine) {
			continue
		}
		held := c.HeldBy[:0:0]
		for _, id := range c.HeldBy {
			if visible[id] {
				held = append(held, id)
			}
		}
		c.HeldBy = held
		// And its own list of businesses. A capability shared between two carries
		// the name of both, so a member who may use it learned the name of a
		// business they cannot see — from the thing that was correctly shown to
		// them. Caught by a test looking for the word rather than for the record.
		if len(c.Projects) > 0 {
			keep := c.Projects[:0:0]
			for _, p := range c.Projects {
				if mine[p] {
					keep = append(keep, p)
				}
			}
			c.Projects = keep
		}
		out.Capabilities = append(out.Capabilities, c)
	}

	out.Workflows = nil
	for _, w := range st.Workflows {
		if w.Project == "" || mine[w.Project] {
			out.Workflows = append(out.Workflows, w)
		}
	}

	// Who else uses this, and what they can reach, is not a member's business. It
	// is also the one field here that would hand over a list of email addresses.
	out.People = nil

	// The spend and the budget are the owner's. The totals are across every
	// business, so showing them says how busy the ones you cannot see have been,
	// and the budget is not a member's to know or to measure themselves against.
	// Per-agent spend stays, on the agents they can already see.
	out.Spend = Spend{}

	return out
}

// sharedOrMine: no businesses named means every business, which is how a built-in
// capability is available to everyone. Otherwise at least one has to be visible.
func sharedOrMine(projects []string, mine map[string]bool) bool {
	if len(projects) == 0 {
		return true
	}
	for _, p := range projects {
		if mine[p] {
			return true
		}
	}
	return false
}
