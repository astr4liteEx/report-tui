// Package ui is the terminal host of the Go report-tui: the Runs panel, the
// report views, the palette and configuration.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/history"
	"github.com/astr4liteEx/report-tui/internal/images"
	"github.com/astr4liteEx/report-tui/internal/notify"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/astr4liteEx/report-tui/internal/terminal"
)

type confirmKind uint8

const (
	confirmNone confirmKind = iota
	confirmQuit
	confirmDelete
	confirmChain
	confirmClear
	confirmOverwrite
)

type confirmState struct {
	kind confirmKind
	id   uint64
	path string
	// A built-in chain that changes the report asks with its own question.
	chain       config.Chain
	hasChain    bool
	question    string
	expectVar   string
	expectValue string
}

// App is the terminal-host application.
type App struct {
	Root     string
	Env      []string
	Unset    []string
	Theme    tui.Theme
	Bindings *tui.Bindings
	Terminal *terminal.Terminal
	// Clipboard receives OSC 52 sequences; nil means copying is unavailable.
	Clipboard io.Writer

	Report *report.ReportView
	Client *report.Client

	Runs   *Runs
	Width  int
	Height int
	Pane   run.Size

	// History, notifications and images: the store opened for this report,
	// the messages run ends raise, and the terminal focus state.
	History        *history.Store
	HistoryOff     string
	NotifyOut      io.Writer
	NotifyTerminal notify.Terminal
	RunNotify      func(string, []string) <-chan string
	Focused        bool
	Notices        []notice
	notifyResults  []<-chan string
	pendingEnds    []pendingEnd

	// The transcript export prompt.
	Export *exportPrompt

	// Checker plugins: the validate problems kept apart, the checker problems
	// and their file stamps, and the background runs.
	CheckerTimeout  time.Duration
	CheckerWarned   string
	baseProblems    []report.Problem
	checkerProblems []checkerProblem
	checkerCh       chan checkerResult
	checking        int

	// Now is the clock; tests replace it to expire toasts and prune history.
	Now func() time.Time

	// Image drawing: the terminal's cell size and the environment it was
	// read from. No cell size means the caption only.
	ImageCell    images.CellSize
	ImageCellSet bool
	ImageEnv     func(string) string
	// ImageCache keeps the last few encoded images: encoding one on every
	// 50ms draw would be wasteful, and a picture can be megabytes.
	ImageCache []imageCacheEntry
	// FullRedraw asks Bubble Tea to clear the screen so sixel/iTerm2 pixels
	// do not survive a change.
	FullRedraw     bool
	ImageLeavesPix bool
	// ImageShown says an image was drawn in the last non-overlay frame, and
	// ImageProtocol is the protocol that drew it. Hiding or changing a
	// pixel-leaving image needs a full redraw.
	ImageShown    bool
	ImageProtocol images.Protocol
	ImageKey      string

	current ViewID
	focus   tui.Panel
	// Each view remembers its focused panel.
	viewFocus [4]tui.Panel
	// The highlighted row of whichever of Findings and Problems was used last.
	lastList tui.Panel
	// Findings, Problems, Pages, Scope rows and Evidence files each keep
	// their own position.
	findingsSel  int
	problemsSel  int
	pagesSel     int
	scopeSel     int
	evidenceSel  int
	pagesUsed    bool
	scopeUsed    bool
	evidenceUsed bool
	expanded     bool
	scroll       int
	toast        string

	// Configuration: the file it came from, the settings as read, the theme
	// profile the terminal allows, and the files' last read times.
	ConfigPath   string
	ConfigDir    string
	Config       config.Config
	ConfigStamps configStamps
	BackedUp     bool
	Profile      tui.Profile

	// The palette, a chain's form, the built-in list picker, the theme
	// picker, the key guide and help.
	Palette     *paletteState
	ListPicker  *listPicker
	ThemePicker *themePicker
	Guide       *guideState
	HelpOpen    bool
	HelpScroll  int
	Recent      []string

	// Chains, keys and the file picker from the config.
	Chains       []config.Chain
	KeySettings  []config.KeySetting
	FilePicker   string
	ThemeSetting *config.ThemeSetting

	// The report commands and plugins listed in the background.
	commands *commandListing

	// A picker run in progress and what it fills.
	picking *picking

	// A finding or page added by a built-in chain is selected when it ends.
	selectNew *selectNew
	// A refresh reads the report off the update loop. refreshSeq marks the
	// newest read; an older read is cancelled and its result is ignored.
	refreshCh     chan refreshOutcome
	refreshCancel context.CancelFunc
	refreshSeq    uint64
	refreshing    bool
	pendingSelect []*selectNew

	// Editor variables, as the TUI started.
	EditorVisual string
	EditorEditor string

	confirm    confirmState
	shouldQuit bool
}

// New starts an empty app for the report at root. A missing root means the
// current folder, which keeps headless tests simple.
func New(root string) *App {
	if root == "" {
		root, _ = os.Getwd()
	}
	a := newApp(root, report.Empty(root), nil)
	// With no report to look at, keys start in Runs, as they always have for
	// the terminal-host tests.
	a.focus = tui.PanelRuns
	a.viewFocus[int(ViewFindings)] = tui.PanelRuns
	return a
}

// NewWithReport starts an app on a loaded report.
func NewWithReport(root string, view *report.ReportView, client *report.Client) *App {
	if root == "" {
		root, _ = os.Getwd()
	}
	if view == nil {
		if client != nil {
			view = report.Load(root, client.Snapshot())
		} else {
			view = report.Empty(root)
		}
	}
	a := newApp(root, view, client)
	a.focus = tui.PanelFindings
	a.viewFocus[int(ViewFindings)] = tui.PanelFindings
	if len(view.Errors) > 0 {
		a.toast = strings.Join(view.Errors, "; ")
	}
	return a
}

func newApp(root string, view *report.ReportView, client *report.Client) *App {
	profile := tui.ProfileFromEnv(os.Getenv)
	theme, _ := tui.ThemeByName("", "", profile)
	cfg := config.Default()
	a := &App{
		Root:         root,
		Report:       view,
		Client:       client,
		baseProblems: append([]report.Problem(nil), view.Problems...),
		Theme:        theme,
		Profile:      profile,
		Config:       cfg,
		Bindings:     tui.NewBindings(tui.RptTUICatalog(), nil, nil),
		Runs:         NewRuns(),
		Width:        80, Height: 24,
		Now:            time.Now,
		Focused:        true,
		NotifyOut:      io.Discard,
		NotifyTerminal: notify.FromEnv(),
		RunNotify:      notify.RunCommand,
		CheckerTimeout: 5 * time.Minute,
		ImageEnv:       os.Getenv,
		current:        ViewFindings,
		lastList:       tui.PanelFindings,
		EditorVisual:   os.Getenv("VISUAL"),
		EditorEditor:   os.Getenv("EDITOR"),
	}
	for _, v := range allViews {
		a.viewFocus[int(v)] = v.panels()[0]
	}
	a.Pane = a.paneFor(a.Width, a.Height)
	a.Runs.Pane = a.Pane
	a.Runs.Full = run.Size{Rows: a.Height, Cols: a.Width}
	return a
}

// NewWithConfig starts an app with the config at path (empty for defaults).
func NewWithConfig(root, path string, view *report.ReportView, client *report.Client) *App {
	a := NewWithReport(root, view, client)
	a.installConfig(config.LoadFile(path), path)
	return a
}

// paneFor is the run pane's size on a w by h screen: the right panel's inside
// as frameFor lays it out with the header's banner but without a passing toast
// or notice, so the run's screen sits under the blank row inside the panel's
// top border and ends on the row above its bottom border.
func (a *App) paneFor(w, h int) run.Size {
	f := a.frameFor(h, a.bannerLines())
	return run.Size{Rows: max(5, boxRows(f.body, f.pad)), Cols: max(20, w-a.leftWidthFor(w)-4)}
}

// syncPane keeps live pane runs at the pane's size. The layout gives up its
// blank rows as Problems and Runs grow on a short screen, so the size can
// change after a run starts or the report reloads, not only on a resize.
func (a *App) syncPane() {
	pane := a.paneFor(a.Width, a.Height)
	if pane == a.Pane {
		return
	}
	a.Pane = pane
	a.Runs.Pane = pane
	for _, e := range a.Runs.Entries {
		if e.IsLive() && a.Runs.TakeoverID != e.ID {
			e.Run.Resize(pane)
		}
	}
}

// leftWidthFor is the left column's width: about two fifths, as the Rust
// screen has it, wider on large terminals and narrower when space is tight.
func (a *App) leftWidthFor(w int) int {
	if w < 50 {
		return max(12, w/3)
	}
	return max(24, min(60, w*42/100))
}

func (a *App) leftWidth() int { return a.leftWidthFor(a.Width) }

// AttachTerminal lets the app hand the real terminal to a raw run.
func (a *App) AttachTerminal(t *terminal.Terminal) {
	a.Terminal = t
	var toggle []byte
	for _, k := range a.Bindings.Keys(tui.ActionToggleTakeover) {
		if b, ok := k.Byte(); ok {
			toggle = append(toggle, b)
		}
	}
	if len(toggle) > 0 {
		t.SetToggle(toggle)
	}
}

// SetSize records the terminal's size and resizes live runs.
func (a *App) SetSize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	a.Width, a.Height = w, h
	a.Pane = a.paneFor(w, h)
	a.Runs.Pane = a.Pane
	a.Runs.Full = run.Size{Rows: h, Cols: w}
	for _, e := range a.Runs.Entries {
		if !e.IsLive() {
			continue
		}
		if a.Runs.TakeoverID == e.ID {
			e.Run.Resize(a.takeoverSize(e.Style))
		} else {
			e.Run.Resize(a.Pane)
		}
	}
}

// RunSize is the pane's inside size.
func (a *App) RunSize() run.Size { return a.Pane }

func (a *App) takeoverSize(style TakeoverStyle) run.Size {
	if style == Raw {
		return run.Size{Rows: a.Height, Cols: a.Width}
	}
	return run.Size{Rows: max(1, a.Height-1), Cols: a.Width}
}

// Launch starts argv in the report as a new run, selected, with the keys.
func (a *App) Launch(label string, argv []string, display Display) (*Entry, error) {
	return a.launch(label, argv, display, nil)
}

// LaunchScratch starts argv with a private RUN_TMP that is deleted at the end.
func (a *App) LaunchScratch(label string, argv []string, display Display, scratch *run.Scratch) (*Entry, error) {
	return a.launch(label, argv, display, scratch)
}

func (a *App) launch(label string, argv []string, display Display, scratch *run.Scratch) (*Entry, error) {
	if len(argv) == 0 {
		return nil, errors.New("empty command")
	}
	launch := run.NewLaunch(argv, a.Root)
	if scratch != nil {
		launch.Env = append(launch.Env, "RUN_TMP="+scratch.RunTmp())
	}
	return a.spawnLaunch(label, launch, display, scratch)
}

// spawnLaunch fills a launch with the report, selection and theme and starts
// it in the pane or takeover. A chain has already set its own folder, steps
// and RUN_TMP.
func (a *App) spawnLaunch(label string, launch *run.Launch, display Display, scratch *run.Scratch) (*Entry, error) {
	if len(launch.Argv) == 0 {
		return nil, errors.New("empty command")
	}
	if launch.Dir == "" {
		launch.Dir = a.Root
	}
	launch.Colors = a.runColors()
	launch.Unset = append(launch.Unset, report.SelectionVars...)
	launch.Unset = append(launch.Unset, a.Unset...)
	launch.Env = append(launch.Env, "REPORT_REPORT_DIR="+a.Root)
	if a.Client != nil {
		launch.Env = append(launch.Env, "PATH="+a.Client.Path)
	}
	launch.Env = append(launch.Env, a.SelectionEnv()...)
	launch.Env = append(launch.Env, a.Env...)
	style := Emulated
	if display.Style == Raw {
		style = Raw
	}
	before := a.focus
	r, err := run.Spawn(*launch, a.Pane)
	if err != nil {
		return nil, err
	}
	a.Runs.nextID++
	e := &Entry{
		ID: a.Runs.nextID, Label: label, Run: r, Style: style,
		Started: time.Now(), Scratch: scratch, ReturnFocus: before,
	}
	a.Runs.Entries = append(a.Runs.Entries, e)
	a.Runs.Sync()
	a.Runs.SelectID(e.ID)
	a.Runs.Keys = true
	a.focus = tui.PanelRuns
	a.viewFocus[int(a.current)] = tui.PanelRuns
	a.expanded = false
	a.Runs.signalDirty()
	if display.Takeover {
		a.EnterTakeover(e)
	}
	return e, nil
}

// Selected returns the highlighted run.
func (a *App) Selected() *Entry { return a.Runs.Selected() }

// AnyLive reports whether a run is still going.
func (a *App) AnyLive() bool { return a.Runs.AnyLive() }

// ShouldQuit reports whether the app is finished.
func (a *App) ShouldQuit() bool { return a.shouldQuit }

// LiveCount is how many runs are still going.
func (a *App) LiveCount() int { return a.Runs.LiveCount() }

// Tick polls runs, applies pane sizes and finishes the ones that ended. It
// reports whether anything changed.
func (a *App) Tick() bool {
	changed := a.pollCommands()
	changed = a.pollNotify() || changed
	changed = a.pollCheckers() || changed
	changed = a.expireNotices() || changed
	if a.focus == tui.PanelRuns && a.Focused {
		a.Runs.Seen()
	}
	// A picker run ends before the others: its output fills a field and the
	// run itself is not kept.
	if a.picking != nil {
		if e := a.Runs.Entry(a.picking.Run); e != nil && !e.IsLive() {
			a.finishPicker()
			changed = true
		}
	}
	var ended []uint64
	for _, e := range a.Runs.Entries {
		if e.Run == nil {
			continue
		}
		before := e.Run.Status()
		now := e.Run.Poll()
		if before.IsLive() && !now.IsLive() {
			ended = append(ended, e.ID)
			changed = true
			continue
		}
		if now.IsLive() {
			if a.Runs.TakeoverID == e.ID {
				want := a.takeoverSize(e.Style)
				if e.Run.Size() != want {
					e.Run.Resize(want)
					changed = true
				}
			} else if e.Run.Size() != a.Pane {
				e.Run.Resize(a.Pane)
				changed = true
			}
		}
	}
	for _, id := range ended {
		a.finish(id, false)
	}
	if len(ended) > 0 {
		if a.Client != nil {
			a.startRefresh()
		}
		var toRemove []uint64
		for _, id := range ended {
			e := a.Runs.Entry(id)
			if e == nil {
				continue
			}
			if e.Editor && e.Ended != nil && e.Ended.Status.State == run.Exited && e.Ended.Status.Code != 0 {
				a.pushToast(fmt.Sprintf("editor exited %d", e.Ended.Status.Code))
			}
			if e.SelectNew != nil {
				if a.Client != nil && a.Report != nil {
					a.pendingSelect = append(a.pendingSelect, e.SelectNew)
				} else {
					a.selectNewItems(e.SelectNew)
				}
				e.SelectNew = nil
			}
			a.toastIfStale(e)
			a.completeRun(e)
			if e.Ephemeral {
				toRemove = append(toRemove, id)
			}
		}
		for _, id := range toRemove {
			e := a.Runs.Entry(id)
			if e == nil {
				continue
			}
			focus := e.ReturnFocus
			a.Runs.Remove(id)
			if a.Runs.TakeoverID == id {
				a.LeaveTakeover()
			}
			if a.focus == tui.PanelRuns {
				a.setFocus(focus)
			}
		}
		if len(toRemove) > 0 {
			a.Runs.Keys = false
		}
		if a.configChanged() {
			a.reloadConfig()
		}
	}
	if len(ended) > 0 {
		a.pruneHistory()
	}
	a.flushPendingEnds()
	if a.Runs.Keys && a.Runs.SelectedLive() == nil && a.Runs.TakeoverID == 0 {
		a.Runs.Keys = false
		changed = true
	}
	changed = a.pollRefresh() || changed
	if changed {
		a.Runs.Sync()
		a.Runs.signalDirty()
	}
	return changed
}

func (a *App) finish(id uint64, killed bool) {
	e := a.Runs.Entry(id)
	if e == nil {
		return
	}
	status := e.Run.Status()
	if killed {
		status = run.Status{State: run.Killed}
	}
	e.Ended = &Ended{Status: status, Took: time.Since(e.Started)}
	if e.ResultFile != "" {
		if result, err := run.ReadStepResult(e.ResultFile); err == nil {
			e.StepResult = result
		}
	}
	if e.Scratch != nil {
		// A picker's output is read after it ends, before its scratch goes.
		if a.picking != nil && a.picking.Run == id {
			// finishPicker reads the output and removes the folder.
		} else {
			if n, ok := e.Scratch.FailedStep(); ok {
				e.FailedStep = n
			}
			_ = e.Scratch.Remove()
			e.Scratch = nil
		}
	}
	if a.Runs.TakeoverID == id {
		a.LeaveTakeover()
	}
	if e.Expanded {
		// Keep the transcript open; it is now complete.
	}
	a.saveRun(e)
}

// HandleKey processes one Bubble Tea key press.
func (a *App) HandleKey(msg tea.KeyPressMsg) bool {
	wasCovered := a.imageCovered()
	defer func() {
		if !wasCovered && a.imageCovered() {
			a.hideImage()
		}
	}()
	if a.Guide != nil {
		a.guideKey(msg)
		return true
	}
	if a.confirm.kind != confirmNone {
		return a.confirmKey(msg)
	}
	if a.Export != nil {
		a.exportKey(msg)
		return true
	}
	if a.toast != "" {
		a.toast = ""
	}
	if a.HelpOpen {
		a.helpKey(msg)
		return true
	}
	if a.ThemePicker != nil {
		a.themePickerKey(msg)
		return true
	}
	if a.ListPicker != nil {
		return a.listPickerKey(msg)
	}
	if a.Palette != nil && a.picking == nil {
		return a.paletteKey(msg)
	}
	if target := a.Runs.KeyTarget(); target != nil {
		if action, ok := a.Bindings.RunAction(tui.KeyFrom(msg)); ok {
			switch action {
			case tui.ActionLeaveRun:
				a.LeaveRun()
			case tui.ActionToggleTakeover:
				a.ToggleTakeover()
			default:
				target.Run.SendKey(msg)
			}
			return true
		}
		target.Run.SendKey(msg)
		return true
	}
	key := tui.KeyFrom(msg)
	action, ok := a.Bindings.Action(key, a.focus)
	if ok {
		a.act(action)
		return true
	}
	if name, ok := a.Bindings.Hotkey(key); ok {
		a.hotkey(name)
		return true
	}
	return false
}

// act performs one bound action.
func (a *App) act(action tui.Action) {
	switch action {
	case tui.ActionPalette:
		a.openPalette()
	case tui.ActionHelp:
		a.openHelp()
	case tui.ActionTheme:
		a.openThemePicker()
	case tui.ActionReloadConfig:
		a.reloadConfig()
	case tui.ActionFixKeys:
		a.openGuide()
	case tui.ActionPluginSettings:
		a.pluginSettings()
	case tui.ActionQuit:
		if a.AnyLive() {
			a.confirm = confirmState{kind: confirmQuit}
		} else {
			a.shouldQuit = true
		}
	case tui.ActionViewFindings:
		a.setView(ViewFindings)
	case tui.ActionViewPages:
		a.setView(ViewPages)
	case tui.ActionViewScope:
		a.setView(ViewScope)
	case tui.ActionViewEvidence:
		a.setView(ViewEvidence)
	case tui.ActionFocusNext:
		a.focusStep(1)
	case tui.ActionFocusPrev:
		a.focusStep(-1)
	case tui.ActionValidate:
		a.validate()
	case tui.ActionDown:
		a.move(1)
	case tui.ActionUp:
		a.move(-1)
	case tui.ActionTop:
		a.moveTo(0)
	case tui.ActionBottom:
		a.moveTo(1 << 30)
	case tui.ActionOpen:
		a.open()
	case tui.ActionBack:
		a.back()
	case tui.ActionTakeover:
		if e := a.Runs.SelectedLive(); e != nil && a.focus == tui.PanelRuns {
			a.EnterTakeover(e)
		}
	case tui.ActionKillOrDelete:
		if a.focus == tui.PanelRuns {
			a.killOrDelete()
		}
	case tui.ActionRerun:
		a.rerunSelected()
	case tui.ActionEdit:
		a.editAction()
	case tui.ActionNewFinding, tui.ActionSetSeverity, tui.ActionRemoveFinding,
		tui.ActionNewPage, tui.ActionRemovePage, tui.ActionAddScope,
		tui.ActionRemoveScope, tui.ActionAddEvidence, tui.ActionPruneEvidence:
		a.writeAction(action)
	case tui.ActionCopy:
		a.copySelected(false)
	case tui.ActionCopyRef:
		a.copySelected(true)
	case tui.ActionCheck:
		a.runCheckers()
	case tui.ActionClearHistory:
		a.askClearHistory()
	case tui.ActionExport:
		a.askExport()
	}
}

func (a *App) resetExpanded() {
	if e := a.Runs.Selected(); e != nil {
		e.Expanded = false
		e.Scroll = 0
	}
	a.expanded = false
	a.scroll = 0
}

func (a *App) confirmKey(msg tea.KeyPressMsg) bool {
	k := tea.Key(msg)
	if k.Code == tea.KeyEsc {
		a.confirm = confirmState{}
		return true
	}
	r := keyRune(k)
	switch r {
	case 'y', 'Y':
		c := a.confirm
		a.confirm = confirmState{}
		switch c.kind {
		case confirmQuit:
			a.KillAll()
			a.shouldQuit = true
		case confirmDelete:
			a.deleteConfirmed(c.id)
		case confirmChain:
			a.confirmedChain(c)
		case confirmClear:
			a.clearHistory()
		case confirmOverwrite:
			a.writeTranscript(c.id, c.path)
		}
		return true
	case 'n', 'N':
		a.confirm = confirmState{}
		return true
	}
	return true
}

func keyRune(k tea.Key) rune {
	if len([]rune(k.Text)) == 1 {
		return []rune(k.Text)[0]
	}
	if k.Code >= 0x20 && k.Code < tea.KeyExtended {
		return k.Code
	}
	return 0
}

func (a *App) openSelected() bool {
	e := a.Runs.Selected()
	if e == nil {
		return false
	}
	if e.IsLive() {
		a.Runs.Keys = true
		a.expanded = false
		return true
	}
	e.Expanded = !e.Expanded
	e.Scroll = 0
	a.expanded = e.Expanded
	a.scroll = 0
	return true
}

func (a *App) killOrDelete() {
	e := a.Runs.Selected()
	if e == nil {
		return
	}
	if e.IsLive() {
		e.Run.Kill()
		return
	}
	a.confirm = confirmState{kind: confirmDelete, id: e.ID}
}

// EnterTakeover gives the selected run the whole screen in its style.
func (a *App) EnterTakeover(e *Entry) {
	if e == nil || !e.IsLive() {
		return
	}
	e.Run.Resize(a.takeoverSize(e.Style))
	e.TookOver = true
	a.Runs.TakeoverID = e.ID
	a.Runs.Keys = true
	a.expanded = false
	a.Runs.SelectID(e.ID)
	if e.Style == Raw && a.Terminal != nil {
		_ = a.Terminal.EnterRaw(e.Run, a.takeoverSize(e.Style))
	}
}

// LeaveTakeover returns to the pane; the run keeps the keys while it lives.
func (a *App) LeaveTakeover() {
	e := a.Runs.Takeover()
	if e == nil {
		return
	}
	if e.Style == Raw && a.Terminal != nil {
		_ = a.Terminal.LeaveRaw()
	}
	a.Runs.TakeoverID = 0
	e.Run.Resize(a.Pane)
	if !e.IsLive() {
		a.Runs.Keys = false
	}
	a.flushPendingEnds()
}

// ToggleTakeover switches between the pane and full-screen takeover.
func (a *App) ToggleTakeover() {
	if a.Runs.TakeoverID != 0 {
		a.LeaveTakeover()
		return
	}
	if e := a.Runs.SelectedLive(); e != nil {
		a.EnterTakeover(e)
	}
}

// LeaveRun gives the keys back to the TUI.
func (a *App) LeaveRun() {
	a.LeaveTakeover()
	a.Runs.Keys = false
}

// MouseMode is the real terminal's mouse mode: only a run that has the keys
// and asked for the mouse gets it, so the terminal keeps its own selection
// everywhere else.
func (a *App) MouseMode() tea.MouseMode {
	target := a.Runs.KeyTarget()
	if target == nil || !target.Run.WantsMouse() {
		return tea.MouseModeNone
	}
	switch target.Run.Modes().Mouse() {
	case run.MouseAnyMotion:
		return tea.MouseModeAllMotion
	case run.MousePress, run.MousePressRelease, run.MouseButtonMotion:
		return tea.MouseModeCellMotion
	}
	return tea.MouseModeNone
}

// paneOrigin is the screen cell of the run pane's first row and column: after
// the left column, the right panel's border and its one-cell padding; under
// the header's lines, its blank row, the top border and the blank row inside.
func (a *App) paneOrigin() run.Point {
	f := a.frame()
	return run.Point{X: a.leftWidth() + 2, Y: f.header + f.gap + 1 + f.pad}
}

// HandleMouse forwards a mouse event to the run that has the keys.
func (a *App) HandleMouse(msg tea.MouseMsg) {
	target := a.Runs.KeyTarget()
	if target == nil || !target.Run.WantsMouse() {
		return
	}
	origin := run.Point{X: 0, Y: 0}
	if a.Runs.TakeoverID == 0 {
		origin = a.paneOrigin()
	}
	target.Run.SendMouse(msg, origin)
}

// HandlePaste puts pasted text in the palette, form or list picker, or sends
// it to the run that has the keys. A pasted line break is a space and never
// runs the line.
func (a *App) HandlePaste(text string) {
	if a.Export != nil {
		a.Export.Text += strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(text)
		return
	}
	if a.Palette != nil && a.picking == nil {
		paste := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(text)
		if a.Palette.Form != nil {
			a.Palette.Form.Form.Paste(paste)
			return
		}
		if a.Palette.Args != nil {
			a.Palette.Args.Text += paste
			return
		}
		a.Palette.P.Type(paste)
		return
	}
	if a.ListPicker != nil {
		a.ListPicker.Query += strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(text)
		a.ListPicker.Sel = 0
		return
	}
	if target := a.Runs.KeyTarget(); target != nil {
		target.Run.SendPaste(text)
	}
}

// HandleTerminalEvent reacts to a raw input notice. Only the toggle is caught
// during raw takeover.
func (a *App) HandleTerminalEvent(ev terminal.Event) {
	if ev.Kind == terminal.Toggle && a.Runs.InRawTakeover() {
		a.LeaveTakeover()
	}
}

// KillAll kills every live run, waits for them to go, then kills their groups
// so grandchildren cannot survive. Each is marked killed and its transcript
// kept.
func (a *App) KillAll() {
	var ids []uint64
	for _, e := range a.Runs.Entries {
		if e.IsLive() {
			e.Run.Kill()
			ids = append(ids, e.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	deadline := time.Now().Add(run.KillGrace)
	for time.Now().Before(deadline) && a.anyOfLive(ids) {
		time.Sleep(10 * time.Millisecond)
		for _, id := range ids {
			if e := a.Runs.Entry(id); e != nil {
				e.Run.Poll()
			}
		}
	}
	for _, id := range ids {
		if e := a.Runs.Entry(id); e != nil {
			e.Run.KillNow()
		}
	}
	// Let the last output be read so the transcript is whole.
	deadline = time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) && a.anyOfLive(ids) {
		time.Sleep(10 * time.Millisecond)
		for _, id := range ids {
			if e := a.Runs.Entry(id); e != nil {
				e.Run.Poll()
			}
		}
	}
	for _, id := range ids {
		e := a.Runs.Entry(id)
		if e == nil {
			continue
		}
		e.Run.Poll()
		if e.Run.Status().IsLive() {
			// The PTY reader did not see EOF within the grace; still record
			// the user's choice rather than leaving a ghost.
			e.Run.KillNow()
		}
		a.finish(id, true)
	}
	a.Runs.Keys = false
	a.pruneHistory()
	a.Runs.Sync()
}

func (a *App) anyOfLive(ids []uint64) bool {
	for _, id := range ids {
		if e := a.Runs.Entry(id); e != nil && e.IsLive() {
			return true
		}
	}
	return false
}

// ConfirmPrompt is the question shown for a pending quit or delete.
func (a *App) ConfirmPrompt() string {
	switch a.confirm.kind {
	case confirmQuit:
		return fmt.Sprintf("kill %d live run and quit? y/n", a.LiveCount())
	case confirmDelete:
		if e := a.Runs.Entry(a.confirm.id); e != nil {
			return "delete run " + e.Label + "? y/n"
		}
		return "delete this run? y/n"
	case confirmChain:
		return a.confirm.question
	case confirmClear, confirmOverwrite:
		return a.confirm.question
	default:
		return ""
	}
}

// Close releases every run's PTY and emulator and cancels a read in flight.
func (a *App) Close() {
	a.cancelRefresh()
	for _, e := range a.Runs.Entries {
		if e.Run != nil {
			e.Run.Close()
		}
		if e.Scratch != nil {
			_ = e.Scratch.Remove()
		}
	}
}

// Transcript returns a run's coloured transcript, or "" when there is none.
func (a *App) Transcript(e *Entry) string { return a.transcriptOf(e) }

// ExportTranscript returns a run's transcript as plain text.
func (a *App) ExportTranscript(e *Entry) string { return run.Plain(a.transcriptOf(e)) }
