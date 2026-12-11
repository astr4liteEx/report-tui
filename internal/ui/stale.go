// Empty-state text for a read that failed: stale data or none must never look
// like a clean, empty report.
package ui

import (
	"github.com/astr4liteEx/report-tui/internal/report"
)

// staleEmpty returns the panel's message for part: the normal empty message
// when the read is fresh, otherwise the failed read's state and reason.
func (a *App) staleEmpty(part report.Part, normal string) string {
	if a.Report != nil {
		if s, ok := a.Report.Stale[part]; ok {
			state := "is unavailable"
			if s.Kept {
				state = "is stale"
			}
			return a.Theme.Muted(string(part) + " " + state + ": " + s.Message)
		}
	}
	return a.Theme.Muted(normal)
}
