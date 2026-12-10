// Running the Go report-tui: Bubble Tea and the real terminal.
package ui

import (
	"os"

	"github.com/astr4liteEx/report-tui/internal/history"
	"github.com/astr4liteEx/report-tui/internal/images"
	"github.com/astr4liteEx/report-tui/internal/notify"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/terminal"
)

// Run opens root, loads the report through client, and runs the TUI until
// the user quits. It never writes to the report itself.
func Run(root string, client *report.Client) error {
	view := report.Load(root, client.Snapshot())
	app := NewWithConfig(root, DefaultConfigPath(), view, client)
	app.Clipboard = os.Stdout
	app.NotifyOut = os.Stdout
	app.NotifyTerminal = notify.FromEnv()
	if cell, ok := images.CellSizeFrom(os.Stdout); ok {
		app.ImageCell, app.ImageCellSet = cell, true
	}
	app.ImageEnv = os.Getenv
	dir, ok := history.Dir(app.Config.History.Dir, os.Getenv("XDG_STATE_HOME"), os.Getenv("HOME"))
	if ok {
		app.OpenHistory(dir)
	} else {
		app.OpenHistory("")
	}
	term := terminal.New(os.Stdin, os.Stdout)
	app.AttachTerminal(term)
	m := &Model{App: app, Term: term}
	err := m.Run()
	app.Close()
	_ = term.Close()
	return err
}
