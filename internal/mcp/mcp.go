// Package mcp is the front door: the MCP server ChatGPT (or Claude, or any
// other client) talks to.
//
// The tool surface is deliberately tiny. ChatGPT freezes a connector's tool
// definitions once approved, so every tool added is one you are stuck with.
package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

// Answer the version the client asks for whenever we know it. We implement a
// version-agnostic subset - initialize, tools/list, tools/call - so echoing is
// honest and substituting is fatal: the spec says a client that cannot support
// the server's answer disconnects, which looks exactly like a silent failure.
// ChatGPT asked for 2025-11-25 on 2026-09-09 and we answered 2026-07-28; it
// went quiet straight after.
var ProtocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"}

const (
	DefaultProtocol = "2026-07-28"
	ServerName      = "KnockBot"
	ServerVersion   = "0.3.0"
)

type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handler owns the tools and the state they touch.
type Handler struct {
	Store     *store.Store
	Registry  *registry.Registry
	Workspace *workspace.Manager
	Log       func(string)

	// The viewer's own three hooks, set by the command layer at startup. Every
	// noun tool goes through these, so a button in the viewer and a sentence
	// typed at ChatGPT run the same code and cannot drift apart. Left nil, the
	// tools say so rather than panicking.
	Do   func(action, id, arg string) string
	Read func(action, id, arg string) (body, why string)
	View func() []byte

	confirms confirms
}

func (h *Handler) log(s string) {
	if h.Log != nil {
		h.Log(s)
	}
}

// Dispatch handles one JSON-RPC message. Returns nil for a notification,
// plus any headers the response should carry.
func (h *Handler) Dispatch(req Request) (*Response, map[string]string) {
	if req.Method == "notifications/initialized" {
		h.log("*** INITIALIZED - the client is live")
		return nil, nil
	}
	if len(req.ID) == 0 {
		return nil, nil // any other notification
	}

	ok := func(result any) *Response {
		return &Response{JSONRPC: "2.0", ID: req.ID, Result: result}
	}

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		asked := p.ProtocolVersion
		version := DefaultProtocol
		for _, v := range ProtocolVersions {
			if v == asked {
				version = asked
			}
		}
		if asked != "" && asked != version {
			h.log(fmt.Sprintf("!!! PROTOCOL MISMATCH: client asked %q, we can only answer %q. "+
				"Expect it to disconnect silently.", asked, version))
		}
		h.log(fmt.Sprintf("*** INITIALIZE from %s %s asked=%s answering=%s",
			p.ClientInfo.Name, p.ClientInfo.Version, asked, version))
		return ok(map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": ServerName, "version": ServerVersion},
			"instructions": "KnockBot holds businesses, the agents (bots) that do their " +
				"business work, and the jobs those agents run. Start with knockbot_list to " +
				"see what exists - every other tool wants an id it returns. You can create " +
				"and change businesses, agents, jobs, workflows and skills from here. " +
				"Anything that deletes something does not act on the first call: it answers " +
				"with a token, and you must show the person what would be lost and get a yes " +
				"from them before calling again with that token.",
		}), map[string]string{"mcp-protocol-version": version}

	case "tools/list":
		h.log("*** TOOLS/LIST - the client asked what we can do")
		return ok(map[string]any{"tools": Tools}), nil

	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		h.log(fmt.Sprintf("*** TOOLS/CALL %s args=%s", p.Name, truncate(string(p.Arguments), 500)))
		text, isErr := h.call(p.Name, p.Arguments)
		return ok(map[string]any{
			"content": []map[string]string{{"type": "text", "text": text}},
			"isError": isErr,
		}), nil

	case "ping":
		return ok(map[string]any{}), nil
	}

	h.log(fmt.Sprintf("!!! unknown method %q", req.Method))
	return &Response{JSONRPC: "2.0", ID: req.ID,
		Error: &RPCError{-32601, "Method not found: " + req.Method}}, nil
}

func (h *Handler) call(name string, args json.RawMessage) (string, bool) {
	switch name {
	case "list_agents":
		return h.listAgents(args), false
	case "assign_task":
		return h.assignTask(args)
	case "knockbot_list":
		return h.listAll(args)
	case "knockbot_businesses":
		return h.businesses(args)
	case "knockbot_agents":
		return h.agents(args)
	case "knockbot_jobs":
		return h.jobs(args)
	case "knockbot_workflows":
		return h.workflows(args)
	case "knockbot_skills":
		return h.skills(args)
	}
	return "Unknown tool: " + name, true
}

func (h *Handler) listAgents(args json.RawMessage) string {
	var a struct {
		Project string `json:"project"`
	}
	_ = json.Unmarshal(args, &a)

	var rows []string
	for _, agent := range h.Store.Snapshot().Agents {
		if a.Project != "" && agent.Project != a.Project {
			continue
		}
		caps := h.Registry.Summarise(agent)
		row := fmt.Sprintf("- %s (%s) - %s [project: %s, waiting: %d]\n"+
			"    operates: %s\n    skills: %s\n    connections: %s",
			agent.ID, agent.Name, agent.Job, dash(agent.Project),
			h.Store.WaitingFor(agent.ID), agent.Operates,
			list(caps.Skills), list(caps.Connections))
		if len(caps.NeedsApproval) > 0 {
			row += "\n    needs approval: " + strings.Join(caps.NeedsApproval, ", ")
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		if a.Project != "" {
			return "No agents match."
		}
		return "No agents exist yet."
	}
	return fmt.Sprintf("%d agent(s):\n%s", len(rows), strings.Join(rows, "\n"))
}

func (h *Handler) assignTask(args json.RawMessage) (string, bool) {
	var a struct {
		Agent      string `json:"agent"`
		Project    string `json:"project"`
		Title      string `json:"title"`
		Details    string `json:"details"`
		Recurrence string `json:"recurrence"`
	}
	_ = json.Unmarshal(args, &a)

	agent, ok := h.Store.Agent(a.Agent)
	if !ok {
		known := h.Store.AgentIDs()
		return fmt.Sprintf("No agent with id %q. Known agents: %s. Call list_agents first.",
			a.Agent, strings.Join(known, ", ")), true
	}
	project := a.Project
	if project == "" {
		project = agent.Project
	}
	if project == "" {
		project = "default"
	}

	task, err := h.Store.AddTask(store.Task{
		Agent: a.Agent, Project: project, Title: a.Title, Details: a.Details,
		Recurrence: a.Recurrence, Source: "mcp",
	})
	if err != nil {
		return "Could not record the task: " + err.Error(), true
	}

	brief := fmt.Sprintf("# %s\n\n- task: %s\n- agent: %s\n- project: %s\n"+
		"- recurrence: %s\n- source: %s\n\n## Brief\n\n%s\n",
		task.Title, task.ID, task.Agent, task.Project,
		orElse(task.Recurrence, "one-off"), task.Source, orElse(task.Details, "(none given)"))

	// A broken workspace must not swallow the task - the record is the thing
	// that matters; the working copy can be recreated.
	job, werr := h.Workspace.Job(project, task.ID, brief)
	if werr != nil {
		h.log(fmt.Sprintf("!!! workspace not created for %s: %v", task.ID, werr))
		job = ""
	} else {
		_ = h.Store.SetTaskWorkspace(task.ID, job)
	}

	h.log(fmt.Sprintf("*** WRITE ACCEPTED: task %s -> agent %s (%q) recurrence=%q",
		task.ID, task.Agent, truncate(task.Title, 60), task.Recurrence))
	if job != "" {
		h.log("    working copy: " + job)
	}

	when := "one-off"
	if task.Recurrence != "" {
		when = "repeating: " + task.Recurrence
	}
	return fmt.Sprintf("Task %s added to %s's list (%s).\n  title: %s\n  project: %s\n"+
		"  status: waiting\n  working copy: %s",
		task.ID, task.Agent, when, task.Title, task.Project, orElse(job, "not created")), false
}

func list(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func dash(s string) string { return orElse(s, "-") }

func orElse(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
