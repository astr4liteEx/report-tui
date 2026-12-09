package ui

// pageRows is filled in by the Pages step.
func (a *App) pageRows(height, width int) []string {
	return []string{a.Theme.Muted("No pages.")}
}
