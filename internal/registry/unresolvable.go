package registry

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Unresolvable is every grant this agent holds that reaches nothing at all.
//
// A step is stopped before the agent starts when this returns anything, with the ids
// in the reason. Settled by Dale on 2026-09-25 against Overwatch 4.2: a granted skill
// id that does not resolve "must stop the job before the agent is started, with the
// offending id in the failure reason - it must not be silently written into the prompt,
// must not be quietly dropped, and must not be downgraded to a prose warning."
//
// Summarise builds its lists from the usable capabilities and drops the blocked ones, so
// before this an agent granted something that did not exist was handed a tool list with
// the grant missing from it and nothing anywhere said which. Overwatch 4.14 is the same
// fault one layer down and is the reason the server case is here: its own eyes were
// moved into the repo, the launch path in the registry was never repointed, and it ran a
// whole step blind. A watcher that cannot see reports nothing, and silence from a
// watcher is indistinguishable from all clear.
//
// Two states are deliberately NOT faults:
//
//   - Switched off. The kill switch is a decision, and failing every job of every agent
//     holding a disabled capability would make turning one thing off unusable.
//   - Scoped to another business. A misgrant, which Effective already reports where a
//     person reads it, and the agent can still work.
//
// What this does not catch: a server that is where it says it is and crashes on start.
// Finding that out means starting it, which is a thing to do before every step and a
// flaky one. The moved-server case is a stat, and that is the one that happened.
func (r *Registry) Unresolvable(a store.Agent) []string {
	var out []string
	for _, id := range a.Grants {
		c := r.Find(id)
		if c == nil {
			out = append(out, fmt.Sprintf("%s is granted and is not in the registry", id))
			continue
		}
		if why := missingServer(c); why != "" {
			out = append(out, why)
		}
	}
	return out
}

// missingServer is why a capability's server cannot be there, or "".
func missingServer(c *Capability) string {
	if c.MCP == nil || strings.EqualFold(c.MCP.Type, "http") || c.MCP.URL != "" {
		// Nothing to check, or it is somebody else's machine: reaching out to find
		// out would be a request made every time a step starts.
		return ""
	}
	cmd := strings.TrimSpace(c.MCP.Command)
	if cmd == "" {
		return ""
	}
	// A bare name is found on PATH, which is a perfectly good way to name python3.
	// Only a path is checked as one.
	if strings.ContainsRune(cmd, '/') {
		if _, err := os.Stat(cmd); err != nil {
			return fmt.Sprintf("%s is granted and its server %s is not there", c.ID, cmd)
		}
	} else if _, err := exec.LookPath(cmd); err != nil {
		return fmt.Sprintf("%s is granted and its server %q is not on the path", c.ID, cmd)
	}

	// And the script, when the command is an interpreter.
	//
	// This is the shape the case that prompted the whole check actually has:
	// overseer-eyes is `python3` with the script in Args. Checking Command alone
	// confirmed python3 was on the path and never looked at the script, so a moved
	// server - the exact fault - would have passed. Found by reading the live registry
	// on homeserver after shipping it.
	//
	// Only an absolute path is treated as one. A flag, a package name and a relative
	// argument are all things a server is legitimately given, and stat'ing them would
	// fail a working connection over "@some/package".
	for _, a := range c.MCP.Args {
		if !strings.HasPrefix(a, "/") {
			continue
		}
		if _, err := os.Stat(a); err != nil {
			return fmt.Sprintf("%s is granted and its server %s is not there", c.ID, a)
		}
	}
	return ""
}
