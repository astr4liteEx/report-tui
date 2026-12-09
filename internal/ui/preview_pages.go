package ui

// pagePreview is filled in by the Pages step.
func (a *App) pagePreview() preview {
	return preview{title: "Preview", lines: []string{a.Theme.Muted("No pages yet.")}}
}
