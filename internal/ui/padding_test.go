package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/charmbracelet/x/ansi"
)

type boxRect struct {
	top, bottom int
	left, right int
}

// findBox finds the rounded box whose top border names marker and returns its
// cell corners.
func findBox(t *testing.T, lines []string, marker string) boxRect {
	t.Helper()
	for y, line := range lines {
		if !strings.Contains(line, marker) {
			continue
		}
		runes := []rune(line)
		left := -1
		for i, r := range runes {
			if r == '╭' && strings.HasPrefix(string(runes[i:]), marker) {
				left = i
				break
			}
		}
		if left < 0 {
			continue
		}
		if b, ok := boxAt(lines, y, left); ok {
			return b
		}
	}
	t.Fatalf("no box named %q:\n%s", marker, strings.Join(lines, "\n"))
	return boxRect{}
}

// boxAt reads the box whose top-left corner is at row y, column left.
func boxAt(lines []string, y, left int) (boxRect, bool) {
	runes := []rune(lines[y])
	if left >= len(runes) || runes[left] != '╭' {
		return boxRect{}, false
	}
	right := -1
	for i := left + 1; i < len(runes); i++ {
		if runes[i] == '╮' {
			right = i
			break
		}
	}
	if right < 0 {
		return boxRect{}, false
	}
	for bottom := y + 1; bottom < len(lines); bottom++ {
		row := []rune(lines[bottom])
		if left < len(row) && row[left] == '╰' {
			return boxRect{top: y, bottom: bottom, left: left, right: right}, true
		}
	}
	return boxRect{}, false
}

func boxInside(lines []string, b boxRect, row int) string {
	if row < 0 || row >= len(lines) {
		return ""
	}
	runes := []rune(lines[row])
	if b.left+1 > len(runes) || b.right > len(runes) {
		return ""
	}
	return string(runes[b.left+1 : b.right])
}

func assertInsideBlank(t *testing.T, lines []string, b boxRect, row int) {
	t.Helper()
	if got := boxInside(lines, b, row); strings.TrimSpace(got) != "" {
		t.Fatalf("inside row %d is not blank: %q\n%s", row, got, strings.Join(lines, "\n"))
	}
}

// firstFilled is the first row inside b that shows something.
func firstFilled(lines []string, b boxRect) int {
	for y := b.top + 1; y < b.bottom; y++ {
		if strings.TrimSpace(boxInside(lines, b, y)) != "" {
			return y
		}
	}
	return -1
}

func screenLines(a *App) []string {
	return strings.Split(strings.TrimRight(screen(a), "\n"), "\n")
}

// topBoxes returns the top-left box and the right box, whose top borders
// share the first row under the header and its blank row.
func topBoxes(t *testing.T, a *App, lines []string) (left, right boxRect) {
	t.Helper()
	f := a.frame()
	row := f.header + f.gap
	left, ok := boxAt(lines, row, 0)
	if !ok {
		t.Fatalf("no box at row %d, column 0:\n%s", row, strings.Join(lines, "\n"))
	}
	right, ok = boxAt(lines, row, left.right+1)
	if !ok {
		t.Fatalf("no right box at row %d, column %d:\n%s", row, left.right+1, strings.Join(lines, "\n"))
	}
	return left, right
}

// mainScreens visits every main view: the four views, Problems and Runs, and
// the expanded preview.
func mainScreens(t *testing.T, a *App, check func(name string)) {
	t.Helper()
	for _, v := range allViews {
		a.setView(v)
		check(v.name())
	}
	a.setView(ViewFindings)
	a.setFocus(tui.PanelProblems)
	check("Problems")
	a.setFocus(tui.PanelRuns)
	check("Runs")
	a.setFocus(tui.PanelFindings)
	a.expanded = true
	check("expanded preview")
	a.expanded = false
}

// TestBoxesKeepTopPaddingOnlyAt80x24 is the regression test for the padding
// review: one blank row under each box's top border, none above the bottom
// border, so a full box's last row sits on the border.
func TestBoxesKeepTopPaddingOnlyAt80x24(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 24)
	lines := screenLines(f.app)
	if len(lines) != 24 {
		t.Fatalf("screen has %d lines, want 24", len(lines))
	}
	for _, name := range []string{"╭─ Findings", "╭─ Problems", "╭─ Runs", "╭─ Preview"} {
		b := findBox(t, lines, name)
		assertInsideBlank(t, lines, b, b.top+1)
		if strings.TrimSpace(boxInside(lines, b, b.top+2)) == "" {
			t.Fatalf("%s has no content after its top padding:\n%s", name, strings.Join(lines, "\n"))
		}
	}
	// Problems is sized to its two problems and the preview overflows: both
	// end on the row above their bottom border.
	for _, name := range []string{"╭─ Problems", "╭─ Preview"} {
		b := findBox(t, lines, name)
		if strings.TrimSpace(boxInside(lines, b, b.bottom-1)) == "" {
			t.Fatalf("%s keeps a blank row above its bottom border:\n%s", name, strings.Join(lines, "\n"))
		}
	}
	out := screen(f.app)
	if !strings.Contains(out, "✘ error") || !strings.Contains(out, "▲ warning") {
		t.Fatalf("padding lost a problem row:\n%s", out)
	}
	// 24 rows: header, its blank row and the footer leave 21; the panel's
	// borders and the blank row under its top border leave 18.
	if got := f.app.RunSize().Rows; got != 18 {
		t.Fatalf("pane rows = %d, want 18 (the right panel's content rows)", got)
	}
}

// TestPanelFillsDownToItsBottomBorder checks the drawing itself: with as many
// lines as fit, the last one is directly above the bottom border.
func TestPanelFillsDownToItsBottomBorder(t *testing.T) {
	f := newFixture(t)
	var content []string
	for i := 1; i <= boxRows(8, 1); i++ {
		content = append(content, fmt.Sprintf("row %d", i))
	}
	lines := strings.Split(screenOf(f.app.panel("Box", false, 20, 8, 1, content)), "\n")
	if len(lines) != 8 {
		t.Fatalf("panel has %d lines, want 8", len(lines))
	}
	b := boxRect{top: 0, bottom: 7, left: 0, right: 19}
	assertInsideBlank(t, lines, b, 1)
	if got := strings.TrimSpace(boxInside(lines, b, 2)); got != "row 1" {
		t.Fatalf("first row = %q", got)
	}
	if got := strings.TrimSpace(boxInside(lines, b, 6)); got != "row 5" {
		t.Fatalf("row above the bottom border = %q", got)
	}
	// Without padding the content starts under the border.
	lines = strings.Split(screenOf(f.app.panel("Box", false, 20, 8, 0, content)), "\n")
	if got := strings.TrimSpace(boxInside(lines, b, 1)); got != "row 1" {
		t.Fatalf("unpadded first row = %q", got)
	}
}

// TestHeaderGapInEveryMainView is the regression test for the header sitting
// on the boxes: one blank row under the header in every main view at 80x24,
// still there when a short screen drops the boxes' padding, and gone before
// a content row on a shorter one.
func TestHeaderGapInEveryMainView(t *testing.T) {
	for _, tc := range []struct {
		w, h     int
		gap, pad bool
	}{
		{80, 24, true, true},
		{120, 36, true, true},
		{80, 18, true, false},
		{80, 12, false, false},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			f := newFixture(t)
			f.app.SetSize(tc.w, tc.h)
			mainScreens(t, f.app, func(name string) {
				lines := screenLines(f.app)
				if len(lines) != tc.h {
					t.Fatalf("%s: %d lines, want %d", name, len(lines), tc.h)
				}
				border := 1
				if tc.gap {
					if strings.TrimSpace(lines[1]) != "" {
						t.Fatalf("%s: no blank row under the header:\n%s", name, strings.Join(lines, "\n"))
					}
					border = 2
				}
				if !strings.HasPrefix(lines[border], "╭") {
					t.Fatalf("%s: boxes do not start on row %d:\n%s", name, border, strings.Join(lines, "\n"))
				}
				b, ok := boxAt(lines, border, 0)
				if !ok {
					t.Fatalf("%s: no box on row %d", name, border)
				}
				if blank := strings.TrimSpace(boxInside(lines, b, border+1)) == ""; blank != tc.pad {
					t.Fatalf("%s: blank row under the top border = %v, want %v:\n%s", name, blank, tc.pad, strings.Join(lines, "\n"))
				}
			})
		})
	}
}

// TestHeaderGapFollowsTheHeadersOwnLines keeps the blank row under a toast,
// which is the header's last line while it shows.
func TestHeaderGapFollowsTheHeadersOwnLines(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 24)
	f.app.toast = "invented toast"
	lines := screenLines(f.app)
	if !strings.Contains(lines[1], "invented toast") || strings.TrimSpace(lines[2]) != "" || !strings.HasPrefix(lines[3], "╭") {
		t.Fatalf("toast, blank row and boxes are not in order:\n%s", strings.Join(lines, "\n"))
	}
	if len(lines) != 24 {
		t.Fatalf("screen has %d lines, want 24", len(lines))
	}
}

// TestShortTerminalDropsBlankRowsBeforeContentRows keeps the short-screen
// fallback: without room, the boxes lose their blank rows and the header its
// blank row, and both problem rows still show.
func TestShortTerminalDropsBlankRowsBeforeContentRows(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 12)
	out := screen(f.app)
	lines := screenLines(f.app)
	if len(lines) != 12 {
		t.Fatalf("screen has %d lines, want 12:\n%s", len(lines), out)
	}
	for _, line := range lines {
		if termWidth(line) > 80 {
			t.Fatalf("line is wider than 80 cells: %q", line)
		}
	}
	if !strings.HasPrefix(lines[1], "╭") {
		t.Fatalf("the short screen kept the header's blank row:\n%s", out)
	}
	b := findBox(t, lines, "╭─ Problems")
	if got := boxInside(lines, b, b.top+1); strings.TrimSpace(got) == "" {
		t.Fatalf("the short Problems box has padding instead of a row:\n%s", out)
	}
	if !strings.Contains(out, "✘ error") || !strings.Contains(out, "▲ warning") {
		t.Fatalf("the short screen lost a problem row:\n%s", out)
	}
	// The screen between keeps the header's blank row and drops the boxes'.
	f.app.SetSize(80, 18)
	lines = screenLines(f.app)
	b = findBox(t, lines, "╭─ Problems")
	if strings.TrimSpace(lines[1]) != "" || strings.TrimSpace(boxInside(lines, b, b.top+1)) == "" {
		t.Fatalf("80x18 should keep the header's blank row only:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(screen(f.app), "▲ warning") {
		t.Fatalf("80x18 lost a problem row:\n%s", screen(f.app))
	}
}

// TestSideBySideBoxesStartTheirRowsTogether: the top-left box and the right
// box always share their padding, so their first rows line up, in every view
// and at sizes that keep or drop the padding.
func TestSideBySideBoxesStartTheirRowsTogether(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 36}, {80, 20}, {80, 19}, {80, 18}, {80, 12}, {100, 16}} {
		f := newFixture(t)
		f.app.SetSize(size[0], size[1])
		mainScreens(t, f.app, func(name string) {
			if f.app.expanded {
				return
			}
			lines := screenLines(f.app)
			left, right := topBoxes(t, f.app, lines)
			if l, r := firstFilled(lines, left), firstFilled(lines, right); l != r || l < 0 {
				t.Fatalf("%dx%d %s: first rows %d and %d differ:\n%s", size[0], size[1], name, l, r, strings.Join(lines, "\n"))
			}
		})
	}
}

// TestRunPaneFollowsTheLayout: the emulated pane is the right panel's inside,
// at every size, after the layout drops its blank rows for a growing Runs
// list, and a run's first cell is drawn where mouse events are measured from.
func TestRunPaneFollowsTheLayout(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct{ w, h, rows int }{
		{80, 24, 18}, // 24 - header - blank - footer - borders - padding
		{120, 36, 30},
		{80, 18, 13}, // the boxes' blank rows go first
		{80, 12, 8},  // then the header's
	} {
		f.app.SetSize(tc.w, tc.h)
		frame := f.app.frame()
		if got := f.app.RunSize().Rows; got != tc.rows || got != boxRows(frame.body, frame.pad) {
			t.Fatalf("%dx%d: pane rows = %d, want %d", tc.w, tc.h, got, tc.rows)
		}
	}

	f.app.SetSize(80, 24)
	e, err := f.app.Launch("origin", []string{"sh", "-c", "printf 'ORIGIN'; sleep 30"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Run.Kill()
	waitContents(t, f.app, e, "ORIGIN", 5*time.Second)
	f.app.setFocus(tui.PanelRuns)
	lines := screenLines(f.app)
	origin := f.app.paneOrigin()
	if origin.Y >= len(lines) || !strings.HasPrefix(string([]rune(lines[origin.Y])[origin.X:]), "ORIGIN") {
		t.Fatalf("the run's first cell is not at %+v:\n%s", origin, strings.Join(lines, "\n"))
	}
	if origin.X != 35 || origin.Y != 4 {
		t.Fatalf("origin = %+v, want {35 4} at 80x24", origin)
	}

	// At 80x20 one run leaves room for the padding; three more make the
	// Runs box a row taller, the boxes drop their blank rows and the live
	// run grows a row.
	f.app.SetSize(80, 20)
	before := f.app.RunSize()
	for i := 0; i < 3; i++ {
		done, err := f.app.Launch("done", []string{"true"}, Pane())
		if err != nil {
			t.Fatal(err)
		}
		waitFinished(t, f.app, done, 5*time.Second)
	}
	f.app.syncPane()
	after := f.app.RunSize()
	if after.Rows != before.Rows+1 {
		t.Fatalf("pane rows %d -> %d, want one more without the padding", before.Rows, after.Rows)
	}
	if got := e.Run.Size(); got != after {
		t.Fatalf("live run size %v, pane %v", got, after)
	}
}

// TestAClickOnThePanesFirstCellReachesTheRunAsOneOne is the mouse regression
// test: a click is measured from the run's first cell as drawn, under the
// header's blank row and the panel's top padding, not from a fixed row.
func TestAClickOnThePanesFirstCellReachesTheRunAsOneOne(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 24)
	e, err := f.app.Launch("mouse", []string{"sh", "-c",
		`printf '\033[?1000;1006h@'; stty raw -echo; head -c 9 | od -An -c; sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Run.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for !e.Run.WantsMouse() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// Give stty time to put the PTY in raw mode before the bytes arrive.
	time.Sleep(200 * time.Millisecond)
	f.app.setFocus(tui.PanelRuns)
	// The run printed "@" in its first cell: click where it is drawn.
	row, col := cellOf(screen(f.app), "@")
	if row != 4 || col != 35 {
		t.Fatalf("the run's first cell is drawn at row %d, column %d, want 4, 35:\n%s", row, col, screen(f.app))
	}
	f.app.HandleMouse(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft})
	s := waitContents(t, f.app, e, "M", 5*time.Second)
	if !strings.Contains(s, "<   0   ;   1   ;   1   M") {
		t.Fatalf("the run did not get a click at 1;1:\n%s", s)
	}
}

// TestOverlayKeepsTopPaddingOnly applies the same rule to the palette box,
// and a box too short for it keeps its rows instead.
func TestOverlayKeepsTopPaddingOnly(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 24)
	f.app.commands = fakeCommands()
	typeKey(f.app, '/', "/")
	lines := screenLines(f.app)
	b := findBox(t, lines, "╭─ palette")
	assertInsideBlank(t, lines, b, b.top+1)
	if !strings.Contains(boxInside(lines, b, b.top+2), "type to filter") {
		t.Fatalf("the query is not under the blank row:\n%s", strings.Join(lines, "\n"))
	}
	// The list overflows the box, so its last row sits on the bottom border.
	if strings.TrimSpace(boxInside(lines, b, b.bottom-1)) == "" {
		t.Fatalf("the palette keeps a blank row above its bottom border:\n%s", strings.Join(lines, "\n"))
	}
	f.app.SetSize(80, 7)
	lines = screenLines(f.app)
	b = findBox(t, lines, "╭─ palette")
	if !strings.Contains(boxInside(lines, b, b.top+1), "type to filter") {
		t.Fatalf("a five-row palette box kept its padding:\n%s", strings.Join(lines, "\n"))
	}
}

func screenOf(s string) string { return strings.TrimRight(ansi.Strip(s), "\n") }
