package markdown

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/charmbracelet/x/ansi"
)

var updateGolden = flag.Bool("update", false, "rewrite Markdown golden files")

const supportedDoc = "## Overall risk\n\nEncode **all** output and *more*.\n\n1. HTML-encode in templates\n2. Set a [CSP](https://e.test/csp)\n\n- bullet long enough to wrap at this narrow width for sure\n"

const fallbackDoc = "## Overall risk\n\n| Name | Value |\n| --- | --- |\n| impact | account takeover with a long explanation that must fit |\n\n![login bypass](evidence/login.png)\n\n```python\n# encode first\nname = \"quoted\"\n```\n"

const wideDoc = "## 設定と **境界**\n\nHost **東京** has a line that must wrap inside the preview width.\n"

func golden(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v (run go test ./internal/markdown -update)", file, err)
	}
	if got != string(want) {
		t.Errorf("%s mismatch\nwant:\n%s\ngot:\n%s", name, want, got)
	}
}

func TestGlamourGoldenHeadingsEmphasisListsLinks(t *testing.T) {
	got := text(Render(supportedDoc, theme(t), 40))
	golden(t, "glamour.golden", got)
	for _, want := range []string{
		"## Overall risk",
		"Encode all output and more.",
		"1. HTML-encode in templates",
		"CSP (https://e.test/csp)",
		"• bullet",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "**") || strings.Contains(got, "[CSP]") {
		t.Fatalf("markers stayed: %s", got)
	}
}

func TestGlamourMatchesPlainFallbackText(t *testing.T) {
	plainTheme, _ := tui.ThemeByName("terminal", "", tui.ProfileNone)
	docs := []string{
		supportedDoc,
		"## Head\nBody.\n",
		"## Head\n\nBody.\n",
		"## Head\n- item one\n",
	}
	for _, doc := range docs {
		for _, width := range []int{0, 40, 80, 120} {
			color := text(Render(doc, theme(t), width))
			plain := text(Render(doc, &plainTheme, width))
			if color != plain {
				t.Fatalf("width %d: Glamour and plain text differ for %q\nGlamour:\n%s\nplain:\n%s", width, doc, color, plain)
			}
		}
	}
}

func TestGlamourFallsBackForUnknownHTML(t *testing.T) {
	doc := "Before <custom>tag</custom> after.\n"
	got := text(Render(doc, theme(t), 40))
	if !strings.Contains(got, "<custom>tag</custom>") {
		t.Fatalf("raw HTML was not left to the plain fallback:\n%s", got)
	}
}

func TestPlainFallbackGoldenForCodeTableImage(t *testing.T) {
	plainTheme, _ := tui.ThemeByName("terminal", "", tui.ProfileNone)
	got := text(Render(fallbackDoc, &plainTheme, 40))
	golden(t, "fallback.golden", got)
	for _, want := range []string{"```python", "# encode first", "Name", "impact", "[img] login bypass (evidence/login.png)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestGlamourWideGlyphsAndANSIStayInsideTheWidth(t *testing.T) {
	lines := Render(wideDoc, theme(t), 24)
	got := text(lines)
	golden(t, "wide.golden", got)
	if !strings.Contains(got, "設定") || !strings.Contains(got, "東京") {
		t.Fatalf("wide text was lost:\n%s", got)
	}
	for _, l := range lines {
		if strings.Contains(l.Text, "\x1b]8;") {
			t.Errorf("OSC 8 hyperlink stayed: %q", l.Text)
		}
		visible := strings.TrimSuffix(l.Text, "\x1b[0m")
		if w := ansi.StringWidth(visible); w > 24 {
			t.Errorf("line is %d cells: %q", w, l.Text)
		}
		if l.Text != "" && !strings.HasSuffix(l.Text, "\x1b[0m") {
			t.Errorf("line has no reset: %q", l.Text)
		}
		if stripped := ansi.Strip(l.Text); strings.Contains(stripped, "\x1b") {
			t.Errorf("escape stayed after strip: %q", l.Text)
		}
	}
}

func TestNoColourSupportedMarkdownHasNoColour(t *testing.T) {
	plainTheme, _ := tui.ThemeByName("terminal", "", tui.ProfileNone)
	for _, line := range Render(supportedDoc, &plainTheme, 40) {
		if strings.Contains(line.Text, "\x1b[38") || strings.Contains(line.Text, "\x1b[48") {
			t.Fatalf("no-colour fallback has a colour: %q", line.Text)
		}
	}
}
