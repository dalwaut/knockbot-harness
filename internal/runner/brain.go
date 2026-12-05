// Package runner takes a waiting task, runs it as a series of short steps, and
// writes the result back.
//
// The shape is forced by three separate constraints that all point the same way:
// a single long `claude -p` call stalls indefinitely; a subscription limit can
// land mid-job; and the machine reboots. So a job is never one long run - it is
// short steps, each committed to the job's working copy, and "resume" just means
// reading where it got to.
package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/usage"
)

// Result is what one step cost and said.
type Result struct {
	Output string
	Usage  usage.Entry
}

// Brain is how a step gets thought about. An interface so the runner can be
// tested without spending money or needing a network.
type Brain interface {
	// Step runs one step in dir with the given prompt. An error means the step
	// did not complete.
	Step(ctx context.Context, dir, prompt string) (Result, error)
}

// DefaultStepBudget is how long one step gets before it is killed.
//
// Exported because the agent has to be told the number. It used to be a literal
// here and an adjective in the prompt - "a couple of minutes, not an hour" - and
// three jobs in one day were killed mid-step having recorded nothing, each
// attempting in one step what had taken four. Work cannot be budgeted against an
// adjective.
const DefaultStepBudget = 5 * time.Minute

// StepBudget is how long this brain gives a step.
func (c Claude) StepBudget() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return DefaultStepBudget
}

// ErrStepTimeout is a step killed for running past its budget. Distinct because
// the response is different from any other failure: whatever it managed is on
// disk, and another step can carry on from there - where failing the job throws
// the run away and asks a person to start it again.
var ErrStepTimeout = errors.New("step timed out - the work needs to be smaller")

// ErrOutOfCredit is returned when the subscription limit is hit. It is a
// distinct error because the response is different from any other failure:
// park everything and wait, rather than retry or fail the job.
var ErrOutOfCredit = errors.New("subscription limit reached")

// Claude drives the real thing: `claude -p` as a subprocess.
type Claude struct {
	Bin     string        // default "claude"
	Timeout time.Duration // per step
	// Tools the agent may use. Deliberately narrow: file work inside its own
	// working copy. Claude's tool permissions are not the same thing as
	// KnockBot capabilities - the registry decides what an agent may reach in
	// the world; this decides what it can do to a folder.
	Tools []string
	// ReadDirs are extra folders the agent may read, beyond its working copy.
	// They come from the agent's granted connections, so what it can reach on
	// disk is decided by the registry like everything else - not by whoever
	// wrote the prompt.
	ReadDirs []string
	// MCPConfig is a file holding the servers this agent may reach. Written
	// per job and deleted after, because it contains resolved credentials.
	MCPConfig string
	// MCPServers are the server names whose tools the agent may call. Passing
	// the config is not enough: an MCP tool still needs allowing by name, and
	// without this the agent is handed a connection it is then refused.
	MCPServers []string
	// Schema, when set, constrains the answer to a JSON shape. Asking a model
	// for "only JSON" in the prompt is a request; this is the shape enforced,
	// and it is the difference between an answer that parses every time and
	// one that parses most times.
	Schema string
}

// DefaultTools: read and write files, nothing else. No Bash, no web. An agent
// that needs more gets it deliberately, not by default - there is no VM here.
var DefaultTools = []string{"Read", "Write", "Edit", "Glob", "Grep"}

// WithTools returns a copy that may also use these tools - what a granted
// capability adds on top of what every agent can do.
func (c Claude) WithTools(extra []string) Brain {
	tools := append([]string{}, DefaultTools...)
	if c.Tools != nil {
		tools = append([]string{}, c.Tools...)
	}
	for _, t := range extra {
		if !hasTool(tools, t) {
			tools = append(tools, t)
		}
	}
	c.Tools = tools
	return c
}

func hasTool(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// WithReadDirs returns a copy that may also read these folders.
func (c Claude) WithReadDirs(dirs []string) Brain {
	c.ReadDirs = dirs
	return c
}

// WithMCP returns a copy that may reach these servers.
func (c Claude) WithMCP(path string, servers []string) Brain {
	c.MCPConfig = path
	c.MCPServers = servers
	return c
}

// FindClaude locates the CLI without trusting PATH.
//
// A systemd user service started at boot inherits whatever PATH existed then,
// which on this fleet is before mise's shims are imported - so `claude` is
// found from a login shell and not found by the service, hours apart, with
// nothing changed. Resolve it once, explicitly, and say so at startup.
func FindClaude() (string, error) {
	if v := os.Getenv("KNOCKBOT_CLAUDE_BIN"); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		}
		return "", fmt.Errorf("KNOCKBOT_CLAUDE_BIN is set to %s, which is not there", v)
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local/share/mise/shims/claude"),
		filepath.Join(home, ".local/bin/claude"),
		filepath.Join(home, ".claude/local/claude"),
		"/usr/local/bin/claude",
		"/usr/bin/claude",
	} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("the claude CLI is not on PATH and not in the usual places — " +
		"set KNOCKBOT_CLAUDE_BIN to its full path")
}

// args is every flag a step runs with, built in one place so it can be read
// and tested without running claude.
func (c Claude) args(prompt string) []string {
	tools := c.Tools
	if tools == nil {
		tools = DefaultTools
	}
	// Allow the tools of every server this agent was granted. "mcp__<server>"
	// covers all of that server's tools; naming the config file without this
	// hands an agent a connection and then refuses every call on it, which is
	// exactly as useful as not granting it.
	for _, name := range c.MCPServers {
		tools = append(tools, "mcp__"+name)
	}
	// Without a permission mode, headless claude waits for an approval nobody
	// can give: the process sits there until killed, having done nothing and
	// said nothing. acceptEdits lets it write inside its own working copy,
	// which is the only place it can reach anyway.
	args := []string{
		"-p", prompt,
		"--permission-mode", "acceptEdits",
		"--allowedTools", strings.Join(tools, ","),
		// JSON so the run reports what it cost. The parser is tolerant: if the
		// shape changes, we lose the accounting, never the job.
		"--output-format", "json",
	}
	for _, d := range c.ReadDirs {
		args = append(args, "--add-dir", d)
	}
	if c.Schema != "" {
		args = append(args, "--json-schema", c.Schema)
	}
	// Whose settings a step runs under.
	//
	// On a workstation, the user's own Claude settings are the right ones: the
	// same login, the same machine, nothing surprising. On a shared box they
	// are not - homeserver's user settings add hooks that stop a run partway
	// through and plugins written for somebody else's work, and an agent would
	// behave differently there for reasons nobody watching the job can see.
	// KNOCKBOT_SETTING_SOURCES=project,local leaves the login alone and drops
	// the rest.
	if v := strings.TrimSpace(os.Getenv("KNOCKBOT_SETTING_SOURCES")); v != "" {
		args = append(args, "--setting-sources", v)
	}
	if c.MCPConfig != "" {
		// --strict-mcp-config is not optional here. Without it the agent also
		// loads whatever MCP servers the user has configured for themselves -
		// so a grant would decide nothing, and a broken personal server would
		// slow every agent call to a crawl.
		args = append(args, "--mcp-config", c.MCPConfig, "--strict-mcp-config")
	}
	return args
}

func (c Claude) Step(ctx context.Context, dir, prompt string) (Result, error) {
	bin := c.Bin
	if bin == "" {
		found, err := FindClaude()
		if err != nil {
			return Result{}, err
		}
		bin = found
	}
	timeout := c.Timeout
	if timeout == 0 {
		// A step is meant to be a couple of minutes. Five is generous; longer
		// than that and the step was too big, which is the thing to fix.
		timeout = DefaultStepBudget
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := c.args(prompt)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	out, err := cmd.Output()

	// Exit code first, parse second. A hard failure can still print to stderr
	// and return non-zero with empty or malformed stdout - trusting stdout
	// because we asked for a format is how a failure gets read as a result.
	if err != nil {
		var ee *exec.ExitError
		stderr := ""
		if errors.As(err, &ee) {
			stderr = string(ee.Stderr)
		}
		if isLimit(stderr) || isLimit(string(out)) {
			return Result{}, ErrOutOfCredit
		}
		if ctx.Err() != nil {
			return Result{}, ErrStepTimeout
		}
		return Result{}, errors.New(strings.TrimSpace(firstLine(stderr) + " " + err.Error()))
	}
	if isLimit(string(out)) {
		return Result{}, ErrOutOfCredit
	}
	return Result{Output: string(out), Usage: usage.ParseClaudeJSON(out)}, nil
}

// isLimit decides whether a failure was the subscription running out.
//
// Deliberately specific. An earlier version matched "429" and "quota" anywhere
// in the output - and the output is JSON full of numbers, so an ordinary token
// count could read as a limit and park every job. A false positive here stops
// all work, so the phrases have to be ones that only appear in a real message.
func isLimit(s string) bool {
	s = strings.ToLower(s)
	for _, marker := range []string{
		"usage limit",
		"rate limit",
		"limit reached",
		"limit exceeded",
		"out of credit",
		"insufficient credit",
		"quota exceeded",
		"too many requests",
		"upgrade to",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
