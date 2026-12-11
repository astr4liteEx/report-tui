// Runs in the UI: the list, each run's life, and where keys and takeover go.
package ui

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/run"
)

// QuietAfter is how long a live run must be silent to show as quiet.
const QuietAfter = 3 * time.Second

// TakeoverStyle is how a taken-over run is shown.
type TakeoverStyle uint8

const (
	// Emulated means report-tui draws the run itself.
	Emulated TakeoverStyle = iota
	// Raw means the run owns the real terminal.
	Raw
)

// Display says where a new run opens.
type Display struct {
	Takeover bool
	Style    TakeoverStyle
}

// Pane returns a display that opens in the pane.
func Pane() Display { return Display{} }

// TakeOver returns a display that opens full screen in style.
func TakeOver(style TakeoverStyle) Display { return Display{Takeover: true, Style: style} }

// Ended is how and for how long a run ran.
type Ended struct {
	Status run.Status
	Took   time.Duration
}

// Entry is one run in the Runs panel.
type Entry struct {
	ID          uint64
	Label       string
	Run         *run.Run
	Style       TakeoverStyle
	Started     time.Time
	Ended       *Ended
	Scratch     *run.Scratch
	FailedStep  int
	Expanded    bool
	Scroll      int
	Ephemeral   bool
	ReturnFocus tui.Panel
	RevGuard    *revGuard
	// ResultFile is a typed built-in step's JSON records; StepResult is what
	// they said, read before the run's scratch folder goes.
	ResultFile string
	StepResult *run.StepResult
	SelectNew  *selectNew
	Invocation string
	Params     []string
	// Chain is a chain run's name; ArgName and Args are a plugin or report
	// command and the argument line as typed.
	Chain       string
	ChainNotify *bool
	ArgName     string
	Args        string
	ParamValues []tui.KeyValue
	// A run read back from history: its folder, and it was not live now.
	SavedKey string
	Earlier  bool
	// TookOver records that it was shown full screen.
	TookOver bool
	// New is an end the user has not looked at yet.
	New bool
	// Editor runs report their exit code in a toast, not as a run.
	Editor bool
}

// Meta is the run row's time: the day for another day, else the time.
func (e *Entry) Meta(now time.Time) string {
	if e.Started.IsZero() {
		return ""
	}
	if e.Started.Year() != now.Year() || e.Started.YearDay() != now.YearDay() {
		return e.Started.Format("2006-01-02 15:04:05")
	}
	return e.Started.Format("15:04:05")
}

// Status is the run's own, else how it ended.
func (e *Entry) Status() run.Status {
	if e.Run != nil {
		return e.Run.Status()
	}
	if e.Ended != nil {
		return e.Ended.Status
	}
	return run.Status{State: run.Killed}
}

// IsLive reports whether the run is still going.
func (e *Entry) IsLive() bool { return e.Status().IsLive() }

// Mark is how a run reads in the panel.
type Mark struct {
	Text string
	Kind string // live, quiet, ok, failed, killed
}

// MarkOf returns the panel text for e.
func MarkOf(e *Entry) Mark {
	st := e.Status()
	quiet := time.Duration(0)
	if e.Run != nil {
		quiet = e.Run.QuietFor()
	}
	switch {
	case st.State == run.Exited && e.FailedStep > 0:
		return Mark{Text: fmt.Sprintf("✘ step %d: %d", e.FailedStep, st.Code), Kind: "failed"}
	case st.State == run.Live && quiet >= QuietAfter:
		return Mark{Text: fmt.Sprintf("◆ quiet %ds", int(quiet.Seconds())), Kind: "quiet"}
	case st.State == run.Live:
		return Mark{Text: "● live", Kind: "live"}
	case st.State == run.Exited && st.Code == 0:
		return Mark{Text: "✔ 0", Kind: "ok"}
	case st.State == run.Exited:
		return Mark{Text: fmt.Sprintf("✘ %d", st.Code), Kind: "failed"}
	case st.State == run.Signalled:
		return Mark{Text: "✘ " + st.Signal, Kind: "failed"}
	case st.State == run.Killed:
		return Mark{Text: "killed", Kind: "killed"}
	default:
		return Mark{Text: "✘ " + st.String(), Kind: "failed"}
	}
}

// Runs is the Runs panel's state.
type Runs struct {
	Entries    []*Entry
	List       *tui.List
	Keys       bool
	TakeoverID uint64
	Pane       run.Size
	Full       run.Size
	nextID     uint64
	dirty      chan struct{}
}

// NewRuns starts an empty panel.
func NewRuns() *Runs {
	return &Runs{
		List:  tui.NewList(),
		Pane:  run.Size{Rows: 20, Cols: 56},
		Full:  run.Size{Rows: 24, Cols: 80},
		dirty: make(chan struct{}, 1),
	}
}

// Sync rebuilds the displayed order: live runs first, then finished ones,
// newest first in both. The selected entry stays selected by ID.
func (r *Runs) Sync() {
	entries := append([]*Entry(nil), r.Entries...)
	sort.SliceStable(entries, func(i, j int) bool {
		li, lj := entries[i].IsLive(), entries[j].IsLive()
		if li != lj {
			return li
		}
		if !entries[i].Started.Equal(entries[j].Started) {
			return entries[i].Started.After(entries[j].Started)
		}
		return entries[i].ID > entries[j].ID
	})
	items := make([]tui.Item, 0, len(entries))
	now := time.Now()
	for _, e := range entries {
		items = append(items, tui.Item{
			ID:    strconv.FormatUint(e.ID, 10),
			Title: e.Label,
			Meta:  e.Meta(now),
			State: MarkOf(e).Text,
			Data:  e,
		})
	}
	r.List.SetItems(items)
}

// NewCount is how many run ends the user has not viewed.
func (r *Runs) NewCount() int {
	n := 0
	for _, e := range r.Entries {
		if e.New {
			n++
		}
	}
	return n
}

// FailedNewCount is how many unviewed run ends failed.
func (r *Runs) FailedNewCount() int {
	n := 0
	for _, e := range r.Entries {
		if e.New && MarkOf(e).Kind == "failed" {
			n++
		}
	}
	return n
}

// Seen marks the selected run viewed.
func (r *Runs) Seen() {
	if e := r.Selected(); e != nil {
		e.New = false
	}
}

// SeenID marks run id viewed.
func (r *Runs) SeenID(id uint64) {
	if e := r.Entry(id); e != nil {
		e.New = false
	}
}

// Selected returns the highlighted entry.
func (r *Runs) Selected() *Entry {
	_, item, ok := r.List.Selected()
	if !ok {
		return nil
	}
	e, _ := item.Data.(*Entry)
	return e
}

// SelectID puts the selection on entry id.
func (r *Runs) SelectID(id uint64) {
	items := r.List.Items()
	for i, item := range items {
		if item.ID == strconv.FormatUint(id, 10) {
			r.List.Select(i)
			return
		}
	}
}

// Entry returns the entry with id.
func (r *Runs) Entry(id uint64) *Entry {
	for _, e := range r.Entries {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// SelectedLive returns the selected entry when it is live.
func (r *Runs) SelectedLive() *Entry {
	if e := r.Selected(); e != nil && e.IsLive() {
		return e
	}
	return nil
}

// KeyTarget is the run keys go to: the taken-over run, else the selected live
// run while it has the keys.
func (r *Runs) KeyTarget() *Entry {
	if r.TakeoverID != 0 {
		return r.Entry(r.TakeoverID)
	}
	if r.Keys {
		return r.SelectedLive()
	}
	return nil
}

// Takeover returns the taken-over entry.
func (r *Runs) Takeover() *Entry {
	if r.TakeoverID == 0 {
		return nil
	}
	return r.Entry(r.TakeoverID)
}

// InRawTakeover reports whether the taken-over run owns the terminal.
func (r *Runs) InRawTakeover() bool {
	e := r.Takeover()
	return e != nil && e.Style == Raw
}

// Remove takes e out of the list and ends takeover or selection on it, then
// selects the nearest remaining entry.
func (r *Runs) Remove(id uint64) *Entry {
	for i, e := range r.Entries {
		if e.ID != id {
			continue
		}
		r.Entries = append(r.Entries[:i], r.Entries[i+1:]...)
		if r.TakeoverID == id {
			r.TakeoverID = 0
		}
		items := r.List.Items()
		pick := -1
		for j, item := range items {
			if item.ID == strconv.FormatUint(id, 10) {
				pick = max(0, min(j, len(items)-2))
				break
			}
		}
		r.Sync()
		if pick >= 0 && len(r.List.Items()) > 0 {
			r.List.Select(min(pick, len(r.List.Items())-1))
		}
		r.signalDirty()
		return e
	}
	return nil
}

// AnyLive reports whether a run is still going.
func (r *Runs) AnyLive() bool {
	for _, e := range r.Entries {
		if e.IsLive() {
			return true
		}
	}
	return false
}

// LiveCount is how many runs are still going.
func (r *Runs) LiveCount() int {
	n := 0
	for _, e := range r.Entries {
		if e.IsLive() {
			n++
		}
	}
	return n
}

func (r *Runs) signalDirty() {
	select {
	case r.dirty <- struct{}{}:
	default:
	}
}
