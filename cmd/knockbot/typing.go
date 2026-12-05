package main

import (
	"sync"
	"time"
)

// typingBeat is how often "typing..." is said again. Telegram clears it after
// about five seconds, so four keeps it on screen without a gap.
const typingBeat = 4 * time.Second

// keepTyping says typing now and again every beat, until the returned stop is
// called. Stop waits for the loop to finish, so nothing is said after it.
// A failed send is not worth stopping for: the reply itself is what matters,
// and it reports its own failures.
func keepTyping(say func() error, every time.Duration) (stop func()) {
	_ = say()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				_ = say()
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(done); wg.Wait() })
	}
}
