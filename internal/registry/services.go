package registry

import "strings"

// Services KnockBot already knows how to set up.
//
// The generic shape for a connection - is it a folder, an address, a program,
// or a person - is right for something nobody has met before. It is wrong for
// a service the app already handles end to end: asked "how is Telegram
// reached?", the helper invents an answer, and somebody is then asked to fill
// in a URL for something that needs a bot token and a group.
//
// So the services below are described once, here, in the shape they actually
// have: what a person supplies, where they supply it, and what it belongs to.
// The helper is given this list and told to name one rather than describe it,
// and anything it describes anyway is folded back onto the real thing before it
// reaches a screen.
//
// Expect this list to grow. Each new service is a few lines here, not a new
// path through the wizard.
type Service struct {
	// ID is what the helper names.
	ID string
	// Name and Summary are what a person reads.
	Name    string
	Summary string
	// Scope: "business" when one setup serves every agent in it, "agent" when
	// each agent needs its own.
	Scope string
	// Grants is the capability an agent is given when it uses this service.
	Grants string
	// Needs is the one thing a person supplies, in their words. Empty when
	// nothing is needed beyond what the business already has.
	Needs string
	// Where says where that happens, so nobody hunts for it.
	Where string
	// Says are the words that mean the helper was trying to describe this
	// service, whatever shape it used.
	Says []string
	// Knowledge marks a service that is a business brain: the owner's own
	// record of what is true about the business, rather than a system to read
	// data out of. A connection built from it carries Capability.Knowledge, and
	// that is what puts the precedence paragraph in an agent's prompt.
	Knowledge bool
	// Recipe is the connection this service actually is. Grants covers the
	// services KnockBot provides itself; a Recipe covers the ones that are a
	// real server with real credentials, so the catalogue can correct the
	// helper's guess instead of only deleting it.
	//
	// Without this, a service the app does not provide has nowhere to land: the
	// helper guesses "a server address", somebody is asked for a URL, and a note
	// underneath mentions an API token the address would never accept. That is
	// exactly what happened with ClickUp.
	Recipe *Recipe
}

// Recipe is the shape a known connection really has: how it is reached, what a
// person must supply, and where the credential ends up.
type Recipe struct {
	How     string   // command | http | folder
	Command string   // for How == "command"
	Args    []string //
	URL     string   // for How == "http"
	Header  string   // the header a URL server wants the credential in
	Prefix  string   // what goes before it, e.g. "Bearer "
	EnvKey  string   // the env var a command reads the credential from
	// Env are values the recipe already knows, which nobody should be typing:
	// the mode a server runs in, a fixed flag. They are not Fields, because a
	// Field is a question, and asking somebody which mode a capability's own
	// half runs in is how one capability ends up doing both.
	Env      map[string]string
	Approval Approval // what should happen before an agent uses it
	// Fields are asked in this order. Exactly one may be Secret.
	Fields []Field
}

// Field is one thing a person types. Secret ones are never shown to the helper
// and never stored in the registry.
type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Secret      bool   `json:"secret"`
	Placeholder string `json:"placeholder"`
	// Where it is found, in words, because "ClickUp API token" is not an
	// instruction and everybody hunts for it the first time.
	Where string `json:"where,omitempty"`
}

func Services() []Service {
	return []Service{{
		ID: "telegram", Name: "Telegram", Scope: "business", Grants: "telegram",
		Summary: "Talking to people in the business's Telegram group, each agent in its own topic.",
		Needs:   "one bot token for the whole business - never one per agent",
		Where:   "the business, once: Connect Telegram, then pair the group. Nothing to set up per agent.",
		Says: []string{"telegram", "bot token", "botfather", "telegram bot", "chat id",
			"message the group", "telegram group", "telegram api"},
	}, {
		ID: "web-search", Name: "Web search", Scope: "agent", Grants: "web-search",
		Summary: "Searching the web and reading the pages it finds.",
		Needs:   "nothing at all - it comes with the Claude subscription",
		Where:   "nowhere: grant it and it works. There is no key, no account and no API to sign up for.",
		Says: []string{"web search", "websearch", "search the web", "search engine",
			"google search", "bing", "brave search", "serpapi", "serp api", "tavily",
			"perplexity", "web fetch", "webfetch", "fetch a web page", "read a web page",
			"browse the web", "internet search", "online research", "search api"},
	}, {
		ID: "clickup", Name: "ClickUp", Scope: "business",
		Summary: "Finding and reading tasks, lists and comments in the ClickUp workspace.",
		Needs:   "one ClickUp personal API token, for the account the agent should act as",
		Where:   "ClickUp: your avatar, Settings, Apps, then Generate. It is not an app or an OAuth client - a personal token.",
		Says: []string{"clickup", "click up", "task manager", "project management",
			"task board", "clickup api", "clickup token", "clickup workspace"},
		Recipe: &Recipe{
			How: "command", Command: "python3",
			Args:     []string{"/home/ops/ClickUpAgent/mcp_server.py"},
			EnvKey:   "CLICKUP_API_KEY",
			Approval: ApprovalNone,
			Fields: []Field{{
				Key: "CLICKUP_API_KEY", Label: "ClickUp personal API token",
				Secret: true, Placeholder: "pk_...",
				Where: "ClickUp, your avatar, Settings, Apps, Generate. " +
					"Whoever owns it is who every change is attributed to.",
			}},
		},
	}, {
		// Not a service with a key, and that is the point: the brain is a folder
		// of Markdown on this machine, read by a local command with no network
		// and no credential. Listed here so the helper names it instead of
		// inventing a URL and a token for it - the ClickUp mistake, which is why
		// this catalogue exists.
		//
		// There is no single capability to grant, because a brain is two: one at
		// `none` that reads and one at `required` that proposes. Scope is
		// "business" because the business decides which brain, and every agent
		// in it reads the same one.
		ID: "business-brain", Name: "The business's brain", Scope: "business",
		Summary: "What the owner of this business says is true about it: its standing " +
			"rules, standards, prices and decisions. The source of truth, not a reference.",
		Needs: "nothing to buy. The business's code in the brain vault, e.g. Vela - " +
			"and the brain already installed on this machine",
		Where: "Two capabilities, because reading and proposing sit on opposite sides " +
			"of the approval gate:\n" +
			"  knockbot cap add --id brain-vela --kind connection --name \"Vela's brain\" \\\n" +
			"    --summary \"What Vela's owner says is true\" --approval none --projects vela \\\n" +
			"    --knowledge VelaTours \\\n" +
			"    --mcp-command /home/ops/brain/bin/brain-agent \\\n" +
			"    --mcp-env BRAIN_AGENT_BUSINESS=Vela --mcp-env BRAIN_AGENT_MODE=read\n" +
			"  the same again with --id brain-vela-propose --approval required " +
			"and BRAIN_AGENT_MODE=propose",
		Says: []string{"business brain", "second brain", "the brain", "brain vault",
			"source of truth", "business knowledge", "what the business knows",
			"standing context", "obsidian vault", "devon's brain"},
		Knowledge: true,
		// The reading half, which is what the wizard can safely build: no
		// credential, no network, `none` because looking something up in your
		// own record needs nobody's permission. The proposing half is the second
		// command in Where above, and it is deliberately not automatic - a write
		// capability that appears without somebody typing it is the one thing
		// this catalogue must not do.
		Recipe: &Recipe{
			How: "command", Command: "brain-agent",
			Env:      map[string]string{"BRAIN_AGENT_MODE": "read"},
			Approval: ApprovalNone,
			Fields: []Field{{
				Key: "BRAIN_AGENT_BUSINESS", Label: "The business's code in the brain",
				Placeholder: "Vela",
				Where: "The Code column of the Businesses table in the brain's " +
					"System/Schema.md. It is short and never changes.",
			}},
		},
	}}
}

// MatchService answers whether a proposal is really one of these, from whatever
// the helper wrote about it. Deliberately generous: a wrong match costs the
// right capability being granted, a miss costs somebody filling in a form for
// a service the app already runs.
func MatchService(parts ...string) *Service {
	// Ids arrive hyphenated ("web-search-api"), prose does not ("a web search
	// API"). One spelling to match against, so the catalogue can be written the
	// way a person would say it.
	hay := strings.ToLower(strings.Join(parts, " \n "))
	hay = strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(hay)
	for _, s := range Services() {
		for _, word := range s.Says {
			if strings.Contains(hay, word) {
				found := s
				return &found
			}
		}
	}
	return nil
}

// ServiceByID is the exact lookup, for a helper that named one properly.
func ServiceByID(id string) *Service {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, s := range Services() {
		if s.ID == id {
			found := s
			return &found
		}
	}
	return nil
}
