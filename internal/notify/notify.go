// Package notify turns a finished run into a toast message, a desktop
// notification, the terminal bell or the user's own command.
package notify

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/history"
)

// RunEnd is a run that just ended.
type RunEnd struct {
	// Name is the run's label.
	Name string
	// Ended is how it ended.
	Ended history.Ended
	// Took is how long it ran.
	Took time.Duration
	// Watched is true when its screen was on display in a focused terminal.
	Watched bool
	// ChainNotify is the chain's notify:, which overrides the rule.
	ChainNotify *bool
}

// OK reports whether the run ended well.
func (e RunEnd) OK() bool {
	return e.Ended.Kind == history.EndedExited && e.Ended.Code == 0
}

// Killed reports that the user killed it.
func (e RunEnd) Killed() bool { return e.Ended.Kind == history.EndedKilled }

// Notifies reports whether the end calls for a desktop notification: a run
// that lasted long enough and was not watched, unless its chain says.
func (e RunEnd) Notifies(s config.Notify) bool {
	if e.Killed() {
		return false
	}
	if e.ChainNotify != nil {
		return *e.ChainNotify
	}
	return !e.Watched && e.Took >= time.Duration(s.AfterSecs)*time.Second
}

// Message is the toast text; a desktop notification shows it too.
func (e RunEnd) Message() string {
	switch e.Ended.Kind {
	case history.EndedExited:
		if e.Ended.Code == 0 {
			return fmt.Sprintf("✔ %s done in %s", e.Name, Took(e.Took))
		}
		if e.Ended.FailedStep > 0 {
			return fmt.Sprintf("✘ %s failed at step %d (exit %d)", e.Name, e.Ended.FailedStep, e.Ended.Code)
		}
		return fmt.Sprintf("✘ %s failed (exit %d)", e.Name, e.Ended.Code)
	case history.EndedSignalled:
		signal := e.Ended.Signal
		if n, err := strconv.Atoi(signal); err == nil && n > 0 && n <= 64 {
			signal = syscall.Signal(n).String()
		}
		return fmt.Sprintf("✘ %s failed (%s)", e.Name, signal)
	default:
		return fmt.Sprintf("✘ %s killed", e.Name)
	}
}

// Took is a duration as the Rust messages write it: 0s, 12s, 2m03s, 1h02m.
func Took(d time.Duration) string {
	secs := int(d.Seconds())
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	if secs < 3600 {
		return fmt.Sprintf("%dm%02ds", secs/60, secs%60)
	}
	return fmt.Sprintf("%dh%02dm", secs/3600, secs/60%60)
}

// CommandEnv is notify.command's environment.
func (e RunEnd) CommandEnv(report string) []string {
	status, exit := "ok", "0"
	switch e.Ended.Kind {
	case history.EndedExited:
		if e.Ended.Code != 0 {
			status = "failed"
		}
		exit = fmt.Sprint(e.Ended.Code)
	case history.EndedSignalled:
		status = "failed"
		if n, ok := history.SignalNumber(e.Ended.Signal); ok {
			exit = fmt.Sprint(128 + n)
		}
	case history.EndedKilled:
		status, exit = "killed", fmt.Sprint(128+int(syscall.SIGKILL))
	}
	return []string{
		"RUN_NAME=" + e.Name,
		"RUN_STATUS=" + status,
		"RUN_EXIT=" + exit,
		"RUN_DURATION=" + fmt.Sprint(int(e.Took.Seconds())),
		"REPORT_REPORT_DIR=" + report,
	}
}

// Terminal describes the terminal for choosing the notification escape.
type Terminal struct {
	Term string
	VTE  bool
	TMUX bool
}

// FromEnv reads the terminal from the environment.
func FromEnv() Terminal {
	set := func(k string) bool { return os.Getenv(k) != "" }
	return Terminal{Term: os.Getenv("TERM"), VTE: set("VTE_VERSION"), TMUX: set("TMUX")}
}

// Plain is an xterm with no tmux.
func Plain() Terminal { return Terminal{Term: "xterm"} }

// Desktop returns the terminal escape that asks for a desktop notification:
// OSC 777 where it is known to work, else OSC 9, wrapped for tmux's
// passthrough. Control characters in the message are left out.
func Desktop(body string, t Terminal) []byte {
	var b strings.Builder
	for _, r := range body {
		if r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	body = b.String()
	osc777 := t.VTE || strings.HasPrefix(t.Term, "foot") || strings.HasPrefix(t.Term, "rxvt")
	var seq string
	if osc777 {
		seq = "\x1b]777;notify;report-tui;" + body + "\x1b\\"
	} else {
		seq = "\x1b]9;" + body + "\x1b\\"
	}
	if t.TMUX {
		seq = "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return []byte(seq)
}

// Bell is the terminal bell.
var Bell = []byte{0x07}

// RunCommand starts command through bash -c in its own session, with no
// input or output kept. The channel gets the toast text when it failed.
func RunCommand(command string, env []string) <-chan string {
	done := make(chan string, 1)
	cmd := exec.Command("bash", "-c", command)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		done <- fmt.Sprintf("notify.command: could not start (%v)", err)
		close(done)
		return done
	}
	go func() {
		defer close(done)
		err := cmd.Wait()
		if err == nil {
			return
		}
		if ee, ok := err.(*exec.ExitError); ok {
			if code := ee.ExitCode(); code >= 0 {
				done <- fmt.Sprintf("notify.command: exited %d", code)
			} else {
				done <- "notify.command: killed by a signal"
			}
			return
		}
		done <- fmt.Sprintf("notify.command: %v", err)
	}()
	return done
}
