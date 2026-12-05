package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/server"
)

// may answers whether a signed-in person may do this action to this thing.
//
// Reads are trimmed by server.ForPerson, and a test fails on any new field that
// nobody classified. Writes cannot work that way: an action names its subject and
// there is no struct to enumerate, so this is deny by default. An action nobody has
// taught it about is refused for a member, and the refusal says which action —
// because the alternative is an action nobody thought about being allowed on a
// business nobody meant to share.
//
// Admin is Dale: everything, exactly as before.
func (a *app) may(who server.Person, action, id, arg string) string {
	if who.Admin {
		return ""
	}
	switch action {
	case "settings", "usage-budget":
		return "the settings and the budget are the owner's"
	case "whats-new", "build-diff":
		// What changed in the app everybody is looking at. Nothing in it is
		// anybody's work - it is the commit subjects of the thing on screen.
		return ""
	}
	owners, known := a.businessesOf(action, id)
	if !known {
		return fmt.Sprintf("%q is not something a member can do yet — ask Dale. "+
			"Anything this has not been taught about is refused rather than guessed at",
			action)
	}
	if len(owners) == 0 {
		// Either the subject does not exist, or it belongs to no business and so is
		// part of the install rather than of anybody's work. Both are a no, and both
		// say the same thing: a refusal that distinguishes them is a way to find out
		// what exists.
		return "there is nothing of yours by that name"
	}
	for _, b := range owners {
		if who.Sees(b) {
			return a.mayRun(who, action, id, arg)
		}
	}
	return "there is nothing of yours by that name"
}

// ownersRun is the refusal for a member reaching for what this machine runs.
const ownersRun = "what a routine or a connection runs, and where, is Dale's to set " +
	"— everything else about it is yours to change"

// mayRun refuses a member any change to what this machine executes or opens: a
// routine's command, its place and a command check, and how a connection is
// reached. Those run as the service's own user, with the service's keys, so a
// member who could type one was a member who could do anything Dale can
// (`curl … | sh` in a routine's command box ran on the next slot).
//
// It compares rather than refuses the action outright, because the viewer sends
// the whole form back: a member renaming their routine sends its command too,
// unchanged, and that is fine.
func (a *app) mayRun(who server.Person, action, id, arg string) string {
	switch action {
	case "routine-save":
		var in struct {
			Command string         `json:"command"`
			Place   string         `json:"place"`
			Check   *routine.Check `json:"check"`
		}
		if err := json.Unmarshal([]byte(arg), &in); err != nil {
			return "could not read that routine"
		}
		for _, rt := range a.book.All() {
			if rt.ID != id {
				continue
			}
			if strings.TrimSpace(in.Command) != rt.Command || strings.TrimSpace(in.Place) != rt.Place ||
				checkRuns(in.Check) != checkRuns(rt.Check) {
				return ownersRun
			}
			return ""
		}
		return "there is nothing of yours by that name"

	case "cap-save":
		var in struct {
			Kind     string   `json:"kind"`
			Projects []string `json:"projects"`
			How      string   `json:"how"`
			Where    string   `json:"where"`
		}
		if err := json.Unmarshal([]byte(arg), &in); err != nil {
			return "could not read that"
		}
		existing := a.reg.Find(id)
		if existing == nil {
			return "there is nothing of yours by that name"
		}
		if existing.Kind != registry.KindSkill && in.Kind != "skill" {
			how, where := capHow(*existing)
			if reaches(in.How) != reaches(how) ||
				(reaches(how) != "" && strings.TrimSpace(in.Where) != strings.TrimSpace(where)) {
				return ownersRun
			}
		}
		// Nor may it be handed to a business the member cannot see, or made
		// everybody's.
		if len(in.Projects) == 0 && len(existing.Projects) > 0 {
			return "making it every business's is Dale's call"
		}
		for _, p := range in.Projects {
			if !slices.Contains(existing.Projects, p) && !who.Sees(p) {
				return "there is no business of yours called " + p
			}
		}

	case "wiz-conn-create":
		// The last step of setup builds whatever connection the draft holds.
		// A member's may reach a server by address; a command it starts, or a
		// folder on this machine, is Dale's to add.
		var in struct {
			Connection wizConnection `json:"connection"`
		}
		if err := json.Unmarshal([]byte(arg), &in); err != nil {
			return "could not read that connection"
		}
		cid := slug(firstNonEmpty(in.Connection.ID, in.Connection.Name))
		if a.reg.Find(cid) == nil && in.Connection.How != "http" {
			return ownersRun
		}
	}
	return ""
}

// reaches is a connection's way in when it opens or runs something, and ""
// for the kinds that are only a note.
func reaches(how string) string {
	switch how {
	case "folder", "http", "command":
		return how
	}
	return ""
}

// checkRuns is the part of a routine's check that runs or opens something.
func checkRuns(c *routine.Check) string {
	if c == nil || c.Kind == "" || c.Kind == "always" {
		return ""
	}
	return c.Kind + "\x00" + strings.TrimSpace(c.Place) + "\x00" + strings.TrimSpace(c.Command)
}

// businessesOf is the businesses an action's subject belongs to, and whether the
// action was understood at all.
//
// A list rather than one, because a capability can be scoped to several and being
// in any of them is enough. Judging it on the first would refuse somebody a
// capability they share, depending on the order it happened to be written in.
func (a *app) businessesOf(action, id string) ([]string, bool) {
	one := func(s string) ([]string, bool) {
		if strings.TrimSpace(s) == "" {
			return nil, true
		}
		return []string{s}, true
	}
	switch action {
	// Named by the business itself.
	case "business-add", "business-remove", "business-pair", "business-pair-cancel",
		"business-check", "business-telegram", "business-profile", "business-look",
		"business-logo", "business-label", "business-report",
		// The order its agents sit in. Named by the business, not by an agent:
		// what is being changed is the list, not anybody in it.
		"agent-order":
		return one(id)

	// An agent, or its conversation.
	case "pause", "name", "voice", "look", "job-new", "job-decline", "say",
		"agent-delete", "agent-move", "agent-new", "wiz-conn-create",
		"cap-grant", "cap-revoke", "handoff", "chat-start", "dev", "wizard-create":
		if ag, ok := a.store.Agent(id); ok {
			return one(ag.Project)
		}
		return nil, true

	// A job. Some ids arrive with a suffix after a colon.
	case "answer", "approve", "refuse", "stop", "close", "cancel", "again",
		"read", "file-open", "job-steps":
		if t, ok := a.task(strings.SplitN(strings.TrimSpace(id), ":", 2)[0]); ok {
			return one(t.Project)
		}
		return nil, true

	// A routine.
	case "routine-on", "routine-off", "routine-run", "routine-remove",
		"routine-save", "routine-draft":
		for _, rt := range a.book.All() {
			if rt.ID == id {
				return one(rt.Project)
			}
		}
		return nil, true

	// A folder: an agent's own desk, or a business's shared one.
	case "files-in", "folder-open", "folder-make", "folder-reveal", "folder-add":
		if rest, ok := strings.CutPrefix(id, "agent:"); ok {
			if ag, ok := a.store.Agent(rest); ok {
				return one(ag.Project)
			}
			return nil, true
		}
		return one(id)

	// A capability: every business it is scoped to. Scoped to none means shared,
	// which is not a member's to change even though it is theirs to use.
	case "cap-toggle", "cap-save", "cap-delete", "cap-secret", "cap-where",
		"cap-approval", "cap-test":
		if c := a.reg.Find(id); c != nil {
			return c.Projects, true
		}
		return nil, true
	}
	return nil, false
}
