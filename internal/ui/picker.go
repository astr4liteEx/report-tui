// The file and scope picker: fzf or file_picker: as a short run in the pane,
// or the built-in filtered list.
package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/astr4liteEx/report/sdk"
)

type pickTarget uint8

const (
	pickField pickTarget = iota
	pickScope
	pickArgs
)

type picking struct {
	Run     uint64
	Scratch *run.Scratch
	Target  pickTarget
	Field   int
	Focus   tui.Panel
}

type listPicker struct {
	Items  []string
	Query  string
	Sel    int
	Target pickTarget
	Field  int
}

func (l *listPicker) picksScope() bool { return l.Target == pickScope }

func (l *listPicker) shown() []string {
	q := strings.ToLower(l.Query)
	var out []string
	for _, item := range l.Items {
		if strings.Contains(strings.ToLower(item), q) {
			out = append(out, item)
		}
	}
	return out
}

// fzfScript prints fzf's highlighted file, or the typed query when nothing
// matches, and fails on esc or an error.
const fzfScript = `out=$(fzf --print-query); code=$?; [ "$code" -le 1 ] || exit "$code"; printf '%s\n' "$out" | tail -n 1`

const fzfScopeScript = "fzf --multi --reverse --header 'tab marks several rows · enter adds their IDs'"

// matchingFiles lists the report's files matching glob, sorted. A glob
// without / matches file names at any depth; one with / matches the path from
// the report root. .git is always skipped.
func matchingFiles(root, glob string) []string {
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				if name != ".git" {
					walk(filepath.Join(dir, name))
				}
				continue
			}
			path := filepath.Join(dir, name)
			info, err := os.Stat(path)
			if err != nil || info.IsDir() {
				continue
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			base := filepath.Base(path)
			matches := glob == ""
			if glob != "" {
				if strings.Contains(glob, "/") {
					matches = globMatch(glob, rel)
				} else {
					matches = globMatch(glob, base)
				}
			}
			if matches {
				out = append(out, rel)
			}
		}
	}
	walk(root)
	sort.Strings(out)
	return out
}

// globMatch matches * (not /) and ? (not /) in a glob.
func globMatch(pattern, s string) bool {
	g, v := []rune(pattern), []rune(s)
	var goMatch func(int, int) bool
	goMatch = func(i, j int) bool {
		if i == len(g) {
			return j == len(v)
		}
		switch g[i] {
		case '*':
			for k := j; k <= len(v); k++ {
				if k > j && v[k-1] == '/' {
					break
				}
				if goMatch(i+1, k) {
					return true
				}
			}
			return false
		case '?':
			return j < len(v) && v[j] != '/' && goMatch(i+1, j+1)
		default:
			return j < len(v) && v[j] == g[i] && goMatch(i+1, j+1)
		}
	}
	return goMatch(0, 0)
}

// shellQuote quotes a path for the palette's argument line.
func shellQuote(s string) string {
	plain := s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("_./-+:@,=%", r))
	}) < 0
	if plain {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// scopeLines lists scope rows as the picker shows them.
func scopeLines(rows []sdk.ScopeRow) []string {
	var out []string
	for _, r := range rows {
		line := r.ID + "  " + r.Host
		if r.Port != 0 {
			line += ":" + itoa(r.Port)
		}
		if r.Protocol != "" {
			line += "/" + r.Protocol
		}
		out = append(out, line)
	}
	return out
}

// pickFile starts the picker for the current field or argument line.
func (a *App) pickFile(target pickTarget) {
	if a.Palette == nil {
		return
	}
	glob := ""
	field := 0
	if a.Palette.Form != nil {
		form := a.Palette.Form
		field = form.Form.Field()
		if field < 0 || field >= len(form.Chain.Params) {
			return
		}
		p := form.Chain.Params[field]
		switch target {
		case pickField:
			if p.Kind != config.KindFile {
				return
			}
			glob = p.Glob
		case pickScope:
			if p.Kind != config.KindScope {
				return
			}
		}
	} else if a.Palette.Args == nil {
		return
	}
	var items []string
	if target == pickScope {
		if len(a.Report.Scope) == 0 {
			a.toast = "scope.csv has no rows to pick from"
			return
		}
		items = scopeLines(a.Report.Scope)
	} else {
		items = matchingFiles(a.Root, glob)
	}
	command := ""
	fzf, _ := exec.LookPath("fzf")
	if target == pickScope {
		if fzf != "" {
			command = fzfScopeScript
		}
	} else if a.FilePicker != "" {
		command = a.FilePicker
	} else if fzf != "" {
		command = fzfScript
	}
	if command == "" {
		a.ListPicker = &listPicker{Items: items, Target: target, Field: field}
		return
	}
	if err := a.startPicker(command, items, target, field); err != nil {
		a.toast = "could not start the picker: " + err.Error()
	}
}

func (a *App) startPicker(command string, items []string, target pickTarget, field int) error {
	scratch, err := run.NewScratch()
	if err != nil {
		return err
	}
	list := filepath.Join(scratch.RunTmp(), "files")
	var data strings.Builder
	for _, item := range items {
		data.WriteString(item)
		data.WriteByte('\n')
	}
	if err := os.WriteFile(list, []byte(data.String()), 0o600); err != nil {
		_ = scratch.Remove()
		return err
	}
	script := "{ " + command + "\n} < \"$1\" > \"$2\""
	argv := []string{"bash", "-c", script, "report-tui-pick", list, scratch.Output()}
	focus := a.focus
	label := "pick a file"
	if target == pickScope {
		label = "pick scope rows"
	}
	e, err := a.launch(label, argv, Pane(), scratch)
	if err != nil {
		_ = scratch.Remove()
		return err
	}
	e.Ephemeral = false
	a.picking = &picking{Run: e.ID, Scratch: scratch, Target: target, Field: field, Focus: focus}
	return nil
}

// finishPicker removes the picker run and fills the field when it exited 0.
func (a *App) finishPicker() {
	p := a.picking
	if p == nil {
		return
	}
	e := a.Runs.Entry(p.Run)
	if e == nil {
		a.picking = nil
		return
	}
	if e.IsLive() {
		return
	}
	a.Runs.Remove(p.Run)
	a.Runs.Sync()
	a.picking = nil
	if e.Ended != nil && e.Ended.Status.State == run.Exited && e.Ended.Status.Code == 0 {
		data, _ := os.ReadFile(p.Scratch.Output())
		if p.Target == pickScope {
			a.fillPicker(p.Target, string(data), p.Field)
		} else {
			lines := strings.Split(string(data), "\n")
			for _, line := range lines {
				line = strings.TrimRight(line, " \t\r")
				if line != "" {
					a.fillPicker(p.Target, line, p.Field)
					break
				}
			}
		}
	}
	_ = p.Scratch.Remove()
	a.Runs.Keys = false
	a.setFocus(p.Focus)
}

// fillPicker puts a picked value in the form field, scope field or argument
// line. Scope IDs are added once, separated by ", ".
func (a *App) fillPicker(target pickTarget, value string, field int) {
	if a.Palette == nil {
		return
	}
	switch target {
	case pickField:
		if a.Palette.Form != nil {
			a.Palette.Form.Form.SetValue(field, value)
		}
	case pickScope:
		if a.Palette.Form == nil {
			return
		}
		form := a.Palette.Form.Form
		existing := form.Value(field)
		for _, line := range strings.Split(value, "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			id := fields[0]
			taken := false
			for _, have := range strings.Split(existing, ",") {
				if strings.TrimSpace(have) == id {
					taken = true
					break
				}
			}
			if taken {
				continue
			}
			if strings.TrimSpace(existing) != "" {
				existing = strings.TrimRight(existing, ", ") + ", "
			}
			existing += id
		}
		form.SetValue(field, existing)
	case pickArgs:
		if a.Palette.Args == nil {
			return
		}
		args := a.Palette.Args
		if args.Text != "" && !strings.HasSuffix(args.Text, " ") {
			args.Text += " "
		}
		args.Text += shellQuote(value)
	}
}

// listPickerKey handles a key while the built-in list is open.
func (a *App) listPickerKey(msg tea.KeyPressMsg) bool {
	lp := a.ListPicker
	if lp == nil {
		return false
	}
	count := len(lp.shown())
	ctrl := msg.Mod&tea.ModCtrl != 0
	switch msg.Code {
	case tea.KeyEsc:
		a.ListPicker = nil
	case tea.KeyEnter:
		typed := ""
		if !lp.picksScope() {
			typed = lp.Query
		}
		shown := lp.shown()
		picked := typed
		if lp.Sel >= 0 && lp.Sel < len(shown) {
			picked = shown[lp.Sel]
		}
		target, field := lp.Target, lp.Field
		a.ListPicker = nil
		if picked != "" {
			a.fillPicker(target, picked, field)
		}
	case tea.KeyUp:
		if lp.Sel > 0 {
			lp.Sel--
		}
	case tea.KeyDown:
		if lp.Sel < count-1 {
			lp.Sel++
		}
	case tea.KeyBackspace:
		if r := []rune(lp.Query); len(r) > 0 {
			lp.Query = string(r[:len(r)-1])
		}
		lp.Sel = 0
	case tea.KeySpace:
		if !ctrl {
			lp.Query += " "
			lp.Sel = 0
		}
	default:
		if ctrl {
			if msg.Code == 'p' && lp.Sel > 0 {
				lp.Sel--
			} else if msg.Code == 'n' && lp.Sel < count-1 {
				lp.Sel++
			}
			return true
		}
		if text, ok := compactKey(msg); ok {
			lp.Query += text
			lp.Sel = 0
		}
	}
	return true
}
