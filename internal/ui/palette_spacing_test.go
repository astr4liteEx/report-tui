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

var paletteHeadings = map[string]bool{"recent": true, "chains": true, "plugins": true, "report": true, "TUI actions": true}

// openSpacedPalette opens the palette over every group: chains (with two of
// the user's), plugins, report and the TUI's actions.
func openSpacedPalette(t *testing.T, w, h int) fixture {
	t.Helper()
	f := newFixture(t)
	f.app.SetSize(w, h)
	writeConfig(t, f, "chains:\n  jump:\n    description: Go somewhere\n    steps: ['echo jump']\n  zebra:\n    description: Last chain\n    steps: ['echo zebra']\n")
	// The config installs its theme; the no-colour one shows the highlight
	// as reverse video.
	f.app.Theme, _ = tui.ThemeByName("terminal", "", tui.ProfileNone)
	f.app.commands = fakeCommands()
	typeKey(f.app, '/', "/")
	return f
}

// assertSpaced checks the palette box's inside: a blank row under the top
// border, the query, a blank row, then every heading after a blank row and
// no blank row doubled. It returns how many headings show.
func assertSpaced(t *testing.T, a *App, query string) int {
	t.Helper()
	in := paletteInside(t, a)
	if in[0] != "" || !strings.HasPrefix(in[1], query) || in[2] != "" || in[3] == "" {
		t.Fatalf("top of the palette:\n%s", strings.Join(in, "\n"))
	}
	last := len(in) - 1
	for last > 0 && in[last] == "" {
		last--
	}
	headings := 0
	for i := 1; i <= last; i++ {
		if paletteHeadings[in[i]] {
			headings++
			if in[i-1] != "" {
				t.Fatalf("heading %q touches %q:\n%s", in[i], in[i-1], strings.Join(in, "\n"))
			}
		}
		if in[i] == "" && in[i-1] == "" {
			t.Fatalf("two blank rows at %d:\n%s", i, strings.Join(in, "\n"))
		}
	}
	return headings
}

// paletteInside is the palette box's inside rows, trimmed.
func paletteInside(t *testing.T, a *App) []string {
	t.Helper()
	lines := screenLines(a)
	b := findBox(t, lines, "╭─ palette")
	var out []string
	for y := b.top + 1; y < b.bottom; y++ {
		out = append(out, strings.TrimSpace(boxInside(lines, b, y)))
	}
	return out
}

// highlightedRow is the palette's reverse-video row, trimmed, which is how the
// no-colour test theme shows the highlight.
func highlightedRow(t *testing.T, a *App) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(a.View(), "\n") {
		if strings.Contains(line, "\x1b[7m") {
			found = append(found, strings.Trim(ansi.Strip(line), " │"))
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d highlighted rows:\n%s", len(found), screen(a))
	}
	return found[0]
}

// selectedRowText is what the highlighted row should say: a fold's noun or
// an entry's name, the same entry Enter acts on.
func selectedRowText(a *App) string {
	rows := a.paletteRows()
	i := a.paletteSelectedRow(rows)
	if i < 0 {
		return ""
	}
	row := rows[i]
	n, _ := row.Index()
	e := a.Palette.P.Entries[n]
	switch {
	case e.Disabled != "":
		return e.Disabled
	case row.Kind == tui.RowFold:
		return e.Fold
	case row.Kind == tui.RowMember:
		return e.Action()
	}
	return e.Name
}

// TestPaletteSeparatesTheInputAndHeadings is the regression test for the
// review of the palette's headings: one blank row between the query and the
// first heading and before every later heading, so none touches the border,
// the query or the group above.
func TestPaletteSeparatesTheInputAndHeadings(t *testing.T) {
	for _, tc := range []struct{ w, h, headings int }{{80, 24, 2}, {120, 36, 3}} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			f := openSpacedPalette(t, tc.w, tc.h)
			if in := paletteInside(t, f.app); in[3] != "chains" {
				t.Fatalf("first heading is %q", in[3])
			}
			if got := assertSpaced(t, f.app, "type to filter"); got < tc.headings {
				t.Fatalf("only %d headings shown:\n%s", got, screen(f.app))
			}
			// Scrolling to the end, every later heading keeps its blank row
			// and the window never opens on a second blank row.
			shown := map[string]bool{}
			for i := 0; i < 60; i++ {
				sendKey(f.app, tea.KeyDown)
				assertSpaced(t, f.app, "type to filter")
				for _, line := range paletteInside(t, f.app) {
					if paletteHeadings[line] {
						shown[line] = true
					}
				}
			}
			for _, heading := range []string{"chains", "plugins", "report", "TUI actions"} {
				if !shown[heading] {
					t.Fatalf("scrolling never showed %q", heading)
				}
			}
			// A typed query lists flat matches under the same blank row.
			typeKey(f.app, 'e', "e")
			assertSpaced(t, f.app, "> e")
		})
	}
}

// TestPaletteCursorSkipsBlankRowsAndHeadings moves through every entry with
// the keys: the highlight only ever rests on an entry, it is the entry Enter
// runs, and the list scrolls to keep it in view.
func TestPaletteCursorSkipsBlankRowsAndHeadings(t *testing.T) {
	f := openSpacedPalette(t, 80, 24)
	entries := 0
	for _, row := range f.app.paletteRows() {
		if row.Selectable() {
			entries++
		}
	}
	seen := map[string]bool{}
	step := func(how string) {
		t.Helper()
		got := highlightedRow(t, f.app)
		if got == "" || paletteHeadings[got] {
			t.Fatalf("%s: highlight on a non-entry row %q", how, got)
		}
		want := selectedRowText(f.app)
		if !strings.HasPrefix(strings.TrimLeft(got, "▌▸▾ "), want) {
			t.Fatalf("%s: highlight %q, selected %q", how, got, want)
		}
		seen[want] = true
	}
	for i := 0; i < entries+2; i++ {
		step(fmt.Sprintf("down %d", i))
		sendKey(f.app, tea.KeyDown)
	}
	if f.app.Palette.P.Sel != entries-1 {
		t.Fatalf("down stopped at %d of %d entries", f.app.Palette.P.Sel, entries)
	}
	for i := 0; i < entries+2; i++ {
		step(fmt.Sprintf("up %d", i))
		sendKey(f.app, tea.KeyUp)
	}
	if f.app.Palette.P.Sel != 0 || len(seen) < entries-1 {
		t.Fatalf("up stopped at %d; saw %d of %d entries", f.app.Palette.P.Sel, len(seen), entries)
	}
	// Folding adds rows that are entries too.
	for i := 0; selectedRowText(f.app) != "finding"; i++ {
		if i > entries {
			t.Fatal("no finding fold")
		}
		sendKey(f.app, tea.KeyDown)
	}
	sendKey(f.app, tea.KeyRight)
	sendKey(f.app, tea.KeyDown)
	step("into the open fold")
	sendKey(f.app, tea.KeyLeft)
	step("folded again")
}

// TestPaletteRecentsHighlightWhatRuns is the regression test for recents: a
// used chain is under "recent" and still in its group, and the row drawn as
// highlighted is the one Enter runs, past the duplicate too.
func TestPaletteRecentsHighlightWhatRuns(t *testing.T) {
	f := openSpacedPalette(t, 100, 40)
	f.app.Recent = []string{"chain jump"}
	in := paletteInside(t, f.app)
	if in[3] != "recent" || !strings.HasPrefix(in[4], "jump") || in[5] != "" || in[6] != "chains" {
		t.Fatalf("recent group:\n%s", strings.Join(in, "\n"))
	}
	jumps := 0
	for _, line := range in {
		if strings.HasPrefix(line, "jump ") {
			jumps++
		}
	}
	if jumps != 2 {
		t.Fatalf("jump is shown %d times, want under recent and in chains:\n%s", jumps, strings.Join(in, "\n"))
	}
	for i := 0; !strings.HasPrefix(highlightedRow(t, f.app), "zebra"); i++ {
		if i > 40 {
			t.Fatal("never highlighted zebra")
		}
		sendKey(f.app, tea.KeyDown)
	}
	sendKey(f.app, tea.KeyEnter)
	e := f.app.Selected()
	if e == nil || e.Label != "zebra" {
		t.Fatalf("the highlighted zebra ran %+v", e)
	}
	waitFinished(t, f.app, e, 5*time.Second)
	// The last row is reachable with a recent above the groups.
	typeKey(f.app, '/', "/")
	rows := f.app.paletteRows()
	n := 0
	for _, row := range rows {
		if row.Selectable() {
			n++
		}
	}
	for i := 0; i < n+2; i++ {
		sendKey(f.app, tea.KeyDown)
	}
	if f.app.Palette.P.Sel != n-1 {
		t.Fatalf("down stopped at %d of %d", f.app.Palette.P.Sel, n)
	}
	if got, want := highlightedRow(t, f.app), selectedRowText(f.app); !strings.HasPrefix(strings.TrimLeft(got, "▸▾ "), want) {
		t.Fatalf("last row: highlight %q, selected %q", got, want)
	}
}

// TestShortPaletteDropsSeparators keeps item rows on a short terminal: with
// fewer than tui.PaletteSpacingRows rows for the palette the blank rows go,
// the headings stay. The palette has the terminal's height less five rows: a
// margin above and below the box, its borders and its blank top row.
func TestShortPaletteDropsSeparators(t *testing.T) {
	short := tui.PaletteSpacingRows + 5 - 1
	f := openSpacedPalette(t, 80, short)
	in := paletteInside(t, f.app)
	if in[0] != "" || !strings.HasPrefix(in[1], "type to filter") || in[2] != "chains" {
		t.Fatalf("%d rows: the query and first heading:\n%s", short, strings.Join(in, "\n"))
	}
	for i, line := range in[1:] {
		if line == "" {
			t.Fatalf("%d rows: blank row %d in a short palette:\n%s", short, i+1, strings.Join(in, "\n"))
		}
	}
	f.app.SetSize(80, short+1)
	in = paletteInside(t, f.app)
	if in[2] != "" || in[3] != "chains" {
		t.Fatalf("%d rows: the palette is not spaced:\n%s", short+1, strings.Join(in, "\n"))
	}
}

// TestPaletteUnderAToastKeepsTheHighlight gives the palette the rows the
// toast leaves, so a scrolled highlight is never cut off at the bottom.
func TestPaletteUnderAToastKeepsTheHighlight(t *testing.T) {
	f := openSpacedPalette(t, 80, 24)
	// A key clears the toast, so it is set again before each look.
	for i := 0; i < 30; i++ {
		sendKey(f.app, tea.KeyDown)
		f.app.toast = "invented toast"
		if got, want := highlightedRow(t, f.app), selectedRowText(f.app); !strings.HasPrefix(strings.TrimLeft(got, "▸▾ "), want) {
			t.Fatalf("down %d: highlight %q, selected %q", i, got, want)
		}
		in := paletteInside(t, f.app)
		if !strings.Contains(in[1], "invented toast") || !strings.HasPrefix(in[3], "type to filter") {
			t.Fatalf("down %d: toast and query:\n%s", i, strings.Join(in, "\n"))
		}
	}
}
