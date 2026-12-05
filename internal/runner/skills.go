package runner

import (
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/prompt"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/skill"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// skillsFor is each skill an agent holds, with the know-how behind it.
//
// Built from caps.Skills rather than from the registry again, so the list an agent
// is shown and the list it actually holds cannot disagree about what is granted. The
// registry is only consulted for the name and the summary.
//
// The body is a path, not its contents. An agent with six skills would otherwise
// carry six pages in every step prompt, most of them nothing to do with the step in
// hand, and it has Read: being told where a thing is and reading it is how its own
// desk already works.
func (r *Runner) skillsFor(agent store.Agent, caps registry.Summary) []prompt.Skill {
	return r.howTos(caps.Skills)
}

// connectionsFor is each connection an agent holds, with what it serves.
//
// The same file as a skill's how-to, keyed by capability id, because a connection is a
// capability. Overwatch 4.18: an agent granted a server was told it had the connection and
// nothing about what the connection offered, and its tools are deferred behind a search,
// so they are names it has to already suspect before it can see them.
func (r *Runner) connectionsFor(agent store.Agent, caps registry.Summary) []prompt.Skill {
	return r.howTos(caps.Connections)
}

// howTos pairs each capability id with its name, summary and where its know-how is.
func (r *Runner) howTos(ids []string) []prompt.Skill {
	var out []prompt.Skill
	have := map[string]bool{}
	if r.Skills != "" {
		have = skill.Have(r.Skills)
	}
	for _, name := range ids {
		s := prompt.Skill{ID: name, Name: name}
		// caps.Skills holds what a person reads, which may be the display name. The
		// id is what a file is named after, so both are tried.
		for _, id := range []string{name, slugish(name)} {
			if have[id] {
				s.ID = id
				s.Body = filepath.Join(r.Skills, id+skill.Ext)
				break
			}
		}
		if r.Registry != nil {
			if c := r.Registry.Find(s.ID); c != nil {
				s.Name, s.Summary = c.Name, c.Summary
			}
		}
		out = append(out, s)
	}
	return out
}

// slugish is a display name as the id it was probably made from. Only ever used to
// look for a file, so a wrong guess costs a skill its how-to line and nothing else.
func slugish(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			return r
		default:
			return -1
		}
	}, s)
}
