package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/oauth"
	"github.com/dalwaut/knockbot-harness/internal/registry"
)

func (a *app) cap(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		pos = []string{"list"}
	}
	switch pos[0] {
	case "list":
		a.capList(rest(pos))
	case "on", "off":
		need(pos, 2, "knockbot cap on|off ID")
		die(a.reg.SetEnabled(pos[1], pos[0] == "on"))
		if pos[0] == "on" {
			fmt.Printf("%s enabled\n", pos[1])
		} else {
			fmt.Printf("%s DISABLED for every agent\n", pos[1])
		}
	case "grant", "revoke":
		need(pos, 3, "knockbot cap grant|revoke AGENT ID")
		a.capGrant(pos[0], pos[1], pos[2])
	case "effective":
		need(pos, 2, "knockbot cap effective AGENT")
		a.capEffective(pos[1])
	case "add":
		a.capAdd(args)
	case "approval":
		if len(pos) < 3 {
			die(fmt.Errorf("usage: knockbot cap approval ID none|required|never\n" +
				"  none      the agent just does it\n" +
				"  required  it stops and asks you, every time\n" +
				"  never     you do it, always"))
		}
		die(a.reg.SetApproval(pos[1], registry.Approval(pos[2])))
		fmt.Printf("%s: %s\n", pos[1], pos[2])
	case "where", "point":
		// Where a connection reaches, changed without opening the registry file
		// in an editor. It exists because moving KnockBot to another machine
		// moves the folders with it - and hand-editing JSON that the service is
		// also writing is how a move ends with a file nothing can read.
		if len(pos) < 3 {
			die(fmt.Errorf("usage: knockbot cap where ID CREDENTIAL\n" +
				"  dir:/path/to/folder        a folder an agent may read and write\n" +
				"  file:/path/to/secret       where a key is kept (never the key)\n" +
				"  remote:user@host:/path     a folder on another machine\n" +
				"  env:NAME | pass:entry      where a key is kept"))
		}
		a.capWhere(pos[1], pos[2])
	case "scope":
		// Which businesses a capability belongs to, changed without opening the
		// registry file in an editor. Same reason `where` exists: hand-editing JSON
		// the service is also writing is how it ends up unreadable.
		//
		// It is not only tidiness. A capability every business holds is a person's
		// to change and not one agent's, so a skill written for one business and
		// marked as belonging to all of them is a skill its own agent cannot
		// perfect the how-to for.
		if len(pos) < 3 {
			die(fmt.Errorf(`usage: knockbot cap scope ID BUSINESS[,BUSINESS...]
       knockbot cap scope ID --every     belongs to every business

  knockbot cap scope research-market boxwood

An agent outside the scope keeps the grant and is blocked on it, so this says who
it takes it from before it does anything.`))
		}
		a.capScope(pos[1], pos[2])
	case "secret", "rotate":
		need(pos, 2, "knockbot cap secret ID")
		a.capSecret(pos[1])
	case "test":
		need(pos, 2, "knockbot cap test ID")
		a.capTest(pos[1])
	case "credentials":
		need(pos, 2, "knockbot cap credentials AGENT")
		a.capCredentials(pos[1], has(args, "--check"))
	default:
		die(fmt.Errorf("unknown: knockbot cap %s", pos[0]))
	}
}

func (a *app) capList(filter []string) {
	granted := map[string][]string{}
	for _, ag := range a.store.Snapshot().Agents {
		for _, id := range ag.Grants {
			granted[id] = append(granted[id], ag.ID)
		}
	}
	fmt.Printf("%-24s %-11s %-4s %-9s %-8s %s\n", "ID", "KIND", "ON", "APPROVAL", "REACH", "AGENTS")
	fmt.Println(strings.Repeat("-", 82))
	unreachable := 0
	for _, c := range a.reg.Sorted() {
		if len(filter) > 0 && string(c.Kind) != filter[0] {
			continue
		}
		who := "-"
		if xs := granted[c.ID]; len(xs) > 0 {
			who = strings.Join(xs, ",")
		}
		// Whether it can actually do anything is the column that matters. A
		// connection with no way to reach anything is a note on a form, and
		// granting it tells an agent nothing.
		reach := "-"
		if c.Kind == registry.KindConnection {
			switch {
			case c.MCP != nil:
				reach = "server"
			case strings.HasPrefix(c.Credential, "dir:"):
				reach = "folder"
			default:
				reach = "NONE"
				unreachable++
			}
		}
		fmt.Printf("%-24s %-11s %-4s %-9s %-8s %s\n", c.ID, c.Kind,
			pick(c.Enabled, "yes", "NO"), c.Approval, reach, who)
	}
	if unreachable > 0 {
		fmt.Printf("\n%d connection(s) reach NONE: granted, they give an agent nothing.\n", unreachable)
		fmt.Println("Give them a server with: knockbot cap add   (or remove them)")
	}
}

func (a *app) capGrant(action, agentID, capID string) {
	// Load, modify, save through the raw state file: grants live on the agent.
	snap := a.store.Snapshot()
	found := false
	for i := range snap.Agents {
		if snap.Agents[i].ID != agentID {
			continue
		}
		found = true
		g := snap.Agents[i].Grants
		if action == "grant" {
			if a.reg.Find(capID) == nil {
				die(fmt.Errorf("no capability %q - add it first", capID))
			}
			for _, x := range g {
				if x == capID {
					fmt.Printf("%s already had %s\n", agentID, capID)
					return
				}
			}
			snap.Agents[i].Grants = append(g, capID)
		} else {
			out := g[:0]
			had := false
			for _, x := range g {
				if x == capID {
					had = true
					continue
				}
				out = append(out, x)
			}
			if !had {
				fmt.Printf("%s did not have %s\n", agentID, capID)
				return
			}
			snap.Agents[i].Grants = out
		}
	}
	if !found {
		die(fmt.Errorf("no agent %q", agentID))
	}
	die(a.store.ReplaceAgents(snap.Agents))
	if action == "grant" {
		fmt.Printf("%s granted %s\n", agentID, capID)
	} else {
		fmt.Printf("%s no longer has %s\n", agentID, capID)
	}
}

func (a *app) capEffective(agentID string) {
	ag, ok := a.store.Agent(agentID)
	if !ok {
		die(fmt.Errorf("no agent %q", agentID))
	}
	usable, blocked := a.reg.Effective(ag)
	fmt.Printf("%s (%s) - project %s\n\ncan use:\n", ag.Name, ag.ID, dashOr(ag.Project))
	if len(usable) == 0 {
		fmt.Println("  nothing")
	}
	for _, c := range usable {
		note := ""
		switch c.Approval {
		case registry.ApprovalRequired:
			note = "  [needs approval]"
		case registry.ApprovalNever:
			note = "  [human only]"
		}
		fmt.Printf("  %-11s %s%s\n", c.Kind, c.ID, note)
	}
	if len(blocked) > 0 {
		fmt.Println("\ngranted but unavailable:")
		for _, b := range blocked {
			fmt.Printf("  %s - %s\n", b.ID, b.Reason)
		}
	}
}

func (a *app) capCredentials(agentID string, check bool) {
	ag, ok := a.store.Agent(agentID)
	if !ok {
		die(fmt.Errorf("no agent %q", agentID))
	}
	creds := a.reg.CredentialsFor(ag)
	fmt.Printf("%s (%s) may use %d credential(s):\n\n", ag.Name, ag.ID, len(creds))
	if len(creds) == 0 {
		fmt.Println("  none")
	}
	for id, loc := range creds {
		line := fmt.Sprintf("  %-16s %s", id, loc)
		if check {
			line += "   -> " + registry.Redact(registry.ResolveSecret(loc))
		}
		fmt.Println(line)
	}
	fmt.Println("\nLocations only. The value is fetched at the moment it is used,")
	fmt.Println("and never written down.")
}

func (a *app) mintClient(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		die(fmt.Errorf("usage: knockbot mint-client NAME [--url URL]"))
	}
	base := flagValue(args, "--url")
	if base == "" {
		base = "http://127.0.0.1:8787"
	}
	base = strings.TrimSuffix(base, "/")

	oa, err := oauth.Open(a.layout.OAuthFile(), os.Getenv("KNOCKBOT_APPROVE_SECRET"), nil)
	die(err)
	c := oa.Mint(pos[0], []string{
		"https://chatgpt.com/connector_platform_oauth_redirect",
		"https://chatgpt.com/aip/callback",
	}, "client_secret_post")

	fmt.Printf(`Connector details for %q

  MCP / server URL     %s/mcp
  Authentication       OAuth

Advanced OAuth settings, only if the form insists:

  Client ID            %s
  Client Secret        %s
  Authorization URL    %s/authorize
  Token URL            %s/token
  Scope                knockbot offline_access
  PKCE                 S256

Try WITHOUT the advanced settings first - the server publishes discovery and
accepts self-registration, so most clients need only the URL.
`, pos[0], base, c.ClientID, c.ClientSecret, base, base)
}

func rest(xs []string) []string {
	if len(xs) < 2 {
		return nil
	}
	return xs[1:]
}

func need(pos []string, n int, usage string) {
	if len(pos) < n {
		die(fmt.Errorf("usage: %s", usage))
	}
}

func dashOr(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// agentPause stops one agent without touching the others.
func (a *app) agentPause(id string, paused bool) {
	if _, ok := a.store.Agent(id); !ok {
		die(fmt.Errorf("no agent %q", id))
	}
	die(a.store.PauseAgent(id, paused))
	if paused {
		fmt.Printf("%s paused. Its running job is parked; the others carry on.\n", id)
		return
	}
	fmt.Printf("%s is working again.\n", id)
}

// agentAdd creates an agent. Three fields, the same three GrokBot asks for -
// and the limits live in --operates, not in a settings screen, because an
// orchestrator that can read them will honour them.
func (a *app) agentAdd(args []string) {
	pos := positional(args)
	if len(pos) < 2 {
		die(fmt.Errorf(`usage: knockbot agent add ID "one main job" --operates "how it works" [--project NAME]`))
	}
	id := pos[0]
	if _, exists := a.store.Agent(id); exists {
		die(fmt.Errorf("agent %q already exists", id))
	}
	operates := flagValue(args, "--operates")
	if operates == "" {
		die(fmt.Errorf(`--operates is required: say how it works and what it must not do`))
	}
	snap := a.store.Snapshot()
	snap.Agents = append(snap.Agents, a.newAgent(id, flagValue(args, "--name"),
		strings.Join(pos[1:], " "), operates, flagValue(args, "--project")))
	die(a.store.ReplaceAgents(snap.Agents))
	fmt.Printf("%s created. It has no skills or connections yet:\n", id)
	fmt.Printf("  knockbot cap grant %s <capability>\n", id)
}

// capWhere re-points one connection. It says what it changed, because a move is
// a long list of small edits and the one you mistyped is the one you will not
// notice until an agent fails a step.
func (a *app) capWhere(id, credential string) {
	c := a.reg.Find(id)
	if c == nil {
		die(fmt.Errorf("no capability %q", id))
	}
	scheme, rest, ok := strings.Cut(credential, ":")
	if !ok || rest == "" {
		die(fmt.Errorf("a credential says where something is: dir:… file:… remote:… env:… pass:…"))
	}
	switch scheme {
	case "dir", "file", "remote", "env", "pass":
	default:
		die(fmt.Errorf("%q is not a kind of place KnockBot knows", scheme))
	}
	// A local folder or file that is not there is almost always a typo in a
	// path, and an agent discovering it mid-job cannot tell you that.
	if scheme == "dir" || scheme == "file" {
		// A per-business folder is checked by the folder they all live in.
		checked, _, _ := strings.Cut(rest, registry.BusinessPlaceholder)
		if _, err := os.Stat(expandHome(checked)); err != nil {
			fmt.Printf("!!! %s is not there on this machine - set it anyway? [y/N] ", rest)
			var yes string
			_, _ = fmt.Scanln(&yes)
			if !strings.HasPrefix(strings.ToLower(yes), "y") {
				die(fmt.Errorf("left as it was: %s", c.Credential))
			}
		}
	}
	was := c.Credential
	next := *c
	next.Credential = credential
	die(a.reg.Replace(next, c.Enabled))
	fmt.Printf("%s\n  was  %s\n  now  %s\n", id, firstNonEmpty(was, "(nothing)"), credential)
}

// expandHome is the same "~/" rule the runner uses, so what you type here and
// what an agent is given mean the same thing.
func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return h + p[1:]
		}
	}
	return p
}

// capScope narrows or widens which businesses a capability belongs to, and says what the
// change does to anybody currently holding it.
func (a *app) capScope(id, spec string) {
	if a.reg.Find(id) == nil {
		die(fmt.Errorf("no capability %q. `knockbot cap list` shows them", id))
	}
	var want []string
	if spec != "--every" && spec != "-" {
		want = strings.Split(spec, ",")
	}

	// Every named business has to exist. A scope naming a business that does not is a
	// scope matching nobody, which blocks every agent while looking deliberate.
	for _, p := range want {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if a.businessNamed(p) == nil {
			die(fmt.Errorf("no business %q. `knockbot business list` shows them", p))
		}
	}

	// Said before it is done, not after.
	lose := a.reg.WouldLose(id, want, a.store.Snapshot().Agents)
	die(a.reg.SetScope(id, want))

	c := a.reg.Find(id)
	if len(c.Projects) == 0 {
		fmt.Printf("%s now belongs to every business.\n", id)
		fmt.Println("  Nobody can change its how-to from a chat: a shared capability is yours to edit.")
		return
	}
	fmt.Printf("%s now belongs to %s.\n", id, strings.Join(c.Projects, ", "))
	fmt.Println("  Its agents there can perfect its how-to from a chat.")
	for _, who := range lose {
		fmt.Printf("  %s still holds it and is now blocked on it: revoke it or widen the scope.\n", who)
	}
}
