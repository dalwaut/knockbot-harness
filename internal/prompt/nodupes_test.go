package prompt_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The two files that build a bot's instructions: one for a job step, one for a
// conversation. Anything true of both belongs in this package.
var promptFiles = []string{
	filepath.Join("..", "runner", "step.go"),
	filepath.Join("..", "runner", "talk.go"),
}

// Long enough to be a rule rather than a word. Forty characters is about a line of
// prose, and below that the matches are things like a field name or a heading that
// two files are entitled to share.
const minClause = 40

var writeString = regexp.MustCompile(`(?s)(?:b|&b)\.WriteString\((.*?)\)\n`)
var quoted = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
var space = regexp.MustCompile(`\s+`)

// clauses are the prose literals a file hands to a model, flattened so that the
// same sentence split across lines in two different places still matches.
func clauses(t *testing.T, path string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}
	out := map[string]bool{}
	for _, m := range writeString.FindAllStringSubmatch(string(raw), -1) {
		var parts []string
		for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
			parts = append(parts, q[1])
		}
		text := strings.ReplaceAll(strings.Join(parts, ""), `\n`, " ")
		text = strings.TrimSpace(space.ReplaceAllString(text, " "))
		if len(text) >= minClause {
			out[text] = true
		}
	}
	return out
}

// A rule a bot must follow is built once and called twice, never written twice.
//
// docs/00-STANDARDS.md section 1. The formatting rule was five identical lines in
// step.go and talk.go, and then one copy grew a clause forbidding bullet lists
// while the other permitted them, so the same bot was told opposite things
// depending on which half of the harness was asking. The choices rule was two
// wordings of one idea, and the job copy carried two clauses the chat copy never
// had. Neither was caught by anything, because both files looked right on their own.
//
// A Go test rather than a line in verify.sh on purpose: it then runs with
// `go test ./...` and there is no second runner for somebody to forget.
func TestNoPromptRuleIsWrittenTwice(t *testing.T) {
	seen := map[string]map[string]bool{}
	for _, f := range promptFiles {
		seen[f] = clauses(t, f)
	}

	var shared []string
	for text := range seen[promptFiles[0]] {
		in := true
		for _, f := range promptFiles[1:] {
			if !seen[f][text] {
				in = false
				break
			}
		}
		if in {
			shared = append(shared, text)
		}
	}
	sort.Strings(shared)

	for _, text := range shared {
		short := text
		if len(short) > 100 {
			short = short[:100] + "..."
		}
		t.Errorf("this is written out in %s:\n    %q\n"+
			"    Build it once in internal/prompt and call it twice.",
			strings.Join(promptFiles, " and "), short)
	}
}

// And the guard has to be able to see anything at all. A regex that silently
// matches nothing would pass this suite for ever while guarding nothing, which is
// the failure mode of every check written against source text.
func TestTheGuardCanActuallyReadTheseFiles(t *testing.T) {
	for _, f := range promptFiles {
		if n := len(clauses(t, f)); n < 5 {
			t.Errorf("%s yielded %d clauses; the parser has stopped matching and "+
				"this check is no longer guarding anything", f, n)
		}
	}
}
