// Running the Go rpt-tui: Bubble Tea and the real terminal.
package ui

import (
	"os"

	"github.com/astr4liteEx/rpt-tui/internal/report"
	"github.com/astr4liteEx/rpt-tui/internal/terminal"
)

// Run opens root, loads the report through client, and runs the TUI until
// the user quits. It never writes to the report itself.
func Run(root string, client *report.Client) error {
	view := report.Load(root, client.Snapshot())
	app := NewWithConfig(root, DefaultConfigPath(), view, client)
	app.Clipboard = os.Stdout
	term := terminal.New(os.Stdin, os.Stdout)
	app.AttachTerminal(term)
	m := &Model{App: app, Term: term}
	err := m.Run()
	app.Close()
	_ = term.Close()
	return err
}
