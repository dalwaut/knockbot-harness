package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/registry"
)

// The capability wizard is deliberately here and not in Telegram. Granting a
// capability is a decision and can be made from a phone; creating one means
// handling keys, tokens and certificates, and a chat is the wrong place to type
// a secret and the wrong place for it to live afterwards.

func ask(r *bufio.Reader, prompt, fallback string) string {
	if fallback != "" {
		fmt.Printf("%s [%s] ", prompt, fallback)
	} else {
		fmt.Printf("%s ", prompt)
	}
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return fallback
	}
	return line
}

// askSecret reads without echoing where the terminal allows it. A secret that
// scrolls up the screen is a secret in your shell's scrollback.
func askSecret(r *bufio.Reader, prompt string) string {
	fmt.Print(prompt + " ")
	restore := func() {}
	if stty, err := exec.LookPath("stty"); err == nil {
		cmd := exec.Command(stty, "-echo")
		cmd.Stdin = os.Stdin
		if cmd.Run() == nil {
			restore = func() {
				c := exec.Command(stty, "echo")
				c.Stdin = os.Stdin
				_ = c.Run()
				fmt.Println()
			}
		}
	}
	line, _ := r.ReadString('\n')
	restore()
	return strings.TrimSpace(line)
}

func (a *app) capAdd(args []string) {
	// The non-interactive form still works, for scripts and for repeatability.
	if flagValue(args, "--id") != "" {
		a.capAddFlags(args)
		return
	}
	r := bufio.NewReader(os.Stdin)

	fmt.Println("A capability is something an agent may use.")
	fmt.Println("  skill       something it knows how to do")
	fmt.Println("  connection  something it can reach — a service, or a folder")
	kind := ask(r, "\nWhich?", "connection")
	if kind != "skill" && kind != "connection" {
		die(fmt.Errorf("kind must be skill or connection"))
	}

	id := ask(r, "Short id, one word (gmail, vault-notes, draft-post):", "")
	if id == "" {
		die(fmt.Errorf("an id is required"))
	}
	if a.reg.Find(id) != nil {
		die(fmt.Errorf("%s already exists — edit it with: knockbot cap show %s", id, id))
	}
	name := ask(r, "Name, as a person would say it:", id)
	summary := ask(r, "What is it, in one line?", "")

	fmt.Println("\nWhen an agent uses this, what should happen?")
	fmt.Println("  none      it just does it")
	fmt.Println("  required  it stops and asks you, every time")
	fmt.Println("  never     you do it, always — passwords, 2FA, card details")
	approval := ask(r, "Approval:", "required")

	cap := registry.Capability{
		ID: id, Kind: registry.Kind(kind), Name: name, Summary: summary,
		Approval: registry.Approval(approval),
		Projects: splitList(ask(r, "Only for certain businesses? comma separated, blank for all:", "")),
	}

	if kind == "connection" {
		a.askDelivery(r, &cap)
	}

	die(a.reg.Add(cap))
	fmt.Printf("\n%s added. Nobody can use it until it is granted:\n", id)
	fmt.Printf("  knockbot cap grant <agent> %s\n", id)
	if cap.MCP != nil {
		fmt.Printf("  knockbot cap test %s\n", id)
	}
}

// askDelivery is the part that matters: how the agent actually reaches it.
// Without an answer here a granted connection is a note on a form.
func (a *app) askDelivery(r *bufio.Reader, cap *registry.Capability) {
	fmt.Println("\nHow does an agent reach it?")
	fmt.Println("  folder  a directory it may read")
	fmt.Println("  mcp     a local MCP server it runs")
	fmt.Println("  url     a remote MCP server")
	fmt.Println("  none    nothing yet — a placeholder")
	switch ask(r, "Delivery:", "mcp") {
	case "folder":
		path := ask(r, "Which folder?", "")
		cap.Credential = "dir:" + path
		return
	case "none":
		return
	case "mcp":
		cmdline := ask(r, "Command to run it (e.g. npx -y @modelcontextprotocol/server-gmail):", "")
		fields := strings.Fields(cmdline)
		if len(fields) == 0 {
			die(fmt.Errorf("a command is required"))
		}
		cap.MCP = &registry.MCPServer{Command: fields[0], Args: fields[1:]}
		if envName := ask(r, "Environment variable it reads the credential from (blank if none):", ""); envName != "" {
			cap.MCP.Env = map[string]string{envName: "{credential}"}
			a.askCredential(r, cap)
		}
	case "url":
		url := ask(r, "URL:", "")
		cap.MCP = &registry.MCPServer{Type: "http", URL: url}
		if header := ask(r, "Header the credential goes in [Authorization]:", "Authorization"); header != "" {
			prefix := ask(r, "Prefix [Bearer ]:", "Bearer ")
			cap.MCP.Headers = map[string]string{header: prefix + "{credential}"}
			a.askCredential(r, cap)
		}
	}
}

// askCredential records WHERE the secret lives, and offers to put it there.
// The registry only ever holds the location.
func (a *app) askCredential(r *bufio.Reader, cap *registry.Capability) {
	fmt.Println("\nWhere does the secret live? KnockBot stores the location, never the value.")
	fmt.Println("  pass    your password store")
	fmt.Println("  file    a file readable only by you")
	fmt.Println("  env     an environment variable")
	switch ask(r, "Store:", "file") {
	case "pass":
		entry := ask(r, "pass entry:", "knockbot/"+cap.ID)
		cap.Credential = "pass:" + entry
		fmt.Printf("\nPut it there with:  pass insert %s\n", entry)
	case "env":
		name := ask(r, "Variable name:", strings.ToUpper(strings.ReplaceAll(cap.ID, "-", "_"))+"_TOKEN")
		cap.Credential = "env:" + name
		fmt.Printf("\nSet it in %s and restart: knockbot restart\n",
			filepath.Join(a.confDir(), "knockbot.env"))
	default:
		path := filepath.Join(a.confDir(), "secrets", cap.ID)
		cap.Credential = "file:" + path
		if secret := askSecret(r, "Paste the secret (or press enter to add it later):"); secret != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				die(err)
			}
			if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
				die(err)
			}
			fmt.Printf("Saved to %s (readable only by you).\n", path)
		} else {
			fmt.Printf("\nWrite it to %s when you have it.\n", path)
		}
	}
}

func (a *app) capAddFlags(args []string) {
	cap := registry.Capability{
		ID:         flagValue(args, "--id"),
		Kind:       registry.Kind(flagValue(args, "--kind")),
		Name:       flagValue(args, "--name"),
		Summary:    flagValue(args, "--summary"),
		Approval:   registry.Approval(orElse(flagValue(args, "--approval"), "required")),
		Credential: flagValue(args, "--credential"),
		Projects:   splitList(flagValue(args, "--projects")),
		Knowledge:  flagValue(args, "--knowledge"),
	}
	// A local MCP server, from flags. The interactive wizard could already set
	// one up and this form could not, so anything with a server had to be
	// clicked through by hand - which is the opposite of what the flag form is
	// for, and means the one kind of capability worth scripting was the one
	// kind you could not.
	if cmd := flagValue(args, "--mcp-command"); cmd != "" {
		cap.MCP = &registry.MCPServer{
			Command: cmd,
			Args:    repeatedFlag(args, "--mcp-arg"),
			Env:     envPairs(repeatedFlag(args, "--mcp-env")),
		}
	}
	die(a.reg.Add(cap))
	fmt.Printf("added %s (%s); nobody is granted it yet\n", cap.ID, cap.Kind)
	if cap.Knowledge != "" {
		fmt.Printf("  it carries %s's business brain, so an agent granted it is told\n", cap.Knowledge)
		fmt.Printf("  that brain is the source of truth for the business\n")
	}
}

// repeatedFlag collects every occurrence, so `--mcp-arg a --mcp-arg b` is two
// arguments rather than the last one winning.
func repeatedFlag(args []string, flag string) []string {
	var out []string
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			out = append(out, args[i+1])
		}
	}
	return out
}

// envPairs turns K=V into a map. A pair with no `=` is a typo worth stopping
// for: silently dropping it ships a server missing the variable that scopes it,
// and the failure then looks like a permissions problem.
func envPairs(pairs []string) map[string]string {
	if len(pairs) == 0 {
		return nil
	}
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || k == "" {
			die(fmt.Errorf("--mcp-env %q is not KEY=VALUE", p))
		}
		out[k] = v
	}
	return out
}

// capTest says whether a capability would actually work, which a grant alone
// never tells you.
func (a *app) capTest(id string) {
	if id == "" {
		die(fmt.Errorf("usage: knockbot cap test ID"))
	}
	c := a.reg.Find(id)
	if c == nil {
		die(fmt.Errorf("no capability %q", id))
	}
	fmt.Printf("%s (%s)\n", c.ID, c.Kind)

	if c.Credential != "" {
		secret := registry.ResolveSecret(c.Credential)
		switch {
		case strings.HasPrefix(c.Credential, "dir:"):
			path := expandTilde(strings.TrimPrefix(c.Credential, "dir:"))
			if under, _, perBusiness := strings.Cut(path, registry.BusinessPlaceholder); perBusiness {
				if fi, err := os.Stat(under); err == nil && fi.IsDir() {
					fmt.Printf("  folder   %s — one per business, under %s\n", path, under)
				} else {
					fmt.Printf("  folder   %s — NOT THERE\n", under)
				}
			} else if fi, err := os.Stat(path); err == nil && fi.IsDir() {
				fmt.Printf("  folder   %s — exists\n", path)
			} else {
				fmt.Printf("  folder   %s — NOT THERE\n", path)
			}
		case secret != "":
			fmt.Printf("  secret   %s — resolves (%s)\n", c.Credential, registry.Redact(secret))
		default:
			fmt.Printf("  secret   %s — DOES NOT RESOLVE\n", c.Credential)
		}
	}

	if c.MCP == nil {
		if c.Kind == registry.KindConnection && !strings.HasPrefix(c.Credential, "dir:") {
			fmt.Println("  reach    nothing — this connection has no server, so granting")
			fmt.Println("           it gives an agent nothing it can act on")
		}
		return
	}
	if c.MCP.URL != "" {
		fmt.Printf("  reach    %s\n", c.MCP.URL)
		return
	}
	if _, err := exec.LookPath(c.MCP.Command); err != nil {
		fmt.Printf("  reach    %s — NOT INSTALLED\n", c.MCP.Command)
		return
	}
	fmt.Printf("  reach    %s %s\n", c.MCP.Command, strings.Join(c.MCP.Args, " "))
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func orElse(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func expandTilde(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return h + p[1:]
		}
	}
	return p
}

// reset clears the example data. The seeds exist so an empty install shows the
// shape of the thing; they are not real, and leaving them in place is how you
// end up granting an agent a connection that reaches nothing.
func (a *app) reset(args []string) {
	pos := positional(args)
	what := "all"
	if len(pos) > 0 {
		what = pos[0]
	}
	if !has(args, "--yes") {
		fmt.Printf("This clears the example %s. Re-run with --yes to do it.\n", what)
		return
	}
	switch what {
	case "agents", "all":
		snap := a.store.Snapshot()
		n := len(snap.Agents)
		snap.Agents = nil
		die(a.store.ReplaceAgents(snap.Agents))
		fmt.Printf("removed %d agent(s)\n", n)
		if what == "agents" {
			return
		}
		fallthrough
	case "capabilities", "caps":
		n := len(a.reg.Capabilities)
		a.reg.Capabilities = nil
		die(a.reg.Save())
		fmt.Printf("removed %d capabilit(ies)\n", n)
	default:
		die(fmt.Errorf("reset what? agents, capabilities, or all"))
	}
	fmt.Println("\nJobs and workspaces are untouched. Start again with:")
	fmt.Println("  knockbot cap add        build a real capability")
	fmt.Println("  knockbot agent add ...  or /newagent in Telegram")
}

// capSecret sets or replaces the secret behind a capability. Rotating is
// routine, so it gets a command rather than a shell redirect - a token echoed
// into a terminal lives in scrollback and shell history afterwards.
func (a *app) capSecret(id string) {
	c := a.reg.Find(id)
	if c == nil {
		die(fmt.Errorf("no capability %q", id))
	}
	if c.Credential == "" {
		die(fmt.Errorf("%s has no credential location. Set one with: knockbot cap add", id))
	}
	scheme, rest, _ := strings.Cut(c.Credential, ":")
	rest = strings.TrimSpace(rest)

	switch scheme {
	case "file":
		path := expandTilde(rest)
		fmt.Printf("%s — %s\n", id, path)
		secret := askSecret(bufio.NewReader(os.Stdin), "Paste the new secret:")
		if secret == "" {
			die(fmt.Errorf("nothing pasted; left alone"))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			die(err)
		}
		if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
			die(err)
		}
		fmt.Printf("Saved (%s).\n", registry.Redact(secret))
	case "pass":
		fmt.Printf("%s reads from your password store. Change it there:\n\n    pass edit %s\n", id, rest)
		return
	case "env":
		fmt.Printf("%s reads the environment variable %s. Change it in\n    %s\nthen: knockbot restart\n",
			id, rest, filepath.Join(a.confDir(), "knockbot.env"))
		return
	default:
		die(fmt.Errorf("%s is not a secret (%s)", id, c.Credential))
	}

	a.capTest(id)

	// A job already running holds the old value: the config is written once per
	// step, with the credential resolved at that moment.
	for _, t := range a.store.Snapshot().Tasks {
		if t.Status == "running" {
			fmt.Printf("\nNote: %s is running and its current step still holds the old\n", t.ID)
			fmt.Println("secret. It picks up the new one on its next step.")
			break
		}
	}
}
