package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// The viewer's state, trimmed to what a chat client needs.
//
// internal/server imports this package, so this package cannot import it back
// and cannot name server.State. It does not need to: the app layer hands over
// that struct already marshalled, and encoding/json drops fields nobody here
// declared. What it costs is that a renamed json tag over there goes quiet
// rather than failing to compile, which is what viewShapeIsStillRight in the
// tests is for.
type view struct {
	Businesses []viewBiz  `json:"businesses"`
	Skills     []viewCap  `json:"capabilities"`
	Workflows  []viewFlow `json:"workflows"`
}

type viewBiz struct {
	Name     string            `json:"name"`
	Label    string            `json:"label"`
	Agents   []viewAgent       `json:"agents"`
	Bot      string            `json:"bot"`
	ChatID   int64             `json:"chat_id"`
	Report   string            `json:"report"`
	Profile  map[string]string `json:"profile"`
	Routines int               `json:"routines"`
}

type viewAgent struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Job      string        `json:"job"`
	Operates string        `json:"operates"`
	Paused   bool          `json:"paused"`
	Voice    string        `json:"voice"`
	Grants   []string      `json:"grants"`
	Project  string        `json:"project"`
	Jobs     []viewJob     `json:"jobs"`
	Routines []viewRoutine `json:"routines"`
	SpentWk  float64       `json:"spent_week"`
}

type viewJob struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Status   string  `json:"status"`
	Brief    string  `json:"brief"`
	Asking   string  `json:"asking"`
	Step     string  `json:"step"`
	Workflow string  `json:"workflow"`
	Spent    float64 `json:"spent"`
	Created  string  `json:"created"`
	Closed   string  `json:"closed"`
}

type viewRoutine struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Schedule string `json:"schedule"`
	Enabled  bool   `json:"enabled"`
	NextRun  string `json:"next_run"`
	Workflow string `json:"workflow"`
	Command  string `json:"command"`
	Place    string `json:"place"`
}

type viewCap struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Enabled  bool     `json:"enabled"`
	Approval string   `json:"approval"`
	Reach    string   `json:"reach"`
	HasKey   bool     `json:"has_key"`
	NeedsKey bool     `json:"needs_key"`
	Projects []string `json:"projects"`
	HeldBy   []string `json:"held_by"`
	BuiltIn  bool     `json:"built_in"`
}

type viewFlow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Steps   int    `json:"steps"`
	Project string `json:"project"`
	Gates   int    `json:"gates"`
}

// snapshot reads the viewer's state through the hook the app layer set.
func (h *Handler) snapshot() (view, error) {
	var v view
	if h.View == nil {
		return v, fmt.Errorf("this KnockBot was built without the read side wired up")
	}
	b := h.View()
	if len(b) == 0 {
		return v, fmt.Errorf("KnockBot returned no state")
	}
	return v, json.Unmarshal(b, &v)
}

// business finds one however it was typed. A business is stored under a
// one-word lower-case name, so "Boxwood" and "Test Co" have to find
// boxwood and test-co or every follow-up call fails on a name the same
// client was just given.
func (v view) business(name string) *viewBiz {
	for i := range v.Businesses {
		if strings.EqualFold(v.Businesses[i].Name, name) {
			return &v.Businesses[i]
		}
	}
	if slug := slugish(name); slug != "" {
		for i := range v.Businesses {
			if v.Businesses[i].Name == slug {
				return &v.Businesses[i]
			}
			if strings.EqualFold(v.Businesses[i].Label, name) {
				return &v.Businesses[i]
			}
		}
	}
	return nil
}

func (v view) agent(id string) (*viewAgent, *viewBiz) {
	for i := range v.Businesses {
		for j := range v.Businesses[i].Agents {
			if strings.EqualFold(v.Businesses[i].Agents[j].ID, id) {
				return &v.Businesses[i].Agents[j], &v.Businesses[i]
			}
		}
	}
	return nil, nil
}

func (v view) businessNames() []string {
	var out []string
	for _, b := range v.Businesses {
		out = append(out, b.Name)
	}
	sort.Strings(out)
	return out
}

func (v view) agentIDs() []string {
	var out []string
	for _, b := range v.Businesses {
		for _, a := range b.Agents {
			out = append(out, a.ID)
		}
	}
	sort.Strings(out)
	return out
}
