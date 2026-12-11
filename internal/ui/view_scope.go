package ui

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

func (a *App) scopeRows(height, width int) []string {
	rows := a.Report.Scope
	missing := a.Report.MissingScope()
	if len(rows) == 0 && len(missing) == 0 {
		return []string{a.staleEmpty(report.PartScope, "No scope rows.")}
	}
	idW, hostW, portW, protoW := 0, 0, 0, 0
	for i := range rows {
		idW = max(idW, termWidth(rows[i].ID))
		hostW = max(hostW, termWidth(rows[i].Host))
		portW = max(portW, termWidth(portText(&rows[i])))
		protoW = max(protoW, termWidth(protoText(&rows[i])))
	}
	var all []string
	for i := range rows {
		line := a.Theme.Muted(fmt.Sprintf("%-*s  ", idW, rows[i].ID)) +
			a.Theme.Paint(tui.TokenText, fmt.Sprintf("%-*s  %-*s  %-*s", hostW, rows[i].Host, portW, portText(&rows[i]), protoW, protoText(&rows[i])))
		for _, extra := range scopeExtras(&rows[i]) {
			line += a.Theme.Muted("  " + extra.value)
		}
		if i == a.scopeSel {
			line = a.selectedRow(line, width)
		}
		all = append(all, line)
	}
	for i, m := range missing {
		var ids []string
		for _, fi := range m.Findings {
			ids = append(ids, a.Report.Findings[fi].ID)
		}
		line := a.Theme.Error("✘ "+m.ID) + a.Theme.Muted("  not a scope row · "+strings.Join(ids, ", "))
		if len(rows)+i == a.scopeSel {
			line = a.selectedRow(line, width)
		}
		all = append(all, line)
	}
	start, count := listWindow(a.scopeSel, len(all), height)
	var out []string
	for i := start; i < start+count; i++ {
		out = append(out, all[i])
	}
	return out
}

func portText(r *sdk.ScopeRow) string {
	if r.Port > 0 {
		return itoa(r.Port)
	}
	return "·"
}

func protoText(r *sdk.ScopeRow) string {
	if r.Protocol != "" {
		return r.Protocol
	}
	return "·"
}
