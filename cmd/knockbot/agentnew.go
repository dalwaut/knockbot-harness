package main

import (
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// newAgent is the only place an agent is built.
//
// There are four paths that create one: the setup wizard, the viewer (which the
// MCP connector's agent-new dispatches to), `knockbot cap new`, and the Telegram
// admin flow. Each used to write its own store.Agent literal, and three of the
// four wrote Grants: []string{}.
//
// That is why the starter set existed and was handed out by nobody. `Default` was
// added to the registry precisely because granting was per agent with no way to
// say "all of them", so anything meant for everyone was granted by hand to
// whoever existed that day and missed on the next agent made: `tasker` ended up
// unable to read its own past work at all, and nothing noticed because nothing
// could. The fix then landed in one path out of four.
//
// So the rule is structural rather than remembered: nothing appends to
// snap.Agents without coming through here, and verify.sh fails when something
// does. A fifth path added later gets the starter set because it cannot avoid it.
// See docs/00-STANDARDS.md section 3.
func (a *app) newAgent(id, name, job, operates, project string) store.Agent {
	return store.Agent{
		ID:       strings.TrimSpace(id),
		Name:     firstNonEmpty(strings.TrimSpace(name), titleOf(id)),
		Job:      strings.TrimSpace(job),
		Operates: strings.TrimSpace(operates),
		Project:  project,
		Grants:   a.reg.DefaultsFor(project),
	}
}

// titleOf is the display name an agent gets when nobody typed one: the id with
// its first letter up. Written once because all four creation paths did it.
func titleOf(id string) string {
	if id == "" {
		return ""
	}
	return strings.ToUpper(id[:1]) + id[1:]
}
