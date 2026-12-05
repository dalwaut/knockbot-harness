package runner

import "testing"

// A false positive here parks every job, so the phrases must be ones that only
// appear in a real limit message - not numbers that show up in ordinary JSON.
func TestIsLimitDoesNotFireOnOrdinaryOutput(t *testing.T) {
	for _, ok := range []string{
		`{"usage":{"input_tokens":429,"output_tokens":1200}}`,
		`{"total_cost_usd":0.429,"duration_api_ms":42900}`,
		`Wrote summary.md with a quota calculation for the client.`,
		`the rate of returns was limited last quarter`,
		``,
	} {
		if isLimit(ok) {
			t.Errorf("ordinary output read as a limit: %q", ok)
		}
	}
	for _, limited := range []string{
		`You've reached your usage limit`,
		`Error: rate limit exceeded, please retry later`,
		`Your included limit has been reached. Upgrade to Pro+`,
		`quota exceeded`,
	} {
		if !isLimit(limited) {
			t.Errorf("a real limit was missed: %q", limited)
		}
	}
}

// Folders an agent may read come from its granted connections, so what it can
// reach on disk is decided by the registry - not by whoever wrote the prompt.
func TestReadDirsBecomeAddDirFlags(t *testing.T) {
	c := Claude{}
	scoped, ok := any(c).(interface{ WithReadDirs([]string) Brain })
	if !ok {
		t.Fatal("Claude no longer supports scoped read dirs")
	}
	b := scoped.WithReadDirs([]string{"/tmp/notes"})
	if got := b.(Claude).ReadDirs; len(got) != 1 || got[0] != "/tmp/notes" {
		t.Errorf("read dirs not carried: %v", got)
	}
	// The original must be untouched: one agent's grant is not another's.
	if len(c.ReadDirs) != 0 {
		t.Error("scoping leaked back into the shared brain")
	}
}

// Passing an MCP config is not enough: an MCP tool still has to be allowed by
// name. Without this the agent is handed a connection and then refused every
// call on it - which is exactly as useful as not granting it.
func TestGrantedServersAreAllowedByName(t *testing.T) {
	c := Claude{}
	scoped, ok := any(c).(interface {
		WithMCP(string, []string) Brain
	})
	if !ok {
		t.Fatal("Claude no longer takes server names")
	}
	got := scoped.WithMCP("/tmp/mcp.json", []string{"bb-supabase"}).(Claude)
	if got.MCPConfig != "/tmp/mcp.json" {
		t.Errorf("config path lost: %q", got.MCPConfig)
	}
	if len(got.MCPServers) != 1 || got.MCPServers[0] != "bb-supabase" {
		t.Errorf("server names lost: %v", got.MCPServers)
	}
	if len(c.MCPServers) != 0 {
		t.Error("scoping leaked back into the shared brain")
	}
}

// On a machine shared with other services - homeserver - the user's Claude
// settings are somebody else's: hooks that stop a run partway through, plugins
// for other work. A step must be able to leave them out without losing the
// login.
func TestSettingSourcesAreOnlyPassedWhenAskedFor(t *testing.T) {
	c := Claude{}

	// Pin the variable this test is about, both ways round. args() reads it
	// from the process environment, and the service sets it for every step -
	// so inside a KnockBot job the "never set" case below inherited
	// project,local from the parent and this test failed on code that was
	// correct. It passed in a shell, which is where it was written, and the
	// red only appeared where the suite actually runs. A test that reads the
	// ambient environment reports on the shell that launched it, not on the
	// code.
	t.Setenv("KNOCKBOT_SETTING_SOURCES", "")
	if has(c.args("go"), "--setting-sources") {
		t.Error("a step that set no setting sources still asked for them")
	}

	t.Setenv("KNOCKBOT_SETTING_SOURCES", "project,local")
	args := c.args("go")
	i := index(args, "--setting-sources")
	if i < 0 || i+1 >= len(args) || args[i+1] != "project,local" {
		t.Errorf("--setting-sources not passed through: %v", args)
	}
	// The things that make a step a step are still there.
	for _, want := range []string{"--permission-mode", "--output-format", "--allowedTools"} {
		if !has(args, want) {
			t.Errorf("%s went missing: %v", want, args)
		}
	}
}

func has(list []string, want string) bool { return index(list, want) >= 0 }

func index(list []string, want string) int {
	for i, v := range list {
		if v == want {
			return i
		}
	}
	return -1
}
