// Drawing the palette, a form, the key guide, help, the theme picker and the
// built-in list picker over the screen.
package ui

import "strings"

func (a *App) overlayOpen() bool {
	if a.picking != nil {
		return false
	}
	return a.Palette != nil || a.Guide != nil || a.HelpOpen || a.ThemePicker != nil || a.ListPicker != nil
}

func (a *App) overlayView() string {
	w := max(24, a.Width)
	h := max(6, a.Height)
	innerW := max(20, min(90, w-4))
	// The box leaves a row above and below it; like every box it keeps one
	// blank row under its top border when it has room.
	boxH := h - 2
	pad := boxPadding(boxH)
	var toast []string
	if a.toast != "" {
		toast = []string{a.Theme.Error(termCut(" ⚠ "+a.toast, innerW-4)), ""}
	}
	// What the help and the palette may fill under a toast.
	rows := max(1, boxRows(boxH, pad)-len(toast))
	title := "palette"
	lines := []string{}
	switch {
	case a.Guide != nil:
		title = "keys"
		lines = a.guideView(innerW)
	case a.HelpOpen:
		title = "keys"
		lines = a.helpView(rows)
	case a.ThemePicker != nil:
		title = "theme"
		lines = a.themeView()
	case a.ListPicker != nil:
		title = "pick"
		lines = a.listPickerView(innerW)
	case a.Palette != nil:
		switch {
		case a.Palette.Form != nil:
			title = "chain " + a.Palette.Form.Chain.Name
			form := a.Palette.Form.Form
			lines = append(strings.Split(form.View(a.Theme, innerW-4), "\n"),
				"", a.Theme.Muted("tab move · enter run · esc back · ctrl-f pick"))
		case a.Palette.Args != nil:
			title = a.Palette.Args.Entry.Name
			lines = a.argLines(innerW - 4)
		default:
			a.paletteRows()
			lines = strings.Split(a.Palette.P.View(a.Theme, innerW-4, rows), "\n")
		}
	}
	lines = append(toast, lines...)
	panel := a.panel(title, true, innerW, boxH, pad, lines)
	// Centre the panel.
	left := max(0, (w-innerW)/2)
	top := max(0, (h-boxH)/2)
	return padLines(panel, left, top, w, h)
}

func (a *App) listPickerView(width int) []string {
	lp := a.ListPicker
	lines := []string{
		a.Theme.Accent("> ") + lp.Query,
		a.Theme.Muted("type to filter · enter pick · esc leaves the field unchanged"),
		"",
	}
	shown := lp.shown()
	if len(shown) == 0 {
		lines = append(lines, a.Theme.Muted("no matching files"))
	}
	for i, item := range shown {
		if i >= 20 {
			break
		}
		line := "  " + item
		if i == lp.Sel {
			line = a.Theme.Selected().Render(termCut("› "+item, width))
		}
		lines = append(lines, line)
	}
	return lines
}

func (a *App) argLines(width int) []string {
	args := a.Palette.Args
	line := "> report " + args.Entry.Name + " " + args.Text
	if len([]rune(line)) > width && width > 1 {
		r := []rune(line)
		line = "…" + string(r[len(r)-width+1:])
	}
	lines := []string{a.Theme.Accent(line)}
	if args.Hint != "" {
		lines = append(lines, "  "+a.Theme.Faint(termCut(args.Hint, max(width-2, 0))))
	}
	if args.Entry.Summary != "" {
		lines = append(lines, "", "  "+a.Theme.Muted(args.Entry.Summary))
	}
	lines = append(lines, "", a.Theme.Muted("enter runs · ctrl-f picks a file · esc back"))
	return lines
}

// padLines puts a block at left and top in a w by h screen.
func padLines(block string, left, top, w, h int) string {
	rows := strings.Split(block, "\n")
	var b strings.Builder
	for i := 0; i < h; i++ {
		if i < top || i >= top+len(rows) || top >= h {
			b.WriteString(strings.Repeat(" ", w))
		} else {
			b.WriteString(strings.Repeat(" ", left))
			b.WriteString(pad(termCut(rows[i-top], max(0, w-left)), max(0, w-left)))
		}
		if i < h-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
