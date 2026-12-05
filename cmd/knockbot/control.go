package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/oauth"
	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/tunnel"
)

const unit = "knockbot.service"

func systemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// systemctlOut is systemctl output when the output is the point, not the effect.
func systemctlOut(args ...string) (string, error) { return systemctl(args...) }

func serviceState() string {
	active, _ := systemctl("is-active", unit)
	enabled, _ := systemctl("is-enabled", unit)
	switch active {
	case "active":
		return fmt.Sprintf("running (%s at boot)", enabled)
	case "":
		return "not installed"
	default:
		return fmt.Sprintf("%s (%s at boot)", active, enabled)
	}
}

func runService(cmd string) {
	if _, err := systemctl(cmd, unit); err != nil {
		die(fmt.Errorf("systemctl --user %s %s failed - is it installed? try ./install.sh", cmd, unit))
	}
	fmt.Printf("%s: %s\n", cmd, serviceState())
}

// doPanic is the kill switch. It shuts the public door FIRST, then stops the
// service - that order matters: closing the door is what stops anything new
// arriving, and it works even if the service is wedged and cannot be talked to.
//
// With --revoke it also invalidates every token and registration, so a client
// cannot simply reconnect when the door reopens. That is the difference between
// "off for now" and "off, and nothing it left behind still works".
func doPanic(revoke bool) {
	fmt.Println("Shutting KnockBot down.")

	if err := tunnel.Close(); err != nil {
		fmt.Printf("  door       could not close: %v\n", err)
	} else {
		fmt.Println("  door       CLOSED - nothing remote can reach KnockBot")
	}

	if _, err := systemctl("stop", unit); err != nil {
		fmt.Println("  service    was not running under systemd")
	} else {
		fmt.Println("  service    STOPPED")
	}

	// Belt and braces: a hand-started server is not under systemd's control.
	if n := killStray(); n > 0 {
		fmt.Printf("  strays     %d hand-started process(es) killed\n", n)
	}

	if revoke {
		l := paths.Resolve()
		if oa, err := oauth.Open(l.OAuthFile(), "", nil); err == nil {
			c, t := oa.RevokeAll()
			fmt.Printf("  access     REVOKED - %d client(s) and %d token(s) invalidated\n", c, t)
			fmt.Println("             every connector will have to be added again")
		}
	}

	fmt.Println("\nStill on disk and untouched: workspaces, agents, task history.")
	fmt.Println("Start again with: knockbot start   (then: knockbot door open)")
}

// killStray finds a knockbot serve started by hand rather than by systemd.
func killStray() int {
	out, err := exec.Command("pgrep", "-f", "knockbot serve").Output()
	if err != nil {
		return 0
	}
	n := 0
	me := os.Getpid()
	for _, line := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(line)
		if err != nil || pid == me {
			continue
		}
		if p, err := os.FindProcess(pid); err == nil && p.Signal(os.Interrupt) == nil {
			n++
		}
	}
	return n
}

func doDoor(args []string) {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "open":
		port := 8787
		if p := os.Getenv("KNOCKBOT_PORT"); p != "" {
			port, _ = strconv.Atoi(p)
		}
		if v := flagValue(args, "--port"); v != "" {
			port, _ = strconv.Atoi(v)
		}
		st, err := tunnel.Open(port)
		die(err)
		fmt.Printf("door OPEN  %s/mcp\n", st.URL)
		fmt.Println("Anyone with the address can reach the sign-in page. The approval")
		fmt.Println("passphrase is the only thing in front of it.")
	case "close":
		die(tunnel.Close())
		fmt.Println("door closed. The service keeps running; only remote clients lose reach.")
	default:
		st := tunnel.Status()
		switch {
		case !st.Available:
			fmt.Println("door closed (tailscale is not installed)")
		case st.Open:
			fmt.Printf("door OPEN  %s/mcp\n", st.URL)
		default:
			fmt.Println("door closed")
		}
	}
}

func serviceRunning() bool {
	out, _ := systemctl("is-active", unit)
	return out == "active"
}
