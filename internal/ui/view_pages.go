package ui

import (
	"fmt"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
)

func (a *App) pageRows(height, width int) []string {
	pages := a.Report.Pages
	if len(pages) == 0 {
		return []string{a.staleEmpty(report.PartPages, "No pages.")}
	}
	at := min(a.Report.FindingsAt, len(pages))
	var rows []string
	for i := 0; i < at; i++ {
		rows = append(rows, a.pageRow(i, width))
	}
	rows = append(rows, a.Theme.Muted(fmt.Sprintf("  ┄┄ findings (%d) ┄┄", len(a.Report.Findings))))
	for i := at; i < len(pages); i++ {
		rows = append(rows, a.pageRow(i, width))
	}
	cursor := a.pagesSel + 1
	if a.pagesSel < at {
		cursor = a.pagesSel
	}
	start, count := listWindow(cursor, len(rows), height)
	var out []string
	for i := start; i < start+count; i++ {
		out = append(out, rows[i])
	}
	return out
}

func (a *App) pageRow(i, width int) string {
	p := &a.Report.Pages[i]
	line := a.Theme.Muted(p.ID+" ") + a.Theme.Paint(tui.TokenText, p.Title)
	if a.Report.IsRequiredPage(p.ID) {
		line += a.Theme.Muted("  required")
	}
	if i == a.pagesSel {
		return a.selectedRow(line, width)
	}
	return line
}
