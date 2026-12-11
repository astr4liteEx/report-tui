// View state: which view is shown, which panel has focus, how the cursor
// moves in each list, and what a run writes after it ends.
package ui

import (
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

// ViewID is one of the four report views.
type ViewID uint8

const (
	ViewFindings ViewID = iota
	ViewPages
	ViewScope
	ViewEvidence
)

var allViews = []ViewID{ViewFindings, ViewPages, ViewScope, ViewEvidence}

func (v ViewID) String() string { return v.name() }

func (v ViewID) name() string {
	switch v {
	case ViewFindings:
		return "Findings"
	case ViewPages:
		return "Pages"
	case ViewScope:
		return "Scope"
	case ViewEvidence:
		return "Evidence"
	}
	return ""
}

// panels are the view's panels in tab order. Runs is in every view.
func (v ViewID) panels() []tui.Panel {
	switch v {
	case ViewFindings:
		return []tui.Panel{tui.PanelFindings, tui.PanelProblems, tui.PanelRuns}
	case ViewPages:
		return []tui.Panel{tui.PanelPages, tui.PanelProblems, tui.PanelRuns}
	case ViewScope:
		return []tui.Panel{tui.PanelScope, tui.PanelRuns}
	case ViewEvidence:
		return []tui.Panel{tui.PanelEvidence, tui.PanelRuns}
	}
	return []tui.Panel{tui.PanelRuns}
}

func (v ViewID) has(panel tui.Panel) bool {
	for _, p := range v.panels() {
		if p == panel {
			return true
		}
	}
	return false
}

// Current is the view on screen.
func (a *App) Current() ViewID { return a.current }

// Focus is the focused panel.
func (a *App) Focus() tui.Panel { return a.focus }

// setView shows view, focusing the panel it had focused. Asking for the view
// already shown focuses its main panel instead.
func (a *App) setView(view ViewID) {
	if view != a.current {
		a.hideImage()
	}
	focus := a.viewFocus[int(view)]
	if view == a.current {
		focus = view.panels()[0]
	}
	a.current = view
	a.pagesUsed = a.pagesUsed || view == ViewPages
	a.scopeUsed = a.scopeUsed || view == ViewScope
	a.evidenceUsed = a.evidenceUsed || view == ViewEvidence
	a.setFocus(focus)
}

// setFocus focuses panel, or the view's main panel when this view doesn't
// show it.
func (a *App) setFocus(panel tui.Panel) {
	if panel != tui.PanelEvidence {
		a.hideImage()
	}
	if !a.current.has(panel) {
		panel = a.current.panels()[0]
	}
	a.focus = panel
	a.viewFocus[int(a.current)] = panel
	if panel == tui.PanelFindings || panel == tui.PanelProblems {
		a.lastList = panel
	}
	a.expanded = false
	a.scroll = 0
	if e := a.Runs.Selected(); e != nil {
		e.Expanded = false
	}
	if panel == tui.PanelRuns {
		a.Runs.Seen()
	}
}

// focusStep moves tab focus around the current view's panels.
func (a *App) focusStep(by int) {
	panels := a.current.panels()
	at := 0
	for i, p := range panels {
		if p == a.focus {
			at = i
			break
		}
	}
	n := len(panels)
	next := panels[((at+by)%n+n)%n]
	a.setFocus(next)
}

// listLen is the number of selectable rows in the focused panel.
func (a *App) listLen() int {
	switch a.focus {
	case tui.PanelFindings:
		return len(a.Report.Findings)
	case tui.PanelProblems:
		return len(a.Report.Problems)
	case tui.PanelPages:
		return len(a.Report.Pages)
	case tui.PanelScope:
		return len(a.Report.ScopeIDs())
	case tui.PanelEvidence:
		return len(a.Report.EvidenceFiles())
	case tui.PanelRuns:
		return a.Runs.List.Len()
	}
	return 0
}

// move moves the cursor or, on an expanded preview, scrolls it.
func (a *App) move(delta int) {
	if a.expanded {
		a.scrollBy(delta)
		return
	}
	if a.focus == tui.PanelRuns {
		a.Runs.List.Move(delta)
		a.Runs.Seen()
		a.resetExpanded()
		return
	}
	sel := a.listSel()
	*nth(a, sel) = max(0, min(*nth(a, sel)+delta, a.listLen()-1))
}

// moveTo selects the first or last row, or scrolls to an end.
func (a *App) moveTo(i int) {
	if a.expanded {
		if i == 0 {
			a.scroll = 0
		} else {
			a.scroll = a.scrollMax()
		}
		return
	}
	if a.focus == tui.PanelRuns {
		if i == 0 {
			a.Runs.List.Top()
		} else {
			a.Runs.List.Bottom()
		}
		a.Runs.Seen()
		a.resetExpanded()
		return
	}
	sel := a.listSel()
	n := a.listLen()
	if n == 0 {
		*nth(a, sel) = 0
		return
	}
	if i == 0 {
		*nth(a, sel) = 0
	} else {
		*nth(a, sel) = n - 1
	}
}

// listSel names the cursor field for the focused list.
func (a *App) listSel() string {
	switch a.focus {
	case tui.PanelPages:
		return "pages"
	case tui.PanelProblems:
		return "problems"
	case tui.PanelScope:
		return "scope"
	case tui.PanelEvidence:
		return "evidence"
	default:
		return "findings"
	}
}

func nth(a *App, name string) *int {
	switch name {
	case "pages":
		return &a.pagesSel
	case "problems":
		return &a.problemsSel
	case "scope":
		return &a.scopeSel
	case "evidence":
		return &a.evidenceSel
	default:
		return &a.findingsSel
	}
}

// clampSelections keeps every cursor inside its list after a refresh.
func (a *App) clampSelections() {
	clamp := func(i, n int) int {
		if n <= 0 {
			return 0
		}
		return max(0, min(i, n-1))
	}
	a.findingsSel = clamp(a.findingsSel, len(a.Report.Findings))
	a.problemsSel = clamp(a.problemsSel, len(a.Report.Problems))
	a.pagesSel = clamp(a.pagesSel, len(a.Report.Pages))
	a.scopeSel = clamp(a.scopeSel, len(a.Report.ScopeIDs()))
	a.evidenceSel = clamp(a.evidenceSel, len(a.Report.EvidenceFiles()))
}

// open expands the selected item, or gives a live run the keys.
func (a *App) open() {
	if a.expanded {
		a.expanded = false
		return
	}
	if a.focus == tui.PanelRuns {
		a.openSelected()
		return
	}
	if a.listLen() == 0 {
		return
	}
	a.expanded = true
	a.scroll = 0
}

// back leaves an expanded preview, or goes from Runs to the list it came
// from. It stays in the current view.
func (a *App) back() {
	if a.expanded {
		a.expanded = false
		if a.focus == tui.PanelRuns {
			if e := a.Runs.Selected(); e != nil {
				e.Expanded = false
			}
		}
		return
	}
	if a.focus == tui.PanelRuns {
		if e := a.Runs.Selected(); e != nil {
			e.Expanded = false
		}
		a.setFocus(a.lastList)
	}
}

// scrollBy moves the expanded preview, stopping at its ends.
func (a *App) scrollBy(delta int) {
	a.scroll = max(0, min(a.scroll+delta, a.scrollMax()))
}

// selectedFinding is the highlighted finding.
func (a *App) selectedFinding() *sdk.Finding {
	if len(a.Report.Findings) == 0 {
		return nil
	}
	i := max(0, min(a.findingsSel, len(a.Report.Findings)-1))
	return &a.Report.Findings[i]
}

// selectedProblem is the highlighted problem.
func (a *App) selectedProblem() *report.Problem {
	if len(a.Report.Problems) == 0 {
		return nil
	}
	i := max(0, min(a.problemsSel, len(a.Report.Problems)-1))
	return &a.Report.Problems[i]
}

// selectedPage is the highlighted page: in Evidence, the selected file's
// page; otherwise the Pages view's once that view has been shown.
func (a *App) selectedPage() *sdk.Page {
	if a.current == ViewEvidence {
		e := a.selectedEvidence()
		if e == nil || e.Kind != "page" {
			return nil
		}
		for i := range a.Report.Pages {
			if a.Report.Pages[i].ID == e.Owner {
				return &a.Report.Pages[i]
			}
		}
		return nil
	}
	if !a.pagesUsed || len(a.Report.Pages) == 0 {
		return nil
	}
	i := max(0, min(a.pagesSel, len(a.Report.Pages)-1))
	return &a.Report.Pages[i]
}

// selectedScopeID is the highlighted Scope row's ID, or "" when the panel is
// empty.
func (a *App) selectedScopeID() string {
	ids := a.Report.ScopeIDs()
	if len(ids) == 0 {
		return ""
	}
	return ids[max(0, min(a.scopeSel, len(ids)-1))]
}

// selectedEvidence is the highlighted evidence entry.
func (a *App) selectedEvidence() *report.EvidenceEntry {
	files := a.Report.EvidenceFiles()
	if len(files) == 0 {
		return nil
	}
	return &files[max(0, min(a.evidenceSel, len(files)-1))]
}

// validate runs report validate in the pane. Its problems are refreshed when the
// run ends, like every run's.
func (a *App) validate() {
	if a.Client == nil {
		a.toast = "report validate needs a report"
		return
	}
	if _, err := a.Launch("report validate", []string{a.Client.Bin, "validate"}, Pane()); err != nil {
		a.toast = err.Error()
	}
}

// refresh re-reads the report after a run, keeping the selection on the same
// item where it still exists.
func (a *App) refresh() {
	if a.Client == nil || a.Report == nil {
		return
	}
	finding := ""
	if f := a.selectedFinding(); f != nil {
		finding = f.ID
	}
	page := ""
	if p := a.selectedPage(); p != nil {
		page = p.ID
	}
	problemPath, problemLine := "", 0
	if p := a.selectedProblem(); p != nil {
		problemPath, problemLine = p.Path, p.Line
	}
	scope := a.selectedScopeID()
	evidence := ""
	if e := a.selectedEvidence(); e != nil {
		evidence = e.Owner + "\x00" + e.Shown
	}
	a.Report = report.LoadMerged(a.Report, a.Root, a.Client.Snapshot())
	a.baseProblems = append([]report.Problem(nil), a.Report.Problems...)
	a.mergeProblems()
	a.clampSelections()
	if finding != "" {
		for i, f := range a.Report.Findings {
			if f.ID == finding {
				a.findingsSel = i
				break
			}
		}
	}
	if page != "" {
		for i, p := range a.Report.Pages {
			if p.ID == page {
				a.pagesSel = i
				break
			}
		}
	}
	if problemPath != "" {
		for i, p := range a.Report.Problems {
			if p.Path == problemPath && p.Line == problemLine {
				a.problemsSel = i
				break
			}
		}
	}
	if scope != "" {
		for i, id := range a.Report.ScopeIDs() {
			if id == scope {
				a.scopeSel = i
				break
			}
		}
	}
	if evidence != "" {
		for i, e := range a.Report.EvidenceFiles() {
			if e.Owner+"\x00"+e.Shown == evidence {
				a.evidenceSel = i
				break
			}
		}
	}
	if len(a.Report.Errors) > 0 {
		a.toast = strings.Join(a.Report.Errors, "; ")
	}
}
