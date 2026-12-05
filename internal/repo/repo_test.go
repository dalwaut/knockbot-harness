package repo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// book returns an empty Book backed by a throwaway file.
func book(t *testing.T) *Book {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "repos.json"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return b
}

// gitDir makes a directory that looks like a working clone.
func gitDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAddRefusesAPathThatIsNotARepository(t *testing.T) {
	b := book(t)
	err := b.Add(Repo{Name: "nope", Path: t.TempDir()})
	if err == nil {
		t.Fatal("a plain directory was registered as a codebase to cut worktrees from")
	}
	if !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("the error should say what is wrong, got: %v", err)
	}
}

// The whole point of the flag: overseer_core.searchable() needs a name and a
// path and nothing else, while the .git check exists for cutting worktrees. One
// list was serving two purposes with different requirements.
func TestASearchOnlyRepoNeedsNoGitDirectory(t *testing.T) {
	b := book(t)
	dir := t.TempDir()
	if err := b.Add(Repo{Name: "my-wordpress", Path: dir, SearchOnly: true}); err != nil {
		t.Fatalf("a search-only codebase should not need .git: %v", err)
	}
	got, ok := b.Find("my-wordpress")
	if !ok {
		t.Fatal("registered and then not found")
	}
	if !got.SearchOnly {
		t.Fatal("it came back without the flag that got it registered")
	}
}

func TestASearchOnlyRepoStillHasToExist(t *testing.T) {
	b := book(t)
	err := b.Add(Repo{Name: "ghost", Path: filepath.Join(t.TempDir(), "nothing"), SearchOnly: true})
	if err == nil {
		t.Fatal("a path that is not there was registered as searchable")
	}
	if !strings.Contains(err.Error(), "is not a directory") {
		t.Fatalf("the error should say the path is not there, got: %v", err)
	}
}

// A check is run from the top of a worktree and a push hands a branch over.
// Neither can happen in a codebase nothing can branch from, so accepting them
// would be registering a promise that cannot be kept.
func TestASearchOnlyRepoCannotCarryACheckOrAPush(t *testing.T) {
	for _, c := range []struct {
		name string
		r    Repo
	}{
		{"check", Repo{Name: "a", SearchOnly: true, Check: "./verify.sh"}},
		{"push", Repo{Name: "b", SearchOnly: true, Push: "/tmp/x.git"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := book(t)
			c.r.Path = t.TempDir()
			err := b.Add(c.r)
			if err == nil {
				t.Fatalf("search-only accepted a %s, which nothing will ever run", c.name)
			}
			if !strings.Contains(err.Error(), "search-only") {
				t.Fatalf("the error should name the conflict, got: %v", err)
			}
		})
	}
}

// Two questions that used to have one answer: what can be read, and what can be
// worked in. Offering a search-only repo as somewhere to work is how an agent
// gets told it may do something that will then be refused.
func TestWorkableLeavesOutWhatCannotBeWorkedIn(t *testing.T) {
	b := book(t)
	if err := b.Add(Repo{Name: "knockbot", Path: gitDir(t), Check: "./verify.sh"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Add(Repo{Name: "my-wordpress", Path: t.TempDir(), SearchOnly: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(b.All()); n != 2 {
		t.Fatalf("both should be registered and searchable, got %d", n)
	}
	w := b.Workable()
	if len(w) != 1 || w[0].Name != "knockbot" {
		t.Fatalf("Workable should be the one that can be branched from, got %v", w)
	}
}

// The refusal lives on the Repo so both job paths give the same reason. Two
// hand-written refusals are two chances to say something different about the
// same state, which is the fault docs/00-STANDARDS.md section 1 is about.
func TestWhyNotWorkableNamesTheReason(t *testing.T) {
	why := Repo{Name: "my-wordpress", SearchOnly: true}.WhyNotWorkable()
	if why == "" {
		t.Fatal("a search-only codebase reported itself workable")
	}
	if !strings.Contains(why, "my-wordpress") || !strings.Contains(why, "search") {
		t.Fatalf("the reason should name the repo and what is wrong, got: %q", why)
	}
	if why := (Repo{Name: "knockbot", Check: "./verify.sh"}).WhyNotWorkable(); why != "" {
		t.Fatalf("a normal codebase was refused: %q", why)
	}
}
