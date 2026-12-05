// Package repo is the short list of codebases an agent may be given a job in.
//
// A normal job's working copy is an empty git repo: the agent makes files, and
// the diff is everything it made. That is right for writing a post and useless
// for fixing a bug, where the work is a change to code that already exists.
//
// So a job can instead be opened as a **worktree** of a real repository. The
// agent then has the codebase in front of it, its edits are a diff against
// main, and the branch it leaves behind is something a person can read, build
// and merge.
//
// Two things are deliberately not the agent's to decide:
//
//  1. **Which repositories exist.** An agent cannot name a path and be given a
//     worktree of it. It names one of these, or it gets nothing.
//  2. **What proving means.** The check command is registered here, next to the
//     repository, by whoever set it up. A command taken from a brief or from a
//     step result is a way to run anything as the service, wearing the clothes
//     of a code fix.
package repo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repo is one codebase, and what it means for a change to it to be good.
type Repo struct {
	// Name is what a job asks for.
	Name string `json:"name"`
	// Path is the repository worktrees are cut from. On homeserver this is
	// the source clone, which pulls from the bare mirror - never a clone with
	// a GitHub remote, because nothing here should be able to reach GitHub.
	Path string `json:"path"`
	// Base is the branch a change starts from. Empty means main.
	Base string `json:"base,omitempty"`
	// Check is the command that decides whether a change is good, run from the
	// top of the worktree BY THE HARNESS, never by the agent. It is why no
	// agent here needs a shell: it writes code, and something else says whether
	// the code is right.
	Check string `json:"check,omitempty"`
	// Push is where a finished branch is handed over - the bare mirror on this
	// machine. Never a remote that publishes: the agreement is that an agent
	// prepares and proves, and a person merges and deploys.
	Push string `json:"push,omitempty"`
	// SearchOnly means this codebase can be read and cannot be worked in.
	SearchOnly bool `json:"search_only,omitempty"`
}

func (r Repo) BaseOr() string {
	if strings.TrimSpace(r.Base) == "" {
		return "main"
	}
	return r.Base
}

// WhyNotWorkable is the empty string when a job can be opened here, and the
// sentence to show when it cannot.
//
// It is a method rather than a check at each call site because there are two
// call sites - a job created in the app and a job an agent offers in a
// conversation - and two hand-written refusals are two chances to say something
// different about the same state.
func (r Repo) WhyNotWorkable() string {
	if r.SearchOnly {
		return r.Name + " is registered for searching, not for working in: " +
			"it is not a git repository, so there is nothing to branch from"
	}
	return ""
}

// Book is the registered list, on disk beside the rest of the state.
type Book struct {
	path  string
	Repos []Repo `json:"repos"`
}

func Open(path string) (*Book, error) {
	b := &Book{path: path}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	return b, json.Unmarshal(data, b)
}

func (b *Book) All() []Repo {
	out := append([]Repo(nil), b.Repos...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Workable is the subset a job can actually be opened in.
//
// Two questions used to share one answer: what can this read, and where can it
// be given work. They came apart the first time something needed reading that
// could not be branched from. Offering a search-only codebase as a place to
// work is how an agent gets told it may do a thing that is then refused, which
// reads to it as the harness being broken.
func (b *Book) Workable() []Repo {
	var out []Repo
	for _, r := range b.All() {
		if !r.SearchOnly {
			out = append(out, r)
		}
	}
	return out
}

func (b *Book) Find(name string) (Repo, bool) {
	for _, r := range b.Repos {
		if strings.EqualFold(r.Name, strings.TrimSpace(name)) {
			return r, true
		}
	}
	return Repo{}, false
}

// Add registers one, or replaces it by name.
func (b *Book) Add(r Repo) error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return fmt.Errorf("a repo needs a name - one word, what a job will ask for")
	}
	abs, err := filepath.Abs(strings.TrimSpace(r.Path))
	if err != nil {
		return err
	}
	// A check is run from the top of a worktree and a push hands a branch over.
	// Neither is possible in a codebase nothing can branch from, so taking them
	// would be recording a promise that cannot be kept - and the promise would
	// be read later by whatever decides a job is finished.
	if r.SearchOnly {
		if r.Check != "" || r.Push != "" {
			return fmt.Errorf("%s is search-only, so it has nothing to run a check in "+
				"and no branch to hand over: drop --check and --push, or drop --search-only",
				r.Name)
		}
		// It still has to be there. The reason the .git check exists at all is
		// that a name registered against nothing fails later, inside a job,
		// reading like the agent's fault. A searchable path that is not on this
		// machine fails the same way, one layer further out: as a search that
		// returns nothing, which is the one answer that must never mean "I could
		// not look".
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a directory on this machine", abs)
		}
	} else if _, err := os.Stat(filepath.Join(abs, ".git")); err != nil {
		// It has to be a repository now, not when somebody first tries to use it.
		// A name registered against a path that is not one fails later, inside a
		// job, as something that reads like the agent's fault.
		if _, err := os.Stat(filepath.Join(abs, "HEAD")); err != nil {
			return fmt.Errorf("%s is not a git repository", abs)
		}
	}
	r.Path = abs
	for i := range b.Repos {
		if strings.EqualFold(b.Repos[i].Name, r.Name) {
			b.Repos[i] = r
			return b.save()
		}
	}
	b.Repos = append(b.Repos, r)
	return b.save()
}

func (b *Book) Remove(name string) error {
	for i := range b.Repos {
		if strings.EqualFold(b.Repos[i].Name, strings.TrimSpace(name)) {
			b.Repos = append(b.Repos[:i], b.Repos[i+1:]...)
			return b.save()
		}
	}
	return fmt.Errorf("no repo called %q", name)
}

func (b *Book) save() error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(b.path, data, 0o600)
}
