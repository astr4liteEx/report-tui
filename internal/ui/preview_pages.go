package ui

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/report-tui/internal/markdown"
	"github.com/astr4liteEx/report-tui/internal/report"
)

func (a *App) pagePreview() preview {
	p := a.selectedPage()
	if p == nil {
		return preview{title: "Preview", lines: []string{a.staleEmpty(report.PartPages, "No pages yet.")}}
	}
	var meta []string
	if a.Report.IsRequiredPage(p.ID) {
		meta = append(meta, "required")
	}
	meta = append(meta, fmt.Sprintf("evidence %d", len(p.Evidence)))
	lines := []string{
		a.Theme.Muted(p.ID+"  ") + a.Theme.Bold(p.Title),
		a.Theme.Muted(strings.Join(meta, "   ")),
		a.Theme.Muted(p.Path),
		"",
	}
	var heads []headingRow
	for _, l := range markdown.Render(p.Body, &a.Theme, a.previewWidth()) {
		if l.Heading == 2 {
			at := len(lines)
			if at > 0 && lines[at-1] == "" {
				at--
			}
			heads = append(heads, headingRow{row: at, nth: len(heads)})
		}
		lines = append(lines, l.Text)
	}
	return preview{title: "Preview", lines: lines, pageHeads: heads}
}
