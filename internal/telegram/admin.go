package telegram

import (
	"fmt"
	"strings"
)

// Admin verbs. These live in General rather than in an agent's thread: they are
// about the agents, not addressed to one.
const (
	VerbAgents    = "ag"  // the roster
	VerbAgent     = "agO" // open one
	VerbAgentNew  = "agN" // build a new one
	VerbAgentJob  = "agJ" // give it work
	VerbAgentCaps = "agC" // what it may use
	VerbGrant     = "gr"  // grant a capability
	VerbRevoke    = "rv"  // take one away
	VerbAgentEdit = "agE" // change how it operates
	VerbApproval  = "ap"  // cycle what must happen before a capability is used
	VerbClose     = "cl"  // done with it: read, and put away
	VerbApprove   = "ok"  // let a gated step run
	VerbReject    = "no"  // refuse it, and stop the job
)

// Commands is the published menu.
func Commands() []Command {
	return []Command{
		{"jobs", "What is running and what needs you"},
		{"agents", "The agents, and what each may use"},
		{"newagent", "Build a new agent"},
		{"spend", "What it has cost today and this week"},
		{"help", "What you can do here"},
	}
}

// AgentRow is one agent on the roster.
type AgentRow struct {
	ID      string
	Name    string
	Job     string
	Project string
	Paused  bool
	Waiting int
	Skills  int
	Conns   int
}

// Roster renders the agents with a button each.
func Roster(rows []AgentRow) (string, Rows) {
	if len(rows) == 0 {
		return "No agents yet.\n<i>Build one:</i> /newagent",
			Rows{{{Label: "+ New agent", Data: VerbAgentNew}}}
	}
	var out strings.Builder
	out.WriteString("<b>Agents</b>\n")
	var buttons Rows
	var row []Button
	for _, a := range rows {
		state := "•"
		if a.Paused {
			state = "⏸"
		}
		fmt.Fprintf(&out, "\n%s <b>%s</b> — %s\n     <i>%s · %d skill(s), %d connection(s)",
			state, Escape(a.Name), Escape(trim(a.Job, 44)), Escape(orDash(a.Project)),
			a.Skills, a.Conns)
		if a.Waiting > 0 {
			fmt.Fprintf(&out, " · %d waiting", a.Waiting)
		}
		out.WriteString("</i>\n")
		row = append(row, Button{Label: trim(a.Name, 14), Data: VerbAgent + ":" + a.ID})
		if len(row) == 3 {
			buttons = append(buttons, row)
			row = nil
		}
	}
	if len(row) > 0 {
		buttons = append(buttons, row)
	}
	buttons = append(buttons, []Button{
		{Label: "+ New agent", Data: VerbAgentNew},
		{Label: "📋 Jobs", Data: VerbBoard},
	})
	return out.String(), buttons
}

// AgentCard is one agent, opened.
type AgentCard struct {
	ID       string
	Name     string
	Job      string
	Operates string
	Project  string
	Paused   bool
	Skills   []string
	Conns    []string
	Waiting  int
	SpentWk  float64
}

func (c AgentCard) Render() string {
	var b strings.Builder
	state := "working"
	if c.Paused {
		state = "paused"
	}
	fmt.Fprintf(&b, "<b>%s</b> — %s\n<code>%s</code> · %s · %s",
		Escape(c.Name), Escape(c.Job), c.ID, Escape(orDash(c.Project)), state)
	if c.SpentWk > 0 {
		fmt.Fprintf(&b, " · $%.2f this week", c.SpentWk)
	}
	fmt.Fprintf(&b, "\n\n<b>How it operates</b>\n%s\n", Escape(c.Operates))
	fmt.Fprintf(&b, "\n<b>Skills</b> %s\n<b>Connections</b> %s\n",
		Escape(list(c.Skills)), Escape(list(c.Conns)))
	if c.Waiting > 0 {
		fmt.Fprintf(&b, "\n<i>%d job(s) waiting</i>", c.Waiting)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (c AgentCard) Buttons() Rows {
	pause := Button{Label: "⏸ Pause", Data: VerbPause + ":" + c.ID}
	if c.Paused {
		pause = Button{Label: "▶ Resume", Data: VerbPause + ":" + c.ID}
	}
	return Rows{
		{{Label: "＋ Give it work", Data: VerbAgentJob + ":" + c.ID},
			{Label: "🔑 What it may use", Data: VerbAgentCaps + ":" + c.ID}},
		{{Label: "✎ How it operates", Data: VerbAgentEdit + ":" + c.ID}, pause},
		{{Label: "← Agents", Data: VerbAgents}},
	}
}

// CapRow is one capability and whether this agent has it.
type CapRow struct {
	ID       string
	Kind     string
	Granted  bool
	Approval string
}

// ApprovalLabel is how a level reads on a button.
func ApprovalLabel(a string) string {
	switch a {
	case "required":
		return "⚠ asks you"
	case "never":
		return "✋ you do it"
	default:
		return "▶ just does it"
	}
}

// CapToggles renders the registry as toggles for one agent: whether it is
// granted, and what has to happen when it is used. Both are policy decisions
// and both belong here; creating a capability is the part that handles keys and
// stays at the desk.
func CapToggles(agentID string, caps []CapRow) (string, Rows) {
	var out strings.Builder
	fmt.Fprintf(&out, "<b>What %s may use</b>\n"+
		"<i>Left: grant or take away. Right: what happens when it is used.</i>\n",
		Escape(agentID))
	var rows Rows
	for _, c := range caps {
		mark := "○"
		verb := VerbGrant
		if c.Granted {
			mark = "●"
			verb = VerbRevoke
		}
		rows = append(rows, []Button{
			{Label: mark + " " + trim(c.ID, 18), Data: verb + ":" + agentID + ":" + c.ID},
			{Label: ApprovalLabel(c.Approval), Data: VerbApproval + ":" + agentID + ":" + c.ID},
		})
	}
	out.WriteString("\n● granted   ○ not granted\n" +
		"▶ just does it   ⚠ stops and asks you   ✋ you do it, always")
	rows = append(rows, []Button{{Label: "← Agent", Data: VerbAgent + ":" + agentID}})
	return out.String(), rows
}

func list(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
