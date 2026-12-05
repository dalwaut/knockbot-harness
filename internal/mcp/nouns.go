package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// The noun tools: one per thing KnockBot holds, each taking an action.
//
// Shaped this way on purpose. ChatGPT freezes a connector's tool definitions
// once it is approved, so a surface of fifteen flat verbs is fifteen things you
// can never change; a surface of six nouns grows by adding a word to an enum,
// which is not a new tool and needs no new approval. Everything here runs
// through the same DoFunc the viewer's buttons call, so a click and a sentence
// typed at ChatGPT cannot drift apart.

// do runs one viewer action. Do returns "" for success and a sentence for a
// refusal, which is the opposite of an error value, so it is wrapped once here
// rather than remembered at thirty call sites.
func (h *Handler) do(action, id, arg string) error {
	if h.Do == nil {
		return fmt.Errorf("this KnockBot was built without the write side wired up")
	}
	if why := h.Do(action, id, arg); why != "" {
		return fmt.Errorf("%s", why)
	}
	return nil
}

func jsonArg(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// ---------------------------------------------------------------- list

func (h *Handler) listAll(args json.RawMessage) (string, bool) {
	var a struct {
		What          string `json:"what"`
		Of            string `json:"of"`
		IncludeClosed bool   `json:"include_closed"`
	}
	_ = json.Unmarshal(args, &a)

	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}

	switch strings.ToLower(strings.TrimSpace(a.What)) {
	case "businesses", "business", "":
		return h.listBusinesses(v), false
	case "agents", "agent":
		return h.listAgentRows(v, a.Of), false
	case "jobs", "job":
		return h.listJobs(v, a.Of, a.IncludeClosed), false
	case "workflows", "workflow":
		return h.listWorkflows(v, a.Of), false
	case "skills", "skill", "capabilities", "connections":
		return h.listSkills(v, a.Of), false
	case "routines", "routine":
		return h.listRoutines(v, a.Of), false
	}
	return fmt.Sprintf("I do not keep a list of %q. Ask for one of: businesses, "+
		"agents, jobs, workflows, skills, routines.", a.What), true
}

func (h *Handler) listBusinesses(v view) string {
	if len(v.Businesses) == 0 {
		return "No businesses yet. Create one with knockbot_businesses action=create."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d business(es):\n", len(v.Businesses))
	for _, biz := range v.Businesses {
		chat := "no Telegram group"
		if biz.ChatID != 0 {
			chat = "Telegram connected"
			if biz.Bot != "" {
				chat += " as @" + biz.Bot
			}
		} else if biz.Bot != "" {
			chat = "bot @" + biz.Bot + " set, group not paired"
		}
		fmt.Fprintf(&b, "- %s%s\n    %d agent(s): %s\n    %s, %d routine(s)\n",
			biz.Name, label(biz.Label), len(biz.Agents),
			list(agentNamesOf(biz)), chat, biz.Routines)
		if len(biz.Profile) > 0 {
			var keys []string
			for k := range biz.Profile {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			fmt.Fprintf(&b, "    described: %s\n", strings.Join(keys, ", "))
		} else {
			b.WriteString("    not described yet (knockbot_businesses action=update)\n")
		}
		if biz.Report != "" {
			fmt.Fprintf(&b, "    report: %s\n", biz.Report)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (h *Handler) listAgentRows(v view, of string) string {
	var rows []string
	for _, biz := range v.Businesses {
		if of != "" && !strings.EqualFold(biz.Name, of) {
			continue
		}
		for _, ag := range biz.Agents {
			open := 0
			for _, j := range ag.Jobs {
				if j.Closed == "" {
					open++
				}
			}
			state := "running"
			if ag.Paused {
				state = "PAUSED"
			}
			row := fmt.Sprintf("- %s (%s) [%s] - %s\n    business: %s, %d open job(s), $%.2f this week\n"+
				"    operates: %s\n    holds: %s",
				ag.ID, ag.Name, state, ag.Job, biz.Name, open, ag.SpentWk,
				oneLine(ag.Operates, 300), list(ag.Grants))
			if ag.Voice != "" {
				row += "\n    voice: " + oneLine(ag.Voice, 120)
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		if of != "" {
			return fmt.Sprintf("No agents in %q. Businesses that exist: %s.",
				of, list(v.businessNames()))
		}
		return "No agents yet. Create one with knockbot_agents action=create."
	}
	return fmt.Sprintf("%d agent(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

func (h *Handler) listJobs(v view, of string, closed bool) string {
	var rows []string
	for _, biz := range v.Businesses {
		for _, ag := range biz.Agents {
			if of != "" && !strings.EqualFold(ag.ID, of) && !strings.EqualFold(biz.Name, of) {
				continue
			}
			for _, j := range ag.Jobs {
				if j.Closed != "" && !closed {
					continue
				}
				row := fmt.Sprintf("- %s [%s] %s\n    agent: %s (%s)", j.ID, j.Status, j.Title, ag.ID, biz.Name)
				if j.Step != "" {
					row += "\n    step: " + j.Step
				}
				if j.Workflow != "" {
					row += "\n    workflow: " + j.Workflow
				}
				if j.Asking != "" {
					row += "\n    ASKING YOU: " + oneLine(j.Asking, 300)
				}
				if j.Spent > 0 {
					row += fmt.Sprintf("\n    spent: $%.2f", j.Spent)
				}
				if j.Closed != "" {
					row += "\n    closed: " + j.Closed
				}
				rows = append(rows, row)
			}
		}
	}
	if len(rows) == 0 {
		where := "anywhere"
		if of != "" {
			where = of
		}
		extra := ""
		if !closed {
			extra = " Pass include_closed:true to see finished ones."
		}
		return fmt.Sprintf("No open jobs in %s.%s", where, extra)
	}
	return fmt.Sprintf("%d job(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

func (h *Handler) listWorkflows(v view, of string) string {
	var rows []string
	for _, w := range v.Workflows {
		if of != "" && !strings.EqualFold(w.Project, of) {
			continue
		}
		rows = append(rows, fmt.Sprintf("- %s (%s) - %s\n    %d step(s), %d checkpoint(s), business: %s",
			w.ID, w.Name, oneLine(w.Summary, 200), w.Steps, w.Gates, dash(w.Project)))
	}
	if len(rows) == 0 {
		return "No workflows yet. Write one with knockbot_workflows action=save."
	}
	return fmt.Sprintf("%d workflow(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

func (h *Handler) listSkills(v view, of string) string {
	var rows []string
	for _, c := range v.Skills {
		if of != "" && !containsFold(c.Projects, of) && !containsFold(c.HeldBy, of) {
			continue
		}
		state := "on"
		if !c.Enabled {
			state = "OFF"
		}
		row := fmt.Sprintf("- %s (%s) [%s, %s] - %s\n    approval: %s, reach: %s",
			c.ID, c.Name, c.Kind, state, oneLine(c.Summary, 200), dash(c.Approval), dash(c.Reach))
		if c.NeedsKey {
			row += "\n    key: " + map[bool]string{true: "set", false: "MISSING"}[c.HasKey]
		}
		if c.BuiltIn {
			row += "\n    built in - nothing to set up, granting it is all there is"
		}
		row += "\n    businesses: " + list(c.Projects) + "\n    held by: " + list(c.HeldBy)
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return "No skills or connections match."
	}
	return fmt.Sprintf("%d skill(s)/connection(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

func (h *Handler) listRoutines(v view, of string) string {
	var rows []string
	for _, biz := range v.Businesses {
		for _, ag := range biz.Agents {
			if of != "" && !strings.EqualFold(ag.ID, of) && !strings.EqualFold(biz.Name, of) {
				continue
			}
			for _, r := range ag.Routines {
				state := "on"
				if !r.Enabled {
					state = "OFF"
				}
				row := fmt.Sprintf("- %s [%s] %s\n    agent: %s (%s)\n    when: %s",
					r.ID, state, r.Title, ag.ID, biz.Name, dash(r.Schedule))
				if r.NextRun != "" {
					row += "\n    next: " + r.NextRun
				}
				if r.Command != "" {
					row += "\n    command: " + r.Command
					if r.Place != "" {
						row += " at " + r.Place
					}
				} else if r.Workflow != "" {
					row += "\n    workflow: " + r.Workflow
				}
				rows = append(rows, row)
			}
		}
	}
	if len(rows) == 0 {
		return "No routines match."
	}
	return fmt.Sprintf("%d routine(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

// ---------------------------------------------------------------- businesses

func (h *Handler) businesses(args json.RawMessage) (string, bool) {
	var a struct {
		Action  string `json:"action"`
		Name    string `json:"name"`
		Label   string `json:"label"`
		Website string `json:"website"`
		Notes   string `json:"notes"`
		Report  string `json:"report"`
		Bot     string `json:"bot"`
		Confirm string `json:"confirm"`
	}
	_ = json.Unmarshal(args, &a)

	action := strings.ToLower(strings.TrimSpace(a.Action))
	if a.Name == "" {
		return "Which business? Pass name. Call knockbot_list what=businesses to see them.", true
	}
	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}
	biz := v.business(a.Name)
	if action != "create" && biz == nil {
		return fmt.Sprintf("No business called %q. These exist: %s.", a.Name, list(v.businessNames())), true
	}
	if biz != nil {
		a.Name = biz.Name // whatever case they typed, act on the real one
	}

	switch action {
	case "create":
		if biz != nil {
			return fmt.Sprintf("%s already exists. Use action=update to change it.", biz.Name), true
		}
		// KnockBot stores a business under one lower-case word. "Test Co" is a
		// reasonable thing to say to a chat client, so it is turned into
		// test-co here and what was typed becomes the label, rather than the
		// call being refused for not knowing the filename rules.
		typed := a.Name
		a.Name = slugish(a.Name)
		if a.Name == "" {
			return fmt.Sprintf("%q does not give me a name to file it under. "+
				"Use letters and numbers.", typed), true
		}
		if a.Label == "" && typed != a.Name {
			a.Label = typed
		}
		if err := h.do("business-add", a.Name, a.Label); err != nil {
			return err.Error(), true
		}
		// A new business with a description in the same breath, because the
		// client has usually been told both at once and a second round trip
		// just to say what the business is invites it being left blank.
		if msg, bad := h.writeProfile(a.Name, nil, profileOf(a.Website, a.Notes), false); msg != "" {
			return fmt.Sprintf("Business %s created, but its description did not save: %s", a.Name, msg), bad
		}
		h.log("*** WRITE ACCEPTED: business " + a.Name + " created over MCP")
		renamed := ""
		if typed != a.Name {
			renamed = fmt.Sprintf(" (filed as %s, because a business name is one "+
				"lower-case word; %q is its label)", a.Name, a.Label)
		}
		return fmt.Sprintf("Business %s created%s.%s\n"+
			"Use %s as the business from now on.\n"+
			"Next: knockbot_agents action=create business=%s to give it an agent, "+
			"and knockbot_businesses action=pair to connect its Telegram group.",
			a.Name, label(a.Label), renamed, a.Name, a.Name), false

	case "update", "describe", "profile":
		// Merged, not replaced: an edit that names only the website must not
		// wipe what the business says about itself.
		if a.Label != "" {
			if err := h.do("business-label", a.Name, a.Label); err != nil {
				return err.Error(), true
			}
		}
		msg, bad := h.writeProfile(a.Name, biz.Profile, profileOf(a.Website, a.Notes), true)
		if msg != "" {
			return msg, bad
		}
		h.log("*** WRITE ACCEPTED: business " + a.Name + " updated over MCP")
		return fmt.Sprintf("%s updated. Read it back with knockbot_list what=businesses.", a.Name), false

	case "report":
		if err := h.do("business-report", a.Name, a.Report); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s's report schedule is now %s.", a.Name, dash(a.Report)), false

	case "telegram":
		if a.Bot == "" {
			return "Pass bot - the token or @name of the Telegram bot this business uses.", true
		}
		if err := h.do("business-telegram", a.Name, a.Bot); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s's bot is set. Now call action=pair to join it to a group.", a.Name), false

	case "pair":
		if err := h.do("business-pair", a.Name, ""); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Pairing started for %s. Read the code with "+
			"knockbot_list what=businesses and send it in the Telegram group.", a.Name), false

	case "disconnect":
		if err := h.do("business-disconnect", a.Name, ""); err != nil {
			return err.Error(), true
		}
		return a.Name + " is no longer connected to Telegram.", false

	case "remove", "delete":
		what := "remove business " + a.Name
		names := agentNamesOf(*biz)
		consequence := fmt.Sprintf("Removing %s deletes the business and its %d agent(s) (%s), "+
			"with their jobs, chat history and routines. This cannot be undone from here.",
			a.Name, len(names), list(names))
		if msg, done, isErr := h.destroy(a.Confirm, what, consequence, "business-remove", a.Name, ""); !done {
			return msg, isErr
		}
		h.log("*** WRITE ACCEPTED: business " + a.Name + " REMOVED over MCP (confirmed)")
		return a.Name + " removed.", false
	}
	return fmt.Sprintf("I cannot %q a business. Actions: create, update, report, "+
		"telegram, pair, disconnect, remove.", a.Action), true
}

// writeProfile sends the description fields as one document. partial keeps
// what is already there for any field the caller did not mention.
func (h *Handler) writeProfile(name string, have, given map[string]string, partial bool) (string, bool) {
	any := false
	for _, v := range given {
		if v != "" {
			any = true
		}
	}
	if !any {
		return "", false
	}
	out := map[string]string{}
	if partial {
		for k, v := range have {
			out[k] = v
		}
	}
	for k, v := range given {
		if v == "" {
			continue
		}
		// A single "-" is how a client clears a field it cannot send empty,
		// because an omitted field has to mean "leave it alone" for a partial
		// edit to be possible at all.
		if v == "-" {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	if err := h.do("business-profile", name, jsonArg(out)); err != nil {
		return err.Error(), true
	}
	return "", false
}

// ---------------------------------------------------------------- agents

func (h *Handler) agents(args json.RawMessage) (string, bool) {
	var a struct {
		Action   string `json:"action"`
		ID       string `json:"id"`
		Business string `json:"business"`
		Name     string `json:"name"`
		Job      string `json:"job"`
		Operates string `json:"operates"`
		Voice    string `json:"voice"`
		Confirm  string `json:"confirm"`
	}
	_ = json.Unmarshal(args, &a)

	action := strings.ToLower(strings.TrimSpace(a.Action))
	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}

	if action == "create" {
		if a.Business == "" {
			return fmt.Sprintf("An agent belongs to a business. Pass business - one of: %s.",
				list(v.businessNames())), true
		}
		if v.business(a.Business) == nil {
			return fmt.Sprintf("No business called %q. These exist: %s.",
				a.Business, list(v.businessNames())), true
		}
		if a.Operates == "" {
			return "Pass operates: how this agent works, including what it must never do. " +
				"The rules travel with every job it runs, so an agent without them is an " +
				"agent without limits and KnockBot refuses it.", true
		}
		if err := h.do("agent-new", v.business(a.Business).Name, jsonArg(map[string]string{
			"id": firstOf(a.ID, a.Name), "name": a.Name, "job": a.Job, "operates": a.Operates,
		})); err != nil {
			return err.Error(), true
		}
		id := firstOf(a.ID, a.Name)
		if a.Voice != "" {
			_ = h.do("voice", slugish(id), a.Voice)
		}
		h.log("*** WRITE ACCEPTED: agent " + id + " created for " + a.Business + " over MCP")
		return fmt.Sprintf("Agent %s created for %s.\nNext: knockbot_skills action=grant "+
			"agent=%s to give it a skill, or knockbot_jobs action=assign agent=%s to put work on it.",
			id, a.Business, slugish(id), slugish(id)), false
	}

	if a.ID == "" {
		return fmt.Sprintf("Which agent? Pass id - one of: %s.", list(v.agentIDs())), true
	}
	ag, biz := v.agent(a.ID)
	if ag == nil {
		return fmt.Sprintf("No agent called %q. These exist: %s.", a.ID, list(v.agentIDs())), true
	}
	id := ag.ID

	switch action {
	case "update", "edit":
		changed := []string{}
		if a.Name != "" {
			if err := h.do("name", id, a.Name); err != nil {
				return err.Error(), true
			}
			changed = append(changed, "name")
		}
		if a.Job != "" {
			if err := h.do("job", id, a.Job); err != nil {
				return err.Error(), true
			}
			changed = append(changed, "job")
		}
		if a.Operates != "" {
			if err := h.do("operates", id, a.Operates); err != nil {
				return err.Error(), true
			}
			changed = append(changed, "operates")
		}
		if a.Voice != "" {
			if err := h.do("voice", id, clear(a.Voice)); err != nil {
				return err.Error(), true
			}
			changed = append(changed, "voice")
		}
		if len(changed) == 0 {
			return "Nothing to change. Pass name, job, operates or voice.", true
		}
		h.log("*** WRITE ACCEPTED: agent " + id + " " + strings.Join(changed, "+") + " changed over MCP")
		return fmt.Sprintf("%s updated: %s.", id, strings.Join(changed, ", ")), false

	case "move":
		if a.Business == "" || v.business(a.Business) == nil {
			return fmt.Sprintf("Move it to which business? One of: %s.", list(v.businessNames())), true
		}
		if err := h.do("agent-move", id, v.business(a.Business).Name); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s moved from %s to %s.", id, biz.Name, a.Business), false

	case "pause":
		if err := h.do("pause", id, "on"); err != nil {
			return err.Error(), true
		}
		return id + " is paused. Nothing new will start; anything running finishes.", false

	case "resume":
		if err := h.do("pause", id, "off"); err != nil {
			return err.Error(), true
		}
		return id + " is running again.", false

	case "delete":
		what := "delete agent " + id
		open := 0
		for _, j := range ag.Jobs {
			if j.Closed == "" {
				open++
			}
		}
		consequence := fmt.Sprintf("Deleting %s (%s, works for %s) removes the agent, its "+
			"chat history and its routines. This cannot be undone from here.",
			id, ag.Name, biz.Name)
		if open > 0 {
			// Said up front, because KnockBot refuses the delete outright while
			// a job is open and finding that out after the yes wastes the ask.
			consequence += fmt.Sprintf("\n\nIt still has %d open job(s), and KnockBot will "+
				"not delete an agent that does. Close or stop them first with "+
				"knockbot_jobs action=close, then delete it.", open)
		}
		if msg, done, isErr := h.destroy(a.Confirm, what, consequence, "agent-delete", id, ""); !done {
			return msg, isErr
		}
		h.log("*** WRITE ACCEPTED: agent " + id + " DELETED over MCP (confirmed)")
		return id + " deleted.", false
	}
	return fmt.Sprintf("I cannot %q an agent. Actions: create, update, move, pause, "+
		"resume, delete.", a.Action), true
}

// ---------------------------------------------------------------- jobs

func (h *Handler) jobs(args json.RawMessage) (string, bool) {
	var a struct {
		Action   string `json:"action"`
		Agent    string `json:"agent"`
		ID       string `json:"id"`
		Title    string `json:"title"`
		Brief    string `json:"brief"`
		Workflow string `json:"workflow"`
		Every    string `json:"every"`
		Text     string `json:"text"`
		Step     string `json:"step"`
		Confirm  string `json:"confirm"`
	}
	_ = json.Unmarshal(args, &a)

	action := strings.ToLower(strings.TrimSpace(a.Action))
	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}

	if action == "assign" || action == "new" {
		if a.Agent == "" {
			return fmt.Sprintf("Which agent should do it? Pass agent - one of: %s.",
				list(v.agentIDs())), true
		}
		ag, biz := v.agent(a.Agent)
		if ag == nil {
			return fmt.Sprintf("No agent called %q. These exist: %s.", a.Agent, list(v.agentIDs())), true
		}
		if a.Title == "" && a.Workflow == "" {
			return "Pass title (one line saying what to do), or workflow to run a recipe.", true
		}
		if err := h.do("job-new", ag.ID, jsonArg(map[string]string{
			"title": a.Title, "brief": a.Brief, "workflow": a.Workflow, "every": a.Every,
		})); err != nil {
			return err.Error(), true
		}
		when := "one-off"
		if a.Every != "" {
			when = "repeating: " + a.Every
		}
		h.log(fmt.Sprintf("*** WRITE ACCEPTED: job for %s (%q, %s) over MCP",
			ag.ID, truncate(firstOf(a.Title, a.Workflow), 60), when))
		return fmt.Sprintf("Given to %s (%s), %s.\n  %s\nIt starts when %s is next free. "+
			"Watch it with knockbot_list what=jobs of=%s.",
			ag.Name, biz.Name, when, firstOf(a.Title, a.Workflow), ag.Name, ag.ID), false
	}

	if a.ID == "" {
		return "Which job? Pass id. Call knockbot_list what=jobs to see them.", true
	}

	switch action {
	case "answer":
		if a.Text == "" {
			return "Pass text - the answer to give it.", true
		}
		if err := h.do("answer", a.ID, a.Text); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Answered %s. It carries on from there.", a.ID), false
	case "approve":
		if err := h.do("approve", a.ID, a.Step); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Approved %s. Whatever was waiting at the gate goes ahead.", a.ID), false
	case "refuse":
		if err := h.do("refuse", a.ID, a.Text); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Refused %s%s.", a.ID, label(a.Text)), false
	case "stop":
		if err := h.do("stop", a.ID, ""); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Stopped %s where it stood. Restart it with action=again.", a.ID), false
	case "close":
		if err := h.do("close", a.ID, ""); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("Closed %s.", a.ID), false
	case "again":
		if err := h.do("again", a.ID, ""); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s is queued to run again.", a.ID), false
	}
	return fmt.Sprintf("I cannot %q a job. Actions: assign, answer, approve, refuse, "+
		"stop, close, again.", a.Action), true
}

// ---------------------------------------------------------------- workflows

func (h *Handler) workflows(args json.RawMessage) (string, bool) {
	var a struct {
		Action   string          `json:"action"`
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		Summary  string          `json:"summary"`
		Business string          `json:"business"`
		Result   string          `json:"result"`
		Steps    json.RawMessage `json:"steps"`
		JSON     string          `json:"json"`
		Confirm  string          `json:"confirm"`
	}
	_ = json.Unmarshal(args, &a)

	action := strings.ToLower(strings.TrimSpace(a.Action))
	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}

	switch action {
	case "save", "create", "update":
		if a.Business != "" && v.business(a.Business) == nil {
			return fmt.Sprintf("No business called %q. These exist: %s.",
				a.Business, list(v.businessNames())), true
		}
		// Two ways in, because a whole workflow is a nested document and a
		// client that can build one should not be made to flatten it, while a
		// client that cannot should still manage the simple case.
		doc := strings.TrimSpace(a.JSON)
		if doc == "" {
			if a.ID == "" || len(a.Steps) == 0 {
				return "Pass json (a whole workflow document), or id + name + result + steps. " +
					"A step is {\"id\":..,\"do\":..}, with \"checkpoint\":true to stop for " +
					"your approval. Read an existing one with action=get to copy its shape.", true
			}
			if strings.TrimSpace(a.Result) == "" {
				// KnockBot refuses a workflow that does not say what done looks
				// like, and it is right to: a recipe with no finish line is how
				// a loop runs until the money is gone. Caught here so the
				// answer names the field rather than quoting the validator.
				return "Pass result: one line saying what done looks like. A workflow " +
					"without it is refused, because nothing can tell whether it finished.", true
			}
			var steps []map[string]any
			if err := json.Unmarshal(a.Steps, &steps); err != nil {
				return "could not read steps: " + err.Error(), true
			}
			for i := range steps {
				normaliseStep(steps[i])
			}
			wf := map[string]any{"id": a.ID, "name": firstOf(a.Name, a.ID),
				"description": a.Summary, "project": a.Business,
				"result": map[string]any{"requirement": a.Result},
				"steps":  steps}
			doc = jsonArg(wf)
		}
		if err := h.do("workflow-save", "", doc); err != nil {
			return err.Error(), true
		}
		h.log("*** WRITE ACCEPTED: workflow saved over MCP")
		return "Workflow saved. Run it with knockbot_jobs action=assign workflow=<id>.", false

	case "get", "read":
		if a.ID == "" {
			return "Which workflow? Pass id. Call knockbot_list what=workflows to see them.", true
		}
		if h.Read == nil {
			return "this KnockBot was built without the read side wired up", true
		}
		body, why := h.Read("workflow-get", a.ID, "")
		if why != "" {
			return why, true
		}
		return body, false

	case "delete", "remove":
		if a.ID == "" {
			return "Which workflow? Pass id.", true
		}
		var found *viewFlow
		for i := range v.Workflows {
			if strings.EqualFold(v.Workflows[i].ID, a.ID) {
				found = &v.Workflows[i]
			}
		}
		if found == nil {
			return fmt.Sprintf("No workflow called %q.", a.ID), true
		}
		what := "delete workflow " + found.ID
		consequence := fmt.Sprintf("Deleting workflow %s (%s, %d steps) removes the recipe. "+
			"Jobs already running it are unaffected; nothing can be started from it again. "+
			"A copy is kept in the workflow folder's .history.", found.ID, found.Name, found.Steps)
		if msg, done, isErr := h.destroy(a.Confirm, what, consequence, "workflow-delete", found.ID, ""); !done {
			return msg, isErr
		}
		h.log("*** WRITE ACCEPTED: workflow " + found.ID + " DELETED over MCP (confirmed)")
		return found.ID + " deleted.", false
	}
	return fmt.Sprintf("I cannot %q a workflow. Actions: save, get, delete.", a.Action), true
}

// ---------------------------------------------------------------- skills

func (h *Handler) skills(args json.RawMessage) (string, bool) {
	var a struct {
		Action     string   `json:"action"`
		ID         string   `json:"id"`
		Agent      string   `json:"agent"`
		Kind       string   `json:"kind"`
		Name       string   `json:"name"`
		Summary    string   `json:"summary"`
		Approval   string   `json:"approval"`
		Businesses []string `json:"businesses"`
		How        string   `json:"how"`
		Where      string   `json:"where"`
		WantsKey   bool     `json:"wants_key"`
		Confirm    string   `json:"confirm"`
	}
	_ = json.Unmarshal(args, &a)

	action := strings.ToLower(strings.TrimSpace(a.Action))
	v, err := h.snapshot()
	if err != nil {
		return err.Error(), true
	}
	capIDs := func() []string {
		var out []string
		for _, c := range v.Skills {
			out = append(out, c.ID)
		}
		sort.Strings(out)
		return out
	}

	switch action {
	case "grant", "revoke":
		if a.Agent == "" {
			return fmt.Sprintf("Which agent? Pass agent - one of: %s.", list(v.agentIDs())), true
		}
		ag, _ := v.agent(a.Agent)
		if ag == nil {
			return fmt.Sprintf("No agent called %q. These exist: %s.", a.Agent, list(v.agentIDs())), true
		}
		if a.ID == "" {
			return fmt.Sprintf("Which skill or connection? Pass id - one of: %s.", list(capIDs())), true
		}
		if err := h.do(action, ag.ID, a.ID); err != nil {
			return err.Error(), true
		}
		h.log("*** WRITE ACCEPTED: " + ag.ID + " " + action + " " + a.ID + " over MCP")
		if action == "grant" {
			return fmt.Sprintf("%s now holds %s.", ag.ID, a.ID), false
		}
		return fmt.Sprintf("%s no longer holds %s.", ag.ID, a.ID), false

	case "create", "update":
		if a.Name == "" && a.ID == "" {
			return "Pass name (and optionally id) for the skill or connection.", true
		}
		for _, p := range a.Businesses {
			if v.business(p) == nil {
				return fmt.Sprintf("No business called %q. These exist: %s.",
					p, list(v.businessNames())), true
			}
		}
		kind := strings.ToLower(firstOf(a.Kind, "skill"))
		if kind != "skill" && kind != "connection" {
			return "kind is either skill (something an agent knows how to do) or " +
				"connection (something it reaches).", true
		}
		// A key is never sent here. It has its own action and its own file, so
		// a secret cannot end up in a chat transcript by accident.
		if err := h.do("cap-save", "", jsonArg(map[string]any{
			"id": a.ID, "new": action == "create", "kind": kind, "name": a.Name,
			"summary": a.Summary, "approval": a.Approval, "projects": a.Businesses,
			"how": a.How, "where": a.Where, "wants_key": a.WantsKey,
		})); err != nil {
			return err.Error(), true
		}
		h.log("*** WRITE ACCEPTED: capability " + firstOf(a.ID, a.Name) + " saved over MCP")
		msg := fmt.Sprintf("%s saved.", firstOf(a.ID, a.Name))
		if a.WantsKey {
			msg += " It wants a key, which cannot be set from here - do that in the " +
				"KnockBot viewer so the secret never enters a chat."
		}
		return msg, false

	case "approval":
		if a.ID == "" {
			return fmt.Sprintf("Which one? Pass id - one of: %s.", list(capIDs())), true
		}
		if err := h.do("approval", a.ID, a.Approval); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s approval is now %s.", a.ID, dash(a.Approval)), false

	case "enable", "disable":
		if a.ID == "" {
			return fmt.Sprintf("Which one? Pass id - one of: %s.", list(capIDs())), true
		}
		var found *viewCap
		for i := range v.Skills {
			if strings.EqualFold(v.Skills[i].ID, a.ID) {
				found = &v.Skills[i]
			}
		}
		if found == nil {
			return fmt.Sprintf("No skill or connection called %q.", a.ID), true
		}
		// cap-toggle flips, so a second enable on something already on would
		// turn it off. Checking first makes the verb mean what it says.
		if found.Enabled == (action == "enable") {
			return fmt.Sprintf("%s is already %sd.", found.ID, action), false
		}
		if err := h.do("cap-toggle", found.ID, ""); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("%s %sd.", found.ID, action), false

	case "delete", "remove":
		if a.ID == "" {
			return fmt.Sprintf("Which one? Pass id - one of: %s.", list(capIDs())), true
		}
		var found *viewCap
		for i := range v.Skills {
			if strings.EqualFold(v.Skills[i].ID, a.ID) {
				found = &v.Skills[i]
			}
		}
		if found == nil {
			return fmt.Sprintf("No skill or connection called %q.", a.ID), true
		}
		what := "delete capability " + found.ID
		consequence := fmt.Sprintf("Deleting %s (%s) takes it off %d agent(s) (%s). "+
			"Any job that depends on it stops being able to do that thing.",
			found.ID, found.Name, len(found.HeldBy), list(found.HeldBy))
		if msg, done, isErr := h.destroy(a.Confirm, what, consequence, "cap-delete", found.ID, ""); !done {
			return msg, isErr
		}
		h.log("*** WRITE ACCEPTED: capability " + found.ID + " DELETED over MCP (confirmed)")
		return found.ID + " deleted.", false
	}
	return fmt.Sprintf("I cannot %q a skill. Actions: grant, revoke, create, update, "+
		"approval, enable, disable, delete.", a.Action), true
}

// ---------------------------------------------------------------- small stuff

// profileOf names the description fields once, in the order the viewer shows them,
// so the two call sites cannot drift.
//
// There were six. Four of them (about, offers, audience, voice) reached no bot's
// prompt and were retired on 2026-10-05; a client still sending one is ignored
// rather than refused, because an approved connector keeps its old schema. See
// cmd/knockbot/bizretire.go and docs/00-STANDARDS.md section 5.
func profileOf(website, notes string) map[string]string {
	return map[string]string{"website": website, "notes": notes}
}

// normaliseStep accepts the obvious guesses for a step's two main fields.
// "instruction" and "gate" are what a model reaches for; KnockBot calls them
// "do" and "checkpoint". Translating beats refusing on a synonym.
func normaliseStep(step map[string]any) {
	for _, alias := range []struct{ from, to string }{
		{"instruction", "do"},
		{"gate", "checkpoint"},
		{"task", "do"},
	} {
		if v, there := step[alias.from]; there {
			if _, taken := step[alias.to]; !taken {
				step[alias.to] = v
			}
			delete(step, alias.from)
		}
	}
}

func agentNamesOf(b viewBiz) []string {
	var out []string
	for _, a := range b.Agents {
		out = append(out, a.ID)
	}
	return out
}

func containsFold(xs []string, s string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func label(s string) string {
	if s == "" {
		return ""
	}
	return " (" + s + ")"
}

func firstOf(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return strings.TrimSpace(x)
		}
	}
	return ""
}

// clear turns the one-character "wipe this" convention into the empty string
// the underlying action wants.
func clear(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

// oneLine is for putting a paragraph in a list row.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
	return truncate(s, n)
}

// slugish mirrors the app layer's slug closely enough to name the agent that
// was just created back to the caller. The store is the authority; this only
// has to be right often enough to be a useful next step.
func slugish(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
