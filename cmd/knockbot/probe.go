package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/gate"
	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The runner every check uses, with ssh's known_hosts kept in this install's
// config folder - the one place the sandboxed service may write.
func (a *app) prober() probe.Runner {
	dir := filepath.Join(os.Getenv("HOME"), ".config", "knockbot", "ssh")
	if home := os.Getenv("KNOCKBOT_HOME"); home != "" && home != filepath.Join(os.Getenv("HOME"), ".local", "share", "knockbot") {
		dir = filepath.Join(home, "ssh")
	}
	return probe.Runner{ConfigDir: dir}
}

// probeReport counts what is in a place, from wherever this process is running.
// Asked of the service, that means from inside its sandbox - which is the only
// answer worth having, because that is where a scheduled check will run.
func (a *app) probeReport(place, kind string) (string, string) {
	p, err := probe.Parse(place)
	if err != nil {
		return "", err.Error()
	}
	n, err := a.prober().Entries(context.Background(), p, kind)
	out := map[string]any{"place": p.String(), "ok": err == nil, "count": n}
	if err != nil {
		out["error"] = err.Error()
	}
	b, _ := json.Marshal(out)
	return string(b), ""
}

// knockbot probe PLACE [--folders|--files] - the same check from a shell.
func (a *app) probeCmd(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		die(fmt.Errorf("usage: knockbot probe user@host:/path | /path [--folders|--files]"))
	}
	kind := ""
	if has(args, "--folders") {
		kind = "d"
	} else if has(args, "--files") {
		kind = "f"
	}
	body, why := a.probeReport(pos[0], kind)
	if why != "" {
		die(fmt.Errorf("%s", why))
	}
	fmt.Println(body)
}

// browseReport lists a folder for the wizard's browser, here or on another
// machine. Paths are not secrets; this is the thing that lets you point at the
// right one instead of typing it from memory.
func (a *app) browseReport(place string) (string, string) {
	p, err := probe.Parse(place)
	if err != nil {
		return "", err.Error()
	}
	entries, err := a.prober().List(context.Background(), p, 500)
	if err == nil {
		a.rememberHost(p.Host)
	}
	out := map[string]any{"place": p.String(), "host": p.Host, "path": p.Path, "ok": err == nil, "entries": entries}
	if err != nil {
		out["error"] = err.Error()
	}
	if entries == nil {
		out["entries"] = []probe.Entry{}
	}
	b, _ := json.Marshal(out)
	return string(b), ""
}

// The places worth offering as a starting point: this machine, and every host
// something is already set up against. Nobody should have to remember the user
// name the tailnet wants.
func (a *app) knownPlaces() []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add("~")
	for _, c := range a.reg.Sorted() {
		if strings.HasPrefix(c.Credential, "remote:") {
			if p, err := probe.Parse(strings.TrimPrefix(c.Credential, "remote:")); err == nil && p.Host != "" {
				add(p.Host + ":~")
			}
		}
	}
	for _, h := range a.recentHosts() {
		add(h + ":~")
	}
	return out
}

// recentHosts remembers every user@host that answered a browse, so the next
// wizard offers it rather than asking you to remember which user name works.
func (a *app) recentHosts() []string {
	var hosts []string
	_ = store.ReadJSON(filepath.Join(a.layout.State, "places.json"), &hosts)
	return hosts
}

func (a *app) rememberHost(host string) {
	if host == "" {
		return
	}
	path := filepath.Join(a.layout.State, "places.json")
	_ = store.WithLock(path, func() error {
		var hosts []string
		_ = store.ReadJSON(path, &hosts)
		for _, h := range hosts {
			if h == host {
				return nil
			}
		}
		return store.WriteJSON(path, append(hosts, host))
	})
}

// checkTest asks a check right now, from inside the service, and says what it
// found - the same question a routine will ask, before you trust it with one.
func (a *app) checkTest(raw string) (string, string) {
	var in struct {
		Check    routine.Check `json:"check"`
		Previous string        `json:"previous"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "", "could not read that check"
	}
	v, err := gate.Gate{Probe: a.prober()}.Check(context.Background(), in.Check, in.Previous)
	out := map[string]any{"ok": err == nil, "work": v.Work, "why": v.Why, "fingerprint": v.Fingerprint}
	if err != nil {
		out["why"] = "could not check: " + err.Error()
	}
	b, _ := json.Marshal(out)
	return string(b), ""
}
