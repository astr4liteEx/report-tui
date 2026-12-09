// `?`: every key as currently bound, grouped by context, then the chains'
// hotkeys.
package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
)

func (a *App) openHelp() {
	a.HelpOpen = true
	a.HelpScroll = 0
	a.Palette = nil
}

func (a *App) helpKey(msg tea.KeyPressMsg) {
	key := tui.KeyFrom(msg)
	for _, k := range a.Bindings.Keys(tui.ActionHelp) {
		if k == key {
			a.HelpOpen = false
			return
		}
	}
	switch msg.Code {
	case tea.KeyEsc:
		a.HelpOpen = false
	case tea.KeyDown:
		a.HelpScroll++
	case tea.KeyUp:
		if a.HelpScroll > 0 {
			a.HelpScroll--
		}
	default:
		if text, ok := compactKey(msg); ok {
			switch text {
			case "j":
				a.HelpScroll++
			case "k":
				if a.HelpScroll > 0 {
					a.HelpScroll--
				}
			case "?":
				a.HelpOpen = false
			}
		}
	}
}

func (a *App) helpLines() []string {
	var lines []string
	var order []string
	groups := map[string][]string{}
	for _, d := range tui.RptTUICatalog() {
		keys := a.Bindings.Keys(d.Action)
		if len(keys) == 0 {
			continue
		}
		var names []string
		for _, k := range keys {
			names = append(names, k.String())
		}
		scope := d.Scope.Label()
		if _, seen := groups[scope]; !seen {
			order = append(order, scope)
		}
		mark := " "
		if a.Bindings.Changed(d.Action) {
			mark = "*"
		}
		groups[scope] = append(groups[scope], fmt.Sprintf("%s  %-18s %s", mark, d.Action, strings.Join(names, ", ")))
	}
	for _, scope := range order {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, a.Theme.Accent(scope))
		lines = append(lines, groups[scope]...)
	}
	if hs := a.Bindings.Hotkeys(); len(hs) > 0 {
		lines = append(lines, "", a.Theme.Accent("chain hotkeys"))
		for _, h := range hs {
			lines = append(lines, fmt.Sprintf("   %-18s %s", h.Name, h.Key.String()))
		}
	}
	lines = append(lines, "", a.Theme.Muted("esc closes · j/k scroll · * changed in config.yaml"))
	return lines
}

func (a *App) helpView(height int) []string {
	lines := a.helpLines()
	maxScroll := max(0, len(lines)-max(height, 1))
	a.HelpScroll = max(0, min(a.HelpScroll, maxScroll))
	if height > 0 && len(lines) > height {
		lines = lines[a.HelpScroll:]
		if len(lines) > height {
			lines = lines[:height]
		}
	}
	return lines
}
