package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// Workflows, from the viewer: read one whole, save a change, remove one.
//
// Every save keeps the version it replaced under workflows/.history, because a
// workflow is what an agent actually does - an edit that breaks one should be a
// file copy away from undone, not a thing you try to remember.

func (a *app) workflowDir() string { return filepath.Join(a.layout.Home, "workflows") }

// workflowGet returns one definition exactly as it is on disk, plus who uses it.
func (a *app) workflowGet(id string) (string, string) {
	wf, ok := a.workflows(nil)[id]
	if !ok {
		return "", "no workflow " + id
	}
	out := map[string]any{"workflow": wf, "used_by": a.workflowUsers(id)}
	b, _ := json.Marshal(out)
	return string(b), ""
}

// workflowUsers is what depends on a workflow: routines that run it and jobs
// still open on it. What you would break by changing or removing it.
func (a *app) workflowUsers(id string) []string {
	var out []string
	for _, rt := range a.book.All() {
		if rt.Workflow == id {
			out = append(out, fmt.Sprintf("routine %s — %s (%s)", rt.ID, rt.Title, rt.Agent))
		}
	}
	for _, t := range a.store.Snapshot().Tasks {
		if t.Workflow == id && t.Closed == "" && !store.Finished(t.Status) {
			out = append(out, fmt.Sprintf("open job %s — %s (%s)", t.ID, t.Title, t.Agent))
		}
	}
	return out
}

// workflowSave writes a workflow after checking it hangs together.
func (a *app) workflowSave(raw string, log func(string)) string {
	var wf workflow.Workflow
	if err := json.Unmarshal([]byte(raw), &wf); err != nil {
		return "could not read that workflow: " + err.Error()
	}
	wf.ID = slug(wf.ID)
	if wf.ID == "" {
		return "a workflow needs an id"
	}
	if strings.TrimSpace(wf.Name) == "" {
		return "give it a name"
	}
	for i := range wf.Steps {
		wf.Steps[i].ID = slug(wf.Steps[i].ID)
	}
	if err := wf.Validate(); err != nil {
		return err.Error()
	}
	if wf.Project != "" && a.businessNamed(wf.Project) == nil {
		return "no business " + wf.Project
	}
	dir := a.workflowDir()
	if err := os.MkdirAll(filepath.Join(dir, ".history"), 0o755); err != nil {
		return err.Error()
	}
	path := filepath.Join(dir, wf.ID+".json")
	if old, err := os.ReadFile(path); err == nil {
		stamp := time.Now().Format("20060102-150405")
		_ = os.WriteFile(filepath.Join(dir, ".history", wf.ID+"-"+stamp+".json"), old, 0o644)
	}
	b, _ := json.MarshalIndent(wf, "", "  ")
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return err.Error()
	}
	log("*** workflow " + wf.ID + " saved from the viewer")
	return ""
}

// workflowDelete moves a workflow into history. Refused while a routine or an
// open job depends on it: removing the recipe out from under a job in progress
// fails the job at its next step, somewhere you are not looking.
func (a *app) workflowDelete(id string, log func(string)) string {
	if users := a.workflowUsers(id); len(users) > 0 {
		return "still in use by " + strings.Join(users, "; ")
	}
	dir := a.workflowDir()
	path := filepath.Join(dir, id+".json")
	if _, err := os.Stat(path); err != nil {
		return "that workflow is not one this app can remove — it ships with KnockBot"
	}
	_ = os.MkdirAll(filepath.Join(dir, ".history"), 0o755)
	stamp := time.Now().Format("20060102-150405")
	if err := os.Rename(path, filepath.Join(dir, ".history", id+"-removed-"+stamp+".json")); err != nil {
		return err.Error()
	}
	log("*** workflow " + id + " removed from the viewer")
	return ""
}

// capHow says how a capability is reached and where, in the terms the wizard
// uses: folder, remote, http, command, manual - and the non-secret location.
func capHow(c registry.Capability) (string, string) {
	if c.Kind == registry.KindSkill {
		return "skill", ""
	}
	switch {
	case strings.HasPrefix(c.Credential, "dir:"):
		return "folder", strings.TrimPrefix(c.Credential, "dir:")
	case strings.HasPrefix(c.Credential, "remote:"):
		return "folder", strings.TrimPrefix(c.Credential, "remote:")
	case c.MCP != nil && c.MCP.URL != "":
		return "http", c.MCP.URL
	case c.MCP != nil:
		return "command", strings.TrimSpace(c.MCP.Command + " " + strings.Join(c.MCP.Args, " "))
	case c.Approval == registry.ApprovalNever:
		return "manual", ""
	}
	return "note", ""
}

// capSave creates or changes a skill or connection from the viewer. A key is
// never part of this: it has its own box, its own action and its own file.
func (a *app) capSave(raw string, log func(string)) string {
	var in struct {
		ID       string   `json:"id"`
		New      bool     `json:"new"`
		Kind     string   `json:"kind"`
		Name     string   `json:"name"`
		Summary  string   `json:"summary"`
		Approval string   `json:"approval"`
		Projects []string `json:"projects"`
		How      string   `json:"how"`
		Where    string   `json:"where"`
		WantsKey bool     `json:"wants_key"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	id := slug(firstNonEmpty(in.ID, in.Name))
	if id == "" || strings.TrimSpace(in.Name) == "" {
		return "it needs a name"
	}
	for _, p := range in.Projects {
		if a.businessNamed(p) == nil {
			return "no business " + p
		}
	}
	existing := a.reg.Find(id)
	if in.New && existing != nil {
		return "there is already one called " + id
	}
	if !in.New && existing == nil {
		return "no capability " + id
	}

	var next registry.Capability
	if in.Kind == "skill" || (existing != nil && existing.Kind == registry.KindSkill) {
		next = registry.Capability{ID: id, Kind: registry.KindSkill, Name: in.Name, Summary: in.Summary,
			Approval: registry.Approval(firstNonEmpty(in.Approval, "none")), Projects: in.Projects}
	} else {
		fields := []wizField{}
		if in.WantsKey {
			fields = append(fields, wizField{Key: "token", Label: "Key", Secret: true})
		}
		key := map[string]string{"folder": "path", "http": "url", "command": "command"}[in.How]
		c, why := connectionFrom(id, "", wizConnection{Name: in.Name, Summary: in.Summary, How: in.How,
			Approval: firstNonEmpty(in.Approval, "required"), Fields: fields,
			Values: map[string]string{key: in.Where}})
		if why != "" {
			return why
		}
		c.Projects = in.Projects
		// Keep a key that is already saved: changing where a connection points
		// must not quietly forget how it gets in.
		if existing != nil && in.WantsKey && strings.HasPrefix(existing.Credential, "file:") &&
			!strings.HasPrefix(c.Credential, "dir:") && !strings.HasPrefix(c.Credential, "remote:") {
			c.Credential = existing.Credential
		}
		next = c
	}
	if next.Projects == nil {
		next.Projects = []string{}
	}
	if existing == nil {
		if err := a.reg.Add(next); err != nil {
			return err.Error()
		}
		log("*** " + string(next.Kind) + " " + id + " added from the viewer")
		return ""
	}
	if err := a.reg.Replace(next, existing.Enabled); err != nil {
		return err.Error()
	}
	log("*** " + id + " changed from the viewer")
	return ""
}

// capDelete removes a capability nobody holds. Refused otherwise: removing one
// an agent is granted leaves the agent believing it can do something it can't.
func (a *app) capDelete(id string, log func(string)) string {
	var held []string
	for _, ag := range a.store.Snapshot().Agents {
		for _, g := range ag.Grants {
			if g == id {
				held = append(held, ag.Name)
			}
		}
	}
	if len(held) > 0 {
		return "still granted to " + strings.Join(held, ", ") + " — take it away from them first"
	}
	if err := a.reg.Remove(id); err != nil {
		return err.Error()
	}
	log("*** " + id + " removed from the viewer")
	return ""
}

// devMark marks one thing as test material, or takes the mark off.
func (a *app) devMark(raw string, log func(string)) string {
	var in struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
		On   bool   `json:"on"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	switch in.Kind {
	case "agent":
		if err := a.updateAgent(in.ID, func(ag *store.Agent) { ag.Dev = in.On }); err != nil {
			return err.Error()
		}
	case "capability":
		c := a.reg.Find(in.ID)
		if c == nil {
			return "no capability " + in.ID
		}
		next := *c
		next.Dev = in.On
		if err := a.reg.Replace(next, c.Enabled); err != nil {
			return err.Error()
		}
	case "routine":
		if err := a.book.SetDev(in.ID, in.On); err != nil {
			return err.Error()
		}
	case "workflow":
		wf, ok := a.workflows(nil)[in.ID]
		if !ok {
			return "no workflow " + in.ID
		}
		copy := *wf
		copy.Tool = in.On
		b, _ := json.Marshal(copy)
		if why := a.workflowSave(string(b), log); why != "" {
			return why
		}
	default:
		return "unknown kind " + in.Kind
	}
	word := "no longer test material"
	if in.On {
		word = "marked as test material"
	}
	log("*** " + in.Kind + " " + in.ID + " " + word)
	return ""
}
