package tunnel

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// The portal is the other door, and it is not the public one.
//
// The public door (Funnel) puts /mcp on the internet for a connector. The
// portal puts the *viewer* on the tailnet - your own devices, over Tailscale's
// tunnel - so KnockBot can be opened from a phone or a laptop away from the
// desk without anything being published. Nobody outside the tailnet can reach
// it, and inside it the viewer still asks who is knocking: the service only
// answers logins on its list.
//
// Both doors sit on :443. When the public door is open it already carries the
// tailnet, so opening the portal is then a setting and nothing else; closing
// the portal must not take the public door with it.

type PortalState struct {
	Available bool   // is tailscale installed
	Serving   bool   // is :443 forwarded to this port
	Funnel    bool   // is that same handler public as well
	URL       string // https://<machine>.<tailnet>.ts.net
	Port      int    // what :443 points at, when it points anywhere
}

// PortalPort is the port on this machine's tailnet name the viewer answers on.
// 443 where KnockBot is the only thing serving; on a shared box it is a port of
// its own - :8462 on homeserver - because :443 is somebody else's.
func PortalPort() int {
	if v := os.Getenv("KNOCKBOT_PORTAL_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 443
}

// PortalStatus reads what tailscale is actually doing, not what we last asked
// it to do - a serve config outlives this process and every restart.
func PortalStatus() PortalState {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return PortalState{}
	}
	st := PortalState{Available: true, URL: DNSName()}
	out, err := exec.Command("tailscale", "serve", "status").CombinedOutput()
	if err != nil {
		return st
	}
	// Only this machine's own front port, not whatever handler happens to be
	// first: on a shared box the others belong to other services.
	if h := On(Handlers(string(out)), PortalPort()); h != nil {
		st.Serving, st.Port, st.Funnel = true, h.Target, h.Funnel
		if h.URL != "" {
			st.URL = h.URL
		}
	}
	return st
}

// PortalOpen forwards :443 on this machine's tailnet name to the local port.
// Tailnet only: no Funnel flag is involved, so nothing becomes public.
func PortalOpen(port int) (PortalState, error) {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return PortalState{}, fmt.Errorf("tailscale is not installed - see https://tailscale.com/download")
	}
	st := PortalStatus()
	// The public door already serves this port to the tailnet. Touching the
	// serve config here would only risk dropping its Funnel flag.
	if st.Funnel && st.Port == port {
		return st, nil
	}
	front := PortalPort()
	out, err := exec.Command("tailscale", "serve", "status").CombinedOutput()
	if err == nil {
		if err := MayTake(Handlers(string(out)), front, port); err != nil {
			return PortalState{}, err
		}
	}
	out, err = exec.Command("tailscale", "serve", "--bg", fmt.Sprintf("--https=%d", front),
		fmt.Sprintf("http://127.0.0.1:%d", port)).CombinedOutput()
	if err != nil {
		return PortalState{}, fmt.Errorf("could not open the portal: %s", strings.TrimSpace(string(out)))
	}
	return PortalStatus(), nil
}

// PortalClose takes :443 off the tailnet and says whether it actually removed
// the handler.
//
// When the public door is open it owns that same handler, and pulling it would
// cut off the connector - which is not what "close the portal" means. Closing
// the portal is not refused in that case: what shuts the viewer is KnockBot's
// own list, not the tailscale config, so the handler stays and the viewer stops
// answering it. The caller says so out loud rather than pretending.
func PortalClose() (removed bool, err error) {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return false, nil
	}
	if PortalStatus().Funnel {
		return false, nil
	}
	out, err := exec.Command("tailscale", "serve", fmt.Sprintf("--https=%d", PortalPort()), "off").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "no serve config") {
		return false, fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return true, nil
}

// DNSName is this machine's tailnet address.
func DNSName() string {
	var s struct {
		Self struct{ DNSName string }
	}
	if statusJSON(&s) != nil {
		return ""
	}
	return "https://" + strings.TrimSuffix(s.Self.DNSName, ".")
}

// Login is the tailnet account this machine belongs to. It is the whole of
// "easy configuration": the portal's list starts as the person who owns the
// machine, so turning it on needs no names typed in.
func Login() string {
	var s struct {
		Self struct{ UserID int64 }
		User map[string]struct {
			LoginName string
		}
	}
	if statusJSON(&s) != nil {
		return ""
	}
	if u, ok := s.User[fmt.Sprint(s.Self.UserID)]; ok {
		return u.LoginName
	}
	return ""
}

func statusJSON(into any) error {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return err
	}
	out, err := exec.Command("tailscale", "status", "--json").Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(out, into)
}
