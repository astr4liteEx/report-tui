// Run-end notices: the toast, the "new" dot, the desktop notification, the
// bell and the user's notify.command.
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/history"
	"github.com/astr4liteEx/report-tui/internal/notify"
	"github.com/astr4liteEx/report-tui/internal/run"
)

// notice is one timed toast. Normal run ends last four seconds and failures
// ten; at most three stack, newest last.
type notice struct {
	Text    string
	Expires time.Time
}

func (a *App) pushNotice(text string, failed bool) {
	if text == "" {
		return
	}
	d := 4 * time.Second
	if failed {
		d = 10 * time.Second
	}
	a.Notices = append(a.Notices, notice{Text: text, Expires: a.now().Add(d)})
	if len(a.Notices) > 3 {
		a.Notices = a.Notices[len(a.Notices)-3:]
	}
}

func (a *App) expireNotices() bool {
	now := a.now()
	kept := a.Notices[:0]
	changed := false
	for _, n := range a.Notices {
		if !now.Before(n.Expires) {
			changed = true
			continue
		}
		kept = append(kept, n)
	}
	a.Notices = kept
	return changed
}

// noticeLines are the timed toasts, newest last.
func (a *App) noticeLines(width int) []string {
	var out []string
	for _, n := range a.Notices {
		out = append(out, cut(a.Theme.Error(" ⚠ "+n.Text), width))
	}
	return out
}

// SetFocused records whether the terminal window has the keyboard focus.
func (a *App) SetFocused(focused bool) { a.Focused = focused }

// runWatched reports whether a run's screen is on display in a focused
// terminal when it ends.
func (a *App) runWatched(e *Entry) bool {
	if !a.Focused || e == nil {
		return false
	}
	if a.Runs.TakeoverID != 0 {
		return a.Runs.TakeoverID == e.ID
	}
	return a.focus == tui.PanelRuns && a.Runs.Selected() != nil && a.Runs.Selected().ID == e.ID
}

// pendingEnd is a run end held back while a raw takeover owns the terminal.
type pendingEnd struct {
	ID      uint64
	Watched bool
}

// completeRun reports one finished run: it saves it, raises its toast and
// dot and sends the notification. During raw takeover it waits for the end.
func (a *App) completeRun(e *Entry) {
	if e == nil || e.Ended == nil {
		return
	}
	watched := a.runWatched(e)
	if a.Runs.InRawTakeover() {
		a.pendingEnds = append(a.pendingEnds, pendingEnd{ID: e.ID, Watched: watched})
		return
	}
	a.raiseEnd(e, watched)
}

// flushPendingEnds raises the ends that waited for a raw takeover to finish.
func (a *App) flushPendingEnds() {
	if len(a.pendingEnds) == 0 || a.Runs.InRawTakeover() {
		return
	}
	pending := a.pendingEnds
	a.pendingEnds = nil
	for _, p := range pending {
		if e := a.Runs.Entry(p.ID); e != nil && e.Ended != nil {
			a.raiseEnd(e, p.Watched)
		}
	}
}

// raiseEnd adds the toast and dot, then sends what the rules allow.
func (a *App) raiseEnd(e *Entry, watched bool) {
	if !watched {
		e.New = true
		a.pushNotice(a.endMessage(e), a.endFailed(e))
	}
	a.notifyEnd(e, watched)
}

func (a *App) endEnded(e *Entry) history.Ended {
	if e == nil || e.Ended == nil {
		return history.Ended{Kind: history.EndedKilled}
	}
	if ended := history.EndedOf(e.Ended.Status, e.FailedStep); ended != nil {
		return *ended
	}
	return history.Ended{Kind: history.EndedKilled}
}

func (a *App) endMessage(e *Entry) string {
	return notify.RunEnd{Name: e.Label, Ended: a.endEnded(e), Took: e.Ended.Took}.Message()
}

func (a *App) endFailed(e *Entry) bool {
	if e == nil || e.Ended == nil {
		return false
	}
	st := e.Ended.Status
	return e.FailedStep > 0 || st.State == run.Signalled || st.State == run.Killed ||
		st.State == run.Exited && st.Code != 0
}

// notifyEnd sends the desktop notification, bell or command when the rules
// allow it. A failure from notify.command becomes its own toast.
func (a *App) notifyEnd(e *Entry, watched bool) {
	if e.Ended == nil {
		return
	}
	end := notify.RunEnd{
		Name: e.Label, Ended: a.endEnded(e), Took: e.Ended.Took,
		Watched: watched, ChainNotify: e.ChainNotify,
	}
	if !end.Notifies(a.Config.Notify) {
		return
	}
	if a.Config.Notify.HasCommand {
		if a.RunNotify == nil {
			return
		}
		a.notifyResults = append(a.notifyResults, a.RunNotify(a.Config.Notify.Command, end.CommandEnv(a.Root)))
		return
	}
	if a.Config.Notify.Desktop && a.NotifyOut != nil {
		_, _ = a.NotifyOut.Write(notify.Desktop(end.Message(), a.NotifyTerminal))
	}
	if a.Config.Notify.Bell && a.NotifyOut != nil {
		_, _ = a.NotifyOut.Write(notify.Bell)
	}
}

// pollNotify takes notify.command's failure, if any.
func (a *App) pollNotify() bool {
	changed := false
	kept := a.notifyResults[:0]
	for _, ch := range a.notifyResults {
		select {
		case msg, ok := <-ch:
			if ok && msg != "" {
				a.pushNotice(msg, true)
				changed = true
			}
		default:
			kept = append(kept, ch)
		}
	}
	a.notifyResults = kept
	return changed
}

// ago describes how long ago a run ended for the run pane.
func ago(d time.Duration) string {
	switch {
	case d < 5*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}

// runPaneTitle is the Run panel's title for e.
func (a *App) runPaneTitle(e *Entry) string {
	base := e.Label + "  " + MarkOf(e).Text
	if e.Ended == nil {
		return base
	}
	parts := []string{"started " + e.Started.Format("15:04:05"),
		notify.Took(e.Ended.Took), ago(a.now().Sub(e.Started.Add(e.Ended.Took)))}
	return base + " · " + strings.Join(parts, " · ")
}
