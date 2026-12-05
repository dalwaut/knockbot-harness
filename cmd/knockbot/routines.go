package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/routine"
)

func (a *app) routines(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		pos = []string{"list"}
	}
	switch pos[0] {
	case "list":
		a.routineList()
	case "add":
		a.routineAdd(pos, args)
	case "on", "off":
		need(pos, 2, "knockbot routine on|off ID")
		die(a.book.SetEnabled(pos[1], pos[0] == "on"))
		fmt.Printf("%s is %s\n", pos[1], map[bool]string{true: "on", false: "paused"}[pos[0] == "on"])
	case "run":
		need(pos, 2, "knockbot routine run ID")
		die(a.book.RunNow(pos[1]))
		fmt.Printf("%s will fire on the next tick (within a few seconds)\n", pos[1])
	case "edit":
		a.routineEdit(pos, args)
	case "remove", "rm":
		need(pos, 2, "knockbot routine remove ID")
		die(a.book.Remove(pos[1]))
		fmt.Printf("%s removed\n", pos[1])
	default:
		die(fmt.Errorf("unknown: knockbot routine %s", pos[0]))
	}
}

// routineEdit changes a routine without changing its id.
//
// There was no way to do this, so adjusting a brief or a title meant remove and
// add - a new id, and every job the old one created still pointing at a routine
// that no longer exists. An agent asked why its jobs looked odd read those
// records, found two different sources for the same daily watch, and reasonably
// concluded there were two competing routines. There was one. Records that lie by
// omission are worse than missing records, because they are reasoned from.
func (a *app) routineEdit(pos []string, args []string) {
	need(pos, 2, `knockbot routine edit ID [--title "..."] [--details "..."] [--every "..."] [--command "..."] [--place "..."]`)
	id := pos[1]
	title := flagValue(args, "--title")
	details := flagValue(args, "--details")
	every := flagValue(args, "--every")
	command := flagValue(args, "--command")
	place := flagValue(args, "--place")
	hasTitle, hasDetails, hasEvery := title != "", details != "", every != ""
	hasCommand, hasPlace := command != "", place != ""
	if !hasTitle && !hasDetails && !hasEvery && !hasCommand && !hasPlace {
		die(fmt.Errorf("nothing to change — give --title, --details, --every, --command or --place"))
	}
	if hasEvery {
		if _, err := routine.Parse(every); err != nil {
			die(err)
		}
	}
	var changed []string
	die(a.book.Update(id, func(r *routine.Routine) {
		if hasTitle && strings.TrimSpace(title) != "" {
			r.Title = strings.TrimSpace(title)
			changed = append(changed, "title")
		}
		if hasDetails {
			r.Details = strings.TrimSpace(details)
			changed = append(changed, "brief")
		}
		if hasEvery {
			r.Schedule = strings.TrimSpace(every)
			changed = append(changed, "schedule")
		}
		if hasCommand {
			r.Command = strings.TrimSpace(command)
			changed = append(changed, "command")
		}
		if hasPlace {
			r.Place = strings.TrimSpace(place)
			changed = append(changed, "place")
		}
	}))
	fmt.Printf("%s updated: %s\n", id, strings.Join(changed, ", "))
	if hasEvery {
		fmt.Println("  the next run is worked out on the next tick")
	}
	fmt.Println("  restart the service for a running instance to see it: knockbot restart")
}

func (a *app) routineList() {
	rs := a.book.All()
	if len(rs) == 0 {
		fmt.Println("No routines. Add one:")
		fmt.Println(`  knockbot routine add ledger "Chase overdue invoices" --every "every Monday 08:00"`)
		return
	}
	for _, r := range rs {
		fmt.Printf("%-6s %-7s %-10s %s\n", r.ID, r.State(), r.Agent, r.Title)
		if s, err := routine.Parse(r.Schedule); err == nil {
			fmt.Printf("       %s · next %s\n", s.Describe(), orDash2(r.NextRun))
		}
		if r.Command != "" {
			fmt.Printf("       command %s", r.Command)
			if r.Place != "" {
				fmt.Printf(" at %s", r.Place)
			}
			fmt.Println()
		} else if r.Workflow != "" {
			fmt.Printf("       workflow %s\n", r.Workflow)
		}
		if r.Check != nil && r.Check.Command != "" {
			fmt.Printf("       gate %s at %s\n", r.Check.Command, r.Check.Place)
		}
		if r.Runs > 0 {
			fmt.Printf("       %d run(s), last %s\n", r.Runs, r.LastRun)
		} else {
			fmt.Printf("       never run yet\n")
		}
	}
}

// routineCheck builds the gate a routine was asked for, or nil for none.
//
// A pure function so the refusal is testable: die() calls os.Exit, and a test
// cannot catch that. Until this existed, a check could only be set through the
// viewer's API - `routine add` ignored the flags entirely, and because they
// were also missing from positional's table their VALUES ended up in the
// routine's title while it ran ungated.
func routineCheck(args []string) (*routine.Check, error) {
	c := flagValue(args, "--check-command")
	if c == "" {
		return nil, nil
	}
	place := flagValue(args, "--check-place")
	if place == "" {
		place = flagValue(args, "--place")
	}
	if place == "" {
		return nil, fmt.Errorf("--check-command needs somewhere to run: pass --check-place, or --place")
	}
	return &routine.Check{Kind: "command", Place: place, Command: c,
		Say: "runs " + c + " first, and only starts a job if it exits 0"}, nil
}


func (a *app) routineAdd(pos []string, args []string) {
	if len(pos) < 3 {
		die(fmt.Errorf(`usage: knockbot routine add AGENT "title" --every "every Monday 08:00" [--details "..."] [--command "..." [--place "[user@]host:/path"]] [--check-command "..." [--check-place "..."]]`))
	}
	agent, ok := a.store.Agent(pos[1])
	if !ok {
		die(fmt.Errorf("no agent %q - try: knockbot agents", pos[1]))
	}
	sched := flagValue(args, "--every")
	if sched == "" {
		die(fmt.Errorf(`--every is required, e.g. --every "every Monday 08:00"`))
	}
	project := agent.Project
	if v := flagValue(args, "--project"); v != "" {
		project = v
	}
	wf := flagValue(args, "--workflow")
	if wf != "" && a.workflows(nil)[wf] == nil {
		die(fmt.Errorf("no workflow %q — try: knockbot workflows", wf))
	}
	check, err := routineCheck(args)
	die(err)
	r, err2 := a.book.Add(routine.Routine{
		Agent: agent.ID, Project: project,
		Title:    strings.Join(pos[2:], " "),
		Details:  flagValue(args, "--details"),
		Schedule: sched, Workflow: wf,
		Command: flagValue(args, "--command"), Place: flagValue(args, "--place"),
		Check: check,
	})
	die(err2)
	parsed, _ := routine.Parse(r.Schedule)
	fmt.Printf("%s added: %s\n", r.ID, r.Title)
	fmt.Printf("  understood as: %s\n  first run: %s\n", parsed.Describe(), r.NextRun)
	if r.Command != "" {
		fmt.Printf("  command: %s\n", r.Command)
		if r.Place != "" {
			fmt.Printf("  place: %s\n", r.Place)
		}
	}
	if r.Check != nil {
		fmt.Printf("  gate: %s at %s\n", r.Check.Command, r.Check.Place)
	}
	if r.Command != "" {
		// Said its piece above.
	} else if r.Workflow != "" {
		fmt.Printf("  workflow: %s\n", r.Workflow)
	} else {
		fmt.Println("  no workflow — it will run from the brief alone")
	}
}

func orDash2(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// routineSave creates a routine, or changes one, from the viewer.
func (a *app) routineSave(id, raw string, log func(string)) string {
	var in struct {
		Agent    string `json:"agent"`
		Title    string `json:"title"`
		Details  string `json:"details"`
		Schedule string `json:"schedule"`
		Workflow string `json:"workflow"`
		// Command and Place make this a command routine. The browser rendered
		// one it could neither create nor edit: the form had no fields for
		// them, and the guard below rejected every command routine because a
		// command routine's brief is normally empty - the command is the work.
		// The viewer is the owner's main surface, so that meant the feature
		// existed only at the command line.
		Command string         `json:"command"`
		Place   string         `json:"place"`
		Check   *routine.Check `json:"check"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that routine"
	}
	agent, ok := a.store.Agent(in.Agent)
	if !ok {
		return "no agent " + in.Agent
	}
	if strings.TrimSpace(in.Title) == "" {
		return "give it a title — what it is, in a few words"
	}
	if _, err := routine.Parse(in.Schedule); err != nil {
		return err.Error()
	}
	in.Command, in.Place = strings.TrimSpace(in.Command), strings.TrimSpace(in.Place)
	if in.Workflow != "" && in.Command != "" {
		return "a routine follows a workflow or runs a command, not both"
	}
	if in.Workflow == "" && in.Command == "" && len(strings.Fields(in.Details)) < 5 {
		return "say what it should do each time — or pick a workflow, or give it a command"
	}
	if in.Place != "" && in.Command == "" {
		return "a place only means something with a command to run there"
	}
	if in.Check != nil {
		if in.Check.Kind == "" || in.Check.Kind == "always" {
			in.Check = nil
		} else if strings.TrimSpace(in.Check.Place) == "" {
			return "the check needs a place to look"
		}
	}
	if id == "" {
		rt, err := a.book.Add(routine.Routine{
			Agent: agent.ID, Project: agent.Project, Title: strings.TrimSpace(in.Title),
			Details: strings.TrimSpace(in.Details), Schedule: in.Schedule,
			Workflow: in.Workflow, Command: in.Command, Place: in.Place,
			Check: in.Check,
		})
		if err != nil {
			return err.Error()
		}
		log("*** routine " + rt.ID + " added for " + agent.ID + " from the viewer")
		return ""
	}
	err := a.book.Update(id, func(r *routine.Routine) {
		changedCheck := fmt.Sprint(r.Check) != fmt.Sprint(in.Check)
		r.Title, r.Details, r.Schedule = strings.TrimSpace(in.Title), strings.TrimSpace(in.Details), in.Schedule
		r.Workflow, r.Check = in.Workflow, in.Check
		r.Command, r.Place = in.Command, in.Place
		if changedCheck {
			// A different question has no "last time" to compare with.
			r.Fingerprint, r.LastVerdict = "", ""
		}
	})
	if err != nil {
		return err.Error()
	}
	log("*** routine " + id + " changed from the viewer")
	return ""
}

// routineParse says back what a schedule was understood as, and when it would
// next run, while it is being typed.
func (a *app) routineParse(text string) (string, string) {
	sched, err := routine.Parse(text)
	out := map[string]any{"ok": err == nil}
	if err != nil {
		out["error"] = err.Error()
	} else {
		out["understood"] = sched.Describe()
		out["next"] = sched.Next(time.Now()).Format("Mon 2 Jan, 15:04")
	}
	b, _ := json.Marshal(out)
	return string(b), ""
}
