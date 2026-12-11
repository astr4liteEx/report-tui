package ui

import (
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

func (a *App) evidenceRows(height, width int) []string {
	if len(a.Report.EvidenceFiles()) == 0 {
		return []string{a.staleEmpty(report.PartEvidence, "No evidence files.")}
	}
	selectedRow := 0
	file := 0
	var rows []string
	for _, g := range a.Report.Evidence {
		if g.Owner == "" {
			rows = append(rows, a.Theme.Style(tui.TokenWarn).Render("orphans"))
		} else if g.Kind == "finding" {
			line := a.Theme.Muted(g.Owner + " ")
			if f := findingByID(a, g.Owner); f != nil {
				line += a.severityText(string(f.Severity)) + " "
			}
			rows = append(rows, line+a.Theme.Paint(tui.TokenText, g.Title))
		} else {
			rows = append(rows, a.Theme.Muted(g.Owner+" ")+a.Theme.Paint(tui.TokenText, g.Title))
		}
		for _, e := range g.Files {
			style := a.Theme.Paint(tui.TokenOK, "✔")
			if !e.Record.Exists {
				style = a.Theme.Paint(tui.TokenErr, "✘")
			}
			if g.Owner == "" {
				style = a.Theme.Style(tui.TokenWarn).Render("⚠")
			}
			text := "  " + style + " " + a.Theme.Paint(tui.TokenText, e.Shown)
			if file == a.evidenceSel {
				selectedRow = len(rows)
			}
			file++
			rows = append(rows, text)
		}
	}
	start, count := listWindow(selectedRow, len(rows), height)
	var out []string
	for i := start; i < start+count; i++ {
		line := rows[i]
		if i == selectedRow {
			line = a.selectedRow(line, width)
		}
		out = append(out, line)
	}
	return out
}

func findingByID(a *App, id string) *sdk.Finding {
	for i := range a.Report.Findings {
		if a.Report.Findings[i].ID == id {
			return &a.Report.Findings[i]
		}
	}
	return nil
}
