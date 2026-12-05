package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

func held(grants ...string) store.Agent {
	return store.Agent{ID: "scout", Name: "Scout", Project: "vela", Grants: grants}
}

// A grant that names nothing is a fault, not something to drop quietly.
//
// Overwatch 4.2, settled by Dale 2026-09-25: "A granted skill id that does not
// resolve at session build must stop the job before the agent is started, with the
// offending id in the failure reason - it must not be silently written into the prompt,
// must not be quietly dropped, and must not be downgraded to a prose warning."
//
// Summarise builds its lists from the usable capabilities and throws the blocked ones
// away, so an agent granted a skill that does not exist was told it had everything it
// asked for, minus one, and nothing anywhere said which.
func TestAGrantNamingNothingIsUnresolvable(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "real", Kind: KindSkill, Enabled: true},
	}}
	bad := r.Unresolvable(held("real", "ghost"))
	if len(bad) != 1 {
		t.Fatalf("unresolvable = %v, want just the one that names nothing", bad)
	}
	if !strings.Contains(bad[0], "ghost") {
		t.Errorf("the fault does not name the grant: %q", bad[0])
	}
}

// A capability somebody switched off is not unresolvable. The kill switch is a
// decision, and failing every job of every agent holding it would make turning one
// thing off unusable.
func TestASwitchedOffGrantIsNotAFault(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "gmail", Kind: KindConnection, Enabled: false},
	}}
	if bad := r.Unresolvable(held("gmail")); len(bad) != 0 {
		t.Errorf("a disabled capability was called unresolvable: %v", bad)
	}
}

// Nor is one scoped to another business. It is a misgrant, and Effective already says
// so where a person reads it, but the agent can still work.
func TestAGrantScopedElsewhereIsNotAFault(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "wordpress", Kind: KindConnection, Enabled: true, Projects: []string{"boxwood"}},
	}}
	if bad := r.Unresolvable(held("wordpress")); len(bad) != 0 {
		t.Errorf("a capability scoped elsewhere was called unresolvable: %v", bad)
	}
}

// A connection whose server is not there is unresolvable, and this is the case that
// actually happened.
//
// Overwatch 4.14: the Overseer's own server was moved into the repo and the launch path
// in the registry was never repointed, so the agent was handed a tool list with the
// grant missing from it and ran a whole step blind. A watcher that cannot see reports
// nothing, and silence from it is indistinguishable from all clear.
func TestAConnectionWhoseServerIsGoneIsUnresolvable(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "overseer-eyes", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Command: "/gone/mcp_server.py"}},
	}}
	bad := r.Unresolvable(held("overseer-eyes"))
	if len(bad) != 1 {
		t.Fatalf("unresolvable = %v, want the moved server", bad)
	}
	for _, must := range []string{"overseer-eyes", "/gone/mcp_server.py"} {
		if !strings.Contains(bad[0], must) {
			t.Errorf("the fault does not name %q: %q", must, bad[0])
		}
	}
}

// A server that is where it says it is passes.
func TestAConnectionWhoseServerIsThereIsFine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp_server.py")
	if err := os.WriteFile(path, []byte("#!/usr/bin/env python3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Registry{Capabilities: []Capability{
		{ID: "eyes", Kind: KindConnection, Enabled: true, MCP: &MCPServer{Command: path}},
	}}
	if bad := r.Unresolvable(held("eyes")); len(bad) != 0 {
		t.Errorf("a server that is there was called missing: %v", bad)
	}
}

// A command found on PATH rather than by absolute path is not a fault. `python3` is a
// perfectly good command and is not a file in the working directory.
func TestACommandOnThePathIsNotAFault(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "eyes", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Command: "sh", Args: []string{"-c", "true"}}},
	}}
	if bad := r.Unresolvable(held("eyes")); len(bad) != 0 {
		t.Errorf("a command on PATH was called missing: %v", bad)
	}
}

// An http server is not checked. Reaching out to it to find out would be a request
// made every time a step starts, to somebody else's machine.
func TestAnHTTPServerIsNotProbed(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "remote", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Type: "http", URL: "https://example.invalid/mcp"}},
	}}
	if bad := r.Unresolvable(held("remote")); len(bad) != 0 {
		t.Errorf("an http server was probed: %v", bad)
	}
}

// Nothing granted, nothing to report.
func TestNoGrantsNoFaults(t *testing.T) {
	r := &Registry{Capabilities: []Capability{{ID: "x", Kind: KindSkill, Enabled: true}}}
	if bad := r.Unresolvable(held()); len(bad) != 0 {
		t.Errorf("an agent with no grants had faults: %v", bad)
	}
}

// A server launched through an interpreter is checked by its script, not by the
// interpreter.
//
// This is the shape the case that prompted the check actually has: overseer-eyes is
// `python3` with the script in Args. The first version of missingServer stated Command
// only, so it confirmed python3 was on the path and never looked at the script - which
// means the very fault it was built for, a moved server, would have passed it.
//
// Found by reading the live registry on homeserver after shipping it.
func TestAScriptPassedToAnInterpreterIsChecked(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "overseer-eyes", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Command: "python3", Args: []string{"/gone/mcp_server.py"}}},
	}}
	bad := r.Unresolvable(held("overseer-eyes"))
	if len(bad) != 1 {
		t.Fatalf("unresolvable = %v, want the missing script", bad)
	}
	for _, must := range []string{"overseer-eyes", "/gone/mcp_server.py"} {
		if !strings.Contains(bad[0], must) {
			t.Errorf("the fault does not name %q: %q", must, bad[0])
		}
	}
}

// And one whose script is there passes, interpreter and all.
func TestAScriptThatIsThereIsFine(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "mcp_server.py")
	if err := os.WriteFile(script, []byte("#!/usr/bin/env python3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Registry{Capabilities: []Capability{
		{ID: "eyes", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Command: "python3", Args: []string{"-u", script}}},
	}}
	if bad := r.Unresolvable(held("eyes")); len(bad) != 0 {
		t.Errorf("a script that is there was called missing: %v", bad)
	}
}

// A flag that looks like a path is not a path. `--config=/etc/thing` and `-u` must not be
// stat'd, and a real argument that is a folder is not a missing file.
func TestOnlyArgumentsThatArePathsAreChecked(t *testing.T) {
	r := &Registry{Capabilities: []Capability{
		{ID: "eyes", Kind: KindConnection, Enabled: true,
			MCP: &MCPServer{Command: "npx", Args: []string{"-y", "@some/package", "--stdio"}}},
	}}
	if bad := r.Unresolvable(held("eyes")); len(bad) != 0 {
		t.Errorf("a package name or a flag was treated as a path: %v", bad)
	}
}
