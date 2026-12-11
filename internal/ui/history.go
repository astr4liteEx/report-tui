// Run history in the app: opening the store, saving runs, listing earlier
// ones, rerunning, deleting, clearing and exporting.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/atomicfile"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/history"
	"github.com/astr4liteEx/report-tui/internal/run"
)

// OpenHistoryFromConfig opens history unless it is off, and says why when it
// cannot be on. It is the one place startup and tests decide.
func (a *App) OpenHistoryFromConfig() {
	if a.Config.History.Off {
		a.HistoryOff = "run history is off (history: off)"
		a.pushToast(a.HistoryOff)
		return
	}
	dir, ok := history.Dir(a.Config.History.Dir, os.Getenv("XDG_STATE_HOME"), os.Getenv("HOME"))
	if !ok {
		a.OpenHistory("")
		return
	}
	a.OpenHistory(dir)
}

// OpenHistory opens this report's history in dir and lists what is kept
// there. An empty dir leaves history off and says why.
func (a *App) OpenHistory(dir string) {
	if dir == "" {
		a.HistoryOff = "run history is off: set HOME or XDG_STATE_HOME"
		a.pushToast(a.HistoryOff)
		return
	}
	limits := history.Limits{
		MaxRuns:       a.Config.History.MaxRuns,
		MaxDays:       a.Config.History.MaxDays,
		MaxTranscript: a.Config.History.MaxTranscriptMiB * 1024 * 1024,
	}
	store, err := history.Open(dir, a.Root, limits)
	if err != nil {
		a.HistoryOff = "run history is off: " + err.Error()
		a.pushToast(a.HistoryOff)
		return
	}
	a.History = store
	a.Recent = store.Recent()
	a.loadEarlier()
}

// loadEarlier prunes and lists the saved runs, newest first.
func (a *App) loadEarlier() {
	store := a.History
	if store == nil {
		return
	}
	store.Prune(a.now())
	listing := store.List()
	for _, saved := range listing.Runs {
		a.Runs.nextID++
		a.Runs.Entries = append(a.Runs.Entries, entryFromSaved(a.Runs.nextID, saved))
	}
	if listing.Unreadable > 0 {
		a.pushToast(fmt.Sprintf("%d %s in history could not be read",
			listing.Unreadable, plural(listing.Unreadable, "run")))
	}
	a.Runs.Sync()
	a.Runs.List.Bottom()
}

func entryFromSaved(id uint64, saved history.Saved) *Entry {
	r := saved.Record
	status := r.Ended.Status()
	e := &Entry{
		ID: id, Label: r.Label, Started: time.UnixMilli(r.StartedMS),
		Ended:    &Ended{Status: status, Took: time.Duration(r.DurationMS) * time.Millisecond},
		SavedKey: saved.Key, Earlier: true, Invocation: r.Invocation.Command,
		Args: r.Invocation.Args, TookOver: r.Takeover,
	}
	if name, ok := strings.CutPrefix(e.Invocation, "chain "); ok {
		e.Chain = name
		for _, kv := range r.Invocation.Params {
			e.ParamValues = append(e.ParamValues, tui.KeyValue{Name: kv[0], Value: kv[1]})
			e.Params = append(e.Params, kv[0]+"="+kv[1])
		}
	} else if name, ok := strings.CutPrefix(e.Invocation, "plugin "); ok {
		e.ArgName = name
	} else if name, ok := strings.CutPrefix(e.Invocation, "report "); ok {
		e.ArgName = name
	}
	return e
}

// saveRun keeps one finished run and marks it saved. It does nothing for an
// ephemeral run, a run with no command to rerun, or one already saved.
func (a *App) saveRun(e *Entry) {
	if a.History == nil || e == nil || e.Ephemeral || e.SavedKey != "" || e.Invocation == "" || e.Ended == nil {
		return
	}
	ended := history.EndedOf(e.Ended.Status, e.FailedStep)
	if ended == nil {
		return
	}
	record := history.Record{
		Label: e.Label, StartedMS: e.Started.UnixMilli(),
		DurationMS: e.Ended.Took.Milliseconds(), Ended: *ended, Takeover: e.TookOver,
		Invocation: history.Invocation{Command: e.Invocation, Args: e.Args},
	}
	for _, kv := range e.ParamValues {
		record.Invocation.Params = append(record.Invocation.Params, [2]string{kv.Name, kv.Value})
	}
	transcript := ""
	if e.Run != nil {
		transcript = e.Run.Transcript()
	}
	key, err := a.History.Save(record, transcript)
	if err != nil {
		a.pushNotice(fmt.Sprintf("could not save %s to history: %v", e.Label, err), false)
		return
	}
	e.SavedKey = key
}

// pruneHistory removes runs history no longer keeps, leaving live runs and
// the taken-over run where it is.
func (a *App) pruneHistory() {
	if a.History == nil {
		return
	}
	gone := a.History.Prune(a.now())
	if len(gone) == 0 {
		return
	}
	removed := map[string]bool{}
	for _, key := range gone {
		removed[key] = true
	}
	for _, e := range append([]*Entry(nil), a.Runs.Entries...) {
		if e.IsLive() || !removed[e.SavedKey] {
			continue
		}
		if a.Runs.TakeoverID == e.ID {
			continue
		}
		a.Runs.Remove(e.ID)
	}
}

// rememberedValues are the last values for a chain's remember: parameters.
func (a *App) rememberedValues(chain config.Chain) []tui.KeyValue {
	if a.History == nil {
		return nil
	}
	var out []tui.KeyValue
	for _, p := range chain.Params {
		if !p.Remember {
			continue
		}
		if v := a.History.Remembered(chain.Name, p.Name); v != "" {
			out = append(out, tui.KeyValue{Name: p.Name, Value: v})
		}
	}
	return out
}

// rememberValues keeps the remember: parameters of a chain that ran.
func (a *App) rememberValues(f *formState) {
	if a.History == nil {
		return
	}
	var values [][2]string
	got := f.Form.Env()
	for _, p := range f.Chain.Params {
		if !p.Remember {
			continue
		}
		for _, kv := range got {
			if kv.Name == p.Name {
				values = append(values, [2]string{kv.Name, kv.Value})
				break
			}
		}
	}
	a.History.Remember(f.Chain.Name, values)
}

// rerunSelected runs the selected finished run again: a chain opens its form
// filled with the values it ran with; a plugin or report command opens its
// argument line with the same text.
func (a *App) rerunSelected() {
	e := a.Runs.Selected()
	if e == nil {
		a.toast = "rerun: no run selected"
		return
	}
	if e.IsLive() {
		a.toast = e.Label + " is still running"
		return
	}
	if e.Chain != "" {
		c, ok := config.FindChain(a.Chains, e.Chain)
		if !ok {
			c, ok = config.FindChain(config.BuiltinChains(a.severities()), e.Chain)
		}
		if !ok {
			a.toast = "chain " + e.Chain + " is no longer in the config"
			return
		}
		a.chooseChain(c, e.ParamValues)
		return
	}
	if e.ArgName == "" {
		a.toast = "rerun: this run has no command to run again"
		return
	}
	kind := tui.RptKind
	if strings.HasPrefix(e.Invocation, "plugin ") {
		kind = tui.PluginKind
	}
	entry := tui.Entry{Kind: kind, Name: e.ArgName, Args: "report " + e.ArgName}
	args := tui.NewArgLine(entry, "report")
	args.Text = e.Args
	a.Palette = &paletteState{P: tui.Palette{Prefix: "report"}}
	a.Palette.Args = args
}

// deleteConfirmed removes a finished run after its yes, from the list and
// from history.
func (a *App) deleteConfirmed(id uint64) {
	e := a.Runs.Entry(id)
	if e == nil || e.IsLive() {
		return
	}
	if e.SavedKey != "" && a.History != nil {
		if err := a.History.Delete(e.SavedKey); err != nil {
			a.pushNotice("could not delete "+e.Label+" from history: "+err.Error(), false)
		}
	}
	a.Runs.Remove(id)
	a.Runs.Sync()
}

// askClearHistory asks before emptying this report's history.
func (a *App) askClearHistory() {
	a.confirm = confirmState{}
	if a.History == nil {
		if a.HistoryOff != "" {
			a.toast = a.HistoryOff
		} else {
			a.toast = "run history is off"
		}
		return
	}
	n := 0
	for _, e := range a.Runs.Entries {
		if e.SavedKey != "" {
			n++
		}
	}
	if n == 0 {
		a.toast = "this report's history is empty"
		return
	}
	a.confirm = confirmState{kind: confirmClear,
		question: fmt.Sprintf("clear %d finished %s from this report's history? y/n", n, plural(n, "run"))}
}

// clearHistory deletes only the saved runs this session listed, leaving live
// runs and another session's new runs.
func (a *App) clearHistory() {
	a.confirm = confirmState{}
	if a.History == nil {
		return
	}
	failed := 0
	for _, e := range append([]*Entry(nil), a.Runs.Entries...) {
		if e.SavedKey == "" {
			continue
		}
		if err := a.History.Delete(e.SavedKey); err != nil {
			failed++
		}
		a.Runs.Remove(e.ID)
	}
	if failed > 0 {
		a.pushNotice(fmt.Sprintf("could not delete %d %s from history", failed, plural(failed, "run")), false)
	}
	a.Runs.Sync()
	a.Runs.List.Bottom()
}

// transcriptOf is a run's coloured transcript: from its process, else from
// history.
func (a *App) transcriptOf(e *Entry) string {
	if e == nil {
		return ""
	}
	if e.Run != nil {
		return e.Run.Transcript()
	}
	if e.SavedKey != "" && a.History != nil {
		text, err := a.History.Transcript(e.SavedKey)
		if err != nil {
			return "(the transcript could not be read: " + err.Error() + ")"
		}
		return text
	}
	return ""
}

// exportPrompt is the path line export-transcript opens.
type exportPrompt struct {
	Run  uint64
	Text string
}

// askExport opens export-transcript on the selected run.
func (a *App) askExport() {
	e := a.Runs.Selected()
	if e == nil {
		a.toast = "export-transcript: no run selected"
		return
	}
	slug := exportSlug(e.Label)
	a.Export = &exportPrompt{Run: e.ID,
		Text: fmt.Sprintf("~/%s-%s.txt", slug, e.Started.Format("20060102-150405"))}
}

func exportSlug(label string) string {
	var b strings.Builder
	for _, r := range label {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// exportKey handles the export path line.
func (a *App) exportKey(msg tea.KeyPressMsg) bool {
	p := a.Export
	if p == nil {
		return false
	}
	switch msg.Code {
	case tea.KeyEsc:
		a.Export = nil
	case tea.KeyEnter:
		a.Export = nil
		a.export(p.Run, p.Text)
	case tea.KeyBackspace:
		r := []rune(p.Text)
		if len(r) > 0 {
			p.Text = string(r[:len(r)-1])
		}
	default:
		if msg.Mod&tea.ModCtrl != 0 {
			if msg.Code == 'u' {
				p.Text = ""
			}
			return true
		}
		if msg.Code == tea.KeySpace {
			p.Text += " "
			return true
		}
		if text, ok := compactKey(msg); ok {
			p.Text += text
		}
	}
	return true
}

// export writes a run's transcript as plain text, asking before overwriting
// and refusing a path inside the report.
func (a *App) export(id uint64, typed string) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		a.toast = "export-transcript: no path"
		return
	}
	path := expandHome(typed, os.Getenv("HOME"))
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if insideReport(path, a.Root) {
		a.toast = "inside the report: report-tui doesn't write there"
		return
	}
	if _, err := os.Stat(path); err == nil {
		a.confirm = confirmState{kind: confirmOverwrite, id: id, path: path,
			question: fmt.Sprintf("overwrite %s? y/n", path)}
		return
	}
	a.writeTranscript(id, path)
}

// writeTranscript saves the run's plain transcript to path.
func (a *App) writeTranscript(id uint64, path string) {
	e := a.Runs.Entry(id)
	if e == nil {
		a.toast = "export-transcript: no run selected"
		return
	}
	text := run.Plain(a.transcriptOf(e))
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := atomicfile.WriteFile(path, []byte(text), mode); err != nil {
		a.toast = "could not save the transcript to " + path + ": " + err.Error()
		return
	}
	a.pushNotice("saved the transcript of "+e.Label+" to "+path, false)
}

func expandHome(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

// insideReport reports whether path is in the report folder, links followed.
// The nearest existing folder decides for a path that does not exist yet.
func insideReport(path, root string) bool {
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	root = real(cleanAbs(root))
	at := cleanAbs(path)
	for {
		if _, err := os.Stat(at); err == nil {
			break
		}
		parent := filepath.Dir(at)
		if parent == at {
			break
		}
		at = parent
	}
	at = real(at)
	return at == root || strings.HasPrefix(at, root+string(filepath.Separator))
}

func cleanAbs(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func (a *App) now() time.Time {
	if a.Now == nil {
		return time.Now()
	}
	return a.Now()
}
