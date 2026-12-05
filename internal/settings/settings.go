// Package settings holds the handful of choices that change how KnockBot
// behaves, in a file both the service and the CLI can see.
//
// On disk rather than in environment variables, because a setting you change
// with a command should take effect without editing a unit file and restarting
// a service. The runner re-reads it every tick, so a toggle lands immediately.
package settings

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

type Settings struct {
	// WaitAtGate: when an agent asks a question, does it sit and wait for the
	// answer, or park the job and take its next one?
	WaitAtGate bool `json:"wait_at_gate"`
	// MaxConcurrent caps how many agents work at once. 0 means no cap.
	MaxConcurrent int `json:"max_concurrent"`
	// MaxSteps stops a job that will not finish.
	MaxSteps int `json:"max_steps"`
	// MaxRounds overrides every workflow's review-loop cap. 0 leaves each
	// workflow's own number alone; -1 means no cap anywhere.
	MaxRounds int `json:"max_rounds"`
	// Portal lets the viewer answer over Tailscale, so KnockBot can be opened
	// from a phone or another laptop while away from the desk. Tailnet only -
	// never the public internet - and only for the logins in Who.
	Portal bool `json:"portal"`
	// PortalWho are the tailnet logins allowed through the portal. Empty means
	// whoever this machine belongs to, worked out from Tailscale, which is what
	// makes turning the portal on a one-click thing.
	PortalWho []string `json:"portal_who"`
	// ShowDev shows test material - engine self-tests, trial routines, anything
	// marked as test. Off by default, so the app a person is handed looks like
	// the product rather than the workbench it was built on.
	ShowDev bool `json:"show_dev"`
	// ShowWorkings puts the machinery back on screen: the step log behind each
	// job, so what led to an answer can be read rather than taken on trust.
	//
	// Separate from ShowDev, which decides whether test material exists at all.
	// Wanting to audit a real job is not the same as wanting the workbench, and
	// one switch for both meant turning on trial agents to see a step list.
	ShowWorkings bool `json:"show_workings"`
}

func Defaults() Settings {
	return Settings{WaitAtGate: false, MaxConcurrent: 0, MaxSteps: 40}
}

// Load reads the file, falling back to defaults, then lets environment
// variables override - so a one-off run can differ without changing the file.
func Load(path string) Settings {
	s := Defaults()
	_ = store.ReadJSON(path, &s)
	if v := os.Getenv("KNOCKBOT_WAIT_AT_GATE"); v != "" {
		s.WaitAtGate = v == "1" || v == "true"
	}
	if v := os.Getenv("KNOCKBOT_MAX_CONCURRENT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			s.MaxConcurrent = n
		}
	}
	if v := os.Getenv("KNOCKBOT_MAX_ROUNDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			s.MaxRounds = n
		}
	}
	if v := os.Getenv("KNOCKBOT_MAX_STEPS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			s.MaxSteps = n
		}
	}
	return s
}

// Set applies one named change. Shared, so the command line and the viewer
// cannot come to mean different things by the same words - and so a new setting
// arrives on both surfaces at once instead of on whichever was remembered.
func (s *Settings) Set(name, value string) error {
	switch name {
	case "wait-at-gate":
		switch value {
		case "on", "true", "yes":
			s.WaitAtGate = true
		case "off", "false", "no":
			s.WaitAtGate = false
		default:
			return fmt.Errorf("wait-at-gate is on or off, not %q", value)
		}
	case "max-concurrent":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fmt.Errorf("max-concurrent is a whole number, 0 for no limit")
		}
		s.MaxConcurrent = n
	case "max-steps":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 {
			return fmt.Errorf("max-steps is at least 1")
		}
		s.MaxSteps = n
	case "portal":
		switch value {
		case "on", "true", "yes":
			s.Portal = true
		case "off", "false", "no":
			s.Portal = false
		default:
			return fmt.Errorf("portal is on or off, not %q", value)
		}
	case "portal-who":
		// "me" (or nothing) puts it back to the machine's own tailnet login.
		if v := strings.TrimSpace(value); v == "" || v == "me" || v == "default" {
			s.PortalWho = nil
			break
		}
		var who []string
		for _, part := range strings.Split(value, ",") {
			if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
				who = append(who, part)
			}
		}
		s.PortalWho = who
	case "show-dev":
		switch value {
		case "on", "true", "yes":
			s.ShowDev = true
		case "off", "false", "no":
			s.ShowDev = false
		default:
			return fmt.Errorf("show-dev is on or off, not %q", value)
		}
	case "show-workings":
		switch value {
		case "on", "true", "yes":
			s.ShowWorkings = true
		case "off", "false", "no":
			s.ShowWorkings = false
		default:
			return fmt.Errorf("show-workings is on or off, not %q", value)
		}
	case "max-rounds":
		switch value {
		case "none", "off":
			s.MaxRounds = -1
		case "workflow", "default":
			s.MaxRounds = 0
		default:
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return fmt.Errorf("max-rounds is a whole number, or none, or workflow")
			}
			s.MaxRounds = n
		}
	default:
		return fmt.Errorf("unknown setting %q", name)
	}
	return nil
}

func Save(path string, s Settings) error {
	return store.WithLock(path, func() error { return store.WriteJSON(path, s) })
}

// Describe is what `knockbot settings` prints: the value, and what it means in
// words, because "wait_at_gate: false" tells nobody anything.
func (s Settings) Describe() []string {
	gate := "park the job, knock, and take the next one"
	if s.WaitAtGate {
		gate = "stop and wait for your answer"
	}
	concurrent := "no limit"
	if s.MaxConcurrent > 0 {
		concurrent = fmt.Sprintf("%d at a time", s.MaxConcurrent)
	}
	return []string{
		fmt.Sprintf("wait-at-gate    %-9s  when an agent needs you: %s", onOff(s.WaitAtGate), gate),
		fmt.Sprintf("max-concurrent  %-9s  how many agents work at once", concurrent),
		fmt.Sprintf("max-steps       %-9d  give up on a job after this many steps", s.MaxSteps),
		fmt.Sprintf("max-rounds      %-9s  review-loop cap", rounds(s.MaxRounds)),
		fmt.Sprintf("portal          %-9s  reach the viewer from your own devices over Tailscale", onOff(s.Portal)),
		fmt.Sprintf("portal-who      %-9s  tailnet logins allowed through it", who(s.PortalWho)),
	}
}

func who(list []string) string {
	if len(list) == 0 {
		return "me"
	}
	return strings.Join(list, ",")
}

func rounds(n int) string {
	switch {
	case n < 0:
		return "none"
	case n == 0:
		return "workflow"
	default:
		return strconv.Itoa(n)
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
