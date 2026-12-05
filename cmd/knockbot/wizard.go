package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// The agent setup wizard.
//
// It is a conversation with a model about an agent that does not exist yet, and
// the whole design turns on one rule: the model never sees a credential. It
// sees names, jobs, rules and the list of capabilities that exist. When
// something needs a key, the wizard asks for the key in a box that posts to the
// service and nowhere else, after the connection exists - so the secret is
// never part of anything that goes to the model, the chat, or a log.

type wizDraft struct {
	Business    string              `json:"business"`
	Name        string              `json:"name"`
	ID          string              `json:"id"`
	Job         string              `json:"job"`
	Operates    string              `json:"operates"`
	Voice       string              `json:"voice"`
	Colour      string              `json:"colour"`
	Shape       int                 `json:"shape"`
	Eyes        int                 `json:"eyes"`
	Steps       []wizStep           `json:"steps"`
	Feedback    string              `json:"feedback"`
	Use         []string            `json:"use"`
	Services    []string            `json:"services"`
	Skills      []wizSkill          `json:"skills"`
	Connections []wizConnection     `json:"connections"`
	ByStep      map[string][]string `json:"by_step"`
}

type wizStep struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Gate   bool   `json:"gate"`
}

type wizSkill struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// Shared means any agent in any business may be granted it. A skill is
	// know-how, and "write an article" is the same know-how for every business
	// that publishes one - scoping it to one is how you end up with five.
	Shared bool `json:"shared"`
}

type wizField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Secret      bool   `json:"secret"`
	Placeholder string `json:"placeholder"`
	// Where it is found, in words. "ClickUp API token" names a thing; it does
	// not say where to go and get one, and everybody hunts the first time.
	Where string `json:"where,omitempty"`
}

type wizConnection struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Summary  string            `json:"summary"`
	How      string            `json:"how"` // folder | http | command | manual
	Approval string            `json:"approval"`
	Fields   []wizField        `json:"fields"`
	Values   map[string]string `json:"values"` // non-secret values only
	// Env are values the catalogue already knew, not answers anybody gave.
	Env map[string]string `json:"env,omitempty"`
	// Knowledge marks this as a business brain, so the capability carries the
	// business it speaks for and the agent is told the precedence.
	Knowledge bool `json:"knowledge,omitempty"`
}

// The shape each stage's answer must take. Enforced by the CLI, not requested
// in the prompt: "reply with only JSON" held most of the time, and "most of the
// time" was an error on the needs stage that went away when you pressed it again.
var wizSchemas = map[string]string{
	"rules": `{"type":"object","additionalProperties":false,"required":["operates","voice"],
	  "properties":{"operates":{"type":"string"},"voice":{"type":"string"}}}`,
	"steps": `{"type":"object","additionalProperties":false,"required":["steps","note"],
	  "properties":{"note":{"type":"string"},"steps":{"type":"array","items":{
	    "type":"object","additionalProperties":false,"required":["title","detail","gate"],
	    "properties":{"title":{"type":"string"},"detail":{"type":"string"},"gate":{"type":"boolean"}}}}}}`,
	"needs": `{"type":"object","additionalProperties":false,
	  "required":["use","services","skills","connections","by_step"],
	  "properties":{
	    "use":{"type":"array","items":{"type":"string"}},
	    "services":{"type":"array","items":{"type":"string"}},
	    "skills":{"type":"array","items":{"type":"object","additionalProperties":false,
	      "required":["id","name","summary","shared"],
	      "properties":{"id":{"type":"string"},"name":{"type":"string"},
	        "summary":{"type":"string"},"shared":{"type":"boolean"}}}},
	    "connections":{"type":"array","items":{"type":"object","additionalProperties":false,
	      "required":["id","name","summary","how","approval","fields"],
	      "properties":{"id":{"type":"string"},"name":{"type":"string"},"summary":{"type":"string"},
	        "how":{"type":"string","enum":["folder","http","command","manual"]},
	        "approval":{"type":"string","enum":["none","required","never"]},
	        "fields":{"type":"array","items":{"type":"object","additionalProperties":false,
	          "required":["key","label","secret","placeholder","where"],
	          "properties":{"key":{"type":"string"},"label":{"type":"string"},
	            "secret":{"type":"boolean"},"placeholder":{"type":"string"},
	            "where":{"type":"string"}}}}}}},
	    "by_step":{"type":"object","additionalProperties":{"type":"array","items":{"type":"string"}}}}}`,
}

// wizardThink asks the model for one stage of the setup and returns its JSON.
func (a *app) wizardThink(stage, raw string) (string, string) {
	var d wizDraft
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return "", "could not read the draft"
	}
	biz := a.businessNamed(d.Business)
	if biz == nil {
		return "", "that business does not exist"
	}
	label := firstNonEmpty(biz.Label, biz.Name)

	var b strings.Builder
	fmt.Fprintf(&b, "You are helping somebody set up a new AI agent for their business, inside "+
		"an app called KnockBot. Agents do real business work: they run jobs in steps, stop "+
		"for a person's approval before anything outward-facing, and only reach what they "+
		"have been granted.\n\n")
	fmt.Fprintf(&b, "Business: %s\nAgent name: %s\nIts main job: %s\n", label, d.Name, d.Job)
	if d.Operates != "" {
		fmt.Fprintf(&b, "How it operates, as written so far:\n%s\n", d.Operates)
	}

	switch stage {
	case "rules":
		b.WriteString("\nWrite its standing rules and its manner.\n" +
			"operates: 4 to 8 short plain lines - how it works, what it checks, and explicitly " +
			"what it must NEVER do (send, publish, pay, delete, or contact anybody outside " +
			"without approval, as fits this job). No headings, no markdown.\n" +
			"voice: one line on how it talks. Manner only.\n\n" +
			`Reply with ONLY JSON: {"operates": "...", "voice": "..."}`)

	case "steps":
		if len(d.Steps) > 0 {
			cur, _ := json.Marshal(d.Steps)
			fmt.Fprintf(&b, "\nThe steps so far:\n%s\n", cur)
		}
		if d.Feedback != "" {
			fmt.Fprintf(&b, "\nWhat they want changed:\n%s\n", d.Feedback)
		}
		b.WriteString("\nSet out the general steps this agent follows to do its main job: 3 to 7, " +
			"in order. Each has a title (2 to 5 words), a detail (one sentence saying what " +
			"happens), and gate: true if a person must approve before it runs - anything that " +
			"sends, publishes, pays, deletes or contacts someone.\n" +
			"If they asked for changes, make exactly those changes and keep the rest.\n\n" +
			`Reply with ONLY JSON: {"steps": [{"title": "", "detail": "", "gate": false}], ` +
			`"note": "one sentence on anything you are unsure about, or empty"}`)

	case "needs":
		steps, _ := json.Marshal(d.Steps)
		fmt.Fprintf(&b, "\nIts steps:\n%s\n\nCapabilities that already exist:\n", steps)
		for _, c := range a.reg.Sorted() {
			if c.Dev {
				continue // test material is not something to build a real agent from
			}
			mark := ""
			if c.BuiltIn {
				mark = " [built in - no key, nothing to set up]"
			}
			fmt.Fprintf(&b, "  %s (%s) - %s%s\n", c.ID, c.Kind, c.Summary, mark)
		}
		b.WriteString("\nServices this app already sets up for you. If the agent needs one, " +
			"put its id in \"services\" and nothing else - never describe it as a connection, " +
			"never ask how it is reached, and never ask for its key here:\n")
		for _, sv := range registry.Services() {
			fmt.Fprintf(&b, "  %s - %s Needs %s. Set up at %s\n", sv.ID, sv.Summary, sv.Needs, sv.Where)
		}
		b.WriteString("\nDecide what this agent needs to do those steps.\n" +
			"- Reuse before you invent. Use an existing capability whenever one fits, even " +
			"loosely, and adapt how the agent uses it in its rules rather than making a " +
			"near-duplicate. Propose something new ONLY for work no existing capability " +
			"covers. A shorter list is a better answer.\n" +
			"- Every agent can already read and write files in its own working copy. " +
			"Capabilities marked built in need no key and nothing set up - never propose " +
			"a connection, an API or a key for anything one of them already does. " +
			"Searching the web and reading a page is one of those: it comes with the " +
			"subscription. Grant it, do not buy it. Talking to people in Telegram is " +
			"another: it comes with the business's own connection, so never propose a " +
			"Telegram bot, token, chat id or any other messaging connection - grant the " +
			"built-in skill instead.\n" +
			"- A skill is know-how and reaches nothing. A connection is access: a folder, " +
			"a service, an account.\n" +
			"- Skills are a small shared toolkit, not a list of this agent's steps. Name a " +
			"skill for the kind of work - write-article, research-sources, check-facts, " +
			"summarise, draft-email - never for the business or the step (not " +
			"write-local-interest-article-for-vela). How THIS agent does its job belongs in " +
			"its rules and steps, which already exist; do not restate them as skills.\n" +
			"- Propose at most 3 new skills, and fewer is better. If two would always be " +
			"used together, they are one skill.\n" +
			"- Mark a skill shared: true when another agent in another business could use " +
			"it as it stands; false only when it genuinely makes sense for this business " +
			"alone.\n" +
			"- For a new connection say how it is reached: folder (a local path), http (an " +
			"MCP server URL), command (a local MCP server program), or manual (a person does " +
			"it, always).\n" +
			"- http means a server that is ALREADY RUNNING at a URL and takes a key in a " +
			"header. A service you have an API token for is almost never that: pick command, " +
			"because something on this machine has to run and hold the token. Never pair an " +
			"http URL with an API-token field - a hosted MCP server that wants OAuth will " +
			"refuse the token, and somebody is left typing an address that can never work. " +
			"If you do not know a real URL, you do not have one; do not invent one.\n" +
			"- List the fields a person must fill in for it, and mark which are secret. You " +
			"never see or ask for a secret's value - the app collects it in its own box.\n" +
			"- Give every field a \"where\": the actual place to go and get it, in a short " +
			"sentence a person can follow (\"ClickUp: your avatar, Settings, Apps, Generate\"). " +
			"Naming the key is not enough - \"API token\" tells nobody where it lives.\n" +
			"- approval: required for anything that sends, publishes, pays or deletes; " +
			"never for passwords, 2FA and anything only a human may do; none otherwise.\n\n" +
			"Reply with ONLY JSON:\n" +
			`{"use": ["existing-id"], "services": ["telegram"], ` +
			`"skills": [{"id": "kebab-id", "name": "", "summary": "one sentence", "shared": true}], ` +
			`"connections": [{"id": "kebab-id", "name": "", "summary": "", ` +
			`"how": "folder|http|command|manual", "approval": "none|required|never", ` +
			`"fields": [{"key": "path|url|command|token", "label": "", "secret": false, ` +
			`"placeholder": "", "where": "where a person goes to get it"}]}], ` +
			`"by_step": {"step title": ["capability-id"]}}`)
	default:
		return "", "unknown stage " + stage
	}

	bin, err := runner.FindClaude()
	if err != nil {
		return "", err.Error()
	}
	scratch, _ := os.MkdirTemp("", "knockbot-wizard-")
	defer os.RemoveAll(scratch)
	schema := strings.Join(strings.Fields(wizSchemas[stage]), " ")
	out, cost, err := runner.Claude{Bin: bin}.Think(context.Background(), scratch, b.String(), schema)
	if err != nil {
		return "", "the helper did not answer: " + err.Error()
	}
	if cost.CostUSD > 0 {
		cost.Agent, cost.Task = "setup", "wizard"
		_ = a.led.Record(cost)
	}
	var check map[string]any
	if json.Unmarshal([]byte(out), &check) != nil {
		return "", "the helper's answer was not readable — try again"
	}
	if stage == "needs" {
		out = foldServices(out)
	}
	return out, ""
}

// foldServices puts a service the helper described back into the shape it
// really has.
//
// Asked what an agent needs, a model will confidently produce "Telegram Bot
// API, reached over http, fields: bot token, chat id" - which is a form for
// something the app already does, and a person filling it in would be setting
// up a second, private Telegram nobody wants. Rather than hope the wording of a
// prompt holds every time, anything that reads like a known service is moved
// out of the connections and named as what it is. The helper's judgement about
// *whether* it is needed is kept; only its shape is corrected.
func foldServices(answer string) string {
	var out struct {
		Use         []string            `json:"use"`
		Services    []string            `json:"services"`
		Skills      []wizSkill          `json:"skills"`
		Connections []wizConnection     `json:"connections"`
		ByStep      map[string][]string `json:"by_step"`
	}
	if json.Unmarshal([]byte(answer), &out) != nil {
		return answer
	}
	named := map[string]bool{}
	for _, id := range out.Services {
		if sv := registry.ServiceByID(id); sv != nil {
			named[sv.ID] = true
		}
	}
	kept := out.Connections[:0]
	for _, c := range out.Connections {
		words := []string{c.ID, c.Name, c.Summary}
		for _, f := range c.Fields {
			words = append(words, f.Key, f.Label, f.Placeholder)
		}
		if sv := registry.MatchService(words...); sv != nil {
			named[sv.ID] = true
			// A service with a recipe is a real connection, so it is corrected
			// rather than dropped: the helper's guess at how it is reached is
			// replaced by the shape it actually has, and the form then asks for
			// the things that exist instead of a URL and a mismatched hint.
			if sv.Recipe != nil {
				kept = append(kept, applyRecipe(c, sv))
				continue
			}
			continue
		}
		kept = append(kept, c)
	}
	out.Connections = kept

	out.Services = nil
	for _, sv := range registry.Services() {
		if !named[sv.ID] {
			continue
		}
		out.Services = append(out.Services, sv.ID)
		// The capability that carries it is granted like any other, so the rest
		// of the app needs to know nothing about services.
		if sv.Grants != "" && !hasString(out.Use, sv.Grants) {
			out.Use = append(out.Use, sv.Grants)
		}
	}
	// A step that pointed at the connection now points at the capability.
	for step, ids := range out.ByStep {
		var fixed []string
		for _, id := range ids {
			if sv := registry.MatchService(id); sv != nil {
				id = sv.Grants
			}
			if id != "" && !hasString(fixed, id) {
				fixed = append(fixed, id)
			}
		}
		out.ByStep[step] = fixed
	}
	b, err := json.Marshal(out)
	if err != nil {
		return answer
	}
	return string(b)
}

func hasString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// wizardCreate makes the agent, anything new it needs, its grants and its
// workflow, all from one reviewed draft.
func (a *app) wizardCreate(raw string, log func(string)) string {
	var d wizDraft
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return "could not read the draft"
	}
	if a.businessNamed(d.Business) == nil {
		return "that business does not exist"
	}
	id := slug(firstNonEmpty(d.ID, d.Name))
	if id == "" {
		return "the agent needs a name"
	}
	// A draft can be older than this code, or edited by hand. Anything in it
	// that is really a service KnockBot runs is put back where it belongs
	// before a single capability is written.
	d.foldServices()
	if _, exists := a.store.Agent(id); exists {
		return "there is already an agent called " + id
	}
	if strings.TrimSpace(d.Job) == "" || strings.TrimSpace(d.Operates) == "" {
		return "it needs a main job and rules to work by"
	}

	// Check everything before changing anything.
	type pendingConn struct {
		id  string
		cap registry.Capability
	}
	var conns []pendingConn
	for _, c := range d.Connections {
		cid := slug(firstNonEmpty(c.ID, c.Name))
		if cid == "" || a.reg.Find(cid) != nil {
			conns = append(conns, pendingConn{id: cid})
			continue
		}
		capability, why := connectionFrom(cid, d.Business, c)
		if why != "" {
			return why
		}
		conns = append(conns, pendingConn{id: cid, cap: capability})
	}

	grants := append([]string{}, d.Use...)
	for _, s := range d.Skills {
		sid := slug(firstNonEmpty(s.ID, s.Name))
		if sid == "" || a.reg.Find(sid) != nil {
			if sid != "" {
				grants = append(grants, sid)
			}
			continue
		}
		projects := []string{d.Business}
		if s.Shared {
			// No projects means any business: the same know-how, granted
			// wherever it is wanted, rather than a copy per business.
			projects = []string{}
		}
		if err := a.reg.Add(registry.Capability{
			ID: sid, Kind: registry.KindSkill, Name: s.Name, Summary: s.Summary,
			Approval: registry.ApprovalNone, Projects: projects,
		}); err != nil {
			return "could not add " + sid + ": " + err.Error()
		}
		grants = append(grants, sid)
		log("*** skill " + sid + " added by the setup wizard")
	}
	for _, pc := range conns {
		if pc.id == "" {
			continue
		}
		if pc.cap.ID == "" {
			grants = append(grants, pc.id)
			continue
		}
		if err := a.reg.Add(pc.cap); err != nil {
			return "could not add " + pc.id + ": " + err.Error()
		}
		grants = append(grants, pc.id)
		log("*** connection " + pc.id + " added by the setup wizard")
	}

	// The starter set comes from newAgent, which every creation path goes
	// through. What the wizard adds is what this particular agent was asked to
	// have: the capabilities picked on screen and the connections just built.
	ag := a.newAgent(id, d.Name, d.Job, d.Operates, d.Business)
	ag.Voice = strings.TrimSpace(d.Voice)
	ag.Colour, ag.Shape, ag.Eyes = d.Colour, d.Shape, d.Eyes
	ag.Grants = dedupe(append(ag.Grants, grants...))

	snap := a.store.Snapshot()
	snap.Agents = append(snap.Agents, ag)
	if err := a.store.ReplaceAgents(snap.Agents); err != nil {
		return err.Error()
	}
	log("*** agent " + id + " created by the setup wizard")

	if len(d.Steps) > 0 {
		if why := a.writeAgentWorkflow(id, d); why != "" {
			log("!!! " + id + " workflow not written: " + why)
		}
	}
	if b, _ := a.botFor(d.Business); b != nil {
		a.topicFor(d.Business, b, id)
	}
	return ""
}

// foldServices is the same correction as the helper's answer gets, applied to
// the draft itself: a described service becomes the granted built-in, and the
// form nobody should have filled in disappears.
func (d *wizDraft) foldServices() {
	named := map[string]bool{}
	for _, id := range d.Services {
		if sv := registry.ServiceByID(id); sv != nil {
			named[sv.ID] = true
		}
	}
	kept := d.Connections[:0]
	for _, c := range d.Connections {
		words := []string{c.ID, c.Name, c.Summary}
		for _, f := range c.Fields {
			words = append(words, f.Key, f.Label, f.Placeholder)
		}
		if sv := registry.MatchService(words...); sv != nil {
			named[sv.ID] = true
			continue
		}
		kept = append(kept, c)
	}
	d.Connections = kept
	d.Services = nil
	for _, sv := range registry.Services() {
		if !named[sv.ID] {
			continue
		}
		d.Services = append(d.Services, sv.ID)
		if sv.Grants != "" && !hasString(d.Use, sv.Grants) {
			d.Use = append(d.Use, sv.Grants)
		}
	}
}

// viewerWizConnCreate makes one connection from the draft, after the agent has
// already been created.
//
// The last step of setup used to be able to say "no capability X" and stop
// there. Being told a thing does not exist, on the one screen with no way back,
// is not a report - it is a dead end. This is what the way out calls: the draft
// still holds the connection, so it is built through the same connectionFrom
// every other path uses, and granted to the agent that needed it.
func (a *app) viewerWizConnCreate(agentID, payload string, log func(string)) string {
	var in struct {
		Business   string        `json:"business"`
		Connection wizConnection `json:"connection"`
	}
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return "could not read that connection"
	}
	cid := slug(firstNonEmpty(in.Connection.ID, in.Connection.Name))
	if cid == "" {
		return "that connection has no name"
	}
	if a.reg.Find(cid) == nil {
		capability, why := connectionFrom(cid, in.Business, in.Connection)
		if why != "" {
			return why
		}
		if err := a.reg.Add(capability); err != nil {
			return "could not add " + cid + ": " + err.Error()
		}
		log("*** connection " + cid + " added from the last step of setup")
	}
	if why := a.viewerGrant(agentID, cid, true, log); why != "" {
		return why
	}
	return ""
}

// applyRecipe rewrites a proposed connection into the one the catalogue says it
// really is. The helper's name and summary are kept when it wrote something
// sensible, because it usually describes the job well; everything about how the
// thing is reached comes from the recipe, because that is what it cannot know.
func applyRecipe(c wizConnection, sv *registry.Service) wizConnection {
	r := sv.Recipe
	out := c
	out.ID = sv.ID
	if strings.TrimSpace(out.Name) == "" {
		out.Name = sv.Name
	}
	if strings.TrimSpace(out.Summary) == "" {
		out.Summary = sv.Summary
	}
	out.How = r.How
	out.Env = r.Env
	out.Knowledge = sv.Knowledge
	if r.Approval != "" {
		out.Approval = string(r.Approval)
	}
	out.Fields = nil
	for _, f := range r.Fields {
		out.Fields = append(out.Fields, wizField{
			Key: f.Key, Label: f.Label, Secret: f.Secret,
			Placeholder: f.Placeholder, Where: f.Where,
		})
	}
	// The value a recipe already knows is filled in, not asked for. Nobody
	// should be typing a path this machine decided.
	if out.Values == nil {
		out.Values = map[string]string{}
	}
	switch r.How {
	case "command":
		out.Values["command"] = strings.TrimSpace(r.Command + " " + strings.Join(r.Args, " "))
	case "http":
		out.Values["url"] = r.URL
	}
	return out
}

// connectionFrom turns a reviewed connection into a registry entry. Secrets are
// not here and cannot be: a field marked secret becomes {credential} in the
// server's config, filled in from a file only at the moment of use.
func connectionFrom(id, business string, c wizConnection) (registry.Capability, string) {
	approval := registry.Approval(c.Approval)
	switch approval {
	case registry.ApprovalNone, registry.ApprovalRequired, registry.ApprovalNever:
	default:
		approval = registry.ApprovalRequired
	}
	cap := registry.Capability{
		ID: id, Kind: registry.KindConnection, Name: c.Name, Summary: c.Summary,
		Approval: approval, Projects: []string{business},
	}
	secretKey := ""
	for _, f := range c.Fields {
		if f.Secret {
			secretKey = f.Key
			cap.Credential = "file:" + secretPath(id)
			break
		}
	}
	val := func(k string) string { return strings.TrimSpace(c.Values[k]) }
	switch c.How {
	case "folder":
		path := firstNonEmpty(val("path"), val("folder"))
		if path == "" {
			return cap, c.Name + " needs the folder's path"
		}
		if p, err := probe.Parse(path); err == nil && p.Host != "" {
			// On another machine. Checks can read it today; an agent running
			// here cannot work inside it, and the wizard says so rather than
			// letting a grant look like access it is not.
			cap.Credential = "remote:" + p.String()
		} else {
			cap.Credential = "dir:" + path
		}
	case "http":
		url := val("url")
		if url == "" {
			return cap, c.Name + " needs the server's address"
		}
		cap.MCP = &registry.MCPServer{Type: "http", URL: url}
		if secretKey != "" {
			cap.MCP.Headers = map[string]string{"Authorization": "Bearer {credential}"}
		}
	case "command":
		parts := strings.Fields(val("command"))
		if len(parts) == 0 {
			return cap, c.Name + " needs the command that starts its server"
		}
		// Always a map, never conditionally one. Every service in the catalogue
		// had a secret, so the branch below always made it; the first service
		// with no credential would have assigned into a nil map and taken the
		// process down, from the one path nobody runs twice.
		cap.MCP = &registry.MCPServer{Command: parts[0], Args: parts[1:],
			Env: map[string]string{}}
		if secretKey != "" {
			cap.MCP.Env[strings.ToUpper(secretKey)] = "{credential}"
		}
		// What the catalogue already knew, before anything anybody typed.
		for k, v := range c.Env {
			cap.MCP.Env[k] = v
		}
		// Every other non-secret field the connection declared is an env var
		// too. Only one field used to reach the server at all, so a service
		// needing a workspace id as well as a token could be filled in on screen
		// and still arrive with the id missing.
		for _, f := range c.Fields {
			if f.Secret || f.Key == "" || f.Key == "command" {
				continue
			}
			if v := val(f.Key); v != "" {
				cap.MCP.Env[strings.ToUpper(f.Key)] = v
			}
		}
	case "manual":
		cap.Approval = registry.ApprovalNever
	}
	// A brain speaks for a business, and the prompt has to name which. The
	// wizard knows the business it is building inside, so it is taken from
	// there rather than asked for; `knockbot cap add --knowledge` overrides it
	// with a fuller name when one reads better.
	if c.Knowledge && business != "" {
		cap.Knowledge = business
	}
	return cap, ""
}

// secretPath is where one connection's credential is kept: beside this
// install's config, readable by this user only. A throwaway instance with its
// own KNOCKBOT_HOME keeps its own - a test must never write a key into the
// real one, which is exactly what the first test of this did.
func secretPath(capID string) string {
	if home := os.Getenv("KNOCKBOT_HOME"); home != "" {
		return filepath.Join(home, "secrets", capID)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "knockbot", "secrets", capID)
}

// saveCredential stores a credential for a connection. It is written to a file only
// this user can read, the registry records where it is, and the value goes
// nowhere else: not the response, not the log, not the chat.
func (a *app) saveCredential(capID, secret string, log func(string)) string {
	c := a.reg.Find(capID)
	if c == nil {
		return "no connection " + capID
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return "nothing to save"
	}
	path := secretPath(capID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err.Error()
	}
	if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
		return err.Error()
	}
	if c.Credential != "file:"+path {
		if err := a.reg.SetCredential(capID, "file:"+path); err != nil {
			return err.Error()
		}
	}
	log("*** credential for " + capID + " saved (" + registry.Redact(secret) + ")")
	return ""
}

// capReport is `knockbot cap test`, as words the viewer can show.
func (a *app) capReport(capID string) (string, string) {
	c := a.reg.Find(capID)
	if c == nil {
		return "", "no capability " + capID
	}
	var lines []string
	ok := true
	if c.Credential != "" {
		switch {
		case strings.HasPrefix(c.Credential, "remote:"):
			place := strings.TrimPrefix(c.Credential, "remote:")
			p, _ := probe.Parse(place)
			if n, err := a.prober().Entries(context.Background(), p, ""); err == nil {
				lines = append(lines, fmt.Sprintf("Reached %s — %d item(s) in it.", place, n))
				lines = append(lines, "It is on another machine: checks can read it, but an agent "+
					"running on this one cannot work inside it yet.")
			} else {
				lines = append(lines, err.Error())
				ok = false
			}
		case strings.HasPrefix(c.Credential, "dir:"):
			path := expandTilde(strings.TrimPrefix(c.Credential, "dir:"))
			// One folder per business: what can be checked here is the folder
			// they all live in.
			path, _, perBusiness := strings.Cut(path, registry.BusinessPlaceholder)
			if fi, err := os.Stat(path); err == nil && fi.IsDir() {
				if perBusiness {
					lines = append(lines, "One folder per business, each agent its own, under: "+path)
					break
				}
				lines = append(lines, "The folder is there: "+path)
			} else {
				lines = append(lines, "The folder is not there: "+path)
				ok = false
			}
		case registry.ResolveSecret(c.Credential) != "":
			lines = append(lines, "The credential is saved and can be read.")
		default:
			lines = append(lines, "No credential saved yet.")
			ok = false
		}
	}
	if c.MCP != nil {
		if c.MCP.URL != "" {
			lines = append(lines, "Reaches "+c.MCP.URL)
		} else if _, err := exec.LookPath(c.MCP.Command); err != nil {
			lines = append(lines, c.MCP.Command+" is not installed on this machine.")
			ok = false
		} else {
			lines = append(lines, "Starts with: "+c.MCP.Command)
		}
	} else if c.Kind == registry.KindConnection && !strings.HasPrefix(c.Credential, "dir:") &&
		!strings.HasPrefix(c.Credential, "remote:") &&
		c.Approval != registry.ApprovalNever {
		lines = append(lines, "It has no server, so granting it gives an agent nothing to act on.")
		ok = false
	}
	b, _ := json.Marshal(map[string]any{"ok": ok, "lines": lines})
	return string(b), ""
}

// writeAgentWorkflow turns the steps you agreed into the agent's workflow, so
// what you saw in the wizard is what it actually does.
func (a *app) writeAgentWorkflow(agentID string, d wizDraft) string {
	w := workflow.Workflow{
		ID: agentID + "-work", Name: firstNonEmpty(d.Name, agentID) + " — how it works",
		Description: d.Job, Project: d.Business,
	}
	w.Result.Requirement = "The agent's main job done for this run: " + d.Job
	seen := map[string]int{}
	for _, s := range d.Steps {
		sid := slug(s.Title)
		if sid == "" {
			sid = "step"
		}
		if n := seen[sid]; n > 0 {
			sid = fmt.Sprintf("%s-%d", sid, n+1)
		}
		seen[slug(s.Title)]++
		step := workflow.Step{ID: sid, Do: strings.TrimSpace(s.Title + ": " + s.Detail)}
		if s.Gate {
			step.Approval = "required"
		}
		w.Steps = append(w.Steps, step)
	}
	for i := range w.Steps {
		if i+1 < len(w.Steps) {
			w.Steps[i].Next = w.Steps[i+1].ID
		}
		if w.Steps[i].Approval == "required" && i > 0 {
			w.Steps[i].OnChanges = w.Steps[i-1].ID
		}
	}
	if err := w.Validate(); err != nil {
		return err.Error()
	}
	dir := filepath.Join(a.layout.Home, "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err.Error()
	}
	b, _ := json.MarshalIndent(w, "", "  ")
	return errText(os.WriteFile(filepath.Join(dir, w.ID+".json"), append(b, '\n'), 0o644))
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

var locateSchema = `{"type":"object","additionalProperties":false,"required":["candidates","question"],
  "properties":{
    "question":{"type":"string"},
    "candidates":{"type":"array","items":{"type":"object","additionalProperties":false,
      "required":["path","why","confidence"],
      "properties":{"path":{"type":"string"},"why":{"type":"string"},
        "confidence":{"type":"string","enum":["high","medium","low"]}}}}}}`

// wizardLocate is "point me in the right direction and I'll look". The service
// outlines the place you pointed at - folders a few levels down, and the files
// that say what a folder is - and the helper picks where the thing it needs most
// likely is. It proposes; you approve. Nothing is read beyond names, and nothing
// is written.
func (a *app) wizardLocate(raw string) (string, string) {
	var in struct {
		Business string `json:"business"`
		Agent    string `json:"agent"`
		Job      string `json:"job"`
		Need     string `json:"need"`    // the connection's name
		Summary  string `json:"summary"` // what it gives access to
		Label    string `json:"label"`   // the field being filled
		Start    string `json:"start"`   // where to look
		Hint     string `json:"hint"`    // anything the person added
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "", "could not read that"
	}
	start, err := probe.Parse(firstNonEmpty(in.Start, "~"))
	if err != nil {
		return "", err.Error()
	}
	tree, err := a.prober().Tree(context.Background(), start, 3, 400)
	if err != nil {
		return "", err.Error()
	}
	a.rememberHost(start.Host)

	var b strings.Builder
	fmt.Fprintf(&b, "You are helping someone set up an agent in KnockBot, and it needs a "+
		"location filled in. Find where it most likely is.\n\n")
	fmt.Fprintf(&b, "Agent: %s — %s\nWhat it needs: %s — %s\nThe field: %s\n",
		in.Agent, in.Job, in.Need, in.Summary, in.Label)
	if in.Hint != "" {
		fmt.Fprintf(&b, "They added: %s\n", in.Hint)
	}
	fmt.Fprintf(&b, "\nThey pointed at: %s\nAn outline of what is there (d = folder, f = file; "+
		"paths are relative to that place; node_modules, .git and build output are left out):\n%s\n\n",
		start.String(), tree)
	b.WriteString("Propose up to 3 candidates, best first. Each path must be a full location in " +
		"the same form they pointed at: the same user@host: prefix if there is one, then an " +
		"absolute path or one starting with ~. Only propose paths that appear in the outline, " +
		"or a new folder directly under one that does if the thing clearly does not exist yet " +
		"(say so in why). why is one sentence a person can check. If nothing fits, return no " +
		"candidates and use question to ask what would help you look in the right place; " +
		"otherwise question is empty.")

	bin, err := runner.FindClaude()
	if err != nil {
		return "", err.Error()
	}
	scratch, _ := os.MkdirTemp("", "knockbot-locate-")
	defer os.RemoveAll(scratch)
	out, cost, err := runner.Claude{Bin: bin}.Think(context.Background(), scratch, b.String(),
		strings.Join(strings.Fields(locateSchema), " "))
	if err != nil {
		return "", "the helper did not answer: " + err.Error()
	}
	if cost.CostUSD > 0 {
		cost.Agent, cost.Task = "setup", "wizard"
		_ = a.led.Record(cost)
	}
	return out, ""
}

var checkSchema = `{"type":"object","additionalProperties":false,
  "required":["kind","place","folders","include","match","invert","command","say","question"],
  "properties":{
    "kind":{"type":"string","enum":["not-empty","changed","contains","new-lines","command"]},
    "place":{"type":"string"},"folders":{"type":"boolean"},"include":{"type":"string"},
    "match":{"type":"string"},"invert":{"type":"boolean"},"command":{"type":"string"},
    "say":{"type":"string"},"question":{"type":"string"}}}`

// wizardCheck works out a routine's check with the person: they say in words
// when the agent should wake, and where to look; the service shows the helper
// what is there - an outline, and the head of one file so it can see the format
// - and the helper writes the check, in words as well as fields, for them to
// test and keep.
func (a *app) wizardCheck(raw string) (string, string) {
	var in struct {
		Agent string `json:"agent"`
		Job   string `json:"job"`
		Title string `json:"title"`
		When  string `json:"when"`  // "when there's a suggestion that isn't closed"
		Place string `json:"place"` // where to look
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "", "could not read that"
	}
	if strings.TrimSpace(in.When) == "" {
		return "", "say when it should start — what counts as work to do"
	}
	place, err := probe.Parse(firstNonEmpty(in.Place, "~"))
	if err != nil {
		return "", err.Error()
	}
	pr := a.prober()
	tree, err := pr.Tree(context.Background(), place, 2, 200)
	if err != nil {
		return "", err.Error()
	}
	// One sample file, so a "contains" check can be written against the real
	// format rather than a guess at it. The first markdown or text file found,
	// its first lines only.
	sample, _ := pr.Run(context.Background(), place, fmt.Sprintf(
		"f=$(find %s -maxdepth 3 -type f \\( -name '*.md' -o -name '*.txt' -o -name '*.json' -o -name '*.log' \\) 2>/dev/null | head -1); "+
			"[ -n \"$f\" ] && { echo \"== $f\"; head -n 25 \"$f\"; }", quotePath(place.Path)))

	var b strings.Builder
	fmt.Fprintf(&b, "A routine in KnockBot wakes an agent on a schedule. Before it spends "+
		"anything on a model, it asks a cheap check whether there is work. Write that check.\n\n")
	fmt.Fprintf(&b, "Agent: %s — %s\nRoutine: %s\nThey want it to start: %s\nWhere to look: %s\n\n",
		in.Agent, in.Job, in.Title, in.When, place.String())
	fmt.Fprintf(&b, "What is there (d = folder, f = file, relative to that place):\n%s\n\n", tree)
	if strings.TrimSpace(sample) != "" {
		fmt.Fprintf(&b, "One file from there, first lines:\n%s\n\n", sample)
	}
	b.WriteString("Kinds of check:\n" +
		"  not-empty: the folder has anything in it (folders: true to count only folders)\n" +
		"  changed: anything under the place differs from last time\n" +
		"  contains: some file holds match, a grep -E pattern (include: a file name glob " +
		"to look in, e.g. suggestion.md; invert: true means a file that does NOT hold it)\n" +
		"  new-lines: a single file has more lines than last time\n" +
		"  command: a shell command, run in the place, exits 0 when there is work\n\n" +
		"Prefer the simplest kind that answers the question exactly. Prefer contains over " +
		"command. If items stay in the folder after they are handled, not-empty is wrong - " +
		"look for what marks an item as handled in the sample and use contains with invert.\n" +
		"place: the full place in the same form as given (keep any user@host: prefix); you " +
		"may point at a sub-folder or a file under it.\n" +
		"say: the check in one plain sentence, e.g. \"when a suggestion is not marked closed\".\n" +
		"Leave fields that do not apply empty or false. If you genuinely cannot tell what " +
		"counts as work, set question to what you need to know and still give your best guess.")

	bin, err := runner.FindClaude()
	if err != nil {
		return "", err.Error()
	}
	scratch, _ := os.MkdirTemp("", "knockbot-check-")
	defer os.RemoveAll(scratch)
	out, cost, err := runner.Claude{Bin: bin}.Think(context.Background(), scratch, b.String(),
		strings.Join(strings.Fields(checkSchema), " "))
	if err != nil {
		return "", "the helper did not answer: " + err.Error()
	}
	if cost.CostUSD > 0 {
		cost.Agent, cost.Task = "setup", "routine-check"
		_ = a.led.Record(cost)
	}
	return out, ""
}

// quotePath keeps a leading ~ outside the quotes so the far shell expands it.
func quotePath(p string) string {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	if strings.HasPrefix(p, "~/") {
		return "~/" + q(p[2:])
	}
	if p == "~" {
		return "~"
	}
	return q(p)
}

var routineDraftSchema = `{"type":"object","additionalProperties":false,
  "required":["title","workflow","details","schedule","check","summary","question"],
  "properties":{
    "title":{"type":"string"},"workflow":{"type":"string"},"details":{"type":"string"},
    "schedule":{"type":"string"},"summary":{"type":"string"},"question":{"type":"string"},
    "check":{"type":"object","additionalProperties":false,
      "required":["kind","place","folders","include","match","invert","command","say"],
      "properties":{
        "kind":{"type":"string","enum":["always","not-empty","changed","contains","new-lines","command"]},
        "place":{"type":"string"},"folders":{"type":"boolean"},"include":{"type":"string"},
        "match":{"type":"string"},"invert":{"type":"boolean"},"command":{"type":"string"},
        "say":{"type":"string"}}}}}`

// agentPlaces is every place an agent has been given: the folders and remote
// places behind its connections. A routine's check is expected to look inside
// one of them - that is what "within its bounds" means for a check.
func (a *app) agentPlaces(ag store.Agent) []string {
	var out []string
	for _, id := range ag.Grants {
		c := a.reg.Find(id)
		if c == nil {
			continue
		}
		if path, ok := c.FolderFor(ag.Project); ok {
			out = append(out, path)
		} else if strings.HasPrefix(c.Credential, "remote:") {
			out = append(out, strings.TrimPrefix(c.Credential, "remote:"))
		}
	}
	return out
}

func within(place string, roots []string) bool {
	for _, r := range roots {
		r = strings.TrimRight(r, "/")
		if place == r || strings.HasPrefix(place, r+"/") {
			return true
		}
	}
	return false
}

// routineDraft turns "what should it do, and when" into a whole routine, built
// only from what the agent already has: its job and rules, its own workflows,
// and the places its connections reach. It proposes; the person reviews it in
// the same form they would have filled in, tests the check, and creates it.
func (a *app) routineDraft(agentID, request string) (string, string) {
	ag, ok := a.store.Agent(agentID)
	if !ok {
		return "", "no agent " + agentID
	}
	if strings.TrimSpace(request) == "" {
		return "", "say what it should do, and when"
	}
	places := a.agentPlaces(ag)
	var flows []string
	for id, w := range a.workflows(nil) {
		if w.Tool || (w.Project != "" && w.Project != ag.Project) {
			continue
		}
		flows = append(flows, fmt.Sprintf("  %s — %s: %s", id, w.Name, w.Description))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Set up a routine for an agent in KnockBot: a standing instruction that wakes it "+
		"on a schedule. Build it ONLY from what this agent already has.\n\n")
	fmt.Fprintf(&b, "Agent: %s\nIts job: %s\nIts rules:\n%s\n\n", ag.Name, ag.Job, ag.Operates)
	b.WriteString("What it may use:\n")
	for _, id := range ag.Grants {
		if c := a.reg.Find(id); c != nil {
			fmt.Fprintf(&b, "  %s (%s) — %s\n", c.ID, c.Kind, c.Summary)
		}
	}
	if len(places) > 0 {
		b.WriteString("\nPlaces its connections reach (a check must look inside one of these):\n")
		for _, p := range places {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	if len(flows) > 0 {
		b.WriteString("\nIts workflows (use one when it fits; otherwise leave workflow empty and write details):\n")
		b.WriteString(strings.Join(flows, "\n") + "\n")
	}
	fmt.Fprintf(&b, "\nWhat they asked for:\n%s\n\n", request)
	b.WriteString("Fill in:\n" +
		"title: a few words.\n" +
		"workflow: a workflow id from the list, or empty.\n" +
		"details: if no workflow, the brief for each run - what to do, what done looks like, " +
		"what to leave alone - within its rules. If a workflow, anything specific to this routine, or empty.\n" +
		"schedule: plain words this parser understands, exactly in one of these shapes: " +
		"\"every 30 minutes\", \"every 2 hours\", \"every hour\", \"every day at 08:00\", " +
		"\"weekdays at 18:00\", \"Tuesday and Thursday at 17:00\", \"the 1st Friday of the month at 08:00\", " +
		"\"the last Friday of the month at 17:00\", \"on the 15th of every month at 09:00\", " +
		"\"every day at 09:00 and 17:00\". Use 24-hour times.\n" +
		"check: whether there is work before it spends anything. kind always if it should run every time " +
		"(a report due every Monday). Otherwise not-empty (folders: only folders), changed, contains " +
		"(include: file name glob; match: grep -E pattern; invert: true for files that do NOT contain it), " +
		"new-lines (one file), or command (exits 0 when there is work). Prefer contains over command; " +
		"if items stay in a folder after they are handled, not-empty is wrong. place must be inside one of " +
		"the places listed above. say: the check in one sentence starting with \"when\". Unused fields " +
		"empty or false.\n" +
		"summary: one sentence a person reads before creating it: who does what, when, and only when.\n" +
		"question: if something they asked for is not possible with what this agent has, or you had to " +
		"guess something important, say it here plainly; otherwise empty.")

	bin, err := runner.FindClaude()
	if err != nil {
		return "", err.Error()
	}
	scratch, _ := os.MkdirTemp("", "knockbot-routine-")
	defer os.RemoveAll(scratch)
	out, cost, err := runner.Claude{Bin: bin}.Think(context.Background(), scratch, b.String(),
		strings.Join(strings.Fields(routineDraftSchema), " "))
	if err != nil {
		return "", "the helper did not answer: " + err.Error()
	}
	if cost.CostUSD > 0 {
		cost.Agent, cost.Task = ag.ID, "routine-draft"
		_ = a.led.Record(cost)
	}

	// Checked here, not trusted: a draft that reaches outside the agent's bounds
	// comes back with the reasons attached rather than quietly corrected.
	var draft map[string]any
	if err := json.Unmarshal([]byte(out), &draft); err != nil {
		return "", "the helper's draft could not be read"
	}
	warnings := []string{}
	if s, _ := draft["schedule"].(string); s != "" {
		if _, err := routine.Parse(s); err != nil {
			warnings = append(warnings, "The schedule was not understood: "+err.Error())
		}
	}
	if w, _ := draft["workflow"].(string); w != "" {
		wf, ok := a.workflows(nil)[w]
		if !ok || (wf.Project != "" && wf.Project != ag.Project) {
			warnings = append(warnings, "It named a workflow this agent does not have ("+w+"), so it was removed.")
			draft["workflow"] = ""
		}
	}
	if c, _ := draft["check"].(map[string]any); c != nil {
		kind, _ := c["kind"].(string)
		place, _ := c["place"].(string)
		if kind != "always" && kind != "" && !within(place, places) {
			warnings = append(warnings, "The check looks at "+place+", which is not somewhere this agent's "+
				"connections reach. Point it inside one of them, or give the agent that connection first.")
		}
	}
	draft["warnings"] = warnings
	draft["places"] = places
	res, _ := json.Marshal(draft)
	return string(res), ""
}
