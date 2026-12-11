// Glamour renders the preview Markdown when the theme has colour and the
// document uses the constructs the stylesheet preserves. Anything else falls
// back to the deterministic plain renderer in render.go.
package markdown

import (
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/astr4liteEx/chainkit/term"
	"github.com/astr4liteEx/chainkit/tui"
	xansi "github.com/charmbracelet/x/ansi"
)

// renderGlamour returns ok=false when the theme has no colour, the document
// uses a construct whose plain rendering is the contract (fences, tables,
// images, HTML, quotes) or Glamour fails. The caller then uses renderPlain.
func renderGlamour(md string, t *tui.Theme, width int) ([]Line, bool) {
	if t == nil || !themeHasColour(t) || !glamourCompatible(md) {
		return nil, false
	}
	wrap := width
	if wrap < 0 {
		wrap = 0
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(glamourStyle(t, width)),
		glamour.WithWordWrap(wrap),
	)
	if err != nil {
		return nil, false
	}
	out, err := r.Render(md)
	if err != nil {
		return nil, false
	}
	lines := glamourLines(out, md, width)
	if len(lines) == 0 && strings.TrimSpace(md) != "" {
		return nil, false
	}
	return lines, true
}

// themeHasColour reports whether the resolved theme can draw a colour. A
// no-colour profile makes every token default; it uses the plain fallback.
func themeHasColour(t *tui.Theme) bool {
	for _, token := range []tui.Token{
		tui.TokenText, tui.TokenMuted, tui.TokenAccent,
		tui.TokenOK, tui.TokenWarn, tui.TokenErr,
	} {
		if !t.Colour(token).IsDefault() {
			return true
		}
	}
	return false
}

// glamourCompatible keeps the constructs whose current output contract the
// legacy renderer owns: fenced code (fences and language highlighting),
// tables, image captions, raw HTML, block quotes, horizontal rules and
// indented code.
func glamourCompatible(md string) bool {
	lines := strings.Split(md, "\n")
	for i, line := range lines {
		if fence(line) {
			return false
		}
		if tableStart(lines, i) {
			return false
		}
		if strings.HasPrefix(strings.TrimLeft(line, " "), ">") {
			return false
		}
		if isRule(strings.TrimSpace(line)) {
			return false
		}
		if len(line)-len(strings.TrimLeft(line, " \t")) >= 4 {
			return false
		}
	}
	return !strings.Contains(md, "![") && !hasHTMLTag(md)
}

func hasHTMLTag(md string) bool {
	for i := 0; i < len(md); i++ {
		if md[i] != '<' || i+1 >= len(md) {
			continue
		}
		c := md[i+1]
		if c == '/' || c == '!' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			if strings.IndexByte(md[i+1:], '>') >= 0 {
				return true
			}
		}
	}
	return false
}

// glamourStyle maps the suite's theme tokens onto a Glamour stylesheet. The
// document margin is zero so a preview line starts where the panel does.
func glamourStyle(t *tui.Theme, width int) ansi.StyleConfig {
	cfg := styles.DarkStyleConfig
	cfg.Document = ansi.StyleBlock{
		StylePrimitive: ansi.StylePrimitive{},
		Margin:         uintPtr(0),
		Indent:         uintPtr(0),
	}
	cfg.Paragraph = ansi.StyleBlock{}
	cfg.Heading = ansi.StyleBlock{
		StylePrimitive: ansi.StylePrimitive{
			Color: colour(t, tui.TokenAccent),
			Bold:  boolPtr(true),
		},
	}
	cfg.H1 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "# "}}
	cfg.H2 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "## "}}
	cfg.H3 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "### "}}
	cfg.H4 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "#### "}}
	cfg.H5 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "##### "}}
	cfg.H6 = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: "###### "}}

	cfg.Emph = ansi.StylePrimitive{Italic: boolPtr(true)}
	cfg.Strong = ansi.StylePrimitive{Bold: boolPtr(true)}
	cfg.Text = ansi.StylePrimitive{Color: colour(t, tui.TokenText)}

	cfg.List = ansi.StyleList{
		StyleBlock:  ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{}},
		LevelIndent: 2,
	}
	cfg.Item = ansi.StylePrimitive{BlockPrefix: "• "}
	cfg.Enumeration = ansi.StylePrimitive{BlockPrefix: ". "}

	cfg.Link = ansi.StylePrimitive{
		Color:     colour(t, tui.TokenMuted),
		Format:    "({{.text}})",
		Underline: boolPtr(false),
	}
	cfg.LinkText = ansi.StylePrimitive{
		Color:     colour(t, tui.TokenAccent),
		Underline: boolPtr(true),
		Bold:      boolPtr(false),
	}
	cfg.Code = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{
		Color:           colour(t, tui.TokenText),
		BackgroundColor: nil,
		Prefix:          "",
		Suffix:          "",
	}}
	cfg.HorizontalRule = ansi.StylePrimitive{
		Color:  colour(t, tui.TokenMuted),
		Format: strings.Repeat("─", max(width, 1)),
	}
	return cfg
}

func colour(t *tui.Theme, token tui.Token) *string {
	c := t.Colour(token)
	if c.IsDefault() {
		return nil
	}
	s := c.String()
	return &s
}

func uintPtr(v uint) *uint { return &v }

func boolPtr(v bool) *bool { return &v }

var osc8 = regexp.MustCompile(`\x1b]8;[^\x07]*\x07`)

// glamourLines turns a Glamour document into panel lines: OSC 8 hyperlinks
// are removed (the preview shows the URL text), trailing width padding is
// trimmed, list continuations keep the legacy hanging indent, headings keep
// the levels page navigation needs, and a source blank line after a heading
// stays a blank line.
func glamourLines(out, source string, width int) []Line {
	out = osc8.ReplaceAllString(out, "")
	blanks := headingBlanks(source)
	headingAt := 0
	raw := strings.Split(out, "\n")
	lines := make([]Line, 0, len(raw))
	listIndent := 0
	for _, source := range raw {
		line := trimRightANSI(source)
		plain := xansi.Strip(line)
		if strings.TrimSpace(plain) == "" {
			lines = append(lines, Line{})
			listIndent = 0
			continue
		}
		if level := heading(plain); level != 0 {
			listIndent = 0
			lines = append(lines, Line{Text: line + "\x1b[0m", Heading: level})
			if headingAt < len(blanks) && blanks[headingAt] {
				lines = append(lines, Line{})
			}
			headingAt++
			continue
		}
		if marker := renderedListMarker(strings.TrimLeft(plain, " ")); marker != "" {
			leading := len(plain) - len(strings.TrimLeft(plain, " "))
			listIndent = min(leading, 3) + term.CellWidth(marker) + 1
			lines = append(lines, Line{Text: line + "\x1b[0m"})
			continue
		}
		if listIndent > 0 {
			wrapped := wrapStyled(line, width, listIndent)
			for _, w := range wrapped {
				lines = append(lines, Line{Text: strings.Repeat(" ", listIndent) + w.Text})
			}
			continue
		}
		lines = append(lines, Line{Text: line + "\x1b[0m"})
	}
	return trimEmpty(lines)
}

// headingBlanks records whether each source heading is followed by a blank
// line. Glamour collapses that blank; the legacy renderer kept it.
func headingBlanks(md string) []bool {
	source := strings.Split(md, "\n")
	var out []bool
	for i, line := range source {
		if heading(strings.TrimLeft(line, " ")) == 0 {
			continue
		}
		out = append(out, i+1 < len(source) && strings.TrimSpace(source[i+1]) == "")
	}
	return out
}

// renderedListMarker also recognises Glamour's bullet character.
func renderedListMarker(line string) string {
	if strings.HasPrefix(line, "• ") {
		return "•"
	}
	return listMarker(line)
}

// trimRightANSI removes trailing spaces measured in terminal cells while
// keeping the SGR sequences before them.
func trimRightANSI(s string) string {
	plain := xansi.Strip(s)
	trimmed := strings.TrimRight(plain, " ")
	if len(trimmed) == len(plain) {
		return s
	}
	return xansi.Truncate(s, xansi.StringWidth(trimmed), "")
}
