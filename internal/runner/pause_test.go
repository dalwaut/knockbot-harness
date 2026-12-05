package runner

import (
	"testing"
	"time"
)

// The bug this pins: time.Parse reads a zoneless stamp as UTC, so on a machine
// hours behind UTC every pause looked older than the retry window and the
// runner probed on every tick - a loop, not a retry.
func TestShouldProbeUsesLocalTime(t *testing.T) {
	now := time.Now()
	justPaused := pauseState{Paused: true, Credit: true, Since: now.Format("2006-01-02T15:04:05")}
	if justPaused.shouldProbe() {
		t.Error("probed immediately after pausing - the retry window was not respected")
	}
	old := pauseState{Paused: true, Credit: true,
		Since: now.Add(-2 * retryAfter).Format("2006-01-02T15:04:05")}
	if !old.shouldProbe() {
		t.Error("never probed again - credit comes back and nobody should have to notice")
	}
	if !(pauseState{}).shouldProbe() {
		t.Error("an unpaused runner should just run")
	}
}

// A pause somebody chose must not lift itself. Only running out of credit
// retries on its own.
func TestAHandPauseDoesNotRetryByItself(t *testing.T) {
	dir := t.TempDir()
	if err := Pause(dir, "stopped from settings"); err != nil {
		t.Fatal(err)
	}
	p := readPause(dir)
	p.Since = time.Now().Add(-2 * time.Hour).Format("2006-01-02T15:04:05")
	if p.shouldProbe() {
		t.Fatal("a pause chosen by a person retried after two hours")
	}
	if err := pauseForCredit(dir); err != nil {
		t.Fatal(err)
	}
	c := readPause(dir)
	c.Since = time.Now().Add(-2 * time.Hour).Format("2006-01-02T15:04:05")
	if !c.shouldProbe() {
		t.Fatal("an out-of-credit pause should try again once enough time has passed")
	}
}
