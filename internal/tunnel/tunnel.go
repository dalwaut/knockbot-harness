// Package tunnel controls the public door.
//
// The door is a separate thing from the service on purpose. The service can be
// up with the door shut - agents, routines and the local viewer all keep
// working; only a remote client like ChatGPT loses its reach. That separation
// is what makes a kill switch meaningful.
package tunnel

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type State struct {
	Kind      string // "tailscale", or "" when nothing is open
	URL       string
	Open      bool
	Available bool // is the tool even installed
}

// FunnelPort is the port on this machine's tailnet name that the public door
// uses. 443 on a machine where KnockBot is the only thing with a serve config;
// on a shared box it must be something nobody else holds - Funnel allows 443,
// 8443 and 10000, and the first two are usually taken.
func FunnelPort() int {
	if v := os.Getenv("KNOCKBOT_FUNNEL_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 443
}

// current reads what tailscale is doing right now.
func current() []Handler {
	out, err := exec.Command("tailscale", "serve", "status").CombinedOutput()
	if err != nil {
		return nil
	}
	return Handlers(string(out))
}

// Status reports what is currently exposed.
func Status() State {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return State{Available: false}
	}
	out, err := exec.Command("tailscale", "funnel", "status").CombinedOutput()
	if err != nil {
		return State{Kind: "tailscale", Available: true}
	}
	text := string(out)
	h := On(Handlers(text), FunnelPort())
	if h == nil || !h.Funnel || !strings.Contains(text, "Funnel on") {
		return State{Kind: "tailscale", Available: true}
	}
	return State{Kind: "tailscale", Available: true, Open: true, URL: h.URL}
}

// Open exposes a local port to the internet.
//
// It refuses rather than replaces. `tailscale funnel` overwrites whatever is on
// that front port without a word, so on a machine running more than one service
// the obvious command is the destructive one: it would cut the other service's
// tunnel and publish it in the same breath.
func Open(port int) (State, error) {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return State{}, fmt.Errorf("tailscale is not installed - see https://tailscale.com/download")
	}
	front := FunnelPort()
	if err := MayTake(current(), front, port); err != nil {
		return State{}, err
	}
	out, err := exec.Command("tailscale", "funnel", "--bg",
		fmt.Sprintf("--https=%d", front), fmt.Sprintf("http://127.0.0.1:%d", port)).CombinedOutput()
	if err != nil {
		return State{}, fmt.Errorf("could not open the funnel: %s", strings.TrimSpace(string(out)))
	}
	return Status(), nil
}

// Close shuts the public door. The service is untouched.
//
// Same guard as Open, and for a worse reason: closing is what panic and the
// uninstaller run, so a wrong port here takes another service off the tailnet
// at exactly the moment nobody is watching.
func Close() error {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return nil // nothing installed, nothing open
	}
	front := FunnelPort()
	hs := current()
	h := On(hs, front)
	if h == nil {
		return nil // nothing there to close
	}
	if err := MayTake(hs, front, localPort()); err != nil {
		return err
	}
	out, err := exec.Command("tailscale", "funnel", fmt.Sprintf("--https=%d", front), "off").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "no serve config") {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// localPort is the port KnockBot itself listens on, which is what any handler
// of ours points at.
func localPort() int {
	if v := os.Getenv("KNOCKBOT_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 8787
}
