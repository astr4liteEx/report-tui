package markdown

import (
	"strings"
	"testing"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/charmbracelet/x/ansi"
)

func theme(t *testing.T) *tui.Theme {
	t.Helper()
	th, _ := tui.ThemeByName("terminal", "", tui.ProfileTrue)
	return &th
}

func text(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(ansi.Strip(l.Text) + "\n")
	}
	return b.String()
}

func TestRenderKeepsStructureAndShowsLinksAndImages(t *testing.T) {
	md := "Encode **all** output.\n\n1. HTML-encode in templates\n2. Set a [CSP](https://example.test/csp)\n\n![login bypass](evidence/login.png)\n"
	got := text(Render(md, theme(t), 80))
	for _, want := range []string{
		"Encode all output.",
		"1. HTML-encode in templates",
		"CSP (https://example.test/csp)",
		"[img] login bypass (evidence/login.png)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "![") || strings.Contains(got, "**") {
		t.Errorf("markers stayed: %s", got)
	}
}

func TestRenderKeepsFencesAndHighlightsKnownCode(t *testing.T) {
	md := "Before.\n\n```python\n# encode first\nlimit = 10\nname = \"quoted\"\n```\n\nAfter."
	lines := Render(md, theme(t), 80)
	got := text(lines)
	rows := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	at := func(s string) int {
		for i, row := range rows {
			if strings.Contains(row, s) {
				return i
			}
		}
		t.Fatalf("missing %q in:\n%s", s, got)
		return -1
	}
	if at("Before.")+2 != at("```python") {
		t.Fatalf("blank line before fence:\n%s", got)
	}
	close := -1
	for i := at("```python") + 1; i < len(rows); i++ {
		if rows[i] == "```" {
			close = i
			break
		}
	}
	if at("```python")+1 != at("# encode first") || at("name = \"quoted\"")+1 != close {
		t.Fatalf("code lines not between fences:\n%s", got)
	}
	raw := lines[3].Text // "# encode first"
	if !strings.Contains(raw, "\x1b[3;") && !strings.Contains(raw, "\x1b[3m") {
		t.Errorf("comment not styled: %q", raw)
	}
}

func TestRenderUnknownCodeStaysInTheCodeColour(t *testing.T) {
	th, _ := tui.ThemeByName("terminal", "", tui.ProfileTrue)
	lines := Render("```nosuchlang\n# not a comment here\n```", &th, 80)
	raw := lines[1].Text
	if strings.Contains(raw, "\x1b[3m") {
		t.Errorf("unknown language comment italicised: %q", raw)
	}
	if !strings.Contains(raw, th.Accent("# not a comment here")) {
		t.Errorf("unknown code is not in the code colour: %q", raw)
	}
}

func TestRenderWithoutColourKeepsCodePlainAndCommentsItalic(t *testing.T) {
	th, _ := tui.ThemeByName("terminal", "", tui.ProfileNone)
	lines := Render("```python\n# encode first\nname = \"quoted\"\n```", &th, 80)
	comment, stringLine := lines[1].Text, lines[2].Text
	if !strings.Contains(comment, "\x1b[3m") {
		t.Errorf("a comment lost its italics: %q", comment)
	}
	if strings.Contains(comment, "\x1b[38") {
		t.Errorf("a comment has a colour: %q", comment)
	}
	if strings.Contains(stringLine, "\x1b[38") {
		t.Errorf("a string has a colour without colour support: %q", stringLine)
	}
	if got := text(lines); !strings.Contains(got, "name = \"quoted\"") ||
		!strings.Contains(got, "```python") || !strings.Contains(got, "```\n") {
		t.Errorf("fences or surrounding text changed:\n%s", got)
	}
}

func TestRenderTableWrapsCellsInANarrowPreview(t *testing.T) {
	lines := Render("| Name | Value |\n| --- | --- |\n| impact | account takeover with a long explanation that must fit |\n", theme(t), 24)
	got := text(lines)
	if !strings.Contains(got, "account") || !strings.Contains(got, "takeover") {
		t.Fatalf("table text was lost:\n%s", got)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(strings.TrimSuffix(l.Text, "\x1b[0m")); w > 24 {
			t.Errorf("line is %d cells: %q", w, l.Text)
		}
	}
	dataRows := 0
	afterRule := false
	for _, l := range lines {
		s := ansi.Strip(l.Text)
		if strings.Contains(s, "┼") {
			afterRule = true
			continue
		}
		if afterRule && strings.TrimSpace(s) != "" {
			dataRows++
		}
	}
	if dataRows < 2 {
		t.Fatalf("a narrow table did not wrap its cell:\n%s", got)
	}
}

func TestRenderTablesAndHeadingsWrapToTheWidth(t *testing.T) {
	md := "## Overall risk\n\n| Name | Value |\n| --- | --- |\n| impact | account takeover with a long explanation that must fit |\n"
	lines := Render(md, theme(t), 40)
	if !strings.Contains(text(lines), "Overall risk") {
		t.Fatalf("heading missing: %v", text(lines))
	}
	if lines[0].Heading != 2 {
		t.Fatalf("heading level = %d", lines[0].Heading)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(strings.TrimSuffix(l.Text, "\x1b[0m")); w > 40 {
			t.Errorf("line is %d cells: %q", w, l.Text)
		}
	}
}

func TestRenderListWrapsWithAHangingMarker(t *testing.T) {
	md := "- a list item long enough to need a second line at this width and more"
	lines := Render(md, theme(t), 24)
	if len(lines) < 2 {
		t.Fatalf("did not wrap: %v", lines)
	}
	if !strings.Contains(strings.TrimLeft(ansi.Strip(lines[0].Text), " "), "•") ||
		strings.HasPrefix(ansi.Strip(lines[1].Text), "•") {
		t.Fatalf("marker on every line: %v", lines)
	}
}

func TestRenderAFenceWithNoLanguageDoesNotPanic(t *testing.T) {
	lines := Render("```\nplain\n```", theme(t), 80)
	if !strings.Contains(text(lines), "plain") {
		t.Fatalf("plain fence: %v", text(lines))
	}
}
