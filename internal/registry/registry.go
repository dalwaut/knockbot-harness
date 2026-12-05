// Package registry is the one list of skills and connections, granted per agent.
//
// Two switches decide whether an agent can use a capability, and both must be
// on: the global Enabled flag (the kill switch) and the agent's grant. A third
// rule scopes a capability to particular businesses.
//
//	effective = Enabled AND granted AND (no Projects, or the agent's project is in it)
//
// That is the whole model: a table and a join. It is also where credential
// scoping and approval boundaries live, which is why it exists before there are
// agents to retrofit.
package registry

import (
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

type Kind string

const (
	KindSkill      Kind = "skill"
	KindConnection Kind = "connection"
)

// Approval says what has to happen before an agent may use this.
type Approval string

const (
	// ApprovalNone - the agent just does it.
	ApprovalNone Approval = "none"
	// ApprovalRequired - stops at the approval gate every time.
	ApprovalRequired Approval = "required"
	// ApprovalNever - a human does this, always. Passwords, 2FA, CAPTCHAs.
	// Not bypassable by any grant.
	ApprovalNever Approval = "never"
)

// MCPServer is how a connection actually reaches a service. Without one, a
// granted connection is a note on a form: "gmail" tells an agent nothing and
// gives it nothing.
//
// Either a local command, or a URL - the same two shapes Claude Code takes.
type MCPServer struct {
	Type    string            `json:"type,omitempty"` // stdio (default) or http
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Needs reports whether this server expects a credential substituted in.
func (m *MCPServer) Needs() bool {
	if m == nil {
		return false
	}
	for _, v := range m.Env {
		if strings.Contains(v, "{credential}") {
			return true
		}
	}
	for _, v := range m.Headers {
		if strings.Contains(v, "{credential}") {
			return true
		}
	}
	return false
}

// Resolved returns a copy with {credential} replaced by the real secret, read
// at the moment of use. The secret is never stored in the registry and never
// written back.
func (m *MCPServer) Resolved(secret string) MCPServer {
	out := *m
	sub := func(in map[string]string) map[string]string {
		if in == nil {
			return nil
		}
		o := make(map[string]string, len(in))
		for k, v := range in {
			o[k] = strings.ReplaceAll(v, "{credential}", secret)
		}
		return o
	}
	out.Env = sub(m.Env)
	out.Headers = sub(m.Headers)
	return out
}

type Capability struct {
	ID       string   `json:"id"`
	Kind     Kind     `json:"kind"`
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Enabled  bool     `json:"enabled"`
	Approval Approval `json:"approval"`
	// Credential records WHERE a credential lives, never the value.
	Credential string   `json:"credential,omitempty"`
	Projects   []string `json:"projects"`
	Added      string   `json:"added,omitempty"`
	// MCP is how a connection is actually delivered to an agent. A connection
	// without one can only be a folder (credential "dir:...") or a note.
	MCP *MCPServer `json:"mcp,omitempty"`
	// Dev marks test material, hidden unless developer items are shown.
	Dev bool `json:"dev,omitempty"`
	// Tools are the agent tools this capability allows, for the things KnockBot
	// can already do itself. Looking something up on the web is the first: it
	// comes with the Claude subscription, so it is a grant to make, never a key
	// to buy. A capability with tools needs no credential and no MCP server.
	Tools []string `json:"tools,omitempty"`
	// Default marks a capability every agent should hold. Granting was per agent
	// and nothing said "all of them", so anything meant for everyone was granted
	// by hand to whoever existed that day and quietly missed on the next agent
	// made: `tasker` ended up unable to read its own past work at all, and
	// nothing noticed because nothing could.
	Default bool `json:"default,omitempty"`
	// BuiltIn marks a capability KnockBot provides rather than one somebody
	// set up. It can be turned off and granted like any other, but it is put
	// back if it is deleted, because it describes what the app can do.
	BuiltIn bool `json:"built_in,omitempty"`
	// Knowledge names the business whose brain this capability reaches - the
	// second brain its owner keeps, which is the source of truth for that
	// business rather than another place to look things up.
	//
	// It is a string and not a bool because the prompt has to say whose brain
	// it is. An agent told only "you have a brain" treats it as one more tool;
	// told "VelaTours's brain is the source of truth for this
	// business", it has somewhere to check itself against.
	//
	// Not to be confused with `runner.Brain`, which is how a step thinks. That
	// name was taken first and means something else entirely, which is why
	// nothing here is called Brain.
	Knowledge string `json:"knowledge,omitempty"`
}

type Registry struct {
	path         string
	Capabilities []Capability `json:"capabilities"`
}

func Open(path string) (*Registry, error) {
	r := &Registry{path: path}
	if err := store.ReadJSON(path, r); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		r.Capabilities = Seed()
		if err := r.Save(); err != nil {
			return nil, err
		}
	}
	r.path = path
	if r.ensureBuiltIns() {
		if err := r.Save(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// BuiltIns are the capabilities KnockBot provides itself.
//
// They exist so that nobody is ever asked to buy a key for something the app
// can already do. Searching the web is the case that started it: an agent was
// told it needed a search API, when Claude's own subscription does it - so it
// is a skill to grant, on the same list as everything else, with nothing to
// fill in.
func BuiltIns() []Capability {
	return []Capability{{
		ID: "hand-off", Kind: KindSkill, Name: "Hand work to another agent",
		Summary: "Turns something it found into a job for a colleague. Who it may hand to, " +
			"how many a day, and whether the job starts on its own are set on the agent.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true,
	}, {
		ID: "business-files", Kind: KindConnection, Name: "The business's shared folder",
		Summary: "Reads and writes the business's shared folder: reference material every agent " +
			"there should be able to use - price lists, style guides, product details, templates. " +
			"Only agents in that business who are given it can reach it.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true, Default: true,
	}, {
		ID: "tidy-jobs", Kind: KindSkill, Name: "Put its finished jobs away",
		Summary: "Closes its own jobs that have already stopped - done, failed or " +
			"cancelled - when asked to. Never a job that is running or waiting on you, " +
			"and never another agent's. Closing means the result has been read, so this " +
			"is tidying rather than deciding.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true, Default: true,
	}, {
		ID: "telegram", Kind: KindSkill, Name: "Talk to people in Telegram",
		Summary: "Reads and answers in the business's Telegram group, in this agent's own " +
			"topic. It comes with the business's Telegram connection - there is nothing to " +
			"set up here, and no key.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true, Default: true,
	}, {
		ID: "ask-a-colleague", Kind: KindSkill, Name: "Ask another agent a question",
		Summary: "Puts a question to another agent at the same business and gets an answer back, " +
			"without making a job of it. The colleague answers read-only - it cannot send, " +
			"publish or change anything on the strength of being asked - and there is a daily " +
			"limit, because two bots asking each other is a bill nobody decided to spend.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true,
	}, {
		ID: "call-a-group", Kind: KindSkill, Name: "Call several agents in on one question",
		Summary: "Puts one question to a few colleagues at once and brings back what each of " +
			"them said. The job stays this agent's throughout - a group moves nothing, which " +
			"is what makes it a group rather than a handoff. Four at most, and every one of " +
			"them is a think paid for the moment it is called.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true,
	}, {
		ID: "coordinator", Kind: KindSkill, Name: "Can be asked by any business",
		Summary: "Marks an agent whose job is watching across the lot, so agents in other " +
			"businesses may ask it a question. The business wall is what a bot per business " +
			"is for, so this is the named exception to it and not a general one. Give it to a " +
			"watcher, never to an agent doing business work.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true,
	}, {
		ID: "report-findings", Kind: KindSkill, Name: "Report faults in KnockBot itself",
		Summary: "Writes up a fault in the harness as a finding: what broke, who paid, and " +
			"the decision it needs from you, with the evidence folded underneath. It proposes " +
			"and stops - a finding waits until somebody picks one of the answers it offered. " +
			"For an agent whose job is watching the system, not for one doing business work.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true,
	}, {
		ID: "web-search", Kind: KindSkill, Name: "Look things up on the web",
		Summary: "Searches the web and reads pages. Comes with the Claude subscription - " +
			"there is no key and nothing to set up.",
		Enabled: true, Approval: ApprovalNone, BuiltIn: true, Default: true,
		Tools: []string{"WebSearch", "WebFetch"},
	}}
}

// ensureBuiltIns adds any that are missing and keeps the description of what
// they do current, without touching the choices a person made about them -
// whether they are on, and what approval they need.
func (r *Registry) ensureBuiltIns() bool {
	changed := false
	for _, b := range BuiltIns() {
		found := false
		for i, c := range r.Capabilities {
			if c.ID != b.ID {
				continue
			}
			found = true
			// What it should be: the app's own description of the capability,
			// carrying over the three things a person decided about it.
			//
			// Compared whole rather than field by field. The hand-written
			// condition here used to name BuiltIn, Tools, Name and Summary, so
			// Default was added to BuiltIns() and reached a fresh install only:
			// every registry already on disk kept the old value for ever,
			// including the one the service runs on. It also tested
			// `c.Tools == nil`, which is true for every built-in without tools,
			// so those were rewritten on every single load.
			want := b
			want.Enabled, want.Approval, want.Projects = c.Enabled, c.Approval, c.Projects
			if !reflect.DeepEqual(c, want) {
				r.Capabilities[i] = want
				changed = true
			}
		}
		if !found {
			r.Capabilities = append(r.Capabilities, b)
			changed = true
		}
	}
	return changed
}

// ToolsFor is every agent tool this agent's granted capabilities allow, on top
// of what every agent can do.
func (r *Registry) ToolsFor(a store.Agent) []string {
	var out []string
	usable, _ := r.Effective(a)
	for _, c := range usable {
		out = append(out, c.Tools...)
	}
	return out
}

func (r *Registry) Save() error {
	return store.WithLock(r.path, func() error { return store.WriteJSON(r.path, r) })
}

// reload picks up another process's writes. The service holds this in memory
// while the CLI adds capabilities to the same file; without re-reading, a
// capability created at the desk is invisible to the running service and the
// toggle list comes back empty with nothing to explain why.
//
// This is the sixth thing in KnockBot to need it. Anything read from disk that
// two processes touch gets re-read, without exception.
func (r *Registry) reload() {
	var fresh Registry
	if err := store.ReadJSON(r.path, &fresh); err == nil {
		r.Capabilities = fresh.Capabilities
	}
}

func (r *Registry) Find(id string) *Capability {
	r.reload()
	for i := range r.Capabilities {
		if r.Capabilities[i].ID == id {
			return &r.Capabilities[i]
		}
	}
	return nil
}

// SetApproval changes what has to happen before an agent may use something.
// A policy decision, not a secret, so it is settable from anywhere - unlike
// creating a capability, which handles credentials.
func (r *Registry) SetApproval(id string, a Approval) error {
	switch a {
	case ApprovalNone, ApprovalRequired, ApprovalNever:
	default:
		return fmt.Errorf("approval must be none, required or never")
	}
	r.reload()
	c := r.Find(id)
	if c == nil {
		return fmt.Errorf("no capability %q", id)
	}
	c.Approval = a
	return r.Save()
}

// Replace swaps one capability for a changed version, keeping whether it was on.
func (r *Registry) Replace(c Capability, enabled bool) error {
	r.reload()
	for i := range r.Capabilities {
		if r.Capabilities[i].ID == c.ID {
			c.Enabled = enabled
			c.Added = r.Capabilities[i].Added
			switch c.Approval {
			case ApprovalNone, ApprovalRequired, ApprovalNever:
			default:
				return fmt.Errorf("approval must be none, required or never")
			}
			r.Capabilities[i] = c
			return r.Save()
		}
	}
	return fmt.Errorf("no capability %q", c.ID)
}

// Remove deletes a capability.
func (r *Registry) Remove(id string) error {
	r.reload()
	for i := range r.Capabilities {
		if r.Capabilities[i].ID == id {
			// A built-in describes what KnockBot can do, so removing it would
			// only mean it reappears. Turning it off is the real thing somebody
			// wants, and that lasts.
			if r.Capabilities[i].BuiltIn {
				return fmt.Errorf("%s is part of KnockBot, so it cannot be removed - "+
					"turn it off instead and no agent can use it", id)
			}
			r.Capabilities = append(r.Capabilities[:i], r.Capabilities[i+1:]...)
			return r.Save()
		}
	}
	return fmt.Errorf("no capability %q", id)
}

// SetCredential records where a connection's credential lives. The location,
// never the value - that stays in the file, the environment or the password
// store it points at.
func (r *Registry) SetCredential(id, location string) error {
	r.reload()
	c := r.Find(id)
	if c == nil {
		return fmt.Errorf("no capability %q", id)
	}
	c.Credential = location
	return r.Save()
}

// NextApproval cycles none -> required -> never -> none, for a tap.
func NextApproval(a Approval) Approval {
	switch a {
	case ApprovalNone:
		return ApprovalRequired
	case ApprovalRequired:
		return ApprovalNever
	default:
		return ApprovalNone
	}
}

func (r *Registry) SetEnabled(id string, on bool) error {
	r.reload()
	c := r.Find(id)
	if c == nil {
		return fmt.Errorf("no capability %q", id)
	}
	c.Enabled = on
	return r.Save()
}

func (r *Registry) Add(c Capability) error {
	r.reload()
	if r.Find(c.ID) != nil {
		return fmt.Errorf("%s already exists", c.ID)
	}
	if c.Kind != KindSkill && c.Kind != KindConnection {
		return fmt.Errorf("kind must be skill or connection")
	}
	switch c.Approval {
	case ApprovalNone, ApprovalRequired, ApprovalNever:
	default:
		return fmt.Errorf("approval must be none, required or never")
	}
	c.Enabled = true
	c.Added = time.Now().Format("2006-01-02")
	r.Capabilities = append(r.Capabilities, c)
	return r.Save()
}

// Blocked explains why a granted capability still cannot be used.
type Blocked struct {
	ID     string
	Reason string
}

// Effective returns what an agent can actually use, and why anything else
// cannot be. Three ways a grant comes back unusable, and the caller is told
// which - a blocked capability that does not say why is a support ticket.
func (r *Registry) Effective(a store.Agent) (usable []Capability, blocked []Blocked) {
	r.reload()
	for _, id := range a.Grants {
		c := r.Find(id)
		switch {
		case c == nil:
			blocked = append(blocked, Blocked{id, "not in the registry"})
		case !c.Enabled:
			blocked = append(blocked, Blocked{id, "globally disabled"})
		case !c.InBusiness(a.Project):
			blocked = append(blocked, Blocked{id, "scoped to " + strings.Join(c.Projects, ", ")})
		case c.CrossesBusinesses():
			blocked = append(blocked, Blocked{id, "a folder every business holds must name " +
				BusinessPlaceholder + " or be scoped, or it opens every business's folder"})
		default:
			usable = append(usable, *c)
		}
	}
	return usable, blocked
}

// Summary is what the list_agents tool reports, so a client sees the same
// picture the UI will.
type Summary struct {
	Skills        []string
	Connections   []string
	NeedsApproval []string
	HumanOnly     []string
	// Knowledge is the businesses whose brains this agent may read, by name.
	// Usually one. More than one is possible and is not a mistake: a bot that
	// prepares a packet for another business legitimately reads both.
	Knowledge []string
}

func (r *Registry) Summarise(a store.Agent) Summary {
	usable, _ := r.Effective(a)
	var s Summary
	for _, c := range usable {
		if c.Kind == KindSkill {
			s.Skills = append(s.Skills, c.ID)
		} else {
			s.Connections = append(s.Connections, c.ID)
		}
		switch c.Approval {
		case ApprovalRequired:
			s.NeedsApproval = append(s.NeedsApproval, c.ID)
		case ApprovalNever:
			s.HumanOnly = append(s.HumanOnly, c.ID)
		}
		// Deduplicated, because one brain is normally reached by two
		// capabilities - reading at `none` and proposing at `required` - and
		// being told twice which business you serve reads as a fault.
		if c.Knowledge != "" && !contains(s.Knowledge, c.Knowledge) {
			s.Knowledge = append(s.Knowledge, c.Knowledge)
		}
	}
	return s
}

// CredentialsFor returns where each credential this agent may use lives.
// Locations, never values. An agent that was granted nothing gets nothing -
// that is the point of per-agent grants.
func (r *Registry) CredentialsFor(a store.Agent) map[string]string {
	out := map[string]string{}
	usable, _ := r.Effective(a)
	for _, c := range usable {
		if c.Kind == KindConnection && c.Credential != "" {
			out[c.ID] = c.Credential
		}
	}
	return out
}

// MCPFor returns the servers an agent may reach, keyed by capability id, with
// credentials resolved. Only granted, enabled, in-project connections appear -
// which is what makes "what it may use" mean something.
func (r *Registry) MCPFor(a store.Agent) map[string]MCPServer {
	return r.mcpFor(a, false)
}

// MCPForTalk is the same, minus anything that has to be approved before use.
//
// A conversation must not be able to send, publish, pay or change anything - that
// is why the chat used to strip every server it was given. But stripping all of
// them meant an agent could see a connection it was granted and be refused every
// call on it, which is how "the ClickUp connector is attached but the task query
// wasn't permitted" came about: the worst of both, because it reads as a
// permission bug in something that looks correctly granted.
//
// Approval is already the line. A capability marked `none` is one nobody needs to
// be asked about, which is exactly what a question in chat should be allowed to
// use; anything gated stays out, and the gate keeps meaning what it meant. Two
// capabilities over one server - read with none, write with required - is how a
// service sits on both sides of that line.
func (r *Registry) MCPForTalk(a store.Agent) map[string]MCPServer {
	return r.mcpFor(a, true)
}

func (r *Registry) mcpFor(a store.Agent, talking bool) map[string]MCPServer {
	out := map[string]MCPServer{}
	usable, _ := r.Effective(a)
	for _, c := range usable {
		if c.MCP == nil {
			continue
		}
		if talking && c.Approval != ApprovalNone {
			continue
		}
		secret := ""
		if c.MCP.Needs() {
			secret = ResolveSecret(c.Credential)
			if secret == "" {
				continue // a server with no credential would fail confusingly
			}
		}
		out[c.ID] = c.MCP.Resolved(secret)
	}
	return out
}

// Defaults is every capability an agent should hold without being asked.
// InBusiness says whether this capability may be used by an agent of a given
// business. No Projects means every business; a Projects list means only those.
//
// One function rather than the predicate written out at each call site, because
// the predicate that decides what an agent may reach is exactly the kind that
// gets copied and then edited in one copy. See docs/00-STANDARDS.md section 1.
func (c Capability) InBusiness(business string) bool {
	return len(c.Projects) == 0 || contains(c.Projects, business)
}

// BusinessPlaceholder in a folder grant stands for the business of the agent
// holding it, so one capability every agent holds opens a different folder for
// each business: dir:/srv/knockbot/home/workspaces/{project}.
const BusinessPlaceholder = "{project}"

// FolderFor is the folder a dir: grant opens for an agent of this business, and
// false when it opens none. A placeholder with no business to fill it opens
// nothing rather than the folder above it, which would be every business.
func (c Capability) FolderFor(business string) (string, bool) {
	path, ok := strings.CutPrefix(c.Credential, "dir:")
	if !ok {
		return "", false
	}
	path = strings.TrimSpace(path)
	if strings.Contains(path, BusinessPlaceholder) {
		if strings.TrimSpace(business) == "" {
			return "", false
		}
		path = strings.ReplaceAll(path, BusinessPlaceholder, business)
	}
	return path, path != ""
}

// CrossesBusinesses is a folder every agent of every business holds by default
// that is the same folder for all of them. job-history was dir:.../workspaces and
// job-transcripts dir:.../transcripts, so Avery's concierge could read Vela's
// drafts and every tool result of every business's jobs. A default folder must
// either name {project} or be scoped to the businesses it belongs to.
func (c Capability) CrossesBusinesses() bool {
	path, ok := strings.CutPrefix(c.Credential, "dir:")
	return ok && c.Default && len(c.Projects) == 0 && !strings.Contains(path, BusinessPlaceholder)
}

// DefaultsFor is what every agent of a business holds without anybody
// remembering to grant it.
//
// Scoped by business and not a flat list, because the capability this matters
// most for is a business's brain: the thing every agent in one business should
// start out knowing, and that no agent outside it may ever see. A flat list of
// defaults would hand Vela's brain to Boxwood's agents.
//
// There is deliberately no business-less form. Defaults() used to be one, and
// a second function that must agree with this one is how the copies drift.
func (r *Registry) DefaultsFor(business string) []string {
	var out []string
	for _, c := range r.Sorted() {
		if c.Default && c.Enabled && !c.Dev && c.InBusiness(business) {
			out = append(out, c.ID)
		}
	}
	return out
}

// MissingCredentials is the granted connections whose secret does not resolve.
// Worth saying out loud: the grant looks right and the agent silently cannot
// use it.
func (r *Registry) MissingCredentials(a store.Agent) []string {
	var out []string
	usable, _ := r.Effective(a)
	for _, c := range usable {
		if c.MCP.Needs() && ResolveSecret(c.Credential) == "" {
			out = append(out, c.ID)
		}
	}
	return out
}

// CredentialsForIDs is the ids of the connections an agent may use.
func (r *Registry) CredentialsForIDs(a store.Agent) []string {
	var out []string
	usable, _ := r.Effective(a)
	for _, c := range usable {
		if c.Kind == KindConnection {
			out = append(out, c.ID)
		}
	}
	return out
}

// ResolveSecret turns a location into the actual secret, at the moment it is
// needed. Supported: env:NAME, file:/path, pass:entry. Anything else returns
// "" - deliberately, so prose like "local path, no credential" cannot be
// mistaken for a secret.
//
// The value is returned, never logged and never written anywhere.
func ResolveSecret(location string) string {
	scheme, rest, ok := strings.Cut(location, ":")
	if !ok {
		return ""
	}
	rest = strings.TrimSpace(rest)
	switch scheme {
	case "env":
		return os.Getenv(rest)
	case "file":
		b, err := os.ReadFile(expand(rest))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	case "pass":
		out, err := exec.Command("pass", "show", rest).Output()
		if err != nil {
			return ""
		}
		line, _, _ := strings.Cut(string(out), "\n")
		return strings.TrimSpace(line)
	}
	return ""
}

// Redact is what goes in a log. Never print a secret, even a broken one.
func Redact(v string) string {
	if v == "" {
		return "<none>"
	}
	return fmt.Sprintf("<%d chars>", len(v))
}

func expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return h + p[1:]
		}
	}
	return p
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// Sorted returns capabilities in a stable display order.
func (r *Registry) Sorted() []Capability {
	r.reload()
	out := append([]Capability(nil), r.Capabilities...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out
}
