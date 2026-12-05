package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
	"github.com/dalwaut/knockbot-harness/internal/usage"
)

// pending is a conversation in progress - building an agent, or waiting for a
// line of text. Kept on disk so it survives a restart mid-answer.
type pending struct {
	Kind  string            `json:"kind"`  // newagent | editoperates | newjob
	Step  string            `json:"step"`  // which question is outstanding
	Agent string            `json:"agent"` // who it is about
	Draft map[string]string `json:"draft"`
}

func (a *app) setPending(name string, p *pending) {
	_ = a.updateBusiness(name, func(x *business) { x.Pending = p })
}

func (a *app) getPending(name string) *pending {
	if b := a.businessNamed(name); b != nil {
		return b.Pending
	}
	return nil
}

// ---------------------------------------------------------------- roster

func (a *app) tgAgents(name string, b *telegram.Bot) {
	var rows []telegram.AgentRow
	for _, ag := range a.store.Snapshot().Agents {
		if ag.Project != name {
			continue // this group is this business, and nothing else
		}
		caps := a.reg.Summarise(ag)
		rows = append(rows, telegram.AgentRow{
			ID: ag.ID, Name: ag.Name, Job: ag.Job, Project: ag.Project,
			Paused: a.store.AgentPaused(ag.ID), Waiting: a.store.WaitingFor(ag.ID),
			Skills: len(caps.Skills), Conns: len(caps.Connections),
		})
	}
	msg, buttons := telegram.Roster(rows)
	_ = b.SendRows("<b>"+telegram.Escape(name)+"</b>\n"+msg, buttons)
}

func (a *app) tgAgentCard(name string, b *telegram.Bot, id string) {
	ag, ok := a.store.Agent(id)
	if !ok {
		_ = b.Send("No agent <code>"+telegram.Escape(id)+"</code>.", nil)
		return
	}
	caps := a.reg.Summarise(ag)
	c := telegram.AgentCard{
		ID: ag.ID, Name: ag.Name, Job: ag.Job, Operates: ag.Operates,
		Project: ag.Project, Paused: a.store.AgentPaused(ag.ID),
		Skills: caps.Skills, Conns: caps.Connections,
		Waiting: a.store.WaitingFor(ag.ID),
		SpentWk: a.spentByAgent(ag.ID),
	}
	_ = b.SendRows(c.Render(), c.Buttons())
}

func (a *app) spentByAgent(id string) float64 {
	return a.led.ByAgent(usage.StartOfWeek(time.Now()))[id].Cost
}

// ------------------------------------------------------------ capabilities

func (a *app) tgCaps(name string, b *telegram.Bot, agentID string) {
	ag, ok := a.store.Agent(agentID)
	if !ok {
		_ = b.Send("No agent <code>"+telegram.Escape(agentID)+"</code>.", nil)
		return
	}
	granted := map[string]bool{}
	for _, g := range ag.Grants {
		granted[g] = true
	}
	var rows []telegram.CapRow
	for _, c := range a.reg.Sorted() {
		rows = append(rows, telegram.CapRow{
			ID: c.ID, Kind: string(c.Kind), Granted: granted[c.ID],
			Approval: string(c.Approval),
		})
	}
	msg, buttons := telegram.CapToggles(agentID, rows)
	_ = b.SendRows(msg, buttons)
}

func (a *app) tgGrant(name string, b *telegram.Bot, agentID, capID string, grant bool, log func(string)) {
	snap := a.store.Snapshot()
	for i := range snap.Agents {
		if snap.Agents[i].ID != agentID {
			continue
		}
		out := snap.Agents[i].Grants[:0]
		for _, g := range snap.Agents[i].Grants {
			if g != capID {
				out = append(out, g)
			}
		}
		if grant {
			if a.reg.Find(capID) == nil {
				_ = b.Send("No capability <code>"+telegram.Escape(capID)+"</code>.", nil)
				return
			}
			out = append(out, capID)
		}
		snap.Agents[i].Grants = out
		if err := a.store.ReplaceAgents(snap.Agents); err != nil {
			_ = b.Send("Could not: "+telegram.Escape(err.Error()), nil)
			return
		}
		word := "granted"
		if !grant {
			word = "no longer has"
		}
		log(fmt.Sprintf("*** %s %s %s (from Telegram)", agentID, word, capID))
		a.tgCaps(name, b, agentID)
		return
	}
	_ = b.Send("No agent <code>"+telegram.Escape(agentID)+"</code>.", nil)
}

// ------------------------------------------------------------ the builder

// tgNewAgent walks the three fields an agent is: a short name, one main job,
// and how it operates. The limits go in that third field rather than a setting
// screen, because an orchestrator that can read them will honour them.
func (a *app) tgNewAgent(name string, b *telegram.Bot) {
	a.setPending(name, &pending{Kind: "newagent", Step: "name",
		Draft: map[string]string{"project": name}})
	_ = b.Send("<b>New agent for "+telegram.Escape(name)+"</b>\n\n"+
		"What should it be called? One word, lower case — "+
		"<code>poster</code>, <code>analytics</code>, <code>inbox</code>.", nil)
}

// tgPending handles the next typed line of a conversation in progress.
// Returns true when it consumed the message.
func (a *app) tgPending(name string, b *telegram.Bot, text string, log func(string)) bool {
	p := a.getPending(name)
	if p == nil {
		return false
	}
	text = strings.TrimSpace(text)
	if strings.EqualFold(text, "cancel") {
		a.setPending(name, nil)
		_ = b.Send("Dropped it.", nil)
		return true
	}

	switch p.Kind {
	case "newagent":
		return a.tgNewAgentStep(name, b, p, text, log)
	case "editoperates":
		_ = a.updateAgent(p.Agent, func(ag *store.Agent) { ag.Operates = text })
		a.setPending(name, nil)
		log("*** " + p.Agent + " operating rules changed from Telegram")
		_ = b.Send("Updated.", nil)
		a.tgAgentCard(name, b, p.Agent)
		return true
	case "newjob":
		// A title with no brief is not a job. Running one means an agent
		// inventing the work, which is expensive and usually wrong.
		if len(strings.Fields(text)) < 5 && !strings.Contains(text, "\n") {
			_ = b.Send("That is a title, not a brief. Say what it should actually "+
				"do — what to work from, what done looks like, what not to touch.\n"+
				"<i>Send</i> <code>cancel</code> <i>to drop it.</i>", nil)
			return true
		}
		if p.Draft["project"] == "" {
			a.setPending(name, nil)
			_ = b.Send("<b>"+telegram.Escape(a.agentName(p.Agent))+"</b> has no business "+
				"set, so a job has nowhere to live. Set one first.", nil)
			return true
		}
		a.setPending(name, nil)
		// The first line is the title; the rest is the brief. Keeping the whole
		// message as the brief repeats the title back inside it, which reads
		// like the job was told the same thing twice.
		title, brief := splitTitle(text)
		t, err := a.store.AddTask(store.Task{
			Agent: p.Agent, Project: p.Draft["project"], Title: title,
			Details: brief, Source: "telegram",
		})
		if err != nil {
			_ = b.Send("Could not: "+telegram.Escape(err.Error()), nil)
			return true
		}
		briefFile := fmt.Sprintf("# %s\n\n- task: %s\n- agent: %s\n\n## Brief\n\n%s\n",
			t.Title, t.ID, t.Agent, brief)
		if dir, err := a.ws.Job(t.Project, t.ID, briefFile); err == nil {
			_ = a.store.SetTaskWorkspace(t.ID, dir)
		}
		log(fmt.Sprintf("*** %s assigned to %s from Telegram", t.ID, t.Agent))
		msg := "<code>" + t.ID + "</code> is on " + telegram.Escape(a.agentName(p.Agent)) + "'s list."
		rows := telegram.Rows{{{Label: "Open", Data: telegram.VerbOpen + ":" + t.ID}}}
		// A job handed to a paused agent goes nowhere. Saying so now beats
		// letting it sit while somebody waits for a reply that cannot come.
		if a.store.AgentPaused(p.Agent) {
			msg += "\n\n⏸ <b>" + telegram.Escape(a.agentName(p.Agent)) +
				" is paused</b>, so it will not start. Resume it to let this run."
			rows[0] = append(rows[0], telegram.Button{Label: "▶ Resume agent",
				Data: telegram.VerbPause + ":" + p.Agent})
		}
		_ = b.SendRows(msg, rows)
		return true
	}
	return false
}

func (a *app) tgNewAgentStep(name string, b *telegram.Bot, p *pending, text string, log func(string)) bool {
	switch p.Step {
	case "name":
		id := strings.ToLower(strings.Fields(text)[0])
		if _, exists := a.store.Agent(id); exists {
			_ = b.Send("There is already an agent called <code>"+id+"</code>. Another name?", nil)
			return true
		}
		p.Draft["id"] = id
		p.Step = "job"
		a.setPending(name, p)
		_ = b.Send("<b>"+telegram.Escape(id)+"</b>. What is its one main job?\n"+
			"<i>One line — \"bookkeeping and invoice chasing\".</i>", nil)
	case "job":
		p.Draft["job"] = text
		p.Step = "operates"
		a.setPending(name, p)
		_ = b.Send("How does it operate — and what must it <b>never</b> do?\n\n"+
			"<i>This is the part that travels with every job, so write the limits "+
			"here rather than assuming them. For example: \"Reconcile against the "+
			"bank export. Flag anything unmatched. Never send an email without "+
			"approval.\"</i>", nil)
	case "operates":
		// No question about which business: the group is the business, which
		// is the whole point of a bot per business.
		id := p.Draft["id"]
		display := titleOf(id)
		snap := a.store.Snapshot()
		snap.Agents = append(snap.Agents,
			a.newAgent(id, display, p.Draft["job"], text, name))
		if err := a.store.ReplaceAgents(snap.Agents); err != nil {
			_ = b.Send("Could not: "+telegram.Escape(err.Error()), nil)
			a.setPending(name, nil)
			return true
		}
		a.setPending(name, nil)
		log("*** agent " + id + " created for " + name + " from Telegram")

		// Its thread is made now rather than at its first knock, so there is
		// somewhere to talk to it straight away.
		if thread := a.topicFor(name, b, id); thread != 0 {
			_ = b.Send("<b>"+telegram.Escape(display)+"</b> created, with its own topic.", nil)
		} else {
			_ = b.Send("<b>"+telegram.Escape(display)+"</b> created.", nil)
		}
		_ = b.Send("It has no skills or connections yet — that is the next thing.", nil)
		a.tgCaps(name, b, id)
	}
	return true
}

func (a *app) updateAgent(id string, fn func(*store.Agent)) error {
	snap := a.store.Snapshot()
	for i := range snap.Agents {
		if snap.Agents[i].ID == id {
			fn(&snap.Agents[i])
			return a.store.ReplaceAgents(snap.Agents)
		}
	}
	return fmt.Errorf("no agent %q", id)
}

// splitTitle takes the first line as the title and the rest as the brief. A
// single line is both - it is all there is.
func splitTitle(text string) (title, brief string) {
	text = strings.TrimSpace(text)
	first, rest, found := strings.Cut(text, "\n")
	title = strings.TrimSpace(first)
	if len(title) > 70 {
		title = title[:69] + "…"
	}
	if !found || strings.TrimSpace(rest) == "" {
		return title, text
	}
	return title, strings.TrimSpace(rest)
}

func firstLineOf(s string) string {
	line := strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	if len(line) > 70 {
		line = line[:69] + "…"
	}
	return line
}
