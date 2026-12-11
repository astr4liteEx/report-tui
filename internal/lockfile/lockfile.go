// Package lockfile serialises writers that share a file in one user's
// report-tui folders. The lock is advisory: it keeps two report-tui processes
// from interleaving a read-modify-write, and a process exit releases it.
package lockfile

import (
	"os"

	"golang.org/x/sys/unix"
)

// With opens path as an advisory exclusive lock, runs fn and releases the
// lock. The parent folder must exist. A waiting writer blocks until the holder
// finishes; there is no timeout and no stale lock to clean up.
func With(path string, fn func() error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	defer unix.Flock(int(f.Fd()), unix.LOCK_UN)
	return fn()
}
