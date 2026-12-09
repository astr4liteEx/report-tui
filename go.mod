module github.com/astr4liteEx/rpt-tui

go 1.27.0

require (
	charm.land/bubbletea/v2 v2.2.0
	charm.land/cvt v1.0.0
	github.com/astr4liteEx/chainkit v0.0.0
	github.com/astr4liteEx/chainkit/tui v0.0.0
	github.com/astr4liteEx/rpt/sdk v0.2.1
	github.com/charmbracelet/ultraviolet v0.0.0-20261125122737-8ed499892fb4
	github.com/charmbracelet/x/ansi v0.12.0
	github.com/charmbracelet/x/term v0.2.2
	github.com/creack/pty v1.1.24
	golang.org/x/sys v0.47.0
)

require (
	charm.land/lipgloss/v2 v2.0.1 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/exp/ordered v0.1.0 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/mattn/go-runewidth v0.0.30 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/xo/terminfo v1.0.0 // indirect
	golang.org/x/sync v0.22.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace charm.land/cvt => ./third_party/cvt

replace github.com/astr4liteEx/chainkit => ../chainkit

replace github.com/astr4liteEx/chainkit/tui => ../chainkit/tui

replace github.com/astr4liteEx/rpt/sdk => ../rpt/sdk
