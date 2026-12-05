package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// Telegram drops "typing..." after about five seconds, and an agent thinks for
// thirty. Said once, the topic goes quiet long before the answer arrives.
func TestTypingRepeatsUntilTheReplyIsDone(t *testing.T) {
	var calls atomic.Int32
	stop := keepTyping(func() error { calls.Add(1); return nil }, 10*time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("typing should show at once, got %d calls before any wait", calls.Load())
	}
	time.Sleep(55 * time.Millisecond)
	stop()
	n := calls.Load()
	if n < 3 {
		t.Errorf("typing said %d times in 55ms at a 10ms beat; it stopped repeating", n)
	}
	time.Sleep(40 * time.Millisecond)
	if calls.Load() != n {
		t.Errorf("typing kept going after the reply was done: %d then %d", n, calls.Load())
	}
}
