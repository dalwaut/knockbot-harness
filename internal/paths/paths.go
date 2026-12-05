// Package paths decides where KnockBot keeps things.
//
// State lives under KNOCKBOT_HOME, never beside the binary. The service runs
// with its application directory read-only, and a program that accumulates
// state next to its own code eventually ships somebody's task history.
package paths

import (
	"os"
	"path/filepath"
)

// Layout under Home:
//
//	state/       agents, tasks, oauth clients, the capability registry
//	workspaces/  one folder per business
//	requests.log every inbound request
type Layout struct {
	Home       string
	State      string
	Workspaces string
	LogPath    string
}

// Resolve reads KNOCKBOT_HOME, falling back to the XDG-ish default.
func Resolve() Layout {
	home := os.Getenv("KNOCKBOT_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".local", "share", "knockbot")
		} else {
			home = ".knockbot"
		}
	}
	return Layout{
		Home:       home,
		State:      filepath.Join(home, "state"),
		Workspaces: filepath.Join(home, "workspaces"),
		LogPath:    filepath.Join(home, "requests.log"),
	}
}

// Ensure creates the directories. Called once at startup; cheap to repeat.
func (l Layout) Ensure() error {
	for _, d := range []string{l.Home, l.State, l.Workspaces} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (l Layout) StateFile() string    { return filepath.Join(l.State, "state.json") }
func (l Layout) OAuthFile() string    { return filepath.Join(l.State, "oauth.json") }
func (l Layout) RegistryFile() string { return filepath.Join(l.State, "registry.json") }
