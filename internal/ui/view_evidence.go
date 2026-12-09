package ui

// evidenceRows is filled in by the Evidence step.
func (a *App) evidenceRows(height, width int) []string {
	return []string{a.Theme.Muted("No evidence files.")}
}
