// Package skill is the know-how behind a granted skill.
//
// The registry holds the grant: an id, a name, a summary, an approval level,
// sometimes a tool list. That is what an agent is *allowed* to do. It carried
// nothing about *how*, which made the thing meant to hold know-how hold a label.
//
// Dale settled the model on 2026-10-06:
//
//	"skills is like how to use a tool and the different ways a tool can be used,
//	 workflows are the process of using skills in a certain manner and process to
//	 achieve a desired outcome, connections are links to outside tools/services,
//	 routines are when the workflows kick off and their required gates ... an agent
//	 could have the email skill and use it in a workflow to check the emails and
//	 draft responses to certain clients, that skill can also be used to search the
//	 gmail for other emails and edit drafts or other things. bots are not locked
//	 down to only what the workflow and routine say."
//
// So the skill is the reusable part and the workflow is one arrangement of it. Before
// this, only the arrangement could hold an instruction, which is backwards for
// anything a bot does outside a workflow - and a bot is not limited to the workflow.
//
// A file per skill rather than a field on the capability: a body is prose, it can be
// long, and it wants diffs and a history. registry.json is rewritten every time
// anything is granted, which is the wrong place for a page of writing.
//
// Scope comes free from the registry. A capability's Projects says which businesses
// it belongs to, and empty means every one - so the shared-recipe rule applies
// unchanged: a business's own skill is its agents' to perfect, a shared one is not.
// See docs/00-STANDARDS.md section 4.
package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ext is what a body is written as. Markdown because it is read by people and by
// models, and both do better with headings than with a JSON string.
const Ext = ".md"

// name is a skill id as a filename, refusing anything that is a path.
//
// An id reaches here from a registry entry, a prompt, or a bot's own reply, and a
// bot asking to read "../../etc/passwd" must get nothing rather than a file. Checked
// here, once, because every function in this package takes an id.
func name(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("a skill needs an id")
	}
	if id != filepath.Base(id) || strings.Contains(id, string(filepath.Separator)) ||
		strings.HasPrefix(id, ".") {
		return "", fmt.Errorf("%q is not a skill id", id)
	}
	return id + Ext, nil
}

// Read is one skill's know-how, and whether it has any.
//
// No body is the normal case and not an error: most grants are a mechanism with
// nothing to explain. Looking something up on the web needs no page about how.
func Read(dir, id string) (string, bool) {
	file, err := name(id)
	if err != nil {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return "", false
	}
	return string(raw), true
}

// Have is which skills have a body, so a prompt can say where to look rather than
// listing a file that is not there.
func Have(dir string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), Ext) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), Ext)
		if _, ok := Read(dir, id); ok {
			out[id] = true
		}
	}
	return out
}

// Write replaces a skill's body, keeping the version it replaced.
//
// A skill body is what an agent actually knows how to do, so an edit that makes one
// worse should be a file copy from undone - the same reason a workflow keeps its
// history.
func Write(dir, id, body string) error {
	file, err := name(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("a skill body with nothing in it reads as know-how that was " +
			"written and then lost, which is worse than no file")
	}
	if err := os.MkdirAll(filepath.Join(dir, ".history"), 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, file)
	if old, err := os.ReadFile(path); err == nil {
		stamp := time.Now().Format("20060102-150405")
		_ = os.WriteFile(filepath.Join(dir, ".history", id+"-"+stamp+Ext), old, 0o644)
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return os.WriteFile(path, []byte(body), 0o644)
}
