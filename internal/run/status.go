// Package run hosts a child in a real PTY, observes it through a terminal
// emulator, and keeps its output for a transcript. It contains no UI code, so
// it can be tested headless.
package run

import "fmt"

// State is how a run is or ended.
type State uint8

const (
	// Live means the child is still running.
	Live State = iota
	// Exited means the child exited rather than being signalled.
	Exited
	// Signalled means a signal not sent by Kill ended the child.
	Signalled
	// Killed means the user (or quitting) killed the child.
	Killed
)

// Status is a run's state and, when it ended, its exit code or signal.
type Status struct {
	State  State
	Code   int
	Signal string
}

// String describes the status for tests and logs.
func (s Status) String() string {
	switch s.State {
	case Live:
		return "live"
	case Exited:
		return fmt.Sprintf("exited %d", s.Code)
	case Signalled:
		return "signalled " + s.Signal
	case Killed:
		return "killed"
	default:
		return "unknown"
	}
}

// IsLive reports whether the child is still running.
func (s Status) IsLive() bool { return s.State == Live }
