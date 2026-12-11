package ui

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

func (a *App) scopePreview() preview {
	id := a.selectedScopeID()
	if id == "" {
		return preview{title: "Scope", lines: []string{a.staleEmpty(report.PartScope, "No scope rows.")}}
	}
	var row *sdk.ScopeRow
	for i := range a.Report.Scope {
		if a.Report.Scope[i].ID == id {
			row = &a.Report.Scope[i]
			break
		}
	}
	if row == nil {
		findings := a.Report.MissingScope()
		var cited []int
		for _, m := range findings {
			if m.ID == id {
				cited = m.Findings
				break
			}
		}
		lines := []string{
			a.Theme.Error("✘ " + id + " isn't a scope row (not in scope.csv, or a row report rejects)"),
			"",
			a.Theme.Accent("Cited by"),
		}
		for _, i := range cited {
			lines = append(lines, a.findingLineText(&a.Report.Findings[i]))
		}
		return preview{title: id, lines: lines}
	}
	key := func(k string) string { return a.Theme.Muted(fmt.Sprintf("%-10s", k)) }
	lines := []string{key("host") + a.Theme.Paint(tui.TokenText, row.Host)}
	if row.Port > 0 {
		lines = append(lines, key("port")+a.Theme.Paint(tui.TokenText, itoa(row.Port)))
	}
	if row.Protocol != "" {
		lines = append(lines, key("protocol")+a.Theme.Paint(tui.TokenText, row.Protocol))
	}
	for _, extra := range scopeExtras(row) {
		lines = append(lines, key(extra.name)+a.Theme.Paint(tui.TokenText, extra.value))
	}
	lines = append(lines, "", a.Theme.Accent("Findings on it"))
	on := a.Report.FindingsOn(row.ID)
	if len(on) == 0 {
		lines = append(lines, a.Theme.Muted(" none"))
	}
	for _, i := range on {
		f := &a.Report.Findings[i]
		line := a.findingLineText(f)
		var places []string
		for _, t := range f.Targets {
			if t.Scope != row.ID {
				continue
			}
			place := report.TargetPlace(t)
			if place == "" {
				place = "the whole row"
			}
			places = append(places, place)
		}
		if len(places) > 0 && !(len(places) == 1 && places[0] == "the whole row") {
			line += a.Theme.Muted("  on " + strings.Join(places, ", "))
		}
		lines = append(lines, line)
	}
	return preview{title: id, lines: lines}
}

func scopeExtras(r *sdk.ScopeRow) []struct{ name, value string } {
	var out []struct{ name, value string }
	for name, raw := range r.Extra {
		if name == "kind" {
			continue
		}
		var s string
		if json.Unmarshal([]byte(raw), &s) == nil {
			out = append(out, struct{ name, value string }{name, s})
			continue
		}
		out = append(out, struct{ name, value string }{name, string(raw)})
	}
	sortScopeExtras(out)
	return out
}

func sortScopeExtras(list []struct{ name, value string }) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].name < list[j-1].name; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}
