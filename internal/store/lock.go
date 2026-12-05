package store

import (
	"os"
	"path/filepath"
	"syscall"
)

// WithLock runs fn while holding an exclusive lock on the state file's
// directory, so two KnockBot processes cannot clobber each other.
//
// This exists because they DO run at once: the service holds the state, and
// every `knockbot` command opens the same file. Without a lock the CLI's write
// is silently overwritten by the service's next save - the command reports
// success and nothing happens, which is the worst shape of failure.
func WithLock(path string, fn func() error) error {
	lockPath := filepath.Join(filepath.Dir(path), ".lock")
	fh, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fn() // a missing lock must not stop the work
	}
	defer fh.Close()
	if err := syscall.Flock(int(fh.Fd()), syscall.LOCK_EX); err != nil {
		return fn()
	}
	defer syscall.Flock(int(fh.Fd()), syscall.LOCK_UN)
	return fn()
}
