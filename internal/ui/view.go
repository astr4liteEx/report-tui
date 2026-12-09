package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const leftWidth = 22

// View draws the terminal-host screen. During a raw takeover Bubble Tea's own
// output is dropped by the terminal gate, so there is nothing to draw.
func (a *App) View() string {
	if a.Runs.InRawTakeover() {
		return ""
	}
	if a.Runs.TakeoverID != 0 {
		if e := a.Runs.Takeover(); e != nil && e.Style == Emulated {
			return a.takeoverView(e)
		}
	}
	if e := a.Runs.Selected(); e != nil && e.Expanded {
		return a.transcriptView(e)
	}
	return a.homeView()
}

func (a *App) homeView() string {
	h := max(1, a.Height)
	w := max(20, a.Width)
	var b strings.Builder
	header := fmt.Sprintf("rpt-tui  Runs  %d live", a.LiveCount())
	b.WriteString(a.Theme.Bold(cut(header, w)))
	b.WriteByte('\n')
	bodyH := max(3, h-2)
	left := a.runsLines(bodyH-2, leftWidth-4)
	if left == "" {
		left = "No runs yet."
	}
	rightW := max(12, w-leftWidth)
	leftBlock := box("Runs", left, leftWidth, bodyH)
	rightBlock := box(a.titleOf(a.Runs.Selected()), a.previewLines(a.Runs.Selected(), bodyH-2, rightW-4), rightW, bodyH)
	ll := strings.Split(leftBlock, "\n")
	rr := strings.Split(rightBlock, "\n")
	for i := 0; i < bodyH; i++ {
		var l, r string
		if i < len(ll) {
			l = ll[i]
		}
		if i < len(rr) {
			r = rr[i]
		}
		b.WriteString(pad(l, leftWidth))
		b.WriteString(r)
		b.WriteByte('\n')
	}
	status := a.statusLine()
	b.WriteString(cut(status, w))
	return strings.TrimSuffix(b.String(), "\n")
}

func (a *App) statusLine() string {
	if p := a.ConfirmPrompt(); p != "" {
		return a.Theme.Error(p)
	}
	switch {
	case a.Runs.TakeoverID != 0:
		return a.Theme.Muted("ctrl-t pane · ctrl-g leave · x kill")
	case a.Runs.KeyTarget() != nil:
		return a.Theme.Muted("run has the keys · ctrl-g leave · ctrl-t takeover")
	default:
		return a.Theme.Muted("enter open · f takeover · x kill/delete · q quit")
	}
}

func (a *App) titleOf(e *Entry) string {
	if e == nil {
		return "No run"
	}
	return e.Label
}

func (a *App) runsLines(height, width int) string {
	items := a.Runs.List.Items()
	if len(items) == 0 {
		return ""
	}
	cursor := a.Runs.List.Cursor()
	start := max(0, cursor-height+1)
	var out []string
	for i := start; i < len(items) && len(out) < height; i++ {
		item := items[i]
		e, _ := item.Data.(*Entry)
		mark := "    "
		if e != nil {
			mark = MarkOf(e).Text
		}
		line := mark + " " + item.Meta + " " + item.Title
		line = cut(line, width)
		if i == cursor {
			line = a.Theme.Selected().Render(line)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func (a *App) previewLines(e *Entry, height, width int) string {
	if e == nil || e.Run == nil {
		return "No run selected."
	}
	raw := e.Run.Render()
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	var out []string
	for i := 0; i < len(lines) && len(out) < height; i++ {
		out = append(out, cut(lines[i], width))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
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
	if e.Scroll > len(lines)-view {
		e.Scroll = max(0, len(lines)-view)
	}
	if e.Scroll < 0 {
		e.Scroll = 0
	}
	var b strings.Builder
	b.WriteString(a.Theme.Bold(cut("transcript · "+e.Label+" · esc back", w)))
	b.WriteByte('\n')
	for i := e.Scroll; i < len(lines) && i < e.Scroll+view; i++ {
		b.WriteString(cut(lines[i], w))
		if i < e.Scroll+view-1 && i < len(lines)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (a *App) transcriptLines(e *Entry) []string {
	if e == nil || e.Run == nil {
		return nil
	}
	text := strings.TrimRight(e.Run.PlainTranscript(), "\n")
	if text == "" {
		return []string{"(no output)"}
	}
	return strings.Split(text, "\n")
}

// HandleExpandedKey scrolls a full transcript. It reports whether the key was
// used.
func (a *App) handleExpandedKey(msg tea.KeyPressMsg) bool {
	e := a.Runs.Selected()
	if e == nil || !e.Expanded {
		return false
	}
	k := tea.Key(msg)
	view := max(1, a.Height-2)
	lines := a.transcriptLines(e)
	switch {
	case k.Code == tea.KeyEsc:
		e.Expanded = false
	case k.Code == tea.KeyUp || k.Text == "k":
		if e.Scroll > 0 {
			e.Scroll--
		}
	case k.Code == tea.KeyDown || k.Text == "j":
		if e.Scroll < len(lines)-view {
			e.Scroll++
		}
	case k.Text == "g":
		e.Scroll = 0
	case k.Text == "G":
		e.Scroll = max(0, len(lines)-view)
	default:
		return false
	}
	return true
}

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
