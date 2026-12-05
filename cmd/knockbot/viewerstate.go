package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/server"
	"github.com/dalwaut/knockbot-harness/internal/settings"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
	"github.com/dalwaut/knockbot-harness/internal/usage"
)

// buildCommit is set at link time by deploy/ship.sh. Empty on a build somebody
// made by hand, which is most of them and is fine.
var buildCommit string

// buildID identifies the running binary.
//
// The commit when there is one, because a build the app can name is a build the
// app can say something about - "here is what changed since you last looked"
// needs two commits and a repository, and a modification time is neither.
//
// Otherwise its own modification time, which changes on every install and on
// nothing else. That is enough to know the code moved; it is not enough to say
// what moved, and the viewer says so rather than guessing.
var buildID = sync.OnceValue(func() string {
	if buildCommit != "" {
		return buildCommit
	}
	exe, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	st, err := os.Stat(exe)
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%d-%d", st.ModTime().Unix(), st.Size())
})

// namedBuild is whether the running build is a commit we could look up, rather
// than a modification time we can only compare.
func namedBuild() bool { return buildCommit != "" }

// expired says whether a deadline in RFC3339 has passed. An unparseable one
// counts as expired: a code nobody can read the clock on is not a live offer.
func expired(deadline string, now time.Time) bool {
	if deadline == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, deadline)
	return err != nil || now.After(t)
}

// viewerState builds the whole picture the viewer draws. One shape rather than
// six endpoints: the viewer redraws from a complete picture, so a half-updated
// one is the thing worth avoiding.
func (a *app) viewerState() server.State {
	now := time.Now()
	snap := a.store.Snapshot()

	// Two windows, because they answer different questions. What an agent cost
	// this week is a budget question; what a job cost is the job's whole life,
	// and a job that ran last month did not become free on Monday.
	perJobWeek := map[string]float64{}
	for _, e := range a.led.EntriesSince(usage.StartOfWeek(now)) {
		perJobWeek[e.Task] += e.CostUSD
	}
	perJob := map[string]float64{}
	for _, e := range a.led.EntriesSince(time.Time{}) {
		perJob[e.Task] += e.CostUSD
	}
	spentByAgent := map[string]float64{}
	for _, t := range snap.Tasks {
		spentByAgent[t.Agent] += perJobWeek[t.ID]
	}

	// Developer items: test material is left out of what the app shows unless
	// they are switched on, so the app looks like the product and not the
	// workbench. Test workflows are the ones marked as tools; a job run from one
	// is test material too.
	set := settings.Load(filepath.Join(a.layout.State, "settings.json"))
	flows := a.workflows(nil)
	devJob := func(t store.Task) bool { w, ok := flows[t.Workflow]; return ok && w.Tool }

	byBiz := map[string][]server.Agent{}
	var order []string
	for _, ag := range snap.Agents {
		if ag.Dev && !set.ShowDev {
			continue
		}
		caps := a.reg.Summarise(ag)
		routines := []server.Routine{}
		for _, rt := range a.book.All() {
			if rt.Agent != ag.ID || (rt.Dev && !set.ShowDev) {
				continue
			}
			routines = append(routines, routineView(rt))
		}
		talk := []server.Line{}
		for _, l := range a.chat.For(ag.ID, 80) {
			// The question and its answers decided together, server side, so
			// the viewer has no parser of its own to disagree with Telegram's.
			ask, opts := lineAsk(l.Options, l.Text)
			line := server.Line{
				ID: l.ID, Job: l.Job, Who: l.Who, Text: ask,
				Files: l.Files, Kind: l.Kind, When: l.When,
				Options: opts, PickMany: l.PickMany, Answer: l.Answer,
			}
			for _, st := range l.Progress {
				line.Progress = append(line.Progress, server.Stage{
					ID: st.ID, Label: st.Label, State: st.State,
				})
			}
			if l.Propose != nil {
				line.Propose = &server.Proposal{
					Title: l.Propose.Title, Brief: l.Propose.Brief,
					Started: l.Propose.Started, Declined: l.Propose.Declined,
					Job: l.Propose.Job, Repo: l.Propose.Repo, About: l.Propose.About,
				}
			}
			talk = append(talk, line)
		}
		var jobs []server.Job
		for i := len(snap.Tasks) - 1; i >= 0; i-- {
			t := snap.Tasks[i]
			if t.Agent != ag.ID || (devJob(t) && !set.ShowDev) {
				continue
			}
			j := a.viewerJob(t, perJob[t.ID])
			j.Dev = devJob(t)
			jobs = append(jobs, j)
		}
		if jobs == nil {
			jobs = []server.Job{}
		}
		if _, seen := byBiz[ag.Project]; !seen {
			order = append(order, ag.Project)
		}
		byBiz[ag.Project] = append(byBiz[ag.Project], server.Agent{
			ID: ag.ID, Name: ag.Name, Job: ag.Job, Operates: ag.Operates,
			Paused: a.store.AgentPaused(ag.ID),
			Skills: caps.Skills, Conns: caps.Connections,
			SpentWk: spentByAgent[ag.ID], Voice: ag.Voice,
			Colour: ag.Colour, Shape: ag.Shape, Eyes: ag.Eyes, Grants: ag.Grants,
			Project: ag.Project, Jobs: jobs, Chat: talk, Routines: routines, Dev: ag.Dev,
			ChatStart: ag.ChatStart,
			Handoff:   handoffView(ag.Handoff),
		})
	}

	st := server.State{
		Now:          now.Format(time.RFC3339),
		Build:        buildID(),
		VaultViewer:  strings.TrimSpace(os.Getenv("KNOCKBOT_VAULT_VIEWER")),
		People:       a.peopleRows(),
		Businesses:   []server.Business{},
		Capabilities: []server.Capability{},
	}
	// Every business that exists, not only the ones with an agent in them. A
	// business you have just made and cannot see is a business you make twice.
	for _, name := range a.businessNames() {
		if _, seen := byBiz[name]; !seen {
			order = append(order, name)
			// An empty list, never a nil one. A nil slice is null in JSON, and
			// a viewer that walks it stops dead - one business with no agents
			// froze every screen at once.
			byBiz[name] = []server.Agent{}
		}
	}
	for _, name := range order {
		b := server.Business{Name: name, Agents: byBiz[name]}
		if biz := a.businessNamed(name); biz != nil {
			b.Label = biz.Label
			b.Bot, b.ChatID, b.Forum = biz.Bot, biz.ChatID, biz.Forum
			b.Topics = len(biz.Topics)
			b.Report, b.ReportNext = biz.SpendReport, biz.SpendNext
			// An offer stays open until it is answered or cancelled, so the
			// code is shown for as long as it is worth typing.
			if biz.PairCode != "" && !expired(biz.PairExpires, now) {
				b.PairCode, b.PairExpires = biz.PairCode, biz.PairExpires
			}
			if biz.Bot != "" {
				b.Invite = telegram.InviteLink(biz.Bot)
			}
			if c := biz.Check; c != nil {
				b.Check = &server.ChatCheck{At: c.At, Title: c.Title, Forum: c.Forum,
					Admin: c.Admin, Topics: c.Topics, Missing: c.Missing, Err: c.Err}
			}
			b.Profile = biz.profileMap()
			b.Look = biz.lookMap()
		}
		for _, ag := range b.Agents {
			b.Routines += len(ag.Routines)
		}
		st.Businesses = append(st.Businesses, b)
	}
	holders := map[string][]string{}
	for _, ag := range snap.Agents {
		for _, g := range ag.Grants {
			holders[g] = append(holders[g], ag.ID)
		}
	}
	for _, c := range a.reg.Sorted() {
		if c.Dev && !set.ShowDev {
			continue
		}
		reach := "-"
		if c.Kind == registry.KindConnection {
			switch {
			case c.MCP != nil:
				reach = "server"
			case strings.HasPrefix(c.Credential, "dir:"):
				reach = "folder"
			case strings.HasPrefix(c.Credential, "remote:"):
				reach = "remote"
			default:
				reach = "none"
			}
		}
		how, where := capHow(c)
		project := ""
		if len(c.Projects) == 1 {
			project = c.Projects[0]
		}
		projects := c.Projects
		if projects == nil {
			projects = []string{}
		}
		held := holders[c.ID]
		if held == nil {
			held = []string{}
		}
		secretLoc := strings.HasPrefix(c.Credential, "file:") || strings.HasPrefix(c.Credential, "env:") ||
			strings.HasPrefix(c.Credential, "pass:")
		st.Capabilities = append(st.Capabilities, server.Capability{
			How: how, Where: where, Projects: projects, HeldBy: held, Dev: c.Dev,
			NeedsKey: (secretLoc || c.MCP.Needs()) && !c.BuiltIn,
			BuiltIn:  c.BuiltIn,
			HasKey:   secretLoc && registry.ResolveSecret(c.Credential) != "",
			ID:       c.ID, Kind: string(c.Kind), Name: c.Name, Summary: c.Summary,
			Enabled: c.Enabled, Approval: string(c.Approval), Reach: reach,
			Project: project,
		})
	}
	st.Spend = server.Spend{
		Day:       a.led.Since(usage.StartOfDay(now)).Cost,
		Week:      a.led.Since(usage.StartOfWeek(now)).Cost,
		BudgetDay: a.led.Budget.Day, BudgetWk: a.led.Budget.Week,
		WarnAt: a.led.Budget.WarnAt,
	}
	for id, w := range flows {
		if w.Tool && !set.ShowDev {
			continue
		}
		gates := 0
		var plan []server.PlanStep
		for _, step := range w.Steps {
			gate := step.Checkpoint || step.Approval == "required"
			if gate {
				gates++
			}
			kind := ""
			switch {
			case step.Approval == "required":
				kind = "gate"
			case step.Checkpoint:
				kind = "asks"
			case step.Loop != nil:
				kind = "loop"
			case step.Report != "":
				kind = "report"
			}
			plan = append(plan, server.PlanStep{ID: step.ID, Do: firstNonEmpty(step.Do, step.Report), Gate: gate, Kind: kind})
		}
		st.Workflows = append(st.Workflows, server.Workflow{
			ID: id, Name: w.Name, Summary: w.Description, Steps: len(w.Steps),
			Project: w.Project, Tool: w.Tool, Gates: gates, Plan: plan,
		})
	}
	sort.Slice(st.Workflows, func(i, j int) bool { return st.Workflows[i].ID < st.Workflows[j].ID })
	st.Settings = server.Settings{
		WaitAtGate: set.WaitAtGate, MaxConcurrent: set.MaxConcurrent,
		MaxSteps: set.MaxSteps, MaxRounds: set.MaxRounds, ShowDev: set.ShowDev,
		ShowWorkings: set.ShowWorkings,
	}
	return st
}

func (a *app) viewerJob(t store.Task, spent float64) server.Job {
	j := server.Job{
		ID: t.ID, Title: t.Title, Status: t.Status, Brief: t.Details,
		Asking: t.Asking, GateStep: a.gateStep(t), Step: t.Step, StepNo: t.Steps,
		Round: t.Round, Workflow: t.Workflow, Note: t.Note, Spent: spent,
		NoteBy: t.NoteBy, TimedOut: t.TimedOut, Retried: t.Retried,
		Created: t.Created, Closed: t.Closed, Workspace: t.Workspace, Updated: t.Updated,
	}
	// The same rule the chat follows: if only certain answers are valid, they
	// are offered rather than typed. A list the agent actually gave beats one
	// scraped back out of its prose - the scraper only finds between two and
	// eight numbered lines, so an agent that phrased its choices any other way
	// had them silently dropped.
	if t.Asking != "" && j.GateStep == "" {
		j.Held = t.Held
		if len(t.Options) > 0 {
			j.Options, j.PickMany = t.Options, t.PickMany
			j.WantsWords = t.WantsWords
		} else {
			j.Options = telegram.OfferedAnswers(t.Asking)
		}
	}
	if t.Workspace != "" {
		j.Files = workspaceFiles(t.Workspace)
		// Only for the job being looked at, in practice - a diff per job on
		// every redraw would shell out to git dozens of times a second.
		if !store.Finished(t.Status) || t.Closed == "" {
			if d, err := a.ws.SinceStart(t.Workspace); err == nil && d != "(nothing changed yet)" {
				j.Diff = d
			}
		}
	}
	return j
}

// viewerDo performs one action from the viewer. Same verbs the chat uses, so
// the two surfaces cannot drift into meaning different things by the same name.
func (a *app) viewerDo(log func(string)) server.DoFunc {
	as := a.viewerDoAs(log)
	return func(action, id, arg string) string { return as(action, id, arg, "Dale") }
}

// viewerDoAs is viewerDo naming who acted, so an answer's decision record and
// an approval line say Devon when it was Devon.
func (a *app) viewerDoAs(log func(string)) server.DoAsFunc {
	return func(action, id, arg, by string) string {
		if by == "" {
			by = "Dale"
		}
		switch action {
		case "answer":
			newJobID, d, decided, err := a.replyTo(id, by, arg)
			if err != nil {
				return "no job " + id
			}
			if newJobID != "" {
				// A finished command task has no question standing: the
				// reply started a job instead of settling one never asked.
				log("*** " + newJobID + " started from a reply to " + id)
				a.sayAbout(id, chat.You, arg, "")
				a.sayAbout(newJobID, chat.Agent, "Started "+newJobID+" from that reply.", "settled")
				break
			}
			if decided {
				log(fmt.Sprintf("*** %s: %s (%s)", d.About, yesNo(d.Yes), d.Answer))
			}
			log("*** " + id + " answered from the viewer by " + by + ": " + arg)
			// The choice goes onto the question, not into the conversation as a
			// message of its own. A typed reply is not a choice and still does.
			if !a.markAnswered(id, arg) {
				a.sayAbout(id, chat.You, arg, "")
			}
			a.sayAbout(id, chat.Agent, "Right — carrying on with "+id+".", "settled")
		case "approve":
			if err := a.store.Approve(id, arg); err != nil {
				return err.Error()
			}
			log("*** " + id + ": step " + arg + " approved from the viewer by " + by)
			a.sayAbout(id, chat.You, "Approved by "+by+": "+arg, "approval")
			a.sayAbout(id, chat.Agent, "Thanks — running "+arg+" now.", "settled")
		case "refuse":
			_ = a.store.UpdateTask(id, func(t *store.Task) {
				t.Status = store.StatusCancelled
				t.SetNote("viewer-refused", "approval refused")
				t.StoppedAsking()
				t.Held, t.HeldSince = false, ""
				t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
			})
			log("*** " + id + ": approval refused from the viewer by " + by)
			a.sayAbout(id, chat.You, "Refused.", "approval")
			a.sayAbout(id, chat.System, id+" was called off at the gate.", "")
		case "stop":
			_ = a.store.UpdateTask(id, func(t *store.Task) {
				t.Status = store.StatusCancelled
				t.SetNote("viewer-stopped", "stopped from the viewer")
			})
		case "close":
			if t, ok := a.task(id); ok && !store.Finished(t.Status) {
				_ = a.store.UpdateTask(id, func(x *store.Task) {
					x.Status = store.StatusDone
					x.StoppedAsking()
					x.Held, x.HeldSince = false, ""
					x.Answered, x.AnsweredBy, x.AnsweredAt = "", "", ""
					if x.Note == "" {
						x.SetNote("viewer-closed", "closed while open — you said it was done")
					}
				})
			}
			if err := a.store.Close(id); err != nil {
				return err.Error()
			}
		case "again":
			// The same helper Telegram's "🔁 Again" uses, so the two surfaces
			// (and the MCP route, which comes through here) cannot drift into
			// copying different fields. Both used to drop Command and Place.
			old, fresh, err := a.again(id)
			if err != nil {
				return err.Error()
			}
			log(fmt.Sprintf("*** %s is a re-run of %s", fresh.ID, old.ID))
		case "pause":
			return errText(a.store.PauseAgent(id, arg != "off"))
		case "folder-reveal":
			return a.folderReveal(id, arg, log)
		case "folder-make":
			return a.folderMake(arg, log)
		case "file-drop":
			return a.folderDrop(arg, log)
		case "file-remove":
			return a.folderRemove(arg, log)
		case "handoff":
			return a.setHandoff(id, arg, log)
		case "chat-start":
			on := arg == "on"
			if err := a.updateAgent(id, func(ag *store.Agent) { ag.ChatStart = on }); err != nil {
				return err.Error()
			}
			what := "waits to be started"
			if on {
				what = "starts work asked for in the chat"
			}
			log("*** " + id + " now " + what)
		case "grant", "revoke":
			return a.viewerGrant(id, arg, action == "grant", log)
		case "approval":
			next := registry.Approval(arg)
			if arg == "" {
				c := a.reg.Find(id)
				if c == nil {
					return "no capability " + id
				}
				next = registry.NextApproval(c.Approval)
			}
			if err := a.reg.SetApproval(id, next); err != nil {
				return err.Error()
			}
			log("*** " + id + " now " + string(next) + " (from the viewer)")
		case "cap-toggle":
			c := a.reg.Find(id)
			if c == nil {
				return "no capability " + id
			}
			if err := a.reg.SetEnabled(id, !c.Enabled); err != nil {
				return err.Error()
			}
			log("*** " + id + " " + map[bool]string{true: "disabled", false: "enabled"}[c.Enabled])
		case "operates":
			if strings.TrimSpace(arg) == "" {
				return "an agent needs rules — including what it must never do"
			}
			if err := a.updateAgent(id, func(ag *store.Agent) { ag.Operates = arg }); err != nil {
				return err.Error()
			}
			log("*** " + id + " operating rules changed from the viewer")
		case "job":
			if err := a.updateAgent(id, func(ag *store.Agent) { ag.Job = arg }); err != nil {
				return err.Error()
			}
		case "setting":
			path := filepath.Join(a.layout.State, "settings.json")
			set := settings.Load(path)
			if err := set.Set(id, arg); err != nil {
				return err.Error()
			}
			if err := settings.Save(path, set); err != nil {
				return err.Error()
			}
			log("*** " + id + " set to " + arg + " from the viewer")
		case "budget":
			// A budget is a number you chose, not one of three we offered, so
			// this is the one place the viewer takes typing rather than a tap.
			amount := 0.0
			if arg != "" && arg != "none" {
				v, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(arg), "$"), 64)
				if err != nil || v < 0 {
					return "a budget is an amount in dollars, or none"
				}
				amount = v
			}
			switch id {
			case "day":
				a.led.Budget.Day = amount
			case "week":
				a.led.Budget.Week = amount
			default:
				return "a budget is per day or per week"
			}
			if err := a.led.SaveBudget(); err != nil {
				return err.Error()
			}
			log(fmt.Sprintf("*** %s budget set to $%.2f from the viewer", id, amount))
		case "warn-at":
			var at []float64
			for _, part := range strings.Split(arg, ",") {
				part = strings.TrimSpace(strings.TrimSuffix(part, "%"))
				if part == "" {
					continue
				}
				v, err := strconv.ParseFloat(part, 64)
				if err != nil || v <= 0 {
					return "warnings are percentages, like 50, 80, 100"
				}
				at = append(at, v/100)
			}
			a.led.Budget.WarnAt = at
			if err := a.led.SaveBudget(); err != nil {
				return err.Error()
			}
			log("*** budget warnings set to " + arg + "% from the viewer")
		case "business-add":
			return a.viewerBusinessAdd(id, arg, log)
		case "business-telegram":
			return a.viewerBusinessTelegram(id, arg, log)
		case "business-disconnect":
			return a.viewerBusinessDisconnect(id, log)
		case "business-profile":
			return a.setBusinessProfile(id, arg, log)
		case "business-look":
			return a.setBusinessLook(id, arg, log)
		case "business-logo":
			return a.setBusinessLogo(id, arg, log)
		case "business-label":
			return a.viewerBusinessLabel(id, arg, log)
		case "business-remove":
			return a.viewerBusinessRemove(id, log)
		case "agent-delete":
			return a.viewerAgentDelete(id, log)
		case "agent-move":
			return a.viewerAgentMove(id, arg, log)
		case "agent-order":
			return a.viewerAgentOrder(id, arg, log)
		case "name":
			if strings.TrimSpace(arg) == "" {
				return "an agent needs a name"
			}
			// The Telegram thread carries the agent's name and was set once, at
			// creation. Renaming here and not there left an agent talking in a
			// topic titled with the name it used to have.
			if ag, ok := a.store.Agent(id); ok && ag.Name != arg {
				if why := a.renameTopic(id, ag.Project, arg); why != "" {
					log("    " + why)
				}
			}
			if err := a.updateAgent(id, func(ag *store.Agent) { ag.Name = arg }); err != nil {
				return err.Error()
			}
		case "business-pair":
			return a.viewerBusinessPair(id, log)
		case "business-pair-cancel":
			return a.viewerBusinessPairCancel(id, log)
		case "business-check":
			a.checkChat(id, log)
			return ""
		case "business-report":
			return a.viewerBusinessReport(id, arg, log)
		case "changes":
			return a.viewerChanges(id, arg, log)
		case "wizard-create":
			return a.wizardCreate(arg, log)
		case "cap-secret":
			return a.saveCredential(id, arg, log)
		case "routine-save":
			return a.routineSave(id, arg, log)
		case "routine-toggle":
			if err := a.book.SetEnabled(id, arg == "on"); err != nil {
				return err.Error()
			}
			log("*** routine " + id + " " + map[bool]string{true: "on", false: "paused"}[arg == "on"])
		case "routine-run":
			if err := a.book.RunNow(id); err != nil {
				return err.Error()
			}
			log("*** routine " + id + " asked to run now")
		case "routine-delete":
			if err := a.book.Remove(id); err != nil {
				return err.Error()
			}
			log("*** routine " + id + " removed")
		case "control":
			return a.controlDo(id, log)
		case "dev-mark":
			return a.devMark(arg, log)
		case "cap-save":
			return a.capSave(arg, log)
		case "cap-delete":
			return a.capDelete(id, log)
		case "workflow-save":
			return a.workflowSave(arg, log)
		case "workflow-delete":
			return a.workflowDelete(id, log)
		case "say":
			return a.viewerSay(id, arg, log)
		case "look":
			var in struct {
				Colour string `json:"colour"`
				Shape  int    `json:"shape"`
				Eyes   int    `json:"eyes"`
			}
			if err := json.Unmarshal([]byte(arg), &in); err != nil {
				return "could not read that"
			}
			if err := a.updateAgent(id, func(ag *store.Agent) {
				ag.Colour, ag.Shape, ag.Eyes = in.Colour, in.Shape, in.Eyes
			}); err != nil {
				return err.Error()
			}
			log("*** " + id + " looks different now")
		case "voice":
			if err := a.updateAgent(id, func(ag *store.Agent) { ag.Voice = strings.TrimSpace(arg) }); err != nil {
				return err.Error()
			}
			log("*** " + id + " voice changed from the viewer")
		case "job-new":
			return a.viewerJobNew(id, arg, log)
		case "job-decline":
			return a.viewerJobDecline(id, arg, log)
		case "wiz-conn-create":
			return a.viewerWizConnCreate(id, arg, log)
		case "people-add":
			return a.viewerPersonAdd(arg, log)
		case "people-password":
			return a.viewerPersonPassword(id, arg, log)
		case "people-businesses":
			return a.viewerPersonBusinesses(id, arg, log)
		case "people-admin":
			return a.viewerPersonAdmin(id, arg, log)
		case "people-remove":
			return a.viewerPersonRemove(id, log)
		case "agent-new":
			return a.viewerAgentNew(id, arg, log)
		case "read":
			// Handled by the server, which needs the body rather than a status.
			return ""
		default:
			return "unknown action " + action
		}
		return ""
	}
}

// readFile is the viewer asking to see one file from a job's working copy.
// Confined to that folder: the viewer is local, but "local" is not a reason to
// let a path out of the workspace it belongs to.
func (a *app) readJobFile(id, name string) (string, string) {
	t, ok := a.task(id)
	if !ok {
		return "", "no such job"
	}
	clean := filepath.Base(name)
	dir := t.Workspace
	// "agent:thing.md" is on the agent's own desk rather than in this job's
	// working copy. Anything an agent keeps lives there, which is exactly the
	// output most worth opening - and it used to be unreachable from the
	// conversation, because only the job's copy could be read.
	if rest, ok := strings.CutPrefix(name, "agent:"); ok {
		clean = filepath.Base(rest)
		home, err := a.ws.AgentHome(t.Project, t.Agent)
		if err != nil || home == "" {
			return "", "that agent has no folder of its own"
		}
		dir = home
	}
	if dir == "" {
		return "", "no working copy"
	}
	b, err := os.ReadFile(filepath.Join(dir, clean))
	if err != nil {
		return "", "cannot read " + clean
	}
	if len(b) > 200_000 {
		b = b[:200_000]
	}
	return string(b), ""
}

// viewerGrant is the same change the chat makes, through the same store, so
// the two surfaces cannot drift into disagreeing about who may use what.
func (a *app) viewerGrant(agentID, capID string, grant bool, log func(string)) string {
	if grant && a.reg.Find(capID) == nil {
		return "no capability " + capID
	}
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
			out = append(out, capID)
		}
		snap.Agents[i].Grants = out
		if err := a.store.ReplaceAgents(snap.Agents); err != nil {
			return err.Error()
		}
		log("*** " + agentID + " " + map[bool]string{true: "granted", false: "no longer has"}[grant] +
			" " + capID + " (from the viewer)")
		return ""
	}
	return "no agent " + agentID
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// open launches the viewer as a window rather than a browser tab. The house
// pattern on this fleet: a Chromium --app window has no tabs and no address
// bar, which is the difference between an application and a page.
func (a *app) open(args []string) {
	port := "8787"
	if v := os.Getenv("KNOCKBOT_PORT"); v != "" {
		port = v
	}
	if v := flagValue(args, "--port"); v != "" {
		port = v
	}
	url := "http://127.0.0.1:" + port + "/"

	if !serviceRunning() {
		// Opening the app is how anyone starts it again after shutting it down
		// from Settings - so opening it starts it, rather than explaining how to.
		fmt.Println("Starting KnockBot…")
		if _, err := systemctl("start", unit); err != nil {
			fmt.Println("The service is not installed or would not start. Try ./install.sh")
			return
		}
		for i := 0; i < 20 && !serviceRunning(); i++ {
			time.Sleep(250 * time.Millisecond)
		}
		time.Sleep(700 * time.Millisecond)
	}
	for _, browser := range []string{"chromium", "google-chrome-stable", "google-chrome", "brave"} {
		if path, err := exec.LookPath(browser); err == nil {
			cmd := exec.Command(path, "--app="+url,
				"--class=KnockBot", "--name=KnockBot",
				"--user-data-dir="+filepath.Join(os.Getenv("HOME"), ".local/share/knockbot/window"))
			if err := cmd.Start(); err != nil {
				die(err)
			}
			fmt.Println("KnockBot is open.")
			return
		}
	}
	fmt.Printf("No Chromium-family browser found. Open this yourself:\n\n    %s\n", url)
}

// handoffView is the agent's handoff bounds as the viewer shows them. Always
// present when the agent holds the skill, so the card can be drawn empty rather
// than not at all - "nobody yet" is the state most agents are in.
func handoffView(h *store.Handoff) *server.Handoff {
	if h == nil {
		return nil
	}
	return &server.Handoff{To: h.To, Start: h.Start, Max: h.Cap()}
}

// routineView converts one stored routine into what the viewer is shown for
// it. A pure function rather than a struct literal typed out at its one call
// site, because that literal is exactly the shape that let a field go missing
// silently before: add a field to routine.Routine and forget it here, and the
// viewer draws it blank, with no error anywhere. A routine with a Command
// shows its command where a briefed routine shows its Workflow; one with
// neither shows neither.
func routineView(rt routine.Routine) server.Routine {
	v := server.Routine{
		Dev: rt.Dev,
		ID:  rt.ID, Title: rt.Title, Details: rt.Details, Schedule: rt.Schedule,
		Workflow: rt.Workflow, Command: rt.Command, Place: rt.Place,
		Enabled: rt.Enabled, NextRun: rt.NextRun,
		LastRun: rt.LastRun, Runs: rt.Runs, Skipped: rt.Skipped,
		LastCheck: rt.LastCheck, LastVerdict: rt.LastVerdict,
	}
	if sched, err := routine.Parse(rt.Schedule); err == nil {
		v.Understood = sched.Describe()
	}
	if rt.Check != nil {
		b, _ := json.Marshal(rt.Check)
		_ = json.Unmarshal(b, &v.Check)
	}
	return v
}

// setHandoff records who an agent may give work to, and on what terms. The
// grant says it may hand work over at all; this says to whom, how many a day,
// and whether a person still presses the button.
func (a *app) setHandoff(agentID, raw string, log func(string)) string {
	var in struct {
		To    []string `json:"to"`
		Start bool     `json:"start"`
		Max   int      `json:"max"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	if _, ok := a.store.Agent(agentID); !ok {
		return "no agent " + agentID
	}
	var to []string
	for _, id := range in.To {
		other, ok := a.store.Agent(id)
		if !ok {
			return "no agent " + id
		}
		if id == agentID {
			return "an agent cannot hand work to itself"
		}
		if this, _ := a.store.Agent(agentID); other.Project != this.Project {
			return other.ID + " works for another business"
		}
		to = append(to, id)
	}
	if in.Max < 0 {
		in.Max = store.NoLimit
	}
	if err := a.updateAgent(agentID, func(ag *store.Agent) {
		ag.Handoff = &store.Handoff{To: to, Start: in.Start, Max: in.Max}
	}); err != nil {
		return err.Error()
	}
	how := "offered to you first"
	if in.Start {
		how = "started straight away"
	}
	log("*** " + agentID + " may hand work to " + strings.Join(append([]string{}, to...), ", ") +
		" (" + how + ")")
	return ""
}
