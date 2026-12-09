package ui

// scopePreview is filled in by the Scope step.
func (a *App) scopePreview() preview {
	return preview{title: "Scope", lines: []string{a.Theme.Muted("No scope rows.")}}
}
