package ui

// scopeRows is filled in by the Scope step.
func (a *App) scopeRows(height, width int) []string {
	return []string{a.Theme.Muted("No scope rows.")}
}
