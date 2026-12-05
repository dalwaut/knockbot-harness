package tunnel

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// What tailscale is already doing, read rather than remembered.
//
// One tailscale, many apps. On a workstation KnockBot is the only thing with a
// serve config and taking :443 costs nothing. On a server it is one of forty
// services, and :443 is somebody else's front door - so before KnockBot opens
// or closes anything it reads what is there and refuses to walk over a handler
// it did not create.

// Handler is one front door: a port on this machine's tailnet name, and what it
// forwards to.
type Handler struct {
	Front  int    // the port on the ts.net name; 443 unless the URL says otherwise
	Target int    // the local port it proxies to, 0 if it proxies nothing local
	Funnel bool   // public as well as tailnet
	URL    string // https://machine.tailnet.ts.net[:port]
	Path   string // the mount, usually "/"
}

var (
	frontLine = regexp.MustCompile(`^(https://[^\s/]+)(?:\s+\((.*)\))?$`)
	mountLine = regexp.MustCompile(`proxy https?://(?:127\.0\.0\.1|localhost):(\d+)`)
)

// Handlers parses `tailscale serve status`. Anything it cannot read it leaves
// out rather than guesses at: a wrong reading here would either refuse a safe
// change or allow a destructive one.
func Handlers(text string) []Handler {
	var out []Handler
	var cur *Handler
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if m := frontLine.FindStringSubmatch(trimmed); m != nil {
			if cur != nil {
				out = append(out, *cur)
			}
			h := Handler{URL: m[1], Front: 443, Funnel: strings.Contains(m[2], "Funnel on")}
			if host, port, ok := strings.Cut(strings.TrimPrefix(m[1], "https://"), ":"); ok && host != "" {
				if n, err := strconv.Atoi(port); err == nil {
					h.Front = n
				}
			}
			cur = &h
			continue
		}
		if cur == nil {
			continue
		}
		if m := mountLine.FindStringSubmatch(trimmed); m != nil {
			cur.Target, _ = strconv.Atoi(m[1])
			if fields := strings.Fields(strings.TrimPrefix(trimmed, "|--")); len(fields) > 0 {
				cur.Path = fields[0]
			}
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// On returns the handler for a front port, if there is one.
func On(hs []Handler, front int) *Handler {
	for i := range hs {
		if hs[i].Front == front {
			return &hs[i]
		}
	}
	return nil
}

// MayTake says whether KnockBot can open or close a front port.
//
// Ours means it forwards to our own local port; that is the only claim anything
// here makes. A handler pointing somewhere else belongs to another service -
// on homeserver, :443 is mcp-front's tailnet front, and taking it would put a
// different app on the internet and cut that one off at the same time.
func MayTake(hs []Handler, front, target int) error {
	h := On(hs, front)
	if h == nil || h.Target == target {
		return nil
	}
	return fmt.Errorf("port %d on this machine's tailnet name already forwards to 127.0.0.1:%d, "+
		"which is not KnockBot. Taking it would break that service and publish it. "+
		"Set KNOCKBOT_FUNNEL_PORT to a port of your own", front, h.Target)
}
