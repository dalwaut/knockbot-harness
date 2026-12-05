package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/repo"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// Setting a business up from the viewer. The bot token is a credential, and
// the rule is that credentials never travel through a chat - the viewer is the
// desk, not a chat: it runs on this machine and answers 404 to anything
// arriving through the tunnel. So the token may be typed here, and nowhere else.

// backfillBotNames asks Telegram once, at startup, for the @username of any
// business that was set up before the name was worth remembering. One call per
// business, never per state read: drawing a screen should not depend on a
// network that might be down.
func (a *app) backfillBotNames(log func(string)) {
	for _, name := range a.businessNames() {
		if b := a.businessNamed(name); b == nil || b.Bot != "" {
			continue
		}
		token, err := a.readToken(name)
		if err != nil {
			continue
		}
		who, err := telegram.New(token, 0).Me()
		if err != nil {
			log("    could not ask Telegram who " + name + "'s bot is: " + err.Error())
			continue
		}
		_ = a.updateBusiness(name, func(b *business) { b.Bot = who })
	}
}

// viewerBusinessAdd makes a business. Nothing else is required: Telegram is a
// connection a business may have, not what a business is. The harness runs
// entirely from the viewer, and a knock that has nowhere else to go lands there.
func (a *app) viewerBusinessAdd(name, label string, log func(string)) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || strings.ContainsAny(name, " /\\") {
		return "a business name is one word, lower case — boxwood, vela"
	}
	if a.businessNamed(name) != nil {
		return name + " already exists"
	}
	if err := a.updateBusiness(name, func(b *business) {
		b.Name, b.Label = name, strings.TrimSpace(label)
	}); err != nil {
		return err.Error()
	}
	log("*** business " + name + " added from the viewer")
	return ""
}

// viewerBusinessTelegram attaches a bot to an existing business. The token is
// proved against Telegram before anything is written, and never echoed back -
// not in part, and not in an error: a reply is a place a secret ends up
// written down.
func (a *app) viewerBusinessTelegram(name, token string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "a bot token is required — @BotFather gives you one"
	}
	who, err := telegram.New(token, 0).Me()
	if err != nil {
		return "Telegram rejected that token"
	}
	if err := a.writeToken(name, token); err != nil {
		return err.Error()
	}
	if err := a.updateBusiness(name, func(b *business) { b.Bot = who }); err != nil {
		return err.Error()
	}
	log("*** " + name + " connected to Telegram as @" + who)
	return a.viewerBusinessPair(name, log)
}

// viewerBusinessDisconnect takes a business off Telegram without touching its
// agents, jobs or history. The token file is deleted rather than orphaned: a
// credential nobody is using is a credential nobody is watching.
func (a *app) viewerBusinessDisconnect(name string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	if err := os.Remove(a.tokenPathFor(name)); err != nil && !os.IsNotExist(err) {
		return err.Error()
	}
	if err := a.updateBusiness(name, func(b *business) {
		b.Bot, b.ChatID, b.Forum = "", 0, false
		b.Topics, b.Board, b.Pending = nil, nil, nil
		b.PairCode, b.PairExpires = "", ""
	}); err != nil {
		return err.Error()
	}
	log("*** " + name + " taken off Telegram from the viewer")
	return ""
}

// viewerBusinessLabel renames what a business is called on screen. The id it
// was made with never changes: it is in every job, every workspace path and
// every file on disk.
func (a *app) viewerBusinessLabel(name, label string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	if err := a.updateBusiness(name, func(b *business) { b.Label = strings.TrimSpace(label) }); err != nil {
		return err.Error()
	}
	log("*** " + name + " renamed to " + label)
	return ""
}

// viewerBusinessRemove deletes a business. It refuses while agents still belong
// to it: an agent whose business has gone is an agent whose jobs have nowhere
// to live, and the failure would surface much later as a job that cannot start.
func (a *app) viewerBusinessRemove(name string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	var held []string
	for _, ag := range a.store.Snapshot().Agents {
		if ag.Project == name {
			held = append(held, ag.Name)
		}
	}
	if len(held) > 0 {
		return name + " still has " + strings.Join(held, ", ") + " in it — delete or move them first"
	}
	if err := os.Remove(a.tokenPathFor(name)); err != nil && !os.IsNotExist(err) {
		return err.Error()
	}
	if err := deleteBusiness(a, name); err != nil {
		return err.Error()
	}
	log("*** business " + name + " deleted from the viewer")
	return ""
}

// viewerAgentDelete removes an agent. Its finished jobs stay in the record -
// they are evidence of what was done, and deleting somebody does not undo it -
// but an agent with work in flight cannot be deleted out from under it.
func (a *app) viewerAgentDelete(id string, log func(string)) string {
	ag, ok := a.store.Agent(id)
	if !ok {
		return "no agent " + id
	}
	var live int
	for _, t := range a.store.Snapshot().Tasks {
		if t.Agent == id && !store.Finished(t.Status) {
			live++
		}
	}
	if live > 0 {
		return fmt.Sprintf("%s still has %d job(s) open — close or stop them first", ag.Name, live)
	}
	snap := a.store.Snapshot()
	out := snap.Agents[:0]
	for _, other := range snap.Agents {
		if other.ID != id {
			out = append(out, other)
		}
	}
	if err := a.store.ReplaceAgents(out); err != nil {
		return err.Error()
	}
	// Its Telegram thread goes with it. Deleting an agent used to leave a topic
	// titled after somebody who no longer exists, still accepting messages nothing
	// would ever answer - and a stale entry in the business's topic map that a new
	// agent with the same id would silently inherit.
	for _, line := range a.moveTopic(id, ag.Project, "") {
		log("    " + line)
	}
	// Its routines have nothing to run them.
	for _, rt := range a.book.All() {
		if rt.Agent == id {
			_ = a.book.Remove(rt.ID)
			log("    routine " + rt.ID + " removed with it")
		}
	}
	log("*** agent " + id + " deleted from the viewer")
	return ""
}

// viewerAgentMove hands an agent to another business. Its finished jobs keep
// the business they were done for, because that is what happened.
func (a *app) viewerAgentMove(id, project string, log func(string)) string {
	agent, ok := a.store.Agent(id)
	if !ok {
		return "no agent " + id
	}
	if a.businessNamed(project) == nil {
		return "no business " + project
	}
	from := agent.Project
	if err := a.updateAgent(id, func(ag *store.Agent) { ag.Project = project }); err != nil {
		return err.Error()
	}
	// The same move the CLI makes. This used to set the project and nothing else,
	// so the agent arrived in its new business without the desk holding everything
	// it had learned, and its routines went on firing work into the old one.
	if from != project {
		for _, line := range a.moveAgentBelongings(id, from, project) {
			log("    " + line)
		}
	}
	log("*** agent " + id + " moved to " + project)
	return ""
}

// viewerAgentOrder puts one business's agents in the order somebody dragged
// them into. The order the rail draws is the order the agents sit in the store,
// so there is no field to add and nothing new to copy across into the viewer's
// structs - the list itself is the setting.
//
// It permutes only the agents it was given, and only among the slots those
// agents already occupy. Two things fall out of that, both of which a simpler
// "replace the whole slice" version got wrong:
//
//   - A dev agent hidden from the viewer keeps its exact place. The browser
//     cannot name an agent it was never sent, and a reorder that appended the
//     ones it did not name would shuffle them every time.
//   - The businesses keep their order on screen. Which business heading comes
//     first is decided by where its first agent sits in this slice, and leaving
//     every slot with the same owner leaves that untouched.
func (a *app) viewerAgentOrder(project, list string, log func(string)) string {
	if a.businessNamed(project) == nil {
		return "no business " + project
	}
	var want []string
	for _, id := range strings.Split(list, ",") {
		if id = strings.TrimSpace(id); id != "" {
			want = append(want, id)
		}
	}
	if len(want) < 2 {
		return "an order needs at least two agents"
	}
	snap := a.store.Snapshot()
	// Where each named agent is now. An id that is not in this business - or not
	// an agent at all - is refused rather than skipped: a list that is quietly
	// half applied leaves the rail showing an order nothing agrees with.
	at := map[string]int{}
	for i, ag := range snap.Agents {
		if ag.Project == project {
			at[ag.ID] = i
		}
	}
	seen := map[string]bool{}
	slots := make([]int, 0, len(want))
	for _, id := range want {
		i, ok := at[id]
		if !ok {
			return id + " is not an agent of " + project
		}
		if seen[id] {
			return id + " is named twice"
		}
		seen[id] = true
		slots = append(slots, i)
	}
	sort.Ints(slots)

	agents := append([]store.Agent(nil), snap.Agents...)
	for n, id := range want {
		agents[slots[n]] = snap.Agents[at[id]]
	}
	if err := a.store.ReplaceAgents(agents); err != nil {
		return err.Error()
	}
	log("*** " + project + " agents reordered from the viewer: " + strings.Join(want, ", "))
	return ""
}

// viewerBusinessPair posts a code for the group to claim. It does not poll:
// the service is already polling, and two pollers steal each other's updates.
func (a *app) viewerBusinessPair(name string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	if _, err := a.readToken(name); err != nil {
		return name + " has no bot token yet"
	}
	code := fmt.Sprintf("knock-%04d", time.Now().UnixNano()%10000)
	// No deadline. Three minutes was less time than making a group, turning
	// Topics on and promoting a bot takes, so the offer expired mid-setup and
	// the viewer stopped showing the code it had just handed out. It ends when
	// a group is claimed or the offer is cancelled.
	err := a.updateBusiness(name, func(b *business) {
		b.PairCode = code
		b.PairExpires = ""
	})
	if err != nil {
		return err.Error()
	}
	log("*** " + name + " waiting to be paired with " + code)
	return ""
}

// viewerBusinessPairCancel closes an open offer. An offer with no deadline
// needs a way out, or a business sits forever advertising a code nobody is
// going to type.
func (a *app) viewerBusinessPairCancel(name string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	if err := a.updateBusiness(name, func(b *business) {
		b.PairCode, b.PairExpires = "", ""
	}); err != nil {
		return err.Error()
	}
	log("*** " + name + " stopped waiting to be paired")
	return ""
}

// viewerBusinessReport sets when the weekly cost goes to the group.
func (a *app) viewerBusinessReport(name, every string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	if every == "" || every == "off" {
		if err := a.updateBusiness(name, func(b *business) { b.SpendReport, b.SpendNext = "", "" }); err != nil {
			return err.Error()
		}
		log("*** " + name + " weekly spend report off")
		return ""
	}
	sched, err := routine.Parse(every)
	if err != nil {
		return err.Error()
	}
	next := sched.Next(time.Now())
	if err := a.updateBusiness(name, func(b *business) {
		b.SpendReport = every
		b.SpendNext = next.Format("2006-01-02T15:04:05")
	}); err != nil {
		return err.Error()
	}
	log("*** " + name + " weekly spend report: " + every)
	return ""
}

// viewerAgentNew creates an agent in a business, and its topic with it, so
// there is somewhere to talk to it before it is asked to do anything.
func (a *app) viewerAgentNew(project, payload string, log func(string)) string {
	var in struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Job      string `json:"job"`
		Operates string `json:"operates"`
	}
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return "could not read that form"
	}
	// "Vela Writer" is a perfectly good thing to type, and refusing it for not
	// being "vela-writer" is the harness being fussy about its own filenames.
	id := slug(in.ID)
	if id == "" {
		return "give it an id — a short name like writer or ledger"
	}
	if strings.TrimSpace(in.Name) == "" && strings.ContainsAny(in.ID, " _") {
		in.Name = strings.TrimSpace(in.ID)
	}
	if _, exists := a.store.Agent(id); exists {
		return "there is already an agent called " + id
	}
	if project == "" || a.businessNamed(project) == nil {
		return "an agent belongs to a business, and that one does not exist"
	}
	if strings.TrimSpace(in.Job) == "" {
		return "say its one main job, in a line"
	}
	// The rules travel with every job it ever runs. An agent with none is an
	// agent with no limits, so this is refused rather than defaulted.
	if strings.TrimSpace(in.Operates) == "" {
		return "say how it operates — including what it must never do"
	}
	snap := a.store.Snapshot()
	snap.Agents = append(snap.Agents,
		a.newAgent(id, in.Name, in.Job, in.Operates, project))
	if err := a.store.ReplaceAgents(snap.Agents); err != nil {
		return err.Error()
	}
	log("*** agent " + id + " created for " + project + " from the viewer")
	if b, _ := a.botFor(project); b != nil {
		if thread := a.topicFor(project, b, id); thread != 0 {
			log("    " + id + " has its own topic in " + project + "'s group")
		}
	}
	return ""
}

// slug turns a name into an id: lower case, words joined by hyphens, nothing
// that could climb out of a folder.
func slug(s string) string {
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

// viewerJobNew puts work on an agent's list. Without this the viewer could
// watch, answer and approve but never ask for anything - which makes Telegram
// compulsory by the back door, and it is not meant to be.
// jobRequest is the new-job form, wherever it was filled in: the viewer, an
// agent's proposal, or a conversation that decided to get on with it.
type jobRequest struct {
	Title    string `json:"title"`
	Brief    string `json:"brief"`
	Workflow string `json:"workflow"`
	Every    string `json:"every"`
	// From is the chat line that offered this work, when the job came from
	// an agent's proposal rather than the new-job form. Sent back so the
	// offer can record what was decided about it.
	From string `json:"from"`
	// Repo is the registered codebase to work in, and Decides the thing that
	// had to be approved before this could be asked for. A job on a codebase
	// is the one kind an agent can start that changes software, so it is the
	// one kind that needs a yes on the record first.
	Repo    string `json:"repo,omitempty"`
	Decides string `json:"decides,omitempty"`
	// Project overrides the agent's own business, for the command line's
	// --project. An agent with no business has nowhere to put a job, and being
	// able to say where is better than being told to go and configure one.
	Project string `json:"project,omitempty"`
	// Quiet leaves the generic "On it - that's t0065." unsaid, because the
	// conversation has already said it better and in the agent's own voice.
	// Only the chat sets this; a job made from a form has nobody speaking for
	// it and must announce itself.
	Quiet bool `json:"quiet,omitempty"`
}

func (a *app) viewerJobNew(agentID, payload string, log func(string)) string {
	var in jobRequest
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return "could not read that form"
	}
	_, why := a.addJob(agentID, in, log)
	return why
}

// addJob is the whole of making a job, and hands back the one it made so a
// caller that has something to say about it can say it.
func (a *app) addJob(agentID string, in jobRequest, log func(string)) (store.Task, string) {
	agent, ok := a.store.Agent(agentID)
	if !ok {
		return store.Task{}, "no agent " + agentID
	}
	if in.Project != "" {
		agent.Project = in.Project
	}
	if agent.Project == "" {
		return store.Task{}, agent.Name + " has no business, so a job has nowhere to live"
	}
	title := strings.TrimSpace(in.Title)
	brief := strings.TrimSpace(in.Brief)
	var wf *workflow.Workflow
	if in.Workflow != "" {
		var ok bool
		if wf, ok = a.workflows(nil)[in.Workflow]; !ok {
			return store.Task{}, "no workflow called " + in.Workflow
		}
		if wf.Project != "" && wf.Project != agent.Project {
			return store.Task{}, wf.Name + " was written for " + wf.Project + ", not " + agent.Project
		}
		// The workflow is the instruction. Asking for a brief as well means
		// writing out the recipe you just picked.
		if title == "" {
			title = wf.Name
		}
		if brief == "" {
			brief = wf.Description
		}
	}
	if title == "" {
		return store.Task{}, "give it a title — one line saying what this is"
	}
	// A title with no brief is not a job. Running one means an agent inventing
	// the work, which is expensive and usually wrong.
	if wf == nil && len(strings.Fields(brief)) < 5 {
		return store.Task{}, "that is a title, not a brief — say what to work from, what done " +
			"looks like, and what not to touch"
	}
	// Working on a codebase is the one kind of job that changes software, so it
	// is the one kind that needs a yes on the record before it can be asked for.
	// Checked against the store, not against a sentence in a file: the Call
	// column was prose, and the agent whose work it approved was the one writing
	// it. → internal/store Decision.
	var work repo.Repo
	if in.Repo != "" {
		var ok bool
		if work, ok = a.repos.Find(in.Repo); !ok {
			return store.Task{}, "no repo called " + in.Repo +
				" — an agent works in one of the registered ones or in none"
		}
		if why := work.WhyNotWorkable(); why != "" {
			return store.Task{}, why
		}
		about := strings.TrimSpace(in.Decides)
		if about == "" {
			return store.Task{}, "a job on " + work.Name + " has to say what it is " +
				"doing, and that has to be something you approved"
		}
		switch d, ok := a.store.Decided(about); {
		case !ok:
			return store.Task{}, "nothing has been decided about " + about +
				" — it has to be asked and answered before anybody works on it"
		case !d.Yes:
			return store.Task{}, about + " was not approved (" + d.Answer + ")"
		}
	}
	if in.Every != "" {
		if _, err := routine.Parse(in.Every); err != nil {
			return store.Task{}, err.Error()
		}
	}
	t, err := a.store.AddTask(store.Task{
		Agent: agent.ID, Project: agent.Project, Workflow: in.Workflow,
		Title: title, Details: brief, Recurrence: in.Every, Source: "viewer",
		Repo: work.Name,
	})
	if err != nil {
		return store.Task{}, err.Error()
	}
	body := fmt.Sprintf("# %s\n\n- task: %s\n- agent: %s\n- project: %s\n\n## Brief\n\n%s\n",
		t.Title, t.ID, t.Agent, t.Project, brief)
	if work.Name != "" {
		branch := "knockbot/" + t.ID
		dir, err := a.ws.Worktree(t.Project, t.ID, work.Path, work.BaseOr(), branch)
		if err != nil {
			log("!!! " + t.ID + " has no working copy: " + err.Error())
			return store.Task{}, err.Error()
		}
		// The brief goes in the scratch folder, not into the repository. A
		// BRIEF.md at the top of somebody's codebase is the first line of the
		// diff, and it is not part of the change.
		_ = os.WriteFile(filepath.Join(dir, ".knockbot", "BRIEF.md"), []byte(body), 0o644)
		_ = a.store.SetTaskWorkspace(t.ID, dir)
		_ = a.store.UpdateTask(t.ID, func(u *store.Task) { u.Branch = branch })
		log(fmt.Sprintf("*** %s works in %s on %s (approved: %s)",
			t.ID, work.Name, branch, in.Decides))
	} else if dir, err := a.ws.Job(t.Project, t.ID, body); err == nil {
		_ = a.store.SetTaskWorkspace(t.ID, dir)
	} else {
		log("!!! " + t.ID + " has no working copy: " + err.Error())
	}
	log(fmt.Sprintf("*** %s assigned to %s from the viewer", t.ID, t.Agent))
	if in.From != "" {
		a.settleProposal(in.From, t.ID, false)
	}

	// The conversation is where work is asked for, so work asked for anywhere
	// else still shows up in it - and it says plainly whether this starts now
	// or waits its turn. An agent runs one job at a time.
	switch {
	case in.Quiet:
		// Already said, in the agent's own words, by whoever is talking to it.
	case a.store.AgentPaused(t.Agent):
		a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: chat.System,
			Text: "On the list as " + t.ID + ", but " + agent.Name +
				" is paused — nothing will start until you resume it."}, log)
	case a.busyWith(t.Agent, t.ID) != "":
		a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: chat.Agent, Kind: "queued",
			Text: "Got it — that's " + t.ID + ". I'll start it once " +
				a.busyWith(t.Agent, t.ID) + " is off my plate."}, log)
	default:
		a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: chat.Agent, Kind: "taken",
			Text: "On it — that's " + t.ID + "."}, log)
	}
	// Read back rather than handed on: the workspace and the branch are written
	// after AddTask, so the copy captured up there is already out of date by the
	// time anybody could use it.
	if fresh, ok := a.task(t.ID); ok {
		return fresh, ""
	}
	return t, ""
}

// settleProposal records on the offering line what was decided about it, so a
// proposal in the conversation shows its outcome instead of two live buttons.
// Amended in place: the decision belongs beside the offer, not at the bottom of
// the chat as if the agent had just said something new.
func (a *app) settleProposal(lineID, job string, declined bool) {
	when := time.Now().Format("2006-01-02T15:04:05")
	a.chat.Amend(lineID, func(l *chat.Line) {
		if l.Propose == nil {
			return
		}
		if declined {
			l.Propose.Declined = when
			return
		}
		l.Propose.Started, l.Propose.Job = when, job
	})
}

// viewerJobDecline is "not now" on an offer. Nothing is created and nothing is
// lost: the offer keeps its title and brief, so the same work can be asked for
// later by reading what it said.
func (a *app) viewerJobDecline(agentID, payload string, log func(string)) string {
	var in struct {
		From string `json:"from"`
	}
	if err := json.Unmarshal([]byte(payload), &in); err != nil || in.From == "" {
		return "could not read that"
	}
	a.settleProposal(in.From, "", true)
	log("*** " + agentID + "'s offer " + in.From + " was left for now")
	return ""
}

// busyWith is the job this agent is already on, if any. One job at a time is
// the runner's rule; saying so is the difference between a queue and a silence.
func (a *app) busyWith(agentID, except string) string {
	for _, t := range a.store.Snapshot().Tasks {
		if t.Agent == agentID && t.ID != except && t.Closed == "" &&
			(t.Status == store.StatusRunning || t.Status == store.StatusAsking) {
			return t.ID
		}
	}
	return ""
}

// jobSteps is what a job actually did, step by step, read back out of its own
// git history rather than kept anywhere twice.
//
// Every step commits its working copy with "<task> step N: <summary>", so the
// log IS the audit trail and it survives the conversation being trimmed. It
// matters because a job now speaks on one updating line: the latest summary is
// on screen and the four before it are not, which is the right default and the
// wrong thing to have no way back from.
//
// Answered on demand, not built into the state every viewer polls. One `git log`
// per job per redraw is sixty processes a second on a real list.
func (a *app) jobSteps(id string) (string, string) {
	t, ok := a.task(id)
	if !ok {
		return "", "no such job"
	}
	if t.Workspace == "" {
		return "", "that job has no working copy, so there is nothing to read back"
	}
	hist, err := a.ws.History(t.Workspace)
	if err != nil {
		return "", "could not read its history: " + err.Error()
	}
	if strings.TrimSpace(hist) == "" {
		return "", "nothing committed yet"
	}
	var out []string
	for _, line := range strings.Split(hist, "\n") {
		sha, rest, found := strings.Cut(strings.TrimSpace(line), " ")
		if !found {
			continue
		}
		// "t0060 step 3: matched 9 of 11" reads better as the summary with the
		// step in front of it; the task id is the thing you are already looking at.
		rest = strings.TrimPrefix(rest, t.ID+" ")
		out = append(out, sha+"  "+rest)
	}
	return strings.Join(out, "\n"), ""
}
