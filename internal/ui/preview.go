// The right-hand previews: a finding, page, problem, scope row or evidence
// file, with the row positions of headings for REPORT_FINDING_LINE and
// REPORT_PAGE_LINE.
package ui

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/markdown"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

type headingRow struct {
	row int
	key string
	nth int
}

type preview struct {
	title     string
	lines     []string
	sections  []headingRow
	pageHeads []headingRow
}

// previewWidth is the inside width of the right panel.
func (a *App) previewWidth() int {
	w := a.Width - a.leftWidth() - 4
	if a.expanded {
		w = a.Width - 4
	}
	return max(10, w)
}

// previewHeight is the content height of the right panel.
func (a *App) previewHeight() int {
	f := a.frame()
	return max(1, boxRows(f.body, f.pad))
}

func (a *App) scrollMax() int {
	if a.focus == tui.PanelRuns {
		if e := a.Runs.Selected(); e != nil {
			return max(0, len(a.transcriptLines(e))-max(1, a.Height-1))
		}
		return 0
	}
	return max(0, len(a.preview().lines)-a.previewHeight())
}

// preview builds the right side for the focused panel.
func (a *App) preview() preview {
	switch a.focus {
	case tui.PanelFindings:
		return a.findingPreview()
	case tui.PanelPages:
		return a.pagePreview()
	case tui.PanelProblems:
		return a.problemPreview()
	case tui.PanelScope:
		return a.scopePreview()
	case tui.PanelEvidence:
		return a.evidencePreview()
	}
	return preview{title: "Preview"}
}

func (a *App) severityText(level string) string {
	return a.Theme.SeverityStyle(level, a.Report.SeverityPosition(level)).Render("● " + level)
}

// findingPreview renders the selected finding's metadata and sections.
func (a *App) findingPreview() preview {
	f := a.findingForPreview()
	if f == nil {
		return preview{title: "Preview", lines: []string{a.staleEmpty(report.PartFindings, "No findings yet.")}}
	}
	width := a.previewWidth()
	var lines []string
	lines = append(lines,
		a.Theme.Muted(f.ID+"  ")+a.Theme.Bold(f.Title),
		a.severityText(string(f.Severity))+a.findingMeta(f),
		a.Theme.Muted(f.Path),
	)
	var sections []headingRow
	for _, section := range a.Report.OrderedSections(f) {
		lines = append(lines, "")
		at := len(lines) - 1 // the blank row belongs to the section
		lines = append(lines, a.Theme.Accent(a.Theme.Bold("## "+section.Heading)))
		sections = append(sections, headingRow{row: at, key: section.Key})
		for _, l := range markdown.Render(section.Body, &a.Theme, width) {
			lines = append(lines, l.Text)
		}
	}
	return preview{title: "Preview", lines: lines, sections: sections}
}

// findingForPreview is the finding the Findings panel would show; the
// Evidence view does not change that panel's selection.
func (a *App) findingForPreview() *sdk.Finding {
	return a.selectedFinding()
}

func (a *App) findingMeta(f *sdk.Finding) string {
	var parts []string
	if len(f.Targets) > 0 {
		var targets []string
		for _, t := range f.Targets {
			targets = append(targets, report.TargetLabel(t))
		}
		parts = append(parts, "targets "+strings.Join(targets, ", "))
	}
	parts = append(parts, fmt.Sprintf("evidence %d", len(f.Evidence)))
	if len(parts) == 0 {
		return ""
	}
	return "   " + a.Theme.Muted(strings.Join(parts, "   "))
}

// pagePreview renders the selected page: its body, with its own `##`
// headings kept as rows for the page line.

func (a *App) problemPreview() preview {
	p := a.selectedProblem()
	if p == nil {
		return preview{title: "Problem", lines: []string{a.staleEmpty(report.PartProblems, "No problems.")}}
	}
	mark := a.Theme.Error("✘ error")
	if !p.IsError() {
		mark = a.Theme.Style(tui.TokenWarn).Render("▲ warning")
	}
	lines := []string{
		mark + "   " + a.Theme.Accent(a.Theme.Bold(p.Rule)),
		a.Theme.Muted(problemLocation(*p)),
		"",
		a.Theme.Paint(tui.TokenText, p.Message),
	}
	if p.Stale != "" {
		lines = append(lines, "", a.Theme.Muted("stale: "+p.Stale+" (c checks again)"))
	}
	return preview{title: "Problem", lines: lines}
}

func problemLocation(p report.Problem) string {
	if p.Line > 0 {
		return fmt.Sprintf("%s:%d", p.Path, p.Line)
	}
	return p.Path
}

func (a *App) findingLineText(f *sdk.Finding) string {
	return a.Theme.Muted(" "+f.ID+" ") + a.severityText(string(f.Severity)) + " " + a.Theme.Paint(tui.TokenText, f.Title)
}

// evidencePreview describes the selected file: its type and size, where it
// is referenced, and the first lines of text. Image pixels are step 10.5.

// evidenceRefs is every finding and page that references the selected copy's
// file, across owners.

// evidenceExtension names a type by extension when no media type is given.
