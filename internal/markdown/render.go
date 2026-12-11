// Package markdown draws report prose in the previews without pulling in a
// browser engine: headings, emphasis, lists, links, images, tables and fenced
// code, in the terminal's theme colours. Data is cleaned first.
package markdown

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/astr4liteEx/chainkit/term"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/charmbracelet/x/ansi"
)

// Line is one drawn line and, for a heading, its level.
type Line struct {
	Text    string
	Heading int
}

type run struct {
	text  string
	style lipgloss.Style
}

// Render lays out md as lines at width cells. A nonpositive width does not
// wrap. A theme with colour and a document the stylesheet preserves is drawn
// by Glamour; fences, tables, images, HTML, quotes, rules and a no-colour
// terminal use the deterministic plain renderer. Fenced code is kept as written and
// not wrapped, as in the Rust previews.
func Render(md string, t *tui.Theme, width int) []Line {
	md = term.CleanBlock(md)
	if lines, ok := renderGlamour(md, t, width); ok {
		return lines
	}
	return renderPlain(md, t, width)
}

// renderPlain is the fallback renderer: no dependency on terminal colours and
// deterministic for the same input.
func renderPlain(md string, t *tui.Theme, width int) []Line {
	lines := strings.Split(md, "\n")
	var out []Line
	blank := func() {
		if len(out) == 0 || out[len(out)-1].Text == "" {
			return
		}
		out = append(out, Line{})
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		switch {
		case trimmed == "":
			out = append(out, Line{})
			i++
		case fence(trimmed):
			info, body, next, ok := codeBlock(lines, i)
			if !ok {
				out = append(out, wrapStyled(t.Style(tui.TokenText).Render(line), width, 0)...)
				i++
				continue
			}
			blank()
			out = append(out, Line{Text: t.Muted("```" + info)})
			for _, code := range body {
				out = append(out, Line{Text: drawCode(code, info, t, width)})
			}
			out = append(out, Line{Text: t.Muted("```")})
			if next >= len(lines) || strings.TrimSpace(lines[next]) != "" {
				out = append(out, Line{})
			}
			i = next
		case heading(trimmed) != 0:
			level := heading(trimmed)
			text := strings.TrimSpace(trimmed[level:])
			marks := strings.Repeat("#", level) + " " + text
			out = append(out, Line{Text: t.Accent(t.Bold(marks)), Heading: level})
			i++
		case tableStart(lines, i):
			table, next := readTable(lines, i)
			out = append(out, drawTable(table, t, width)...)
			i = next
		case listMarker(trimmed) != "":
			marker, rest := listMarker(trimmed), listText(trimmed)
			prefix := strings.Repeat(" ", min(indent, 3)) + marker + " "
			styled := renderInline(rest, t)
			wrapped := wrapStyled(styled, width, term.CellWidth(prefix))
			for j, w := range wrapped {
				if j == 0 {
					out = append(out, Line{Text: t.Accent(prefix) + w.Text})
				} else {
					out = append(out, Line{Text: strings.Repeat(" ", term.CellWidth(prefix)) + w.Text})
				}
			}
			i++
		case strings.HasPrefix(trimmed, ">"):
			text := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			out = append(out, wrapStyled(t.Muted("│ ")+renderInline(text, t), width, 2)...)
			i++
		case isRule(trimmed):
			rule := strings.Repeat("─", max(width, 1))
			out = append(out, Line{Text: t.Muted(rule)})
			i++
		default:
			// A paragraph: consecutive prose lines join, as Markdown reads them.
			var para []string
			for i < len(lines) {
				l := strings.TrimLeft(lines[i], " ")
				if strings.TrimSpace(l) == "" || fence(l) || heading(l) != 0 ||
					listMarker(l) != "" || strings.HasPrefix(l, ">") || tableStart(lines, i) || isRule(l) {
					break
				}
				para = append(para, l)
				i++
			}
			text := strings.Join(para, " ")
			styled := renderInline(text, t)
			out = append(out, wrapStyled(styled, width, 0)...)
		}
	}
	return trimEmpty(out)
}

func trimEmpty(in []Line) []Line {
	for len(in) > 0 && in[0].Text == "" {
		in = in[1:]
	}
	for len(in) > 0 && in[len(in)-1].Text == "" {
		in = in[:len(in)-1]
	}
	return in
}

// wrapStyled wraps already-styled text without cleaning it. Each output line
// ends with a reset so a style cannot leak into the next panel row.
func wrapStyled(styled string, width, indent int) []Line {
	if width <= 0 || ansi.StringWidth(styled) <= width-indent {
		return []Line{{Text: styled + "\x1b[0m"}}
	}
	text := ansi.Wrap(styled, max(width-indent, 1), "")
	parts := strings.Split(text, "\n")
	out := make([]Line, 0, len(parts))
	for _, line := range parts {
		out = append(out, Line{Text: strings.TrimRight(line, " ") + "\x1b[0m"})
	}
	return out
}

func fence(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" {
		return false
	}
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func codeBlock(lines []string, start int) (info string, body []string, next int, ok bool) {
	first := strings.TrimLeft(lines[start], " ")
	marker := first[:3]
	info = strings.TrimSpace(first[3:])
	for i := start + 1; i < len(lines); i++ {
		l := strings.TrimLeft(lines[i], " ")
		if strings.HasPrefix(l, marker) && strings.TrimSpace(l[3:]) == "" {
			return info, body, i + 1, true
		}
		body = append(body, lines[i])
	}
	return "", nil, len(lines), false
}

func heading(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n == len(line) || line[n] != ' ' {
		return 0
	}
	return n
}

func listMarker(line string) string {
	if len(line) >= 2 && (line[0] == '-' || line[0] == '*' || line[0] == '+') && line[1] == ' ' {
		return "•"
	}
	i := 0
	for i < len(line) && i < 4 && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' ' {
		return line[:i+1]
	}
	return ""
}

func listText(line string) string {
	marker := listMarker(line)
	if marker == "" {
		return line
	}
	if marker == "•" {
		return strings.TrimSpace(line[2:])
	}
	return strings.TrimSpace(line[len(marker)+1:])
}

func isRule(line string) bool {
	s := strings.TrimSpace(line)
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return true
}

func tableStart(lines []string, i int) bool {
	if i+1 >= len(lines) {
		return false
	}
	return strings.Contains(lines[i], "|") && isTableRule(lines[i+1])
}

func isTableRule(line string) bool {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "-") || !strings.Contains(s, "|") {
		return false
	}
	for _, r := range s {
		if r != '-' && r != '|' && r != ':' && r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

func readTable(lines []string, start int) ([][]string, int) {
	var rows [][]string
	i := start
	for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
		if i != start+1 { // skip the separator row
			rows = append(rows, tableCells(lines[i]))
		}
		i++
	}
	return rows, i
}

func tableCells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func drawTable(rows [][]string, t *tui.Theme, width int) []Line {
	if len(rows) == 0 {
		return nil
	}
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	widths := make([]int, cols)
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], term.CellWidth(cell))
		}
	}
	const separator = " │ "
	if width > 0 {
		// Fit the columns into the width, shrinking the widest first; each
		// column keeps at least one cell.
		room := max(cols, width-len(separator)*(cols-1))
		for {
			total := 0
			for _, w := range widths {
				total += w
			}
			if total <= room {
				break
			}
			at := 0
			for i, w := range widths {
				if w > widths[at] {
					at = i
				}
			}
			if widths[at] <= 1 {
				break
			}
			widths[at]--
		}
	}
	rowLines := func(row []string, header bool) []string {
		cells := make([][]string, cols)
		height := 1
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			cells[i] = wrapCell(cell, widths[i])
			height = max(height, len(cells[i]))
		}
		var out []string
		for line := 0; line < height; line++ {
			parts := make([]string, cols)
			for i := 0; i < cols; i++ {
				cell := ""
				if line < len(cells[i]) {
					cell = cells[i][line]
				}
				if header {
					cell = t.Bold(cell)
				}
				parts[i] = padPlain(cell, widths[i])
			}
			text := strings.Join(parts, separator)
			if width > 0 {
				text = ansi.Truncate(text, width, "…")
			}
			out = append(out, text)
		}
		return out
	}
	out := make([]Line, 0, len(rows))
	for _, line := range rowLines(rows[0], true) {
		out = append(out, Line{Text: line})
	}
	var rule []string
	for _, w := range widths {
		rule = append(rule, strings.Repeat("─", max(w, 1)))
	}
	ruleLine := t.Muted(strings.Join(rule, "─┼─"))
	if width > 0 {
		ruleLine = ansi.Truncate(ruleLine, width, "…")
	}
	out = append(out, Line{Text: ruleLine})
	for _, row := range rows[1:] {
		for _, line := range rowLines(row, false) {
			out = append(out, Line{Text: line})
		}
	}
	return out
}

// wrapCell wraps one table cell at its column width, keeping every word.
func wrapCell(cell string, width int) []string {
	if width < 1 {
		return []string{""}
	}
	if ansi.StringWidth(cell) <= width {
		return []string{cell}
	}
	wrapped := ansi.Wrap(cell, width, " ")
	parts := strings.Split(wrapped, "\n")
	for i := range parts {
		parts[i] = strings.TrimRight(parts[i], " ")
	}
	return parts
}

func padPlain(text string, width int) string {
	if w := ansi.StringWidth(text); w < width {
		return text + strings.Repeat(" ", width-w)
	}
	return text
}

// renderInline styles emphasis, code, links and images. Images show as a
// caption and path, never as a terminal graphics request.
func renderInline(text string, t *tui.Theme) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], "!["):
			if end, alt, url, ok := linkAt(text[i:]); ok {
				b.WriteString(t.Style(tui.TokenMuted).Italic(true).Render(
					"[img] " + alt + " (" + url + ")"))
				i += end
				continue
			}
		case text[i] == '[':
			if end, label, url, ok := linkAt(text[i:]); ok {
				b.WriteString(t.Style(tui.TokenAccent).Underline(true).Render(label))
				b.WriteString(t.Muted(" (" + url + ")"))
				i += end
				continue
			}
		case strings.HasPrefix(text[i:], "**"):
			if j := strings.Index(text[i+2:], "**"); j >= 0 {
				b.WriteString(t.Bold(text[i+2 : i+2+j]))
				i += j + 4
				continue
			}
		case text[i] == '*':
			if j := strings.Index(text[i+1:], "*"); j > 0 {
				b.WriteString(lipgloss.NewStyle().Italic(true).Render(text[i+1 : i+1+j]))
				i += j + 2
				continue
			}
		case text[i] == '_':
			if j := strings.Index(text[i+1:], "_"); j > 0 {
				b.WriteString(lipgloss.NewStyle().Italic(true).Render(text[i+1 : i+1+j]))
				i += j + 2
				continue
			}
		case text[i] == '`':
			if j := strings.Index(text[i+1:], "`"); j >= 0 {
				b.WriteString(t.Paint(tui.TokenText, text[i+1:i+1+j]))
				i += j + 2
				continue
			}
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// linkAt reads [label](url) or ![alt](url) at the start of s.
func linkAt(s string) (end int, label, url string, ok bool) {
	prefix := 1
	if strings.HasPrefix(s, "![") {
		prefix = 2
	}
	closeLabel := strings.Index(s[prefix:], "](")
	if closeLabel < 0 {
		return 0, "", "", false
	}
	closeLabel += prefix
	closeURL := strings.IndexByte(s[closeLabel+2:], ')')
	if closeURL < 0 {
		return 0, "", "", false
	}
	closeURL += closeLabel + 2
	return closeURL + 1, s[prefix:closeLabel], s[closeLabel+2 : closeURL], true
}

var keywords = map[string]map[string]bool{
	"sh":     set("if then else elif fi for while do done case esac function return export local readonly in"),
	"python": set("def class if elif else for while in return import from as with try except finally raise pass None True False and or not lambda yield global nonlocal"),
	"sql":    set("select from where insert update delete join inner left right outer on and or not null values set group by order limit as create table drop alter union all"),
	"go":     set("package import func var const type struct interface if else for range return go defer map chan select case switch break continue nil true false"),
	"json":   set("true false null"),
	"yaml":   set("true false null yes no"),
}

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

func language(info string) string {
	fields := strings.Fields(info)
	if len(fields) == 0 {
		return ""
	}
	lang := strings.ToLower(fields[0])
	switch lang {
	case "bash", "shell", "zsh":
		return "sh"
	case "py":
		return "python"
	case "yml":
		return "yaml"
	case "golang":
		return "go"
	}
	return lang
}

func knownLanguage(lang string) bool {
	_, ok := keywords[lang]
	return ok
}

// codeStyle is the block's base: text on the surface when the theme has one,
// else text for known code and the accent colour for an unknown language, as
// tui-markdown draws unknown code.
func codeStyle(t *tui.Theme, known bool) lipgloss.Style {
	surface := t.Colour(tui.TokenSurface)
	if !surface.IsDefault() {
		return t.Style(tui.TokenText).Background(lipgloss.Color(surface.String()))
	}
	if known {
		return t.Style(tui.TokenText)
	}
	return t.Style(tui.TokenAccent)
}

func drawCode(code, info string, t *tui.Theme, width int) string {
	lang := language(info)
	if strings.TrimSpace(code) == "" {
		return ""
	}
	base := codeStyle(t, knownLanguage(lang))
	if !knownLanguage(lang) {
		line := base.Render(code)
		if width > 0 {
			line = ansi.Truncate(line, width, "…")
		}
		return line + "\x1b[0m"
	}
	var b strings.Builder
	for _, tok := range codeTokens(code, lang, t) {
		b.WriteString(tok.style.Render(tok.text))
	}
	line := b.String()
	if width > 0 {
		line = ansi.Truncate(line, width, "…")
	}
	return line + "\x1b[0m"
}

func codeTokens(code, lang string, t *tui.Theme) []run {
	base := codeStyle(t, true)
	if lang == "" {
		return []run{{code, base}}
	}
	comment := "#"
	switch lang {
	case "sql":
		comment = "--"
	case "go":
		comment = "//"
	}
	var out []run
	for i := 0; i < len(code); {
		switch {
		case strings.HasPrefix(code[i:], comment):
			out = append(out, run{code[i:], t.Style(tui.TokenMuted).Italic(true)})
			i = len(code)
		case code[i] == '"' || code[i] == '\'' || code[i] == '`':
			end := stringEnd(code, i)
			out = append(out, run{code[i:end], t.Style(tui.TokenOK)})
			i = end
		case code[i] >= '0' && code[i] <= '9':
			j := i + 1
			for j < len(code) && (code[j] >= '0' && code[j] <= '9' || code[j] == '.') {
				j++
			}
			out = append(out, run{code[i:j], t.Style(tui.TokenWarn)})
			i = j
		case isWordStart(code[i]):
			j := i + 1
			for j < len(code) && isWord(code[j]) {
				j++
			}
			word := code[i:j]
			switch {
			case keywords[lang][word]:
				out = append(out, run{word, t.Style(tui.TokenAccent)})
			case lang == "go" && boolWord(word):
				out = append(out, run{word, t.Style(tui.TokenWarn)})
			default:
				out = append(out, run{word, base})
			}
			i = j
		default:
			j := i + 1
			for j < len(code) && !isWordStart(code[j]) && code[j] != '"' && code[j] != '\'' && code[j] != '`' &&
				!strings.HasPrefix(code[j:], comment) {
				j++
			}
			out = append(out, run{code[i:j], base})
			i = j
		}
	}
	return out
}

func boolWord(word string) bool {
	return word == "true" || word == "false" || word == "nil"
}

func isWordStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isWord(c byte) bool {
	return isWordStart(c) || c >= '0' && c <= '9'
}

func stringEnd(code string, start int) int {
	quote := code[start]
	for i := start + 1; i < len(code); i++ {
		if code[i] == '\\' {
			i++
			continue
		}
		if code[i] == quote {
			return i + 1
		}
	}
	return len(code)
}
