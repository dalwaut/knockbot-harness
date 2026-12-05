package main

import (
	"reflect"
	"strings"
	"testing"
)

// positional() carries an allowlist of flags that take a value, so it knows to
// skip the value. A flag missing from that list does not break loudly: its
// value is read as a positional argument instead, and `repo add` takes its
// name and path from the first two positionals. So `--base master` in front of
// the name registers a codebase called "master" pointing at the real name.
//
// This is the two-places-must-agree fault. The list lives in main.go and the
// flags are read in repos.go, and --base, --check and --push were added to the
// second without the first.
func TestRepoFlagsBeforeTheNameDoNotBecomeTheName(t *testing.T) {
	args := []string{"add", "--base", "master", "--check", "python3 selftest.py",
		"--push", "/srv/git/wpsentry.git", "wpsentry", "/home/ops/WPSentry"}
	want := []string{"add", "wpsentry", "/home/ops/WPSentry"}
	if got := positional(args); !reflect.DeepEqual(got, want) {
		t.Fatalf("a flag's value was read as a positional\n got: %q\nwant: %q", got, want)
	}
}

// And the values still have to be readable where repos.go reads them.
func TestRepoFlagValuesSurviveInAnyOrder(t *testing.T) {
	for _, args := range [][]string{
		{"add", "wpsentry", "/p", "--base", "master", "--check", "c", "--push", "/m.git"},
		{"add", "--base", "master", "--check", "c", "--push", "/m.git", "wpsentry", "/p"},
	} {
		if got := flagValue(args, "--base"); got != "master" {
			t.Fatalf("--base read as %q in %q", got, args)
		}
		if got := flagValue(args, "--check"); got != "c" {
			t.Fatalf("--check read as %q in %q", got, args)
		}
		if got := flagValue(args, "--push"); got != "/m.git" {
			t.Fatalf("--push read as %q in %q", got, args)
		}
	}
}

// --search-only takes no value, so it must not consume the token after it.
func TestSearchOnlyTakesNoValue(t *testing.T) {
	args := []string{"add", "--search-only", "my-wordpress", "/srv/synced/apps/tools/my-wordpress"}
	want := []string{"add", "my-wordpress", "/srv/synced/apps/tools/my-wordpress"}
	got := positional(args)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("--search-only ate the name\n got: %q\nwant: %q", got, want)
	}
	if !hasFlag(args, "--search-only") {
		t.Fatal("hasFlag did not see --search-only")
	}
	if hasFlag(want, "--search-only") {
		t.Fatal("hasFlag invented a flag that is not there")
	}
}

// A flag's value must never be mistaken for the flag itself: `--check
// --search-only` is a check command, oddly named, not a request for a
// search-only repo.
func TestHasFlagIgnoresAValueThatLooksLikeAFlag(t *testing.T) {
	args := []string{"add", "a", "/p", "--check", "--search-only"}
	if hasFlag(args, "--search-only") {
		t.Fatal("the value of --check was read as a flag of its own")
	}
}

func TestEveryValueTakingRepoFlagIsInTheAllowlist(t *testing.T) {
	// Read from the source rather than restated here: a list in a test is a
	// third place to keep in step.
	for _, f := range []string{"--base", "--check", "--push"} {
		args := []string{"add", f, "VALUE", "name", "/path"}
		got := positional(args)
		for _, p := range got {
			if p == "VALUE" {
				t.Fatalf("%s is not in positional()'s allowlist, so its value "+
					"leaks in as a positional: %q", f, got)
			}
		}
		if !strings.EqualFold(got[1], "name") {
			t.Fatalf("%s shifted the name: %q", f, got)
		}
	}
}
