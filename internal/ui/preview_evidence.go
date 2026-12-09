package ui

// evidencePreview is filled in by the Evidence step.
func (a *App) evidencePreview() preview {
	return preview{title: "Evidence", lines: []string{a.Theme.Muted("No evidence files.")}}
}
