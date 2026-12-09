package ui

import (
	"strings"
	"testing"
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
			if r == '╭' {
				left = i
				break
			}
		}
		if left < 0 {
			continue
		}
		right := -1
		for i := left + 1; i < len(runes); i++ {
			if runes[i] == '╮' {
				right = i
				break
			}
		}
		if right < 0 {
			continue
		}
		for bottom := y + 1; bottom < len(lines); bottom++ {
			row := []rune(lines[bottom])
			if left < len(row) && row[left] == '╰' {
				return boxRect{top: y, bottom: bottom, left: left, right: right}
			}
		}
	}
	t.Fatalf("no box named %q", marker)
	return boxRect{}
}

func boxInside(lines []string, b boxRect, row int) string {
	runes := []rune(lines[row])
	if row < 0 || row >= len(lines) || b.left+1 > len(runes) || b.right > len(runes) {
		return ""
	}
	return string(runes[b.left+1 : b.right])
}

func assertInsideBlank(t *testing.T, lines []string, b boxRect, row int) {
	t.Helper()
	if got := boxInside(lines, b, row); strings.TrimSpace(got) != "" {
		t.Fatalf("inside row %d is not blank: %q", row, got)
	}
}

// TestPanelsKeepVerticalPaddingAt80x24 is the regression test for content
// sitting directly on a panel's top and bottom borders.
func TestPanelsKeepVerticalPaddingAt80x24(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 24)
	lines := strings.Split(strings.TrimRight(screen(f.app), "\n"), "\n")
	if len(lines) != 24 {
		t.Fatalf("screen has %d lines, want 24", len(lines))
	}
	for _, name := range []string{"╭─ Findings", "╭─ Problems", "╭─ Runs", "╭─ Preview"} {
		b := findBox(t, lines, name)
		assertInsideBlank(t, lines, b, b.top+1)
		assertInsideBlank(t, lines, b, b.bottom-1)
		if strings.TrimSpace(boxInside(lines, b, b.top+2)) == "" {
			t.Fatalf("%s has no content after its top padding:\n%s", name, strings.Join(lines, "\n"))
		}
	}
	if !strings.Contains(screen(f.app), "✘ error") ||
		!strings.Contains(screen(f.app), "▲ warning") {
		t.Fatalf("padding lost a problem row:\n%s", screen(f.app))
	}
	if got := f.app.RunSize().Rows; got != 18 {
		t.Fatalf("pane rows = %d, want 18 (the right panel's content rows)", got)
	}
}

// TestShortTerminalDropsPaddingInsteadOfRows keeps the short-screen fallback:
// boxes without room for a blank row above and below still show their rows.
func TestShortTerminalDropsPaddingInsteadOfRows(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(80, 12)
	out := screen(f.app)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 12 {
		t.Fatalf("screen has %d lines, want 12:\n%s", len(lines), out)
	}
	for _, line := range lines {
		if termWidth(line) > 80 {
			t.Fatalf("line is wider than 80 cells: %q", line)
		}
	}
	b := findBox(t, lines, "╭─ Problems")
	if b.bottom-b.top+1 >= 7 {
		t.Fatalf("the short Problems box grew to %d rows", b.bottom-b.top+1)
	}
	if got := boxInside(lines, b, b.top+1); strings.TrimSpace(got) == "" {
		t.Fatalf("the short Problems box has padding instead of a row:\n%s", out)
	}
	if !strings.Contains(out, "✘ error") || !strings.Contains(out, "▲ warning") {
		t.Fatalf("the short screen lost a problem row:\n%s", out)
	}
}
