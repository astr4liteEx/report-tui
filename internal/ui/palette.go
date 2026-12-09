// The command palette: chains, plugins, rpt commands and the TUI's own
// actions, ranked as you type, with an argument line or a chain's form.
package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/rpt-tui/internal/config"
)

type paletteState struct {
	P         tui.Palette
	Args      *tui.ArgLine
	Form      *formState
	FormAlone bool
}

// unlistedActions are palette actions that have a row elsewhere or are the
// palette's own movement.
var unlistedActions = map[tui.Action]bool{
	tui.ActionPalette: true, tui.ActionDown: true, tui.ActionUp: true,
	tui.ActionTop: true, tui.ActionBottom: true, tui.ActionOpen: true,
	tui.ActionBack: true, tui.ActionEdit: true, tui.ActionValidate: true,
	tui.ActionLeaveRun: true, tui.ActionToggleTakeover: true,
}

// notImplemented are actions whose features arrive in 10.5; they keep their
// keys but get no palette row.
var notImplemented = map[tui.Action]bool{
	tui.ActionCheck: true, tui.ActionRerun: true, tui.ActionClearHistory: true,
	tui.ActionExport: true,
}

func (a *App) openPalette() {
	a.Palette = &paletteState{P: tui.Palette{Prefix: "rpt"}}
	a.HelpOpen = false
}

func (a *App) paletteOpen() bool { return a.Palette != nil }

// paletteEntries builds every row the palette offers, group by group.
func (a *App) paletteEntries() []tui.Entry {
	var out []tui.Entry
	written := func(action tui.Action) string {
		keys := a.Bindings.Keys(action)
		var names []string
		for _, k := range keys {
			names = append(names, k.String())
		}
		return strings.Join(names, ", ")
	}
	unmet := func(needs config.Needs) string { return a.unmet(needs) }

	user, hasUserEdit := config.FindChain(a.Chains, "edit")
	if hasUserEdit {
		e := tui.Entry{Kind: tui.ChainKind, Name: "edit", Summary: user.Description, Disabled: unmet(user.Needs)}
		e.Key = written(tui.ActionEdit)
		out = append(out, e)
	} else {
		e := tui.Entry{Kind: tui.ChainKind, Name: "edit", Builtin: true,
			Summary: "Open the selected finding or problem in your editor", Key: written(tui.ActionEdit)}
		if _, ok := a.editTarget(); !ok {
			e.Disabled = "edit: needs a finding or problem"
		}
		out = append(out, e)
	}

	builtins := config.BuiltinChains(a.severities())
	for _, b := range config.BuiltinActions {
		if _, replaced := config.FindChain(a.Chains, b.Name); replaced {
			continue
		}
		c, ok := config.FindChain(builtins, b.Name)
		if !ok {
			continue
		}
		e := tui.Entry{Kind: tui.ChainKind, Name: c.Name, Summary: c.Description, Builtin: true}
		e.Key = written(tui.Action(b.Action))
		switch c.Name {
		case "remove-scope":
			if why := a.noScopeRow(); why != "" {
				e.Disabled = c.Name + ": " + why
			}
		default:
			if why := unmet(c.Needs); why != "" {
				e.Disabled = c.Name + ": " + why
			}
		}
		out = append(out, e)
	}
	for _, c := range a.Chains {
		if c.Name == "edit" {
			continue
		}
		e := tui.Entry{Kind: tui.ChainKind, Name: c.Name, Summary: c.Description}
		if why := unmet(c.Needs); why != "" {
			e.Disabled = c.Name + ": " + why
		}
		if k, ok := a.hotkeyNamed(c.Name); ok {
			e.Key = k.String()
		} else if action, ok := config.BuiltinAction(c.Name); ok {
			e.Key = written(tui.Action(action))
		}
		out = append(out, e)
	}

	if a.commands != nil && a.commands.Ready {
		for _, p := range a.commands.Plugins {
			out = append(out, pluginEntry(p))
		}
		for _, c := range a.commands.Builtins {
			if !offeredBuiltin(c.Name) {
				continue
			}
			for _, f := range commandForms(c) {
				e := tui.Entry{Kind: tui.RptKind, Name: f.Name, Summary: f.Summary, Args: f.Args, Fold: f.Fold}
				if f.Name == "validate" {
					e.Key = written(tui.ActionValidate)
				}
				out = append(out, e)
			}
		}
	}

	for _, d := range tui.RptTUICatalog() {
		if !d.Works || unlistedActions[d.Action] || notImplemented[d.Action] {
			continue
		}
		if _, ok := config.BuiltinAction(string(d.Action)); ok {
			continue
		}
		if d.Action == tui.ActionFixKeys && len(a.fixableTroubles()) == 0 {
			continue
		}
		out = append(out, tui.Entry{Kind: tui.TUIActionKind, Name: string(d.Action), Summary: d.Summary, Key: written(d.Action)})
	}
	return out
}

func (a *App) paletteLoading() bool {
	return a.commands != nil && a.commands.ch != nil && !a.commands.Ready
}

// paletteRows is the palette's current rows.
func (a *App) paletteRows() []tui.Row {
	if a.Palette == nil {
		return nil
	}
	a.Palette.P.Entries = a.paletteEntries()
	a.Palette.P.Kinds = tui.DefaultKinds()
	a.Palette.P.Recent = a.Recent
	a.Palette.P.Loading = a.paletteLoading()
	if strings.TrimSpace(a.Palette.P.Query) != "" {
		return a.Palette.P.Rows()
	}
	// With an empty query, a used command is under Recent and still in its
	// group, as the Rust palette has it; chainkit's grouped order would move
	// it out of the group.
	return groupedRows(a.Palette.P.Entries, a.Recent, a.paletteLoading(), a.Palette.P.Open, tui.DefaultKinds())
}

// groupedRows is the empty-query order: recents first, then each group, with
// used entries kept in their group and rpt nouns folded.
func groupedRows(entries []tui.Entry, recent []string, loading bool, open []string, kinds []tui.Kind) []tui.Row {
	rows := []tui.Row{}
	for _, id := range recent {
		for i, e := range entries {
			if e.ID() == id {
				rows = append(rows, tui.Row{Kind: tui.RowEntry, Entry: i})
				break
			}
		}
	}
	if len(rows) > 0 {
		rows = append([]tui.Row{{Kind: tui.RowHeader, Header: "recent"}}, rows...)
	}
	folded := func(name string) bool {
		n := 0
		for _, e := range entries {
			if e.Fold == name {
				n++
			}
		}
		return n > 1
	}
	for _, kind := range kinds {
		var members []tui.Row
		folds := map[string]bool{}
		for i, e := range entries {
			if e.Kind != kind {
				continue
			}
			if e.Fold != "" && folded(e.Fold) {
				if folds[e.Fold] {
					continue
				}
				folds[e.Fold] = true
				members = append(members, tui.Row{Kind: tui.RowFold, Fold: i})
				for _, name := range open {
					if name != e.Fold {
						continue
					}
					for j, a := range entries {
						if a.Kind == kind && a.Fold == e.Fold {
							members = append(members, tui.Row{Kind: tui.RowMember, Member: j})
						}
					}
				}
				continue
			}
			members = append(members, tui.Row{Kind: tui.RowEntry, Entry: i})
		}
		loadingHere := loading && kind == tui.PluginKind
		if len(members) == 0 && !loadingHere {
			continue
		}
		rows = append(rows, tui.Row{Kind: tui.RowHeader, Header: kind.Group})
		rows = append(rows, members...)
		if loadingHere {
			rows = append(rows, tui.Row{Kind: tui.RowLoading})
		}
	}
	return rows
}

func (a *App) clampPalette() {
	if a.Palette == nil {
		return
	}
	rows := a.paletteRows()
	n := 0
	for _, r := range rows {
		if r.Selectable() {
			n++
		}
	}
	if a.Palette.P.Sel >= n {
		a.Palette.P.Sel = max(0, n-1)
	}
}

// compactKey returns a printable key's text, or "" for a control or named key.
func compactKey(msg tea.KeyPressMsg) (string, bool) {
	if msg.Mod&tea.ModCtrl != 0 || msg.Mod&tea.ModAlt != 0 {
		return "", false
	}
	if msg.Text != "" && msg.Code != tea.KeySpace {
		if len([]rune(msg.Text)) == 1 {
			return msg.Text, true
		}
	}
	if msg.Code >= 0x20 && msg.Code < 0x7f && msg.Code != tea.KeySpace {
		return string(msg.Code), true
	}
	return "", false
}

// paletteKey handles one key while the palette is open. It returns true when
// the key was the palette's.
func (a *App) paletteKey(msg tea.KeyPressMsg) bool {
	if a.Palette == nil {
		return false
	}
	if a.Palette.Form != nil {
		a.formKey(msg)
		return true
	}
	if a.Palette.Args != nil {
		a.argsKey(msg)
		return true
	}
	p := &a.Palette.P
	rows := a.paletteRows()
	ctrl := msg.Mod&tea.ModCtrl != 0
	switch msg.Code {
	case tea.KeyEsc:
		a.Palette = nil
	case tea.KeyEnter:
		a.paletteChoose(rows)
	case tea.KeyRight:
		if a.paletteFold(rows, true) {
			break
		}
	case tea.KeyLeft:
		if a.paletteFold(rows, false) {
			break
		}
	case tea.KeyUp:
		p.Move(-1)
	case tea.KeyDown:
		p.Move(1)
	case tea.KeyBackspace:
		p.Backspace()
		a.clampPalette()
	case tea.KeySpace:
		if !ctrl {
			p.Type(" ")
			a.clampPalette()
		}
	default:
		if ctrl {
			switch msg.Code {
			case 'p':
				p.Move(-1)
			case 'n':
				p.Move(1)
			}
			break
		}
		if text, ok := compactKey(msg); ok {
			p.Type(text)
			a.clampPalette()
		}
	}
	return true
}

// paletteFold unfolds (open true) or folds (open false) the highlighted rpt
// noun. On folding from an action, the highlight goes back to the fold.
func (a *App) paletteFold(rows []tui.Row, open bool) bool {
	selected := a.paletteSelectedRow(rows)
	if selected < 0 {
		return false
	}
	row := rows[selected]
	if row.Kind != tui.RowFold && row.Kind != tui.RowMember {
		return false
	}
	i, ok := row.Index()
	if !ok || i < 0 || i >= len(a.Palette.P.Entries) {
		return false
	}
	name := a.Palette.P.Entries[i].Fold
	if name == "" {
		return false
	}
	wasOpen := false
	for _, o := range a.Palette.P.Open {
		if o == name {
			wasOpen = true
		}
	}
	if open && !wasOpen {
		a.Palette.P.Open = append(a.Palette.P.Open, name)
	} else if !open && wasOpen {
		for j, o := range a.Palette.P.Open {
			if o == name {
				a.Palette.P.Open = append(a.Palette.P.Open[:j], a.Palette.P.Open[j+1:]...)
				break
			}
		}
		if row.Kind == tui.RowMember {
			a.selectFoldRow(name)
		}
	} else if !open || wasOpen {
		return false
	}
	a.clampPalette()
	return true
}

func (a *App) selectFoldRow(name string) {
	rows := a.paletteRows()
	sel := 0
	for _, row := range rows {
		if !row.Selectable() {
			continue
		}
		if row.Kind == tui.RowFold {
			i, _ := row.Index()
			if i >= 0 && i < len(a.Palette.P.Entries) && a.Palette.P.Entries[i].Fold == name {
				a.Palette.P.Sel = sel
				return
			}
		}
		sel++
	}
}

// paletteSelectedRow is the absolute row index of the highlight.
func (a *App) paletteSelectedRow(rows []tui.Row) int {
	sel := a.Palette.P.Sel
	at := 0
	for i, row := range rows {
		if !row.Selectable() {
			continue
		}
		if at == sel {
			return i
		}
		at++
	}
	return -1
}

// paletteChoose runs the highlighted entry: a fold switches, a chain opens
// its form or runs, a plugin or rpt command opens its argument line.
func (a *App) paletteChoose(rows []tui.Row) {
	selected := a.paletteSelectedRow(rows)
	if selected < 0 {
		return
	}
	row := rows[selected]
	if row.Kind == tui.RowFold {
		a.paletteFold(rows, true)
		return
	}
	i, ok := row.Index()
	if !ok || i < 0 || i >= len(a.Palette.P.Entries) {
		return
	}
	entry := a.Palette.P.Entries[i]
	if entry.Disabled != "" {
		return
	}
	if strings.TrimSpace(entry.Args) != "" {
		a.Palette.Args = tui.NewArgLine(entry, "rpt")
		return
	}
	switch entry.Kind {
	case tui.ChainKind:
		if entry.Builtin {
			if action, ok := config.BuiltinAction(entry.Name); ok {
				query := a.Palette.P.Query
				a.Palette = nil
				a.writeAction(tui.Action(action))
				// A form opened from the list returns to the list, with the
				// query it had.
				if a.Palette != nil && a.Palette.Form != nil && a.Palette.FormAlone {
					a.Palette.FormAlone = false
					a.Palette.P.Query = query
				}
				return
			}
			if entry.Name == "edit" {
				a.Palette = nil
				a.editAction()
				return
			}
		}
		c, ok := config.FindChain(a.Chains, entry.Name)
		if !ok {
			return
		}
		a.chooseChain(c, nil)
	case tui.PluginKind, tui.RptKind:
		a.Palette = nil
		a.runLine(entry.ID(), "rpt "+entry.Name, entry.Kind == tui.PluginKind)
	case tui.TUIActionKind:
		a.Palette = nil
		a.act(tui.Action(entry.Name))
	}
}

// argsKey handles the argument line under a plugin or rpt command.
func (a *App) argsKey(msg tea.KeyPressMsg) {
	args := a.Palette.Args
	ctrl := msg.Mod&tea.ModCtrl != 0
	switch msg.Code {
	case tea.KeyEsc:
		a.Palette.Args = nil
	case tea.KeyEnter:
		id := args.Entry.ID()
		a.Palette = nil
		a.runLine(id, args.Command(), args.Entry.Kind == tui.PluginKind)
	case tea.KeyBackspace:
		r := []rune(args.Text)
		if len(r) > 0 {
			args.Text = string(r[:len(r)-1])
		}
	case tea.KeySpace:
		if !ctrl {
			args.Text += " "
		}
	default:
		if ctrl {
			if msg.Code == 'f' {
				a.pickFile(pickArgs)
			} else if msg.Code == 'u' {
				args.Text = ""
			}
			return
		}
		if text, ok := compactKey(msg); ok {
			args.Text += text
		}
	}
}

func offeredBuiltin(name string) bool {
	switch name {
	case "new", "ls", "help", "completion":
		return false
	}
	return true
}

type usageForm struct {
	Name    string
	Args    string
	Summary string
	Fold    string
}

// commandForms turns one rpt usage into the rows the palette offers. A form
// reading stdin gives no row: it is for chains.
func commandForms(c record.Command) []usageForm {
	usage := c.Usage
	prefix := "rpt " + c.Name
	var out []usageForm
	stdinOnly := false
	for _, form := range strings.Split(usage, " | ") {
		for _, part := range strings.Split(form, ", or ") {
			part = strings.TrimSpace(part)
			if strings.Contains(part, "< ") {
				stdinOnly = true
				continue
			}
			rest, ok := strings.CutPrefix(part, prefix)
			if !ok || rest != "" && !strings.HasPrefix(rest, " ") {
				continue
			}
			words := strings.Fields(rest)
			if len(words) == 1 && words[0] == "<action>" {
				continue
			}
			var row usageForm
			if len(words) > 0 && isActionWord(words[0]) {
				row = usageForm{Name: c.Name + " " + words[0], Summary: c.Summary, Fold: c.Name}
				if len(words) > 1 {
					row.Args = part
					row.Summary = strings.Join(words[1:], " ")
				}
			} else {
				row = usageForm{Name: c.Name, Summary: c.Summary}
				if len(words) > 0 && strings.HasPrefix(words[0], "<") {
					row.Args = part
				}
			}
			seen := false
			for _, o := range out {
				if o.Name == row.Name {
					seen = true
				}
			}
			if !seen {
				out = append(out, row)
			}
		}
	}
	if len(out) == 0 && !stdinOnly {
		out = append(out, usageForm{Name: c.Name, Summary: c.Summary})
	}
	return out
}

func isActionWord(w string) bool {
	if w == "" || w[0] < 'a' || w[0] > 'z' || strings.HasPrefix(w, "-") {
		return false
	}
	for _, r := range w {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// hotkeyNamed finds a chain hotkey by chain name.
func (a *App) hotkeyNamed(name string) (tui.Key, bool) {
	for _, h := range a.Bindings.Hotkeys() {
		if h.Name == name {
			return h.Key, true
		}
	}
	return tui.Key{}, false
}
