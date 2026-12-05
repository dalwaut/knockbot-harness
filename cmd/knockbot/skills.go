package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/skill"
)

// skillDir is where each skill's know-how lives: one markdown file per capability id,
// beside the workflows rather than inside the registry. A body is prose, it can be
// long, and it wants a diff and a history; registry.json is rewritten every time
// anything is granted.
func (a *app) skillDir() string { return filepath.Join(a.layout.Home, "skills") }

// skillCmd is `knockbot skill list | show ID | set ID [FILE]`.
func (a *app) skillCmd(args []string) {
	pos := positional(args)
	action := "list"
	if len(pos) > 0 {
		action = pos[0]
	}
	switch action {
	case "list":
		fmt.Print(a.skillReport())
	case "show":
		need(pos, 2, "knockbot skill show ID")
		body, ok := skill.Read(a.skillDir(), pos[1])
		if !ok {
			die(fmt.Errorf("%s has no how-to written yet. Add one with: "+
				"knockbot skill set %s <file>", pos[1], pos[1]))
		}
		fmt.Print(body)
	case "set":
		need(pos, 2, "knockbot skill set ID [FILE]   (FILE, or - for stdin)")
		id := pos[1]
		if a.reg.Find(id) == nil {
			die(fmt.Errorf("no skill %q in the registry. `knockbot cap list skill` "+
				"lists them: a how-to belongs to a capability that exists", id))
		}
		body, err := readBodyFrom(pos)
		die(err)
		die(skill.Write(a.skillDir(), id, body))
		fmt.Printf("%s: how-to written, %d characters.\n", id, len(strings.TrimSpace(body)))
	default:
		die(fmt.Errorf("knockbot skill list | show ID | set ID [FILE]"))
	}
}

// readBodyFrom takes the body from a file, or from stdin when given "-" or nothing.
func readBodyFrom(pos []string) (string, error) {
	if len(pos) > 2 && pos[2] != "-" {
		raw, err := os.ReadFile(pos[2])
		return string(raw), err
	}
	raw, err := os.ReadFile("/dev/stdin")
	return string(raw), err
}

// skillReport is every skill, and whether anybody has written down how to use it.
//
// The count at the end is the point of the list. A skill with no how-to is not broken,
// but a registry where none of them has one is the thing meant to carry know-how
// carrying a label.
func (a *app) skillReport() string {
	have := skill.Have(a.skillDir())
	var skills []registry.Capability
	for _, c := range a.reg.Sorted() {
		if c.Kind == registry.KindSkill && !c.Dev {
			skills = append(skills, c)
		}
	}
	if len(skills) == 0 {
		return "no skills in the registry.\n"
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].ID < skills[j].ID })

	var b strings.Builder
	missing := 0
	for _, c := range skills {
		mark := "  "
		if have[c.ID] {
			mark = "* "
		} else {
			missing++
		}
		scope := "every business"
		if len(c.Projects) > 0 {
			scope = strings.Join(c.Projects, ", ")
		}
		fmt.Fprintf(&b, "%s%-24s %-34s %s\n", mark, c.ID, trimTo(c.Name, 34), scope)
	}
	b.WriteString("\n* has a how-to written\n")
	if missing > 0 {
		fmt.Fprintf(&b, "%d skill(s) have no how-to. An agent holding one is told it has "+
			"the skill\nand nothing about how to use it.\n", missing)
		fmt.Fprintf(&b, "  knockbot skill set <id> <file>\n")
	}
	return b.String()
}

func trimTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
