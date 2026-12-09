package config

import (
	"fmt"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
)

// YAMLKey writes a key as a YAML scalar: bare when it is plain, else quoted.
func YAMLKey(k string) string {
	plain := k != "" && isAlpha(k[0]) || k != "" && k[0] >= '0' && k[0] <= '9'
	for i := 0; i < len(k) && plain; i++ {
		c := k[i]
		plain = isAlpha(c) || c >= '0' && c <= '9' || c == '-'
	}
	lower := strings.ToLower(k)
	if lower == "null" || lower == "true" || lower == "false" {
		plain = false
	}
	if plain {
		return k
	}
	return "'" + strings.ReplaceAll(k, "'", "''") + "'"
}

// YAMLKeys writes keys as one scalar, a flow list, or null for none.
func YAMLKeys(keys []string) string {
	switch len(keys) {
	case 0:
		return "null"
	case 1:
		return YAMLKey(keys[0])
	}
	var out []string
	for _, k := range keys {
		out = append(out, YAMLKey(k))
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func indent(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func blank(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, "#")
}

// opensBlock reports whether line is `name:` with only a comment after it.
func opensBlock(line, name string) bool {
	trimmed := strings.TrimLeft(line, " ")
	rest, ok := strings.CutPrefix(trimmed, name)
	if !ok || !strings.HasPrefix(rest, ":") {
		return false
	}
	return blank(rest[1:])
}

// block returns the lines after at that belong to its block, and the indent
// of their first entry.
func block(lines []string, at, outer int) (end, inner int, ok bool) {
	end = at + 1
	inner = -1
	for end < len(lines) && (blank(lines[end]) || indent(lines[end]) > outer) {
		if !blank(lines[end]) && inner < 0 {
			inner = indent(lines[end])
		}
		end++
	}
	for end > at+1 && blank(lines[end-1]) {
		end--
	}
	return end, inner, inner >= 0
}

// opensEntry reports whether line starts with `name:`.
func opensEntry(line, name string) bool {
	trimmed := strings.TrimLeft(line, " ")
	rest, ok := strings.CutPrefix(trimmed, name)
	return ok && strings.HasPrefix(rest, ":")
}

func splitLines(text string) []string { return strings.SplitAfter(text, "\n") }

// SetChainKey rewrites chain name's key: line, or removes it when key is
// empty. It returns false when the file's shape cannot be edited safely; the
// result is read back and must differ only there.
func SetChainKey(text, name, key string) (string, bool) {
	lines := splitLines(text)
	chains := -1
	for i, l := range lines {
		if indent(l) == 0 && opensBlock(l, "chains") {
			chains = i
			break
		}
	}
	if chains < 0 {
		return "", false
	}
	end, _, ok := block(lines, chains, 0)
	if !ok {
		return "", false
	}
	head := -1
	for i := chains + 1; i < end; i++ {
		if opensBlock(lines[i], name) {
			head = i
			break
		}
	}
	if head < 0 {
		return "", false
	}
	ci := indent(lines[head])
	bodyEnd, ki, ok := block(lines, head, ci)
	if !ok {
		return "", false
	}
	var replacement string
	if key != "" {
		replacement = strings.Repeat(" ", ki) + "key: " + YAMLKey(key) + "\n"
	}
	at := -1
	for i := head + 1; i < bodyEnd; i++ {
		if indent(lines[i]) == ki && strings.HasPrefix(strings.TrimLeft(lines[i], " "), "key:") {
			at = i
			break
		}
	}
	out := append([]string(nil), lines...)
	switch {
	case at >= 0 && key != "":
		out[at] = strings.TrimSuffix(replacement, "\n") + commentOf(lines[at]) + "\n"
	case at >= 0:
		out = append(out[:at], out[at+1:]...)
	case key != "":
		out = append(out[:head+1], append([]string{replacement}, out[head+1:]...)...)
	}
	joined := strings.Join(out, "")
	want := Load(text)
	for i := range want.Chains {
		if want.Chains[i].Name == name {
			want.Chains[i].Key = key
		}
	}
	got := Load(joined)
	if !same(want, got) {
		return "", false
	}
	return joined, true
}

// SetActionKeys rewrites the keys: entry for action to keys (nil removes the
// entry), adding keys: when missing. It returns false when the file cannot be
// edited safely; the result is read back and must differ only there.
func SetActionKeys(text, action string, keys []string, bound bool) (string, bool) {
	lines := splitLines(text)
	out := append([]string(nil), lines...)
	entry := func(i int) string {
		if !bound {
			return ""
		}
		return strings.Repeat(" ", i) + action + ": " + YAMLKeys(keys) + "\n"
	}
	at := -1
	for i, l := range lines {
		if indent(l) == 0 && strings.HasPrefix(strings.TrimLeft(l, " "), "keys:") {
			at = i
			break
		}
	}
	if at >= 0 {
		if !opensBlock(lines[at], "keys") {
			return "", false
		}
		end, inner, ok := block(lines, at, 0)
		if !ok {
			inner = 2
		}
		found := -1
		for i := at + 1; i < end; i++ {
			if indent(lines[i]) == inner && opensEntry(lines[i], action) {
				found = i
				break
			}
		}
		switch {
		case found >= 0:
			last := found + 1
			for last < end && (indent(lines[last]) > inner ||
				indent(lines[last]) == inner && strings.HasPrefix(strings.TrimLeft(lines[last], " "), "- ")) {
				last++
			}
			var repl []string
			if bound {
				line := strings.TrimSuffix(entry(inner), "\n") + commentOf(lines[found]) + "\n"
				repl = []string{line}
			}
			out = append(out[:found], append(repl, out[last:]...)...)
		case bound:
			out = append(out[:end], append([]string{entry(inner)}, out[end:]...)...)
		}
	} else if bound {
		if n := len(out); n > 0 && !strings.HasSuffix(out[n-1], "\n") {
			out = append(out, "\n")
		}
		out = append(out, "keys:\n"+entry(2))
	}
	joined := strings.Join(out, "")
	want := Load(text)
	wantAt := -1
	for i := range want.Keys {
		if want.Keys[i].Action == action {
			wantAt = i
			break
		}
	}
	switch {
	case wantAt >= 0 && bound:
		want.Keys[wantAt].Keys = append([]string(nil), keys...)
	case wantAt >= 0 && !bound:
		want.Keys = append(want.Keys[:wantAt], want.Keys[wantAt+1:]...)
	case bound:
		want.Keys = append(want.Keys, KeySetting{Action: action, Keys: append([]string(nil), keys...)})
	}
	got := Load(joined)
	if !same(want, got) {
		return "", false
	}
	return joined, true
}

// SetTheme rewrites theme: to name, or its base: when it is a map, adding
// theme: at the end when missing. Comments are kept. It returns false when the
// file cannot be edited safely.
func SetTheme(text, name string) (string, bool) {
	lines := splitLines(text)
	out := append([]string(nil), lines...)
	value := YAMLKey(name)
	at := -1
	for i, l := range lines {
		if indent(l) == 0 && opensEntry(l, "theme") {
			at = i
			break
		}
	}
	switch {
	case at < 0:
		if n := len(out); n > 0 && !strings.HasSuffix(out[n-1], "\n") {
			out = append(out, "\n")
		}
		out = append(out, "theme: "+value+"\n")
	case opensBlock(lines[at], "theme"):
		end, ti, ok := block(lines, at, 0)
		if !ok {
			return "", false
		}
		base := -1
		for i := at + 1; i < end; i++ {
			if indent(lines[i]) == ti && opensEntry(lines[i], "base") {
				base = i
				break
			}
		}
		if base >= 0 {
			replaced, ok := replaceValue(out[base], value)
			if !ok {
				return "", false
			}
			out[base] = replaced
		} else {
			out = append(out[:at+1], append([]string{strings.Repeat(" ", ti) + "base: " + value + "\n"}, out[at+1:]...)...)
		}
	default:
		line := lines[at]
		rest := strings.TrimLeft(strings.TrimPrefix(strings.TrimLeft(line, " "), "theme:"), " ")
		if strings.HasPrefix(rest, "{") {
			replaced, ok := setFlowBase(line, value)
			if !ok {
				return "", false
			}
			out[at] = replaced
		} else {
			replaced, ok := replaceValue(line, value)
			if !ok {
				return "", false
			}
			out[at] = replaced
		}
	}
	joined := strings.Join(out, "")
	want := Load(text)
	switch {
	case want.Theme != nil && want.Theme.IsMap && want.Theme.Spec != nil:
		s := *want.Theme.Spec
		s.Base = name
		want.Theme = &ThemeSetting{Name: name, Spec: &s, IsMap: true}
	default:
		want.Theme = &ThemeSetting{Name: name}
	}
	got := Load(joined)
	if !sameTheme(want.Theme, got.Theme) {
		return "", false
	}
	want.Theme, got.Theme = nil, nil
	if !same(want, got) {
		return "", false
	}
	return joined, true
}

// setFlowBase adds or replaces base: in a theme: { ... } line.
func setFlowBase(line, value string) (string, bool) {
	if strings.Count(line, "base:") > 1 {
		return "", false
	}
	if strings.Count(line, "base:") == 1 {
		start := strings.Index(line, "base:") + len("base:")
		tail := line[start:]
		end := strings.IndexAny(tail, ",}")
		if end < 0 {
			end = len(tail)
		}
		return line[:start-len("base:")] + "base: " + value + tail[end:], true
	}
	open := strings.Index(line, "{")
	if open < 0 {
		return "", false
	}
	rest := line[open+1:]
	rest = strings.TrimLeft(rest, " ")
	if strings.HasPrefix(rest, "}") {
		return line[:open+1] + " base: " + value + " " + line[open+1:], true
	}
	return line[:open+1] + " base: " + value + "," + line[open+1:], true
}

// replaceValue replaces a line's value, keeping its key, spacing and comment.
func replaceValue(line, value string) (string, bool) {
	colon := strings.IndexByte(line, ':')
	if colon < 0 {
		return "", false
	}
	after := line[colon+1:]
	lead := len(after) - len(strings.TrimLeft(after, " "))
	body := strings.TrimLeft(after, " ")
	trimmedNewlines := strings.TrimRight(body, "\r\n")
	end := strings.Index(trimmedNewlines, " #")
	if end < 0 {
		end = len(trimmedNewlines)
	}
	old := body[:end]
	kept := old[len(strings.TrimRight(old, " ")):]
	return line[:colon+1] + after[:lead] + value + kept + body[end:], true
}

// commentOf returns the trailing `# comment` of a line, with its leading
// space, or "".
func commentOf(line string) string {
	body := strings.TrimRight(line, "\r\n")
	at := strings.Index(body, " #")
	if at < 0 {
		return ""
	}
	return body[at:]
}

func sameTheme(a, b *ThemeSetting) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.IsMap != b.IsMap {
		return false
	}
	if a.Name != b.Name {
		return false
	}
	if a.Spec == nil || b.Spec == nil {
		return a.Spec == nil && b.Spec == nil
	}
	return sameSpec(*a.Spec, *b.Spec)
}

func sameSpec(a, b tui.ThemeSpec) bool {
	if a.Base != b.Base || len(a.Colours) != len(b.Colours) ||
		len(a.Severity) != len(b.Severity) || len(a.SeverityScale) != len(b.SeverityScale) {
		return false
	}
	for k, v := range a.Colours {
		if b.Colours[k] != v {
			return false
		}
	}
	for i := range a.Severity {
		if a.Severity[i] != b.Severity[i] {
			return false
		}
	}
	for i := range a.SeverityScale {
		if a.SeverityScale[i] != b.SeverityScale[i] {
			return false
		}
	}
	return true
}

func same(a, b Config) bool {
	if len(a.Chains) != len(b.Chains) || len(a.Keys) != len(b.Keys) ||
		a.FilePicker != b.FilePicker || a.History != b.History ||
		a.Notify != b.Notify || a.Images != b.Images ||
		a.CheckersSet != b.CheckersSet || len(a.Checkers) != len(b.Checkers) ||
		len(a.Errors) != len(b.Errors) || len(a.OwnChainNames) != len(b.OwnChainNames) {
		return false
	}
	for i := range a.Chains {
		if !sameChain(a.Chains[i], b.Chains[i]) {
			return false
		}
	}
	for i := range a.Keys {
		if a.Keys[i].Action != b.Keys[i].Action || len(a.Keys[i].Keys) != len(b.Keys[i].Keys) {
			return false
		}
		for j := range a.Keys[i].Keys {
			if a.Keys[i].Keys[j] != b.Keys[i].Keys[j] {
				return false
			}
		}
	}
	for i := range a.Checkers {
		if a.Checkers[i] != b.Checkers[i] {
			return false
		}
	}
	for i := range a.Errors {
		if a.Errors[i] != b.Errors[i] {
			return false
		}
	}
	for i := range a.OwnChainNames {
		if a.OwnChainNames[i] != b.OwnChainNames[i] {
			return false
		}
	}
	return sameTheme(a.Theme, b.Theme)
}

func sameChain(a, b Chain) bool {
	if a.Name != b.Name || a.Description != b.Description || a.Key != b.Key ||
		a.Needs != b.Needs || a.Ephemeral != b.Ephemeral || a.Display != b.Display ||
		a.Takeover != b.Takeover || a.Source != b.Source || len(a.Steps) != len(b.Steps) ||
		len(a.Params) != len(b.Params) {
		return false
	}
	if (a.Notify == nil) != (b.Notify == nil) || a.Notify != nil && *a.Notify != *b.Notify {
		return false
	}
	for i := range a.Steps {
		if a.Steps[i] != b.Steps[i] {
			return false
		}
	}
	for i := range a.Params {
		if fmt.Sprint(a.Params[i]) != fmt.Sprint(b.Params[i]) {
			return false
		}
	}
	return true
}
