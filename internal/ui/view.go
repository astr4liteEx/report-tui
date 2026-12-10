// Drawing: the header, the view's left panels, the right preview (or run
// pane), the footer hints and the full-width preview.
package ui

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/charmbracelet/x/ansi"
)

// View draws the terminal-host screen. During a raw takeover Bubble Tea's own
// output is dropped by the terminal gate, so there is nothing to draw.
func (a *App) View() string {
	if a.Runs.InRawTakeover() {
		a.hideImage()
		return ""
	}
	if a.overlayOpen() {
		a.hideImage()
		return a.overlayView()
	}
	if a.Runs.TakeoverID != 0 {
		a.hideImage()
		if e := a.Runs.Takeover(); e != nil && e.Style == Emulated {
			return a.takeoverView(e)
		}
	}
	if a.expanded {
		if a.focus == tui.PanelRuns {
			if e := a.Runs.Selected(); e != nil && e.Expanded {
				return a.transcriptView(e)
			}
		}
		return a.fullPreviewView()
	}
	return a.homeView()
}

// bodyHeight is the rows between the header and footer.
func (a *App) bodyHeight() int {
	extra := 0
	if a.Report != nil && a.Report.Banner() != "" {
		extra++
	}
	if a.toast != "" {
		extra++
	}
	extra += len(a.Notices)
	return max(3, a.Height-1-extra-1)
}

// leftHeights splits the body into the Findings/Pages main panel, Problems and
// Runs. The small panels ask for a blank row inside each border; a short
// terminal drops the padding before it drops a row.
func (a *App) leftHeights(bodyH int) (mainH, probH, runsH int) {
	probWant := max(7, min(len(a.Report.Problems)+5, 10))
	runWant := max(7, min(max(len(a.Runs.Entries), 1)+5, 8))
	mainH = bodyH - probWant - runWant
	if mainH >= 3 {
		return mainH, probWant, runWant
	}
	// Too short for padding: keep the rows and use borders only.
	probH = max(3, min(len(a.Report.Problems)+2, 8))
	runsH = max(3, min(max(len(a.Runs.Entries), 1)+2, 7))
	mainH = bodyH - probH - runsH
	if mainH >= 3 {
		return mainH, probH, runsH
	}
	// Too short even for three bordered panels: give each its one row.
	return max(3, bodyH-6), 3, 3
}

// mainHeights splits Scope/Evidence and Runs. It keeps the Runs panel's
// padding when there is room, then falls back to borders only.
func (a *App) mainHeights(bodyH int) (mainH, runsH int) {
	runWant := max(7, min(max(len(a.Runs.Entries), 1)+5, 8))
	mainH = bodyH - runWant
	if mainH >= 3 {
		return mainH, runWant
	}
	runsH = max(3, min(max(len(a.Runs.Entries), 1)+2, 7))
	mainH = bodyH - runsH
	if mainH >= 3 {
		return mainH, runsH
	}
	return 3, max(3, bodyH-3)
}

func (a *App) headerLines(width int) []string {
	keys := func(action tui.Action) string {
		if ks := a.Bindings.Keys(action); len(ks) > 0 {
			return ks[0].String()
		}
		return ""
	}
	var b strings.Builder
	b.WriteString(a.Theme.Badge(a.Theme.Colour(tui.TokenAccent)).Render(" report-tui "))
	b.WriteString("  ")
	for _, v := range allViews {
		key := ""
		switch v {
		case ViewFindings:
			key = keys(tui.ActionViewFindings)
		case ViewPages:
			key = keys(tui.ActionViewPages)
		case ViewScope:
			key = keys(tui.ActionViewScope)
		case ViewEvidence:
			key = keys(tui.ActionViewEvidence)
		}
		label := strings.TrimSpace(key + " " + v.name())
		if v == a.current {
			b.WriteString(a.Theme.Accent(a.Theme.Bold(label)))
		} else {
			b.WriteString(a.Theme.Muted(label))
		}
		b.WriteString("  ")
	}
	if a.Report != nil {
		errors, warnings := 0, 0
		for _, p := range a.Report.Problems {
			if p.IsError() {
				errors++
			} else {
				warnings++
			}
		}
		b.WriteString(a.Theme.Paint(tui.TokenText, fmt.Sprintf(" %d findings  ", len(a.Report.Findings))))
		errorText := fmt.Sprintf("%d %s  ", errors, plural(errors, "error"))
		if errors > 0 {
			b.WriteString(a.Theme.Error(errorText))
		} else {
			b.WriteString(a.Theme.Muted(errorText))
		}
		warningText := fmt.Sprintf("%d %s", warnings, plural(warnings, "warning"))
		if warnings > 0 {
			b.WriteString(a.Theme.Style(tui.TokenWarn).Render(warningText))
		} else {
			b.WriteString(a.Theme.Muted(warningText))
		}
		b.WriteString(a.Theme.Muted("   " + a.Root))
	}
	out := []string{cut(b.String(), width)}
	if a.Report != nil && a.Report.Banner() != "" {
		out = append(out, cut(a.Theme.Style(tui.TokenWarn).Render(" ▲ "+a.Report.Banner()), width))
	}
	if a.toast != "" {
		out = append(out, cut(a.Theme.Error(" ⚠ "+a.toast), width))
	}
	out = append(out, a.noticeLines(width)...)
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func (a *App) homeView() string {
	w := max(20, a.Width)
	header := a.headerLines(w)
	bodyH := a.bodyHeight()
	leftW := a.leftWidth()
	if w < 50 {
		leftW = max(12, w/3)
	}
	rightW := max(14, w-leftW)

	var left []string
	var right []string
	switch a.current {
	case ViewFindings, ViewPages:
		mainH, probH, runsH := a.leftHeights(bodyH)
		var main string
		if a.current == ViewPages {
			main = a.panel("Pages", a.focus == tui.PanelPages, leftW, mainH, a.pageRows(panelRows(mainH), leftW-4))
		} else {
			main = a.panel(a.findingsTitle(), a.focus == tui.PanelFindings, leftW, mainH, a.findingRows(panelRows(mainH), leftW-4))
		}
		left = append(left, strings.Split(main, "\n")...)
		left = append(left, strings.Split(a.panel("Problems", a.focus == tui.PanelProblems, leftW, probH, a.problemRows(panelRows(probH), leftW-4)), "\n")...)
		left = append(left, strings.Split(a.panel(a.runsTitle(), a.focus == tui.PanelRuns, leftW, runsH, a.runRows(panelRows(runsH), leftW-4)), "\n")...)
	default:
		mainH, runsH := a.mainHeights(bodyH)
		var main string
		if a.current == ViewScope {
			main = a.panel(a.scopeTitle(), a.focus == tui.PanelScope, leftW, mainH, a.scopeRows(panelRows(mainH), leftW-4))
		} else {
			main = a.panelBottom("Evidence", a.evidenceCountsText(), a.focus == tui.PanelEvidence, leftW, mainH, a.evidenceRows(panelRows(mainH), leftW-4))
		}
		left = append(left, strings.Split(main, "\n")...)
		left = append(left, strings.Split(a.panel(a.runsTitle(), a.focus == tui.PanelRuns, leftW, runsH, a.runRows(panelRows(runsH), leftW-4)), "\n")...)
	}

	if a.focus == tui.PanelRuns {
		right = strings.Split(a.runPanel(rightW, bodyH), "\n")
	} else {
		right = strings.Split(a.previewPanel(rightW, bodyH, false), "\n")
	}
	var b strings.Builder
	for _, line := range header {
		b.WriteString(line + "\n")
	}
	for i := 0; i < bodyH; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		b.WriteString(pad(l, leftW))
		b.WriteString(cut(r, rightW))
		b.WriteString("\n")
	}
	b.WriteString(a.footerLine(w))
	return strings.TrimSuffix(b.String(), "\n")
}

func (a *App) fullPreviewView() string {
	w := max(20, a.Width)
	header := a.headerLines(w)
	bodyH := a.bodyHeight()
	panel := a.previewPanel(w, bodyH, true)
	var b strings.Builder
	for _, line := range header {
		b.WriteString(line + "\n")
	}
	b.WriteString(panel + "\n")
	b.WriteString(a.footerLine(w))
	return strings.TrimSuffix(b.String(), "\n")
}

// previewPanel draws the right side, scrolled when expanded.
func (a *App) previewPanel(width, height int, full bool) string {
	p := a.preview()
	title := p.title
	inner := panelRows(height)
	start := 0
	if full {
		if a.scroll > len(p.lines)-inner {
			a.scroll = max(0, len(p.lines)-inner)
		}
		if a.scroll < 0 {
			a.scroll = 0
		}
		start = a.scroll
	}
	var lines []string
	for i := start; i < len(p.lines) && len(lines) < inner; i++ {
		lines = append(lines, p.lines[i])
	}
	if len(lines) == 0 && len(p.lines) == 0 {
		lines = append(lines, a.Theme.Muted("Nothing selected."))
	}
	return a.panel(title, full || a.focus != tui.PanelRuns, width, height, lines)
}

func (a *App) runPanel(width, height int) string {
	e := a.Runs.Selected()
	if e == nil {
		return a.panel("Run", a.focus == tui.PanelRuns, width, height, []string{a.Theme.Muted("No run selected.")})
	}
	text := a.transcriptOf(e)
	if e.Run != nil {
		text = e.Run.Render()
	} else {
		text = run.Plain(text)
	}
	raw := strings.Split(strings.TrimRight(text, "\n"), "\n")
	var lines []string
	for _, line := range raw {
		lines = append(lines, line)
	}
	if len(lines) == 0 || len(lines) == 1 && lines[0] == "" {
		lines = []string{a.Theme.Muted("No output.")}
	}
	if e.Run == nil {
		if inner := panelRows(height); inner > 0 && len(lines) > inner {
			lines = lines[len(lines)-inner:]
		}
	}
	title := a.runPaneTitle(e)
	return a.panel(title, a.focus == tui.PanelRuns, width, height, lines)
}

func (a *App) footerLine(width int) string {
	if a.Export != nil {
		return cut(a.Theme.Accent("export to "+a.Export.Text+" · enter save · esc cancel"), width)
	}
	if p := a.ConfirmPrompt(); p != "" {
		return cut(a.Theme.Error(p), width)
	}
	if a.Runs.KeyTarget() != nil {
		return cut(a.Theme.Muted("keys go to the run · ctrl-g leave · ctrl-t takeover"), width)
	}
	if a.expanded {
		if a.focus == tui.PanelRuns {
			return cut(a.Theme.Muted("j/k scroll · esc back · q quit"), width)
		}
		return cut(a.Theme.Muted("j/k scroll · esc back · q quit"), width)
	}
	key := func(action tui.Action) string {
		ks := a.Bindings.Keys(action)
		if len(ks) == 0 {
			return ""
		}
		return ks[0].String()
	}
	var hints []string
	switch a.focus {
	case tui.PanelFindings:
		hints = []string{key(tui.ActionPalette) + " palette", key(tui.ActionHelp) + " help", "enter open", "n/s/d write", "e edit", "v validate", "q quit"}
	case tui.PanelPages:
		hints = []string{key(tui.ActionPalette) + " palette", key(tui.ActionHelp) + " help", "enter open", "n/d write", "e edit", "q quit"}
	case tui.PanelScope:
		hints = []string{key(tui.ActionPalette) + " palette", key(tui.ActionHelp) + " help", "enter open", "n/d write", "e edit", "q quit"}
	case tui.PanelEvidence:
		hints = []string{key(tui.ActionPalette) + " palette", key(tui.ActionHelp) + " help", "enter open", "a/P write"}
		if e := a.selectedEvidence(); e != nil && e.Record.File != "" && isTextFile(e.Record.File) {
			hints = append(hints, "e edit")
		}
		hints = append(hints, "q quit")
	case tui.PanelProblems:
		hints = []string{key(tui.ActionPalette) + " palette", key(tui.ActionHelp) + " help", "enter open", "j/k move", "e edit", "v validate", "q quit"}
	case tui.PanelRuns:
		if e := a.Runs.Selected(); e == nil || e.IsLive() {
			hints = []string{"enter keys", "f takeover", "x kill", "tab focus", "q quit"}
		} else {
			hints = []string{"enter open", "r rerun", "x delete", "tab focus", "q quit"}
		}
	}
	return cut(a.Theme.Muted(" "+strings.Join(hints, " · ")), width)
}

// panelPadding is the blank rows a panel keeps inside its top and bottom
// border. A box too short for them drops the padding instead of a row.
func panelPadding(h int) int {
	if h >= 7 {
		return 1
	}
	return 0
}

// panelRows is how many content rows fit in a panel of height h.
func panelRows(h int) int {
	return max(0, h-2-2*panelPadding(h))
}

// panel draws a rounded panel with a title and already-styled content.
func (a *App) panel(title string, focused bool, w, h int, lines []string) string {
	return a.panelBottom(title, "", focused, w, h, lines)
}

// panelBottom draws a panel with a faint line in its bottom border.
func (a *App) panelBottom(title, bottomText string, focused bool, w, h int, lines []string) string {
	w = max(4, w)
	h = max(3, h)
	inner := w - 2
	contentW := max(1, inner-2)
	border := a.Theme.Style(tui.TokenBorder)
	if focused {
		border = a.Theme.Style(tui.TokenBorderFocus)
	}
	titleStyle := a.Theme.Muted
	if focused {
		titleStyle = func(s string) string { return a.Theme.Accent(a.Theme.Bold(s)) }
	}
	title = termCut(title, max(inner-4, 1))
	top := "╭─ " + titleStyle(title) + " "
	if termWidth("╭─ "+title+" ") < w-1 {
		top += strings.Repeat("─", w-1-termWidth("╭─ "+title+" "))
	}
	top = termCut(top, w-1) + "╮"
	bottom := "╰" + strings.Repeat("─", max(inner, 0)) + "╯"
	if bottomText != "" {
		label := " " + bottomText + " "
		label = termCut(label, max(inner-2, 1))
		left := "╰─" + a.Theme.Muted(label)
		pad := max(0, w-termWidth(left)-1)
		bottom = left + strings.Repeat("─", pad) + "╯"
	}
	var b strings.Builder
	b.WriteString(border.Render(top))
	b.WriteByte('\n')
	vpad := panelPadding(h)
	contentRows := h - 2 - 2*vpad
	for i := 0; i < h-2; i++ {
		line := ""
		if row := i - vpad; row >= 0 && row < contentRows && row < len(lines) {
			line = lines[row]
		}
		line = termCut(line, contentW)
		b.WriteString(border.Render("│"))
		b.WriteByte(' ')
		b.WriteString(pad(line, contentW))
		b.WriteByte(' ')
		b.WriteString(border.Render("│"))
		if i < h-3 {
			b.WriteByte('\n')
		}
	}
	if h > 2 {
		b.WriteByte('\n')
	}
	b.WriteString(border.Render(bottom))
	return b.String()
}

// listWindow returns the first row to draw and how many rows fit.
func listWindow(cursor, n, height int) (start, count int) {
	if height <= 0 {
		return 0, 0
	}
	start = 0
	if cursor >= height {
		start = cursor - height + 1
	}
	if start > max(0, n-height) {
		start = max(0, n-height)
	}
	return start, min(height, n-start)
}

// selectedRow paints one highlighted row with the panel's selection mark.
func (a *App) selectedRow(text string, width int) string {
	text = termCut("▌"+text, width)
	if width > 0 && ansi.StringWidth(text) < width {
		text += strings.Repeat(" ", width-ansi.StringWidth(text))
	}
	return a.Theme.Selected().Render(text)
}

func (a *App) runsTitle() string {
	title := "Runs"
	if n := a.Runs.NewCount(); n > 0 {
		title += fmt.Sprintf(" · %d new", n)
	}
	if n := a.Runs.FailedNewCount(); n > 0 {
		title += fmt.Sprintf(" · %d ✘", n)
	}
	return title
}

func (a *App) evidenceCountsText() string {
	files, missing, orphans := a.Report.EvidenceCounts()
	title := fmt.Sprintf("%d %s", files, plural(files, "file"))
	if missing > 0 {
		title += fmt.Sprintf(" · %d missing", missing)
	}
	if orphans > 0 {
		title += fmt.Sprintf(" · %d %s", orphans, plural(orphans, "orphan"))
	}
	return title
}

func (a *App) scopeTitle() string {
	title := fmt.Sprintf("Scope  %d %s", len(a.Report.Scope), plural(len(a.Report.Scope), "row"))
	if n := len(a.Report.MissingScope()); n > 0 {
		title += fmt.Sprintf(" · %d missing", n)
	}
	return title
}

func (a *App) findingsTitle() string {
	title := "Findings"
	for _, c := range a.Report.SeverityCounts() {
		title += fmt.Sprintf("  %d %s", c.Count, c.Severity)
	}
	return title
}

func (a *App) findingRows(height, width int) []string {
	if len(a.Report.Findings) == 0 {
		return []string{a.Theme.Muted("No findings yet.")}
	}
	start, count := listWindow(a.findingsSel, len(a.Report.Findings), height)
	var out []string
	for i := start; i < start+count; i++ {
		f := &a.Report.Findings[i]
		line := a.Theme.Muted(f.ID+" ") + a.severityText(string(f.Severity)) + " " + a.Theme.Paint(tui.TokenText, f.Title)
		if i == a.findingsSel {
			line = a.selectedRow(line, width)
		}
		out = append(out, line)
	}
	return out
}

func (a *App) problemRows(height, width int) []string {
	if len(a.Report.Problems) == 0 {
		return []string{a.Theme.Paint(tui.TokenOK, "No problems.")}
	}
	start, count := listWindow(a.problemsSel, len(a.Report.Problems), height)
	var out []string
	for i := start; i < start+count; i++ {
		p := &a.Report.Problems[i]
		mark := a.Theme.Error("✘ error")
		if !p.IsError() {
			mark = a.Theme.Style(tui.TokenWarn).Render("▲ warning")
		}
		loc := problemLocation(*p)
		room := max(1, width-termWidth(mark)-termWidth(loc)-5)
		msg := termCut(p.Rule+": "+p.Message, room)
		line := mark + " " + a.Theme.Paint(tui.TokenText, msg) + "  " + a.Theme.Muted(loc)
		if p.Stale != "" {
			line = a.Theme.Faint(termCut("stale  "+p.Rule+": "+p.Message+"  "+loc, width))
		}
		if i == a.problemsSel {
			line = a.selectedRow(line, width)
		}
		out = append(out, line)
	}
	return out
}

func (a *App) runRows(height, width int) []string {
	items := a.Runs.List.Items()
	if len(items) == 0 {
		return []string{a.Theme.Muted("No runs yet.")}
	}
	cursor := a.Runs.List.Cursor()
	start, count := listWindow(cursor, len(items), height)
	var out []string
	for i := start; i < start+count; i++ {
		item := items[i]
		line := item.State + " " + item.Meta + " " + item.Title
		if e, ok := item.Data.(*Entry); ok {
			if e.New {
				line = "● " + line
			}
			if e.Earlier {
				line = a.Theme.Faint(line)
			}
		}
		if i == cursor {
			line = a.selectedRow(line, width)
		}
		out = append(out, line)
	}
	return out
}

func (a *App) takeoverView(e *Entry) string {
	h := max(1, a.Height)
	w := max(1, a.Width)
	lines := strings.Split(strings.TrimRight(e.Run.Render(), "\n"), "\n")
	var b strings.Builder
	for i := 0; i < h-1; i++ {
		line := ""
		if i < len(lines) {
			line = cut(lines[i], w)
		}
		b.WriteString(pad(line, w))
		b.WriteByte('\n')
	}
	b.WriteString(cut(MarkOf(e).Text+" "+e.Label, w))
	return b.String()
}

func (a *App) transcriptView(e *Entry) string {
	h := max(1, a.Height)
	w := max(1, a.Width)
	lines := a.transcriptLines(e)
	view := max(1, h-1)
	if a.scroll > len(lines)-view {
		a.scroll = max(0, len(lines)-view)
	}
	if a.scroll < 0 {
		a.scroll = 0
	}
	var b strings.Builder
	b.WriteString(a.Theme.Bold(cut("transcript · "+e.Label+" · esc back", w)))
	b.WriteByte('\n')
	for i := a.scroll; i < len(lines) && i < a.scroll+view; i++ {
		b.WriteString(cut(lines[i], w))
		if i < a.scroll+view-1 && i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (a *App) transcriptLines(e *Entry) []string {
	if e == nil {
		return nil
	}
	text := strings.TrimRight(run.Plain(a.transcriptOf(e)), "\n")
	if text == "" {
		return []string{"(no output)"}
	}
	return strings.Split(text, "\n")
}

func cut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

func pad(s string, w int) string {
	if width := ansi.StringWidth(s); width < w {
		return s + strings.Repeat(" ", w-width)
	}
	return s
}

func termWidth(s string) int { return ansi.StringWidth(s) }
func termCut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// Legacy helpers kept for the run-only tests' layout.
func box(title, content string, w, h int) string {
	w = max(4, w)
	h = max(3, h)
	inner := w - 2
	top := "╭─ " + title + " "
	if len([]rune(top)) < w-1 {
		top += strings.Repeat("─", w-1-len([]rune(top)))
	}
	top = cut(top, w-1) + "╮"
	bottom := "╰" + strings.Repeat("─", w-2) + "╯"
	lines := strings.Split(content, "\n")
	var b strings.Builder
	b.WriteString(top)
	b.WriteByte('\n')
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		b.WriteString("│")
		b.WriteString(pad(cut(line, inner), inner))
		b.WriteString("│")
		if i < h-3 {
			b.WriteByte('\n')
		}
	}
	if h > 2 {
		b.WriteByte('\n')
	}
	b.WriteString(bottom)
	return b.String()
}

// portText/protoText read a scope row's optional parts.
