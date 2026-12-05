package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/skill"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/usage"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// applyAmendments carries out a bot's changes to how it works, and returns what to
// add to its reply.
//
// The reply naming what changed is the whole of the accountability here. The change
// lands rather than waiting, which is right for something that cannot weaken a gate
// and cannot cost more - but a change nobody was told about is one nobody can undo,
// so a silent success is the failure this guards against.
//
// A refusal is told back the same way, for the reason every other refusal is: a rule
// the agent cannot see is a rule it breaks again on every run.
func (a *app) applyAmendments(agent store.Agent, amends []runner.Amendment, log func(string)) []string {
	var notes []string
	for _, am := range amends {
		switch {
		case strings.TrimSpace(am.Routine) != "":
			notes = append(notes, a.amendRoutine(agent, am, log))
		case strings.TrimSpace(am.Workflow) != "":
			notes = append(notes, a.amendWorkflow(agent, am, log))
		case strings.TrimSpace(am.Skill) != "":
			notes = append(notes, a.amendSkill(agent, am, log))
		default:
			notes = append(notes, "One of your changes named neither a routine, a "+
				"workflow nor a skill, so nothing was changed. Say which.")
		}
	}
	return notes
}

// amend is applyAmendments that also says which changes really landed, by
// looking at what is stored afterwards rather than at what was said about it.
//
// landed is keyed by what was named - a routine id, a workflow id, a skill id - so
// a claim about one of them can be checked against it (runner.Unmade). Read back
// from the store on purpose: Gladys said "r019's brief now says" a rule on
// 2026-10-13, nothing had sent the change, and the reply went out unchallenged.
func (a *app) amend(agent store.Agent, amends []runner.Amendment, log func(string)) ([]string, map[string]bool) {
	notes := a.applyAmendments(agent, amends, log)
	landed := map[string]bool{}
	for _, am := range amends {
		switch {
		case strings.TrimSpace(am.Routine) != "":
			if rt, ok := a.book.Find(am.Routine); ok && rt.Agent == agent.ID &&
				(strings.TrimSpace(am.Brief) == "" || strings.TrimSpace(rt.Details) == strings.TrimSpace(am.Brief)) &&
				(strings.TrimSpace(am.Title) == "" || rt.Title == strings.TrimSpace(am.Title)) {
				landed[am.Routine] = true
			}
		case strings.TrimSpace(am.Workflow) != "":
			if wf, ok := a.workflows(nil)[am.Workflow]; ok {
				for _, st := range wf.Steps {
					if st.ID == am.Step &&
						(strings.TrimSpace(am.Do) == "" || st.Do == strings.TrimSpace(am.Do)) &&
						(strings.TrimSpace(am.Report) == "" || st.Report == strings.TrimSpace(am.Report)) {
						landed[am.Workflow] = true
					}
				}
			}
		case strings.TrimSpace(am.Skill) != "":
			if body, ok := skill.Read(a.skillDir(), am.Skill); ok &&
				strings.TrimSpace(body) == strings.TrimSpace(am.Body) {
				landed[am.Skill] = true
			}
		}
	}
	return notes, landed
}

// amendableFor is what an agent may change about how it works: its own routines
// that have a brief, the recipes its business runs, and the how-tos of skills
// scoped to its business. One list for the conversation and the job, so a bot is
// offered the same changes wherever it is corrected.
func (a *app) amendableFor(agent store.Agent) runner.Amendable {
	var amendable runner.Amendable
	for _, r := range a.book.All() {
		if r.Agent == agent.ID && strings.TrimSpace(r.Command) == "" {
			amendable.Routines = append(amendable.Routines,
				fmt.Sprintf("%s — %s", r.ID, r.Title))
		}
	}
	for id, wf := range a.workflows(nil) {
		if wf.Project == agent.Project {
			amendable.Workflows = append(amendable.Workflows,
				fmt.Sprintf("%s — %s, steps: %s", id, wf.Name, strings.Join(stepNames(wf), ", ")))
		}
	}
	sort.Strings(amendable.Workflows)
	// A skill's how-to, when the skill is scoped to this business. One held by every
	// business is not this agent's to rewrite, the same as a shared recipe.
	for _, id := range agent.Grants {
		c := a.reg.Find(id)
		if c == nil || c.Kind != registry.KindSkill || len(c.Projects) == 0 ||
			!c.InBusiness(agent.Project) {
			continue
		}
		line := c.ID + " — " + c.Name
		if _, written := skill.Read(a.skillDir(), c.ID); !written {
			line += " (nothing written yet)"
		}
		amendable.Skills = append(amendable.Skills, line)
	}
	sort.Strings(amendable.Skills)
	return amendable
}

func (a *app) amendRoutine(agent store.Agent, am runner.Amendment, log func(string)) string {
	if err := a.book.Reword(am.Routine, agent.ID, am.Title, am.Brief); err != nil {
		return "I could not change " + am.Routine + ": " + err.Error() + "."
	}
	rt, _ := a.book.Find(am.Routine)
	log("*** " + agent.ID + " reworded its routine " + am.Routine)
	// The schedule is said out loud even though it cannot have changed, because the
	// first question about a changed routine is whether it still runs when it did.
	return fmt.Sprintf("I have changed %s: it now says %q. Its schedule (%s) is untouched.",
		am.Routine, truncate(rt.Details, 200), rt.Schedule)
}

func (a *app) amendWorkflow(agent store.Agent, am runner.Amendment, log func(string)) string {
	wf, ok := a.workflows(nil)[am.Workflow]
	if !ok {
		return "I could not change " + am.Workflow + ": there is no workflow by that name."
	}
	// A recipe written for one business is not another's to edit. Project is empty
	// for a workflow offered to every business, and those are shared, so they are
	// nobody's to quietly change from a chat.
	if wf.Project == "" {
		return "I could not change " + am.Workflow + ": it is offered to every " +
			"business, so changing it would change it for all of them. That is a " +
			"change for a person to make."
	}
	if wf.Project != agent.Project {
		return fmt.Sprintf("I could not change %s: it belongs to %s, and I work for %s.",
			am.Workflow, wf.Project, agent.Project)
	}
	if err := wf.Reword(am.Step, am.Do, am.Report); err != nil {
		return "I could not change " + am.Workflow + ": " + err.Error() + "."
	}
	raw, err := json.Marshal(wf)
	if err != nil {
		return "I could not change " + am.Workflow + ": " + err.Error() + "."
	}
	// Through the same save the viewer uses, so it is validated and the version it
	// replaced is kept. An edit that breaks a recipe should be a file copy away
	// from undone.
	if why := a.workflowSave(string(raw), func(string) {}); why != "" {
		return "I could not change " + am.Workflow + ": " + why + "."
	}
	log("*** " + agent.ID + " reworded step " + am.Step + " of workflow " + am.Workflow)
	return fmt.Sprintf("I have changed step %q of %s. Its checkpoints and approvals are untouched.",
		am.Step, am.Workflow)
}

// stepNames is a recipe's steps, so a bot naming one gets the name right. It is
// the same list the error from Reword gives, but given up front costs a round trip
// less.
func stepNames(wf *workflow.Workflow) []string {
	var out []string
	for _, s := range wf.Steps {
		out = append(out, s.ID)
	}
	return out
}

// answerAsColleague is one agent thinking about a question another one asked.
//
// Equipped the way a conversation is: its own folder, and the connections it holds
// that need no approval. registry.MCPForTalk draws that line, and it is drawn here
// rather than a second way, because an answer that could send an email is a bot
// acting on another bot's say-so with nobody in between.
func (a *app) answerAsColleague(to store.Agent, asker, question string, log func(string)) (string, usage.Entry, error) {
	bin, err := runner.FindClaude()
	if err != nil {
		return "", usage.Entry{}, err
	}
	desk, _ := a.ws.AgentHome(to.Project, to.ID)
	var dirs []string
	if desk != "" {
		dirs = append(dirs, desk)
	}
	if hasString(to.Grants, "business-files") {
		if root, err := a.ws.ProjectRoot(to.Project); err == nil {
			dirs = append(dirs, filepath.Join(root, "shared"))
		}
	}
	// The same equipping the chat uses, which is the whole point: an answer that
	// could send an email would be one bot acting on another's say-so with nobody
	// in between, and EquipForTalk is where that line is already drawn.
	equipped, release := runner.EquipForTalk(runner.Claude{Bin: bin}, a.reg, to, dirs, log)
	defer release()
	brain, ok := equipped.(runner.Claude)
	if !ok {
		return "", usage.Entry{}, fmt.Errorf("could not equip %s to answer", to.ID)
	}
	answer, spent, err := runner.AnswerAs(brain, to, desk, asker, question)
	if err != nil {
		log("!!! " + to.ID + " could not answer a colleague: " + err.Error())
	}
	return answer, spent, err
}

// amendSkill rewrites a skill's how-to: the know-how behind the grant.
//
// A skill is the reusable part, so this is where what has been learned about using a
// tool accumulates across jobs and across workflows. A bot that works out a better
// way of using the email skill should be able to write it down once, rather than in
// the one workflow step that happened to need it.
//
// Bounded the same way a recipe is, and for the same reason: a skill with no Projects
// is held by every business, so one bot's rewrite would reach all of them.
func (a *app) amendSkill(agent store.Agent, am runner.Amendment, log func(string)) string {
	c := a.reg.Find(am.Skill)
	if c == nil || c.Kind != registry.KindSkill {
		return "I could not change the how-to for " + am.Skill + ": there is no skill by that name."
	}
	if !hasString(agent.Grants, c.ID) {
		return "I could not change the how-to for " + am.Skill + ": I have not been granted it."
	}
	if len(c.Projects) == 0 {
		return "I could not change the how-to for " + am.Skill + ": it is held by every " +
			"business, so rewriting it would change it for all of them. That is a change " +
			"for a person to make."
	}
	if !c.InBusiness(agent.Project) {
		return fmt.Sprintf("I could not change the how-to for %s: it belongs to %s, and I work for %s.",
			am.Skill, strings.Join(c.Projects, ", "), agent.Project)
	}
	if err := skill.Write(a.skillDir(), c.ID, am.Body); err != nil {
		return "I could not change the how-to for " + am.Skill + ": " + err.Error() + "."
	}
	log("*** " + agent.ID + " rewrote the how-to for skill " + c.ID)
	return fmt.Sprintf("I have rewritten how to use %s. What it replaced is kept.", c.ID)
}
