package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// sayAbout records something said about one job, on that job's agent's thread.
// The chat and the buttons are two ways to do the same things, so both have to
// leave the same trail - an answer given with a button that never appears in
// the conversation makes the conversation a lie.
func (a *app) sayAbout(jobID, who, text, kind string) {
	t, ok := a.store.Task(jobID)
	if !ok {
		return
	}
	a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: who, Text: text, Kind: kind}, func(string) {})
}

// markAnswered writes the choice onto the question it answers, and says whether
// that was enough on its own.
//
// Picking an option used to post the option's text back into the conversation as
// a message from Dale. It read as the same thing said twice, and it was the only
// record of what was chosen - so when the job closed and the question stopped
// offering buttons, the conversation kept the answer and lost the question.
//
// Written onto the question instead. It returns false when there was no question
// to write on, or when what was said is not one of the answers it offered: a typed
// reply is a message and still belongs in the conversation as one.
func (a *app) markAnswered(jobID, answer string) bool {
	t, ok := a.store.Task(jobID)
	if !ok {
		return false
	}
	line, ok := a.chat.Latest(t.Agent, jobID, "ask")
	if !ok || len(line.Options) == 0 {
		return false
	}
	if !offered(answer, line.Options) {
		return false
	}
	return a.chat.Amend(line.ID, func(l *chat.Line) { l.Answer = answer })
}

// offered reports whether every part of an answer is one of the options. A
// pick-many answer arrives as its choices joined with "; ", the same join the
// tick list uses - comparing the whole reply against one option is the bug that
// filed every ticked list as a refusal, so this splits first.
func offered(answer string, options []string) bool {
	parts := strings.Split(answer, ";")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return false
		}
		var found bool
		for _, o := range options {
			if strings.EqualFold(strings.TrimSpace(o), part) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return len(parts) > 0
}

// viewerSay is the desk's way in to the same conversation Telegram uses.
func (a *app) viewerSay(agentID, text string, log func(string)) string {
	return a.converse(agentID, text, log)
}

// agentReplies asks the agent what to say back, with its own work in front of
// it, and posts the answer into the conversation.
func (a *app) agentReplies(agent store.Agent, text string, log func(string)) {
	defer func() {
		if r := recover(); r != nil {
			log(fmt.Sprintf("!!! reply for %s panicked: %v", agent.ID, r))
		}
	}()
	// "typing..." in the agent's topic for as long as it thinks, so a message
	// is visibly heard rather than met with half a minute of silence.
	if agent.Project != "" {
		if b, _ := a.botFor(agent.Project); b != nil {
			b = b.In(a.topicFor(agent.Project, b, agent.ID))
			defer keepTyping(b.Typing, typingBeat)()
		}
	}

	var live []store.Task
	for _, t := range a.store.Snapshot().Tasks {
		if t.Agent == agent.ID && t.Closed == "" {
			live = append(live, t)
		}
	}
	// The most recent conversation, so it does not answer a question that was
	// settled three messages ago.
	var history []string
	recent := a.chat.For(agent.ID, 12)
	for _, l := range recent {
		who := "you"
		if l.Who == chat.Agent {
			who = agent.Name
		}
		history = append(history, who+": "+truncate(l.Text, 300))
	}

	// Somewhere to think from: the job it is on, or its workspace if it is idle.
	dir, _ := a.ws.AgentHome(agent.Project, agent.ID)
	for _, t := range live {
		if t.Workspace != "" {
			dir = t.Workspace
			break
		}
	}
	if dir == "" {
		dir = a.layout.State
	}

	bin, err := runner.FindClaude()
	if err != nil {
		a.tell(chat.Line{Agent: agent.ID, Who: chat.System,
			Text: "I could not reach Claude to answer: " + err.Error()}, log)
		return
	}
	// In chat an agent gets exactly what it gets on a job: the folders it was
	// granted, the servers it may reach, its tools. It used to get none of them,
	// so asked to read a file it had been granted it answered that it could only
	// see its own working directory - true, and indistinguishable from the grant
	// being wrong. Answering a question should not need a whole job.
	brain := runner.Claude{Bin: bin}
	var extraDirs []string
	if h, err := a.ws.AgentHome(agent.Project, agent.ID); err == nil && h != "" {
		extraDirs = append(extraDirs, h)
	}
	if hasString(agent.Grants, "business-files") {
		if root, err := a.ws.ProjectRoot(agent.Project); err == nil {
			extraDirs = append(extraDirs, filepath.Join(root, "shared"))
		}
	}
	equipped, releaseCaps := runner.EquipForTalk(brain, a.reg, agent, extraDirs, log)
	defer releaseCaps()
	// Equip hands back a Brain, and the chat needs Claude's own Ask for the
	// structured reply. Same value either way; the assertion is only to get the
	// concrete type back.
	if c, ok := equipped.(runner.Claude); ok {
		brain = c
	}
	// What it is waiting on, if anything.
	//
	// One agent can have two jobs parked on questions at once - a watch that
	// asked this morning and a second job that asked ten minutes ago - and
	// taking whichever came first in the list is how an answer lands on the
	// wrong one. Overwatch asked about t0063, was answered, and recorded the
	// decision against t0060; the reply then talked about both as though they
	// were one conversation.
	//
	// The question being answered is the last one that was actually asked out
	// loud, so the conversation decides and the task list only confirms.
	asking := map[string]store.Task{}
	for _, t := range live {
		if t.Status == store.StatusAsking && t.Asking != "" {
			asking[t.ID] = t
		}
	}
	waiting, waitingJob := "", ""
	for _, l := range recent {
		if l.Who != chat.Agent || l.Job == "" {
			continue
		}
		if t, ok := asking[l.Job]; ok && l.Kind == "ask" {
			waiting, waitingJob = t.ID+" — "+t.Asking, t.ID
		}
	}
	// Nothing in the window said it out loud - a question older than the
	// conversation we kept. Fall back to the task list, oldest first.
	if waitingJob == "" {
		for _, t := range live {
			if _, ok := asking[t.ID]; ok {
				waiting, waitingJob = t.ID+" — "+t.Asking, t.ID
				break
			}
		}
	}
	desk, _ := a.ws.AgentHome(agent.Project, agent.ID)
	// Its own schedule, so it can answer a question about its routines instead
	// of inferring them from the jobs they left behind.
	var mine []string
	for _, r := range a.book.All() {
		if r.Agent != agent.ID {
			continue
		}
		state := "on"
		if !r.Enabled {
			state = "paused"
		}
		line := fmt.Sprintf("%s (%s) %q — %s, next %s", r.ID, state, r.Title, r.Schedule, r.NextRun)
		if r.Details != "" {
			line += "\n      brief: " + truncate(r.Details, 200)
		}
		mine = append(mine, line)
	}
	// The answer is written down before anything is run on it. Recording it used
	// to be the last thing the reply did, so a reply that timed out threw the
	// decision away with it - t0061 was answered and was still sitting on the
	// same question hours later. Written here, a failed reply costs the reply
	// and not the decision. The question is deliberately left standing: this is
	// what was heard, not a settlement, and only Answer below settles it.
	if waitingJob != "" {
		if said := strings.TrimSpace(text); said != "" {
			if err := a.store.Heard(waitingJob, said, "Dale"); err != nil {
				log("!!! could not record that answer against " + waitingJob + ": " + err.Error())
			}
		}
	}
	// The codebases it could offer to work in. Only the registered ones, and the
	// approval is still checked when the offer is pressed - so naming one here
	// gives it nothing a person has not already agreed to.
	// Workable, not All: a search-only codebase can be read and not worked in,
	// and naming it here is how an agent gets told it may do a thing that is
	// then refused, which reads to it as the harness being broken.
	var repos []string
	for _, r := range a.repos.Workable() {
		repos = append(repos, fmt.Sprintf("%s — %s, proved by %s",
			r.Name, r.BaseOr(), firstNonEmpty(r.Check, "nothing, so it cannot be proved")))
	}
	// The same capability summary the job path builds, so a conversation is told
	// what a job is told: most of all that the business brain outranks the agent's
	// own notes. Without this the precedence rule reached jobs only.
	// What it may reword: its own routines that have a brief, and the recipes it
	// runs that belong to its business. A command routine has no brief a model
	// reads, and a recipe offered to every business is not one agent's to change,
	// so neither is offered rather than being offered and then refused.
	amendable := a.amendableFor(agent)

	prompt := runner.TalkPrompt(agent, a.reg.Summarise(agent), live, history,
		text, waiting, desk, mine, amendable, repos...)
	reply, err := brain.Ask(context.Background(), dir, prompt)
	if err != nil {
		// One more go, the same once-only retry the step loop has. A reply is a
		// single model call and the commonest way it fails is a timeout, which
		// the second attempt usually survives.
		log("!!! " + agent.ID + " could not reply (" + err.Error() + "); trying once more")
		reply, err = brain.Ask(context.Background(), dir, prompt)
	}
	if err != nil {
		a.tell(chat.Line{Agent: agent.ID, Who: chat.System,
			Text: "I could not answer just now: " + err.Error()}, log)
		// It said something about a job that is waiting on him, so the answer is
		// recorded and the question still stands. Knocking is the only thing that
		// tells him that: without it the job looks answered on his phone and asks
		// nothing again, which is exactly how t0061 was lost.
		if waitingJob != "" {
			if t, ok := a.task(waitingJob); ok {
				a.knocker(log)(t, "I have your answer and could not reply: \""+
					truncate(strings.TrimSpace(text), 200)+"\". The question still stands.")
			}
		}
		return
	}
	if reply.Usage.CostUSD > 0 {
		reply.Usage.Agent, reply.Usage.Task = agent.ID, "chat"
		_ = a.led.Record(reply.Usage)
	}
	// Adjusting the agent itself - how it writes, a rule to keep, something to
	// remember - is not a job, and it used to be a promise the harness could not
	// keep: the prompt told it to write on its desk and the conversation ran with
	// no write tool at all. Carried out here instead, in its own folder, with the
	// job's working copy nowhere in sight.
	if w := strings.TrimSpace(reply.Desk); w != "" && desk != "" {
		switch note, spent, err := brain.DeskWork(context.Background(), desk, w); {
		case err != nil:
			log("!!! " + agent.ID + " could not change its desk: " + err.Error())
			reply.Text = strings.TrimSpace(reply.Text) +
				"\n\nI could not write that to my folder just now: " + err.Error()
		default:
			if spent.CostUSD > 0 {
				spent.Agent, spent.Task = agent.ID, "desk"
				_ = a.led.Record(spent)
			}
			log("*** " + agent.ID + " changed its own desk: " + truncate(note, 120))
		}
	}
	// Changes to how it works: a routine of its own, a step of a workflow it runs.
	// They land here, and what changed is appended to the reply - which is the whole
	// of the accountability, so a silent success is the failure.
	//
	// And a reply that says it changed one of them when nothing landed is
	// corrected in the same message: the reply is the whole of the accountability,
	// so a false one is worse than none (Gladys, r019, 2026-10-13).
	notes, landed := a.amend(agent, reply.Amend, log)
	notes = append(notes, runner.Unmade(reply.Text, amendable, landed)...)
	if len(notes) > 0 {
		reply.Text = strings.TrimSpace(strings.TrimSpace(reply.Text) +
			"\n\n" + strings.Join(notes, "\n"))
	}
	line := chat.Line{Agent: agent.ID, Who: chat.Agent, Text: reply.Text,
		Options: reply.Options, PickMany: reply.PickMany}
	if waitingJob != "" && reply.Settles {
		answer := strings.TrimSpace(firstNonEmpty(reply.Answer, text))
		newJobID, d, decided, err := a.replyTo(waitingJob, "Dale", answer)
		switch {
		case err != nil:
			log("!!! could not record that answer: " + err.Error())
		case newJobID != "":
			// waitingJob only ever names a task actually asking (Status ==
			// StatusAsking, above), so this is not reachable today - a
			// finished command task never gets that far. Handled anyway:
			// ReplyTo is the one place that decides this, for every route in.
			log("*** " + newJobID + " started from a reply to " + waitingJob)
			line.Job = newJobID
			line.Text = "Started " + newJobID + " from that reply."
		default:
			log("*** " + waitingJob + " answered from the chat: " + answer)
			// Only marks when what was typed IS one of the offered answers -
			// typing "close it" against those four buttons is still a choice, and
			// typing a paragraph is not.
			a.markAnswered(waitingJob, answer)
			if decided {
				log(fmt.Sprintf("*** %s: %s (%s)", d.About, yesNo(d.Yes), d.Answer))
			}
			line.Job = waitingJob
			line.Kind = "settled"
		}
	} else if waitingJob != "" {
		// Still waiting, and the message says which job it is about.
		line.Job = waitingJob
	}
	// Putting finished jobs away, when it was asked to and holds tidy-jobs. Every
	// id is checked here rather than taken on trust: its own job, already stopped,
	// not already closed. An agent naming a running job gets it refused, which is
	// the difference between tidying and deciding.
	if reply.Tidy && len(reply.TidyJobs) > 0 && hasString(agent.Grants, "tidy-jobs") {
		var closed, refused []string
		for _, id := range reply.TidyJobs {
			t, ok := a.task(strings.TrimSpace(id))
			switch {
			case !ok:
				refused = append(refused, id+" (no such job)")
			case t.Agent != agent.ID:
				refused = append(refused, id+" (not its job)")
			case t.Closed != "":
				// Already away. Not worth mentioning as a refusal.
			case !store.Finished(t.Status):
				refused = append(refused, id+" ("+t.Status+", so not finished)")
			default:
				if err := a.store.Close(t.ID); err != nil {
					refused = append(refused, id+" ("+err.Error()+")")
				} else {
					closed = append(closed, t.ID)
				}
			}
		}
		if len(closed) > 0 {
			log("*** " + agent.ID + " closed " + strings.Join(closed, ", ") +
				" from the chat")
		}
		if len(refused) > 0 {
			log("!!! " + agent.ID + " asked to close " + strings.Join(refused, ", "))
			a.tell(chat.Line{Agent: agent.ID, Who: chat.System,
				Text: "Left open: " + strings.Join(refused, ", ") + "."}, log)
		}
	}

	if reply.Work && strings.TrimSpace(reply.Title) != "" {
		req := jobRequest{
			Title: strings.TrimSpace(reply.Title),
			Brief: strings.TrimSpace(firstNonEmpty(reply.Brief, text)),
		}
		// Work on a codebase, if it named one it may use and a call that has
		// already been made. Checked again when the job is actually created -
		// this only decides whether to carry it onto the offer.
		if r := strings.TrimSpace(reply.Repo); r != "" {
			if found, ok := a.repos.Find(r); !ok {
				log("!!! " + agent.ID + " offered work in " + r + ", which is not registered")
			} else if why := found.WhyNotWorkable(); why != "" {
				log("!!! " + agent.ID + " offered work in " + r + ": " + why)
			} else if d, ok := a.store.Decided(strings.TrimSpace(reply.About)); !ok || !d.Yes {
				log("!!! " + agent.ID + " offered work in " + r + " about " +
					reply.About + ", which has not been approved")
			} else {
				req.Repo, req.Decides = r, strings.TrimSpace(reply.About)
			}
		}
		if agent.ChatStart {
			// Told to get on with it. "Yes, do that" followed by a button
			// labelled "Start it" is the same yes asked for twice, and it is
			// most of what made talking to an agent feel like filing a form.
			//
			// Nothing is loosened by starting here: the job has the same step
			// budget and the same spend ceiling, and anything outward-facing
			// still stops at the gate. What changes is who presses.
			req.Quiet = true
			t, why := a.addJob(agent.ID, req, log)
			if why != "" {
				line.Text = strings.TrimSpace(line.Text) + "\n\nI could not put that " +
					"on my list: " + why
			} else {
				// Said on the job's own line, so the runner's "Picked up ..."
				// is recognised as the same news and stays unsaid.
				line.Job, line.Kind = t.ID, "taken"
			}
		} else {
			// Offered rather than started. The press is the consent, exactly as
			// it is at a gate.
			line.Kind = "propose"
			line.Propose = &chat.Proposal{Title: req.Title, Brief: req.Brief,
				Repo: req.Repo, About: req.Decides}
		}
	}
	a.tell(line, log)
	log("*** " + agent.ID + " replied in the chat")
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// viewerChanges is "changes first" at a gate: the work goes back a step with
// what you said, rather than the question being asked again.
func (a *app) viewerChanges(jobID, note string, log func(string)) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return "say what should be different"
	}
	t, ok := a.store.Task(jobID)
	if !ok {
		return "no job " + jobID
	}
	back := a.reviseStep(t)
	if back == "" {
		return "this job has nowhere to send changes back to — stop it instead"
	}
	if err := a.store.Revise(jobID, back, note); err != nil {
		return err.Error()
	}
	log("*** " + jobID + ": changes asked for, back to " + back)
	a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: chat.You, Text: note}, log)
	a.tell(chat.Line{Agent: t.Agent, Job: t.ID, Who: chat.Agent, Kind: "revising",
		Text: "Right — back to it, and I'll show you again."}, log)
	return ""
}

// reviseStep is where this job's current step sends changes back to.
func (a *app) reviseStep(t store.Task) string {
	if t.Workflow == "" {
		return ""
	}
	wf, ok := a.workflows(nil)[t.Workflow]
	if !ok {
		return ""
	}
	step := wf.Step(t.Step)
	if step == nil {
		return ""
	}
	if step.OnChanges != "" {
		return step.OnChanges
	}
	if step.Loop != nil {
		return step.Loop.Revise
	}
	return ""
}
