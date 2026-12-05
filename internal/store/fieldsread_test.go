package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Where a field on an agent can legitimately be read: the prompts that tell a bot
// about itself, the viewer, and the payload the viewer is sent.
var readers = []string{
	filepath.Join("..", "runner"),
	filepath.Join("..", "server"),
	filepath.Join("..", "..", "web"),
	filepath.Join("..", "..", "cmd", "knockbot"),
}

var field = regexp.MustCompile(`(?m)^\t([A-Z][A-Za-z0-9]*)\s+[^/\n]*?(?:` + "`" + `json:"([a-z_]+))?`)

// Every field on an agent is read by something.
//
// docs/00-STANDARDS.md section 5. A business was asked six description questions that
// reached no bot's prompt: stored, drawn on screen, and read by no bot ever. Four of
// them were retired. The rule that came out of it is that a field is either for a bot,
// wired into a prompt in the same change, or for the owner and read by a screen - and
// that it says which. A field read by nothing at all is neither.
//
// A Go test rather than a verify.sh section so it runs with `go test ./...` and there
// is no second runner for somebody to forget, the same as the prompt-duplication guard.
func TestEveryAgentFieldIsReadBySomething(t *testing.T) {
	src, err := os.ReadFile("store.go")
	if err != nil {
		t.Fatal(err)
	}
	block := between(t, string(src), "type Agent struct {", "\n}")
	names := field.FindAllStringSubmatch(block, -1)
	if len(names) < 8 {
		t.Fatalf("found %d fields on Agent; the parser has stopped matching and this "+
			"check is no longer guarding anything", len(names))
	}

	corpus := readAll(t, readers)
	for _, m := range names {
		goName, jsonName := m[1], m[2]
		if strings.Contains(corpus, "."+goName) || (jsonName != "" && strings.Contains(corpus, jsonName)) {
			continue
		}
		t.Errorf("Agent.%s is read by nothing in %s.\n"+
			"    A field is either for a bot, wired into a prompt in the same change, "+
			"or for the owner and read by a screen. One read by neither is ceremony: "+
			"delete it, or wire it. See docs/00-STANDARDS.md section 5.",
			goName, strings.Join(readers, ", "))
	}
}

// between is the body of a struct, so the check reads the real field list rather than a
// copy of it written out here.
func between(t *testing.T, s, open, close string) string {
	t.Helper()
	i := strings.Index(s, open)
	if i < 0 {
		t.Fatalf("%q is not in store.go any more; this check is reading nothing", open)
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		t.Fatalf("no end to %q", open)
	}
	return rest[:j]
}

func readAll(t *testing.T, dirs []string) string {
	t.Helper()
	var b strings.Builder
	for _, dir := range dirs {
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			switch filepath.Ext(path) {
			case ".go", ".js", ".html":
			default:
				return nil
			}
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err == nil {
				b.Write(raw)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("cannot read %s: %v", dir, err)
		}
	}
	if b.Len() < 10000 {
		t.Fatalf("read only %d bytes of source; this check is no longer guarding anything", b.Len())
	}
	return b.String()
}
