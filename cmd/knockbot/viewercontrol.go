package main

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/settings"

	"github.com/dalwaut/knockbot-harness/internal/oauth"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/tunnel"
)

// The controls that used to be command-line only: the public door, stopping all
// work, cutting connectors off, and shutting the whole thing down. They were
// kept off the viewer when it could be reached by more than this machine; the
// viewer answers 404 to anything that did not start here, so this is the desk.

func (a *app) port() int {
	if p, err := strconv.Atoi(os.Getenv("KNOCKBOT_PORT")); err == nil && p > 0 {
		return p
	}
	return 8787
}

// controlStatus is what the Settings page shows about the door and the runner.
// Asked for, not pushed with every state: the door status runs tailscale, and
// that is not something to do every time a job takes a step.
func (a *app) controlStatus() (string, string) {
	door := tunnel.Status()
	paused, why, since := runner.PauseState(a.layout.State)
	out := map[string]any{
		"door":   map[string]any{"available": door.Available, "open": door.Open, "url": door.URL},
		"portal": a.portalReport(),
		"paused": paused, "why": why, "since": since,
	}
	b, _ := json.Marshal(out)
	return string(b), ""
}

func (a *app) controlDo(action string, log func(string)) string {
	switch action {
	case "door-open":
		st, err := tunnel.Open(a.port())
		if err != nil {
			return err.Error()
		}
		log("*** door opened from the viewer: " + st.URL)
	case "door-close":
		if err := tunnel.Close(); err != nil {
			return err.Error()
		}
		log("*** door closed from the viewer")
	case "portal-on":
		if err := a.portalSet(true); err != nil {
			return err.Error()
		}
		log("*** portal opened from the viewer: the tailnet can reach it as " + strings.Join(whoList(a), ", "))
	case "portal-off":
		if err := a.portalSet(false); err != nil {
			return err.Error()
		}
		log("*** portal closed from the viewer")
	case "pause-all":
		if err := runner.Pause(a.layout.State, "paused from Settings"); err != nil {
			return err.Error()
		}
		log("*** all work paused from the viewer")
	case "resume-all":
		n, err := runner.Resume(a.layout.State, a.store)
		if err != nil {
			return err.Error()
		}
		log("*** all work resumed from the viewer (" + strconv.Itoa(n) + " parked job(s) back on their lists)")
	case "revoke-all":
		oa, err := oauth.Open(a.layout.OAuthFile(), "", nil)
		if err != nil {
			return err.Error()
		}
		c, t := oa.RevokeAll()
		log("*** every connector disconnected from the viewer: " + strconv.Itoa(c) + " client(s), " + strconv.Itoa(t) + " token(s)")
	case "shutdown":
		// The door first - closing it is what stops anything new arriving, and
		// it works even if the rest does not. Then the service, a moment later,
		// so this request can answer before the process it is running in goes.
		_ = tunnel.Close()
		log("*** shut down from the viewer")
		go func() {
			_, _ = systemctl("stop", unit)
		}()
	default:
		// portal-who:you@github,them@github - the list of logins the portal
		// answers. A login is a name, never a secret, so it is safe to log.
		if rest, ok := strings.CutPrefix(action, "portal-who:"); ok {
			set := settings.Load(a.settingsPath())
			if err := set.Set("portal-who", rest); err != nil {
				return err.Error()
			}
			if err := settings.Save(a.settingsPath(), set); err != nil {
				return err.Error()
			}
			log("*** portal list set from the viewer: " + strings.Join(whoList(a), ", "))
			return ""
		}
		return "unknown control " + action
	}
	return ""
}

func whoList(a *app) []string {
	_, who := a.portalWho()
	return who
}
