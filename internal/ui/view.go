// Drawing: the header, the view's left panels, the right preview (or run
// pane), the footer hints and the full-width preview.
package ui

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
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

// The main views draw the header's lines, one blank row, the boxes and the
// footer line, and every box keeps one blank row under its top border (none
// above its bottom border). A short screen gives rows up in this order: the
// boxes' blank rows, all at once so boxes side by side start their content on
// the same row; then the header's blank row; then content rows.
const (
	mainMinRows    = 3 // the main list's rows before any blank row is kept
	problemMaxRows = 5 // Problems shows up to five problems, as the Rust screen
	runMinRows     = 3 // Runs keeps room for three runs, as the Rust screen
	runMaxRows     = 4
)

// frame is one screen's vertical layout.
type frame struct {
	header int // the header's lines: title, banner, toast and notices
	gap    int // blank rows between the header and the boxes
	body   int // rows for the boxes
	pad    int // blank rows under every box's top border
}

// headerExtra is how many header lines follow the title line.
func (a *App) headerExtra() int {
	extra := a.bannerLines()
	if a.toast != "" {
		extra++
	}
	return extra + len(a.Notices)
}

func (a *App) bannerLines() int {
	if a.Report != nil && a.Report.Banner() != "" {
		return 1
	}
	return 0
}

// frame is the current screen's layout.
func (a *App) frame() frame { return a.frameFor(a.Height, a.headerExtra()) }

// frameFor lays out height rows whose header has extra lines after its title.
// The blank rows are kept only when the tallest left column (Findings over
// Problems and Runs, at their wanted sizes) still fits, so every view at one
// size keeps the same rows and switching views never moves a box.
func (a *App) frameFor(height, extra int) frame {
	f := frame{header: 1 + extra}
	space := max(3, height-f.header-1)
	stack := func(pad int) int {
		return boxHeight(mainMinRows, pad) + boxHeight(a.problemRowsWanted(), pad) + boxHeight(a.runRowsWanted(), pad)
	}
	switch {
	case stack(1)+1 <= space:
		f.gap, f.pad = 1, 1
	case stack(0)+1 <= space:
		f.gap = 1
	}
	f.body = space - f.gap
	return f
}

// problemRowsWanted is the Problems list's rows: one per problem, from one
// (for "No problems.") to five.
func (a *App) problemRowsWanted() int {
	n := 0
	if a.Report != nil {
		n = len(a.Report.Problems)
	}
	return min(max(n, 1), problemMaxRows)
}

// runRowsWanted is the Runs list's rows: one per run, from three to four.
func (a *App) runRowsWanted() int {
	return min(max(len(a.Runs.Entries), runMinRows), runMaxRows)
}

// leftHeights splits the body into the Findings/Pages list, Problems and
// Runs. frameFor kept the blank rows only where all three fit; a screen too
// short even without them shrinks Runs to its runs and the main list to one
// row, then gives every box one row.
func (a *App) leftHeights(f frame) (mainH, probH, runsH int) {
	probH = boxHeight(a.problemRowsWanted(), f.pad)
	runsH = boxHeight(a.runRowsWanted(), f.pad)
	mainH = f.body - probH - runsH
	if mainH >= boxHeight(mainMinRows, f.pad) {
		return mainH, probH, runsH
	}
	runsH = boxHeight(min(max(len(a.Runs.Entries), 1), runMaxRows), f.pad)
	mainH = f.body - probH - runsH
	if mainH >= boxHeight(1, f.pad) {
		return mainH, probH, runsH
	}
	return max(3, f.body-6), 3, 3
}

// mainHeights splits the body into the Scope/Evidence list and Runs, falling
// back as leftHeights does.
func (a *App) mainHeights(f frame) (mainH, runsH int) {
	runsH = boxHeight(a.runRowsWanted(), f.pad)
	mainH = f.body - runsH
	if mainH >= boxHeight(mainMinRows, f.pad) {
		return mainH, runsH
	}
	runsH = boxHeight(min(max(len(a.Runs.Entries), 1), runMaxRows), f.pad)
	mainH = f.body - runsH
	if mainH >= boxHeight(1, f.pad) {
		return mainH, runsH
	}
	return 3, max(3, f.body-3)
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
	f := a.frame()
	bodyH := f.body
	leftW := a.leftWidth()
	if w < 50 {
		leftW = max(12, w/3)
	}
	rightW := max(14, w-leftW)

	var left []string
	var right []string
	switch a.current {
	case ViewFindings, ViewPages:
		mainH, probH, runsH := a.leftHeights(f)
		var main string
		if a.current == ViewPages {
			main = a.panel("Pages", a.focus == tui.PanelPages, leftW, mainH, f.pad, a.pageRows(boxRows(mainH, f.pad), leftW-4))
		} else {
			main = a.panel(a.findingsTitle(), a.focus == tui.PanelFindings, leftW, mainH, f.pad, a.findingRows(boxRows(mainH, f.pad), leftW-4))
		}
		left = append(left, strings.Split(main, "\n")...)
		left = append(left, strings.Split(a.panel("Problems", a.focus == tui.PanelProblems, leftW, probH, f.pad, a.problemRows(boxRows(probH, f.pad), leftW-4)), "\n")...)
		left = append(left, strings.Split(a.panel(a.runsTitle(), a.focus == tui.PanelRuns, leftW, runsH, f.pad, a.runRows(boxRows(runsH, f.pad), leftW-4)), "\n")...)
	default:
		mainH, runsH := a.mainHeights(f)
		var main string
		if a.current == ViewScope {
			main = a.panel(a.scopeTitle(), a.focus == tui.PanelScope, leftW, mainH, f.pad, a.scopeRows(boxRows(mainH, f.pad), leftW-4))
		} else {
			main = a.panelBottom("Evidence", a.evidenceCountsText(), a.focus == tui.PanelEvidence, leftW, mainH, f.pad, a.evidenceRows(boxRows(mainH, f.pad), leftW-4))
		}
		left = append(left, strings.Split(main, "\n")...)
		left = append(left, strings.Split(a.panel(a.runsTitle(), a.focus == tui.PanelRuns, leftW, runsH, f.pad, a.runRows(boxRows(runsH, f.pad), leftW-4)), "\n")...)
	}

	if a.focus == tui.PanelRuns {
		right = strings.Split(a.runPanel(rightW, bodyH, f.pad), "\n")
	} else {
		right = strings.Split(a.previewPanel(rightW, bodyH, f.pad, false), "\n")
	}
	var b strings.Builder
	for _, line := range header {
		b.WriteString(line + "\n")
	}
	for i := 0; i < f.gap; i++ {
		b.WriteString("\n")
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
	f := a.frame()
	panel := a.previewPanel(w, f.body, f.pad, true)
	var b strings.Builder
	for _, line := range header {
		b.WriteString(line + "\n")
	}
	for i := 0; i < f.gap; i++ {
		b.WriteString("\n")
	}
	b.WriteString(panel + "\n")
	b.WriteString(a.footerLine(w))
	return strings.TrimSuffix(b.String(), "\n")
}

// previewPanel draws the right side, scrolled when expanded.
func (a *App) previewPanel(width, height, pad int, full bool) string {
	p := a.preview()
	title := p.title
	inner := boxRows(height, pad)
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
	return a.panel(title, full || a.focus != tui.PanelRuns, width, height, pad, lines)
}

func (a *App) runPanel(width, height, pad int) string {
	e := a.Runs.Selected()
	if e == nil {
		return a.panel("Run", a.focus == tui.PanelRuns, width, height, pad, []string{a.Theme.Muted("No run selected.")})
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
		if inner := boxRows(height, pad); inner > 0 && len(lines) > inner {
			lines = lines[len(lines)-inner:]
		}
	}
	title := a.runPaneTitle(e)
	return a.panel(title, a.focus == tui.PanelRuns, width, height, pad, lines)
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

// boxHeight is the height of a box with rows of content and pad blank rows
// under its top border.
func boxHeight(rows, pad int) int { return rows + 2 + pad }

// boxRows is how many content rows fit in a box of height h with pad.
func boxRows(h, pad int) int { return max(0, h-2-pad) }

// boxPadding is the blank row a box sized on its own, such as an overlay,
// keeps under its top border: one while at least three content rows remain,
// none in a shorter box, which keeps its rows instead.
func boxPadding(h int) int {
	if h >= 6 {
		return 1
	}
	return 0
}

// panel draws a rounded panel with a title and already-styled content, vpad
// blank rows under its top border and the content down to its bottom border.
func (a *App) panel(title string, focused bool, w, h, vpad int, lines []string) string {
	return a.panelBottom(title, "", focused, w, h, vpad, lines)
}

// panelBottom draws a panel with a faint line in its bottom border.
func (a *App) panelBottom(title, bottomText string, focused bool, w, h, vpad int, lines []string) string {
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
	vpad = min(max(vpad, 0), h-2)
	for i := 0; i < h-2; i++ {
		line := ""
		if row := i - vpad; row >= 0 && row < len(lines) {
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
		return []string{a.staleEmpty(report.PartFindings, "No findings yet.")}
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
		return []string{a.staleEmpty(report.PartProblems, "No problems.")}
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
