package main

import (
	"os"
	"strings"
	"testing"
)

// Every flag that takes a value has to be in two places: wherever it is read,
// and positional()'s skip list. Miss the second and the value is read as a
// verb - which is how a routine ended up with its flag's value in its title.
// That fault has no red test to its name, so these flags get one.
func TestEveryNewFlagIsAlsoInPositional(t *testing.T) {
	for _, flag := range []string{"--knowledge", "--mcp-command", "--mcp-arg", "--mcp-env"} {
		args := []string{"add", flag, "swallowed", "--id", "x"}
		pos := positional(args)
		for _, p := range pos {
			if p == "swallowed" {
				t.Errorf("%s is read for its value but is not in positional()'s skip "+
					"list, so %q is being dispatched on as a verb", flag, p)
			}
		}
		if len(pos) == 0 || pos[0] != "add" {
			t.Errorf("%s: expected to still dispatch on \"add\", got %v", flag, pos)
		}
	}
}

func TestRepeatedFlagKeepsEveryOccurrence(t *testing.T) {
	// `--mcp-arg a --mcp-arg b` is two arguments to the server. Last-one-wins
	// would silently drop the first, and an MCP server started with half its
	// argv fails in a way that reads as the server being broken.
	got := repeatedFlag([]string{"--mcp-arg", "a", "--mcp-arg", "b"}, "--mcp-arg")
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("expected both arguments, got %v", got)
	}
	if got := repeatedFlag([]string{"--other", "x"}, "--mcp-arg"); got != nil {
		t.Fatalf("absent flag should give nothing, got %v", got)
	}
}

func TestEnvPairsNeedsAnEquals(t *testing.T) {
	got := envPairs([]string{"BRAIN_AGENT_BUSINESS=Vela", "BRAIN_AGENT_MODE=read"})
	if got["BRAIN_AGENT_BUSINESS"] != "Vela" || got["BRAIN_AGENT_MODE"] != "read" {
		t.Fatalf("pairs not parsed: %v", got)
	}
	if envPairs(nil) != nil {
		t.Fatal("no pairs should mean no map, not an empty one")
	}
}

// The brain is two capabilities over one server, and the whole gate rests on
// their modes differing. A catalogue entry that told somebody to register both
// in read mode would produce an install where the write never stops and asks,
// and nothing in the registry would look wrong.
func TestTheCatalogueEntryRegistersTwoModesNotOne(t *testing.T) {
	src, err := os.ReadFile("../../internal/registry/services.go")
	if err != nil {
		t.Fatalf("services.go not readable: %v", err)
	}
	body := string(src)
	start := strings.Index(body, `ID: "business-brain"`)
	if start < 0 {
		t.Fatal("the business-brain entry has gone; a brain is no longer something " +
			"the catalogue can name, so the wizard will invent a URL for it")
	}
	entry := body[start:]
	if end := strings.Index(entry, "}}"); end > 0 {
		entry = entry[:end]
	}
	for _, want := range []string{"BRAIN_AGENT_MODE=read", "BRAIN_AGENT_MODE=propose",
		"--approval none", "--approval required"} {
		if !strings.Contains(entry, want) {
			t.Errorf("the business-brain entry no longer shows %q, so following it "+
				"produces one capability doing both and an approval gate that is a fiction", want)
		}
	}
}

// A connection with no credential at all. Every service in the catalogue had a
// secret, so the env map was only ever created inside the `if secretKey != ""`
// branch and the loop after it always had a map to write into. The first
// service reached by a program and needing no key - a brain, which is Markdown
// on this machine - would have assigned into a nil map and taken the process
// down, on the one path nobody runs twice.
func TestACommandConnectionWithNoSecretDoesNotPanic(t *testing.T) {
	cap, problem := connectionFrom("brain-vela", "vela", wizConnection{
		Name: "Vela's brain", How: "command", Approval: "none",
		Fields:    []wizField{{Key: "BRAIN_AGENT_BUSINESS", Label: "code"}},
		Values:    map[string]string{"command": "brain-agent", "BRAIN_AGENT_BUSINESS": "Vela"},
		Env:       map[string]string{"BRAIN_AGENT_MODE": "read"},
		Knowledge: true,
	})
	if problem != "" {
		t.Fatalf("unexpected problem: %s", problem)
	}
	if cap.MCP == nil {
		t.Fatal("no server was built")
	}
	if cap.MCP.Env["BRAIN_AGENT_BUSINESS"] != "Vela" {
		t.Errorf("the business the person typed did not reach the server: %v", cap.MCP.Env)
	}
	if cap.MCP.Env["BRAIN_AGENT_MODE"] != "read" {
		t.Errorf("the mode the catalogue knew did not reach the server: %v", cap.MCP.Env)
	}
	if cap.Credential != "" {
		t.Errorf("a brain needs no credential, yet one was recorded: %q", cap.Credential)
	}
	// Scoping the prompt's precedence paragraph to a business is the whole
	// point of carrying this through; a brain that arrives without it is a
	// grant the agent is never told about.
	if cap.Knowledge != "vela" {
		t.Errorf("the capability does not say whose brain it is: %q", cap.Knowledge)
	}
}
