package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/settings"
	"github.com/dalwaut/knockbot-harness/internal/tunnel"
)

// The portal: KnockBot on your own devices, over Tailscale.
//
// Away from the desk you still want the viewer - a job knocks, a draft needs a
// yes. The portal is the shortest safe way to that: Tailscale already carries
// an encrypted tunnel between your machines and already knows which account
// each one belongs to, so the only thing KnockBot adds is a list of logins it
// will answer. Nothing is published; the public door is a different door.
//
// Easy configuration means two words - `knockbot portal on` - and the list
// starts as the account this machine belongs to.

func (a *app) settingsPath() string { return filepath.Join(a.layout.State, "settings.json") }

// The tailnet login rarely changes and asking costs a subprocess, so it is
// remembered for a few minutes rather than looked up per request.
var (
	loginMu   sync.Mutex
	loginWas  string
	loginWhen time.Time
)

func tailnetLogin() string {
	loginMu.Lock()
	defer loginMu.Unlock()
	if loginWas != "" && time.Since(loginWhen) < 5*time.Minute {
		return loginWas
	}
	if l := tunnel.Login(); l != "" {
		loginWas, loginWhen = l, time.Now()
	}
	return loginWas
}

// portalWho is what the service asks on every forwarded request: is the portal
// open, and whose login may come through it.
func (a *app) portalWho() (bool, []string) {
	set := settings.Load(a.settingsPath())
	if !set.Portal {
		return false, nil
	}
	who := set.PortalWho
	if len(who) == 0 {
		if l := tailnetLogin(); l != "" {
			who = []string{strings.ToLower(l)}
		}
	}
	return true, who
}

// portalReport is what the Settings page shows.
func (a *app) portalReport() map[string]any {
	set := settings.Load(a.settingsPath())
	st := tunnel.PortalStatus()
	_, who := a.portalWho()
	if !set.Portal {
		if l := tailnetLogin(); l != "" && len(set.PortalWho) == 0 {
			who = []string{strings.ToLower(l)}
		} else if len(set.PortalWho) > 0 {
			who = set.PortalWho
		}
	}
	return map[string]any{
		"on": set.Portal, "available": st.Available, "serving": st.Serving && st.Port == a.port(),
		"url": st.URL, "who": who, "funnel": st.Funnel,
	}
}

// portalSet opens or closes the portal: the setting and the Tailscale handler
// move together, so nobody is left with one without the other.
func (a *app) portalSet(on bool) error {
	path := a.settingsPath()
	set := settings.Load(path)
	if on {
		if _, err := tunnel.PortalOpen(a.port()); err != nil {
			return err
		}
	} else if _, err := tunnel.PortalClose(); err != nil {
		return err
	}
	set.Portal = on
	return settings.Save(path, set)
}

func (a *app) doPortal(args []string) {
	action := "status"
	if pos := positional(args); len(pos) > 0 {
		action = pos[0]
	}
	switch action {
	case "on":
		die(a.portalSet(true))
		r := a.portalReport()
		fmt.Printf("portal OPEN  %s\n", r["url"])
		fmt.Printf("Open that on any device signed in to your tailnet as %s.\n", strings.Join(r["who"].([]string), " or "))
		fmt.Println("Tailnet only - nothing is on the public internet, and any other")
		fmt.Println("login gets the same 404 a stranger does.")
	case "off":
		die(a.portalSet(false))
		fmt.Println("portal closed. The viewer answers only at this machine again.")
		if tunnel.PortalStatus().Funnel {
			fmt.Println("The public door is still open on the same address, so tailscale")
			fmt.Println("keeps forwarding it - but the viewer now answers nobody through it.")
		}
	case "who":
		pos := positional(args)
		if len(pos) < 2 {
			r := a.portalReport()
			fmt.Printf("allowed: %s\n", strings.Join(r["who"].([]string), ", "))
			fmt.Println("change it with: knockbot portal who you@github,them@github   (or: me)")
			return
		}
		path := a.settingsPath()
		set := settings.Load(path)
		die(set.Set("portal-who", strings.Join(pos[1:], ",")))
		die(settings.Save(path, set))
		_, who := a.portalWho()
		fmt.Printf("allowed: %s\n", strings.Join(who, ", "))
	default:
		r := a.portalReport()
		if !r["available"].(bool) {
			fmt.Println("portal closed (tailscale is not installed)")
			return
		}
		if r["on"].(bool) {
			fmt.Printf("portal OPEN  %s  for %s\n", r["url"], strings.Join(r["who"].([]string), ", "))
			if !r["serving"].(bool) {
				fmt.Println("but tailscale is not forwarding it - run: knockbot portal on")
			}
			return
		}
		fmt.Println("portal closed. Turn it on to reach KnockBot from your phone:")
		fmt.Println("  knockbot portal on")
	}
}
