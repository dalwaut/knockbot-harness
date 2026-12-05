package main

import (
	"fmt"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

func (a *app) jobs(args []string) {
	only := ""
	if pos := positional(args); len(pos) > 0 {
		only = pos[0]
	}
	all := has(args, "--all") || only == "closed"
	tasks := a.store.Snapshot().Tasks
	shown, closed := 0, 0
	for i := len(tasks) - 1; i >= 0; i-- {
		t := tasks[i]
		if only == "closed" {
			if t.Closed == "" {
				continue
			}
		} else if t.Closed != "" && !all {
			// Closed means read and done with. Keeping them in the default
			// list buries the ones that still need something.
			closed++
			continue
		}
		if only != "" && only != "closed" && t.Status != only {
			continue
		}
		shown++
		mark := ""
		if t.Closed != "" {
			mark = " ·closed"
		}
		fmt.Printf("%-7s %-14s %-10s %s%s\n", t.ID, t.Status, t.Agent, t.Title, mark)
		if t.Asking != "" {
			fmt.Printf("        asking: %s\n", t.Asking)
		}
		if t.Note != "" {
			if t.NoteBy != "" {
				fmt.Printf("        %s (%s)\n", t.Note, t.NoteBy)
			} else {
				fmt.Printf("        %s\n", t.Note)
			}
		}
		if t.TimedOut > 0 {
			fmt.Printf("        %d step(s) ran out of time, %d carried on\n", t.TimedOut, t.Retried)
		}
		if t.Steps > 0 {
			fmt.Printf("        %d step(s) · %s\n", t.Steps, t.Workspace)
		}
	}
	if shown == 0 {
		fmt.Println("nothing to show")
	}
	if closed > 0 {
		fmt.Printf("\n%d closed (knockbot jobs closed)\n", closed)
	}
}

// closeJob records that you have read a finished job and are done with it.
// Stop ends a job where it is; Close is what you do afterwards.
func (a *app) closeJob(args []string) {
	pos := positional(args)
	finished := has(args, "--finished")
	if len(pos) == 0 && !finished {
		die(fmt.Errorf("usage: knockbot close ID [ID...]  |  knockbot close --finished"))
	}
	ids := pos
	if finished {
		ids = nil
		for _, t := range a.store.Snapshot().Tasks {
			if store.Finished(t.Status) && t.Closed == "" {
				ids = append(ids, t.ID)
			}
		}
		if len(ids) == 0 {
			fmt.Println("nothing finished is waiting to be closed")
			return
		}
	}
	for _, id := range ids {
		if err := a.store.Close(id); err != nil {
			fmt.Printf("%s: %v\n", id, err)
			continue
		}
		fmt.Printf("%s closed\n", id)
	}
}

// inbox is everything waiting on a person - the queue the approval gate feeds.
func (a *app) inbox() {
	n := 0
	for _, t := range a.store.Snapshot().Tasks {
		if t.Status != store.StatusAsking {
			continue
		}
		n++
		fmt.Printf("\n%s  %s  (%s)\n", t.ID, t.Title, t.Agent)
		fmt.Printf("  asks: %s\n", t.Asking)
		if t.Workspace != "" {
			if diff, err := a.ws.SinceStart(t.Workspace); err == nil {
				for _, line := range strings.Split(diff, "\n") {
					fmt.Printf("  %s\n", line)
				}
			}
			fmt.Printf("  look: %s\n", t.Workspace)
		}
	}
	if n == 0 {
		fmt.Println("Nothing is waiting on you.")
		return
	}
	fmt.Printf("\n%d waiting. Answer with: knockbot answer ID \"your answer\"\n", n)
}

// answer unparks a job and puts the reply into its brief, so the next step sees it.
func (a *app) answer(args []string) {
	pos := positional(args)
	if len(pos) < 2 {
		die(fmt.Errorf("usage: knockbot answer ID \"your answer\""))
	}
	id, reply := pos[0], strings.Join(pos[1:], " ")
	newJobID, d, decided, err := a.replyTo(id, "the command line", reply)
	die(err)
	if newJobID != "" {
		// A finished command task has no question standing: this reply
		// started a fresh job instead of settling one that was never asked.
		fmt.Printf("%s started from your reply to %s.\n", newJobID, id)
		return
	}
	// So the desk shows which option was taken by somebody at a terminal.
	a.markAnswered(id, reply)
	fmt.Printf("%s is back on the list.\n", id)
	if decided {
		fmt.Printf("Recorded against %s: %s\n", d.About, yesNo(d.Yes))
	}
}

func (a *app) resume() {
	n, err := runner.Resume(a.layout.State, a.store)
	die(err)
	fmt.Printf("%d task(s) back on their lists.\n", n)
	if serviceState() == "not installed" {
		fmt.Println("Note: the runner is part of the service. Start it with: knockbot start")
	}
}

func (a *app) pause(args []string) {
	why := "paused by hand"
	if pos := positional(args); len(pos) > 0 {
		why = strings.Join(pos, " ")
	}
	die(runner.Pause(a.layout.State, why))
	fmt.Println("Runner paused. Running jobs finish their current step; nothing new starts.")
	fmt.Println("Resume with: knockbot resume")
}

// assign puts a task on an agent's list from the command line - the same thing
// ChatGPT does over MCP, without needing ChatGPT.
//
// Through addJob, the same call the app and the chat make. It used to build the
// job itself, which meant every rule added to one path had to be remembered in
// the other - and it was not. A job in a codebase needs an approval on the
// record and gets a worktree instead of an empty folder, and none of that was
// reachable from here, which is the only place a person could actually ask for
// one.
func (a *app) assign(args []string) {
	pos := positional(args)
	if len(pos) < 2 {
		die(fmt.Errorf(`usage: knockbot assign AGENT "title" [--details "..."] [--every "Monday 08:00"]
                          [--repo NAME --decides REF]

  --repo NAME     work in a registered codebase: the job's working copy becomes a
                  branch of it, and its own tests decide when the work is done.
                  knockbot repo list shows them.
  --decides REF   what this job is doing, which has to be something already
                  approved. knockbot decisions shows what you have decided.`))
	}
	if _, ok := a.store.Agent(pos[0]); !ok {
		die(fmt.Errorf("no agent %q - try: knockbot agents", pos[0]))
	}
	t, why := a.addJob(pos[0], jobRequest{
		Title:    strings.Join(pos[1:], " "),
		Brief:    flagValue(args, "--details"),
		Workflow: flagValue(args, "--workflow"),
		Every:    flagValue(args, "--every"),
		Project:  flagValue(args, "--project"),
		Repo:     flagValue(args, "--repo"),
		Decides:  flagValue(args, "--decides"),
	}, func(line string) { fmt.Println(line) })
	if why != "" {
		die(fmt.Errorf("%s", why))
	}
	fmt.Printf("%s on %s's list\n", t.ID, t.Agent)
	if t.Workspace != "" {
		fmt.Printf("  %s\n", t.Workspace)
	}
	if t.Repo != "" {
		fmt.Printf("  a branch of %s: %s\n", t.Repo, t.Branch)
	}
}

// replyTo is where every typed reply lands, whichever surface it arrived on:
// the command line, Telegram, the chat and the viewer all come through here to
// Runner.ReplyTo, which is the one place that decides what a reply means.
//
// There is always a runner. open() builds a minimal one on every command, and
// serve() swaps in the real one - so the four hand-written "if a.runner != nil
// ... else answer directly" branches were dead code, and the comments on them
// describing a --no-runner fallback described something that never happens.
// Worse, in --no-runner the claim was inverted: the fallback path answered a
// finished command task directly, which is exactly what must not happen, while
// the comment said the opposite. Four copies of a decision is four chances for
// them to disagree about it; this is one.
func (a *app) replyTo(id, by, text string) (newJobID string, d store.Decision,
	decided bool, err error) {
	return a.runner.ReplyTo(id, by, text)
}

// again makes a fresh copy of a job and returns the old one and the new one.
//
// One helper, because there were two hand-written copies of this - Telegram's
// "🔁 Again" button and the viewer's, which is also the MCP route - and both
// had forgotten Command and Place. The new task was then a model job carrying
// a command routine's title and an empty brief, on an agent wired to a client's
// live site: the button silently turned a deterministic command into a model
// asked to guess what it meant. A field-by-field clone written twice is two
// chances to forget a field, and it had already cost one.
func (a *app) again(id string) (old, fresh store.Task, err error) {
	old, ok := a.task(id)
	if !ok {
		return store.Task{}, store.Task{}, fmt.Errorf("no job %s", id)
	}
	fresh, err = a.store.AddTask(store.Task{
		Agent: old.Agent, Project: old.Project, Title: old.Title,
		Details: old.Details, Workflow: old.Workflow,
		Command: old.Command, Place: old.Place,
		Source: "again:" + old.ID, Parent: old.ID,
	})
	if err != nil {
		return old, store.Task{}, err
	}
	// A command task has no brief to read and nobody to read it. Giving it a
	// working copy would leave an empty folder per re-run - the same rule
	// startRoutine follows when a command routine fires.
	if fresh.Command == "" {
		brief := fmt.Sprintf("# %s\n\n- task: %s\n- agent: %s\n- re-run of: %s\n\n## Brief\n\n%s\n",
			fresh.Title, fresh.ID, fresh.Agent, old.ID, orDash(fresh.Details))
		if dir, werr := a.ws.Job(fresh.Project, fresh.ID, brief); werr == nil {
			_ = a.store.SetTaskWorkspace(fresh.ID, dir)
		}
	}
	return old, fresh, nil
}

// againSays what the re-run will do, when what it will do is a shell command.
// A tap that starts something on a client's live site is never blind.
func againSays(fresh store.Task) string {
	if fresh.Command == "" {
		return ""
	}
	out := "\nIt will run <code>" + telegram.Escape(fresh.Command) + "</code>"
	if fresh.Place != "" {
		out += " at <code>" + telegram.Escape(fresh.Place) + "</code>"
	}
	return out + "."
}

func orDash(s string) string {
	if s == "" {
		return "(none given)"
	}
	return s
}

// cancel takes a job off the list. There is no "delete" - the record of what
// was asked for stays, which is the point of an audit trail.
func (a *app) cancel(args []string) {
	pos := positional(args)
	want := flagValue(args, "--status")
	if len(pos) == 0 && want == "" {
		die(fmt.Errorf(`usage: knockbot cancel ID [ID...]  |  knockbot cancel --status waiting`))
	}
	ids := pos
	if want != "" {
		ids = nil
		for _, t := range a.store.Snapshot().Tasks {
			if t.Status == want {
				ids = append(ids, t.ID)
			}
		}
		if len(ids) == 0 {
			fmt.Printf("nothing is %q\n", want)
			return
		}
	}
	for _, id := range ids {
		err := a.store.UpdateTask(id, func(t *store.Task) {
			t.Status = store.StatusCancelled
			t.SetNote("cli-cancelled", "cancelled by hand")
			// A cancelled job is not asking anything either. Leaving the
			// question on it left t0067 cancelled and still carrying four
			// options for a decision nobody would ever make.
			t.StoppedAsking()
			t.Held, t.HeldSince = false, ""
			t.Answered, t.AnsweredBy, t.AnsweredAt = "", "", ""
		})
		if err != nil {
			fmt.Printf("%s: %v\n", id, err)
			continue
		}
		fmt.Printf("%s cancelled\n", id)
	}
}

// approve allows a gated step from the command line.
func (a *app) approve(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		die(fmt.Errorf("usage: knockbot approve ID"))
	}
	t, ok := a.task(pos[0])
	if !ok {
		die(fmt.Errorf("no job %q", pos[0]))
	}
	if t.Step == "" {
		die(fmt.Errorf("%s is not at a step that needs approving", t.ID))
	}
	die(a.store.Approve(t.ID, t.Step))
	fmt.Printf("%s: step %s approved. It will run on the next tick.\n", t.ID, t.Step)
}

// decide records a call Dale made himself.
//
// The gate exists so an approval is not a sentence the agent wrote about its own
// work. It was never meant to stop him deciding something on his own - he reads
// a list of findings and says yes to one, and no job asked him anything. Without
// this the only way to approve was for an agent to ask first, which made the
// whole thing unusable on the day it shipped.
func (a *app) decide(args []string) {
	pos := positional(args)
	if len(pos) < 2 {
		die(fmt.Errorf(`usage: knockbot decide REF yes|no ["what you decided"]

  knockbot decide round4/4.8 yes "fix it, one row at a time"

REF is whatever names the thing - a finding's row, a ticket. It is handed back
to whoever asks, so use it exactly as it is written where the thing lives.

When REF names one of this harness's own findings, answer it with the number or
the words of one of the answers it offered instead of yes or no:

  knockbot decide overwatch/2026-10-06/1 2

Run "knockbot findings" to list the open ones with their numbers.`))
	}
	// A finding is answered with one of the answers it offered, not with yes or
	// no: that is the whole point of the shape. So if the reference names one,
	// this hands over to the finding path, which checks the answer against the
	// options and refuses anything else.
	if a.found != nil {
		answer := strings.Join(pos[1:], " ")
		if _, ok := a.found.Find(pos[0]); ok {
			if why := a.answerFinding(pos[0], answer); why != "" {
				die(fmt.Errorf("%s", why))
			}
			rec, _ := a.found.Find(pos[0])
			fmt.Printf("%s: %s\n  %s\n", rec.Ref, rec.Breaks, rec.Answer)
			return
		}
		// An answer that is neither yes nor no can only have been meant for a
		// finding, so if no finding has that reference, the reference is what is
		// wrong. Falling through here answered "say yes or no, not \"1\"", which
		// points at the half of the line that was right.
		if why := a.whyNotAFinding(pos[0], pos[1:]...); why != "" {
			die(fmt.Errorf("%s", why))
		}
	}
	var yes bool
	switch strings.ToLower(pos[1]) {
	case "yes", "y", "approve", "approved", "ok":
		yes = true
	case "no", "n", "refuse", "refused", "reject":
		yes = false
	default:
		die(fmt.Errorf("say yes or no, not %q", pos[1]))
	}
	answer := strings.Join(pos[2:], " ")
	if answer == "" {
		answer = pick(yes, "approved", "not approved")
	}
	d, err := a.store.Decide(pos[0], answer, "Dale", yes)
	die(err)
	fmt.Printf("%s: %s\n  %s\n", d.About, yesNo(d.Yes), d.Answer)
}

// yesNo says which way a decision went, for the one place that prints it.
func yesNo(yes bool) string {
	if yes {
		return "approved"
	}
	return "not approved"
}

// decisions is what was decided and which way, for the times somebody needs to
// know whether a thing was approved without opening the app.
//
// Reading it back matters as much as writing it: an approval nothing can check
// is the prose Call column again, and that is what this replaced.
func (a *app) decisions(args []string) {
	want := strings.TrimSpace(strings.Join(positional(args), " "))
	all := a.store.Decisions()
	if len(all) == 0 {
		fmt.Println("Nothing decided yet.")
		return
	}
	var shown int
	for i := len(all) - 1; i >= 0; i-- {
		d := all[i]
		if want != "" && !strings.Contains(strings.ToLower(d.About), strings.ToLower(want)) {
			continue
		}
		shown++
		fmt.Printf("%-10s %-9s %s\n", d.When[:10], yesNo(d.Yes), d.About)
		fmt.Printf("           %s\n", d.Answer)
		if d.By != "" || d.Job != "" {
			fmt.Printf("           %s%s\n", d.By, pick(d.Job == "", "", " · "+d.Job))
		}
	}
	if shown == 0 {
		fmt.Printf("Nothing decided about %q.\n", want)
	}
}
