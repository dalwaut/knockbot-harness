package runner

import (
	"path/filepath"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Pause state lives in a file rather than in memory, so the CLI and the running
// service agree without needing to talk to each other. `knockbot resume` writes
// it; the runner reads it on the next poll.
type pauseState struct {
	Paused bool   `json:"paused"`
	Why    string `json:"why,omitempty"`
	Since  string `json:"since,omitempty"`
	// Credit marks a pause the runner took itself because the subscription ran
	// out. Only that kind retries on its own: credit comes back without anyone
	// doing anything. A pause somebody chose stays until somebody lifts it -
	// the first version retried every pause after fifteen minutes, so "stop
	// taking work" quietly meant "stop for a quarter of an hour".
	Credit bool `json:"credit,omitempty"`
}

func pausePath(stateDir string) string { return filepath.Join(stateDir, "runner.json") }

func readPause(stateDir string) pauseState {
	var p pauseState
	_ = store.ReadJSON(pausePath(stateDir), &p)
	return p
}

func writePause(stateDir string, p pauseState) error {
	return store.WriteJSON(pausePath(stateDir), p)
}

// Pause stops the runner taking new work until someone resumes it.
func Pause(stateDir, why string) error {
	return writePause(stateDir, pauseState{Paused: true, Why: why,
		Since: time.Now().Format("2006-01-02T15:04:05")})
}

// pauseForCredit is the runner's own pause when the subscription runs out. It
// is the only pause that tries again by itself.
func pauseForCredit(stateDir string) error {
	return writePause(stateDir, pauseState{Paused: true, Why: "out of credit", Credit: true,
		Since: time.Now().Format("2006-01-02T15:04:05")})
}

// PauseState is whether the runner is paused, why, and since when.
func PauseState(stateDir string) (paused bool, why, since string) {
	p := readPause(stateDir)
	return p.Paused, p.Why, p.Since
}

// Resume clears the pause and puts parked tasks back on their lists.
func Resume(stateDir string, st *store.Store) (int, error) {
	if err := writePause(stateDir, pauseState{}); err != nil {
		return 0, err
	}
	return st.Resume(), nil
}

// retryAfter is how long the runner waits before probing whether credit came
// back. Long enough not to hammer a limit, short enough that a person does not
// have to remember to come back.
const retryAfter = 15 * time.Minute

// shouldProbe reports whether it is worth trying one job again.
func (p pauseState) shouldProbe() bool {
	if !p.Paused {
		return true
	}
	if !p.Credit {
		return false // chosen by a person; lifted by a person
	}
	// ParseInLocation, not Parse: Parse reads a stamp with no zone as UTC,
	// so on a machine hours behind it the elapsed time is always "long enough"
	// and the probe fires on every tick. That is a loop, not a retry.
	since, err := time.ParseInLocation("2006-01-02T15:04:05", p.Since, time.Local)
	if err != nil {
		return false
	}
	return time.Since(since) > retryAfter
}
