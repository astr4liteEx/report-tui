// y and Y: copy the selected item's text or reference through OSC 52, as
// chainkit/tui does.
package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
)

// CopyTarget is what the focused panel's selection copies. It is a variable
// for tests, which have no terminal.
func (a *App) copyTarget() (tui.CopyTarget, bool) {
	switch a.focus {
	case tui.PanelFindings, tui.PanelPages:
		var id, path string
		if a.focus == tui.PanelPages {
			p := a.selectedPage()
			if p == nil {
				return tui.CopyTarget{}, false
			}
			id, path = p.ID, p.Path
		} else {
			f := a.selectedFinding()
			if f == nil {
				return tui.CopyTarget{}, false
			}
			id, path = f.ID, f.Path
		}
		contents := ""
		if data, err := os.ReadFile(filepath.Join(a.Root, path)); err == nil {
			contents = string(data)
		}
		return tui.FileTarget(id, id, contents), true
	case tui.PanelProblems:
		p := a.selectedProblem()
		if p == nil {
			return tui.CopyTarget{}, false
		}
		return tui.ProblemTarget(p.Path, p.Line, p.Level, p.Rule, p.Message), true
	case tui.PanelScope:
		id := a.selectedScopeID()
		if id == "" {
			return tui.CopyTarget{}, false
		}
		line := ""
		for _, row := range a.Report.Scope {
			if row.ID != id {
				continue
			}
			if row.Lines != nil && row.Lines.Row > 0 {
				line = a.csvLine(row.Lines.Row)
			}
			break
		}
		return tui.LineTarget(id, line), true
	case tui.PanelEvidence:
		e := a.selectedEvidence()
		if e == nil {
			return tui.CopyTarget{}, false
		}
		ref := e.Record.File
		text := ref
		if e.Record.File != "" && isTextFile(e.Record.File) {
			if data, err := os.ReadFile(e.Record.File); err == nil {
				text = string(data)
				ref = e.Record.File
			}
		}
		return tui.CopyTarget{What: e.Shown, Text: text, Ref: ref}, true
	case tui.PanelRuns:
		e := a.Runs.Selected()
		if e == nil || e.Run == nil {
			return tui.CopyTarget{}, false
		}
		return tui.CopyTarget{What: e.Label, Text: e.Run.PlainTranscript(), Ref: e.Label}, true
	}
	return tui.CopyTarget{}, false
}

// csvLine reads a 1-based line of scope.csv for a scope row's copy.
func (a *App) csvLine(line int) string {
	data, err := os.ReadFile(filepath.Join(a.Root, "scope.csv"))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return lines[line-1]
}

// copySelected copies the focused panel's selection.
func (a *App) copySelected(reference bool) bool {
	target, ok := a.copyTarget()
	if !ok {
		a.toast = "nothing selected to copy"
		return false
	}
	w := a.Clipboard
	if w == nil {
		a.toast = "copying needs a terminal"
		return false
	}
	msg, err := tui.CopyTo(w, target, reference)
	if err != nil {
		if msg != "" {
			a.toast = msg
		} else {
			a.toast = err.Error()
		}
		return false
	}
	a.toast = msg
	return true
}
