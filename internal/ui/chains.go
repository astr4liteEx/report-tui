// Built-in write chains, their confirmations, needs, hotkeys and editors.
package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/astr4liteEx/report/sdk"
)

type sdkConfig = sdk.Config

type selectNew struct {
	Run    uint64
	Pages  bool
	Before []string
}

type revGuard struct {
	Chain string
	ID    string
}

// severities is the report's severity order.
func (a *App) severities() []string {
	if a.Report == nil || len(a.Report.Severities) == 0 {
		return []string{"critical", "high", "medium", "low", "info"}
	}
	return a.Report.Severities
}

// unmet is why a chain with needs cannot run now, or "".
func (a *App) unmet(needs config.Needs) string {
	finding := a.selectedFinding() != nil
	problem := a.selectedProblem() != nil
	page := a.selectedPage() != nil
	if a.current == ViewEvidence {
		// In Evidence, the selection is the file's owner, not the Findings
		// or Pages panel's own selection.
		finding, problem, page = false, false, false
		if e := a.selectedEvidence(); e != nil {
			switch e.Kind {
			case "finding":
				finding = true
			case "page":
				page = true
			}
		}
	}
	selected := finding || problem
	switch needs {
	case config.NeedsFinding:
		if !finding {
			return "needs a finding"
		}
	case config.NeedsProblem:
		if !problem {
			return "needs a problem"
		}
	case config.NeedsPage:
		if !page {
			return "needs a page"
		}
	case config.NeedsAny:
		if !selected && !page {
			return "needs a finding, page or problem"
		}
	case config.NeedsFindingOrPage:
		if !finding && !page {
			return "needs a finding or page"
		}
	}
	return ""
}

// noScopeRow is why remove-scope cannot run on the Scope selection.
func (a *App) noScopeRow() string {
	if !a.scopeUsed {
		return "needs a scope row (in the Scope view)"
	}
	ids := a.Report.ScopeIDs()
	if len(ids) == 0 {
		return "needs a scope row"
	}
	id := a.selectedScopeID()
	for _, row := range a.Report.Scope {
		if row.ID == id {
			return ""
		}
	}
	return "can't remove an ID that isn't in scope.csv"
}

// hotkey runs a user chain from its configured key.
func (a *App) hotkey(name string) {
	c, ok := config.FindChain(a.Chains, name)
	if !ok {
		return
	}
	if why := a.unmet(c.Needs); why != "" {
		a.toast = name + " " + why
		return
	}
	a.chooseChain(c, nil)
}

// writeAction runs a view's write chain: the user's chain of that name, or
// the built-in, asking before it deletes anything named.
func (a *App) writeAction(action tui.Action) {
	name := ""
	for _, b := range config.BuiltinActions {
		if b.Action == string(action) {
			name = b.Name
			break
		}
	}
	if name == "" {
		return
	}
	if user, ok := config.FindChain(a.Chains, name); ok {
		a.hotkey(user.Name)
		return
	}
	builtins := config.BuiltinChains(a.severities())
	chain, ok := config.FindChain(builtins, name)
	if !ok {
		return
	}
	if name == "remove-scope" {
		if why := a.noScopeRow(); why != "" {
			a.toast = "remove-scope " + why
			return
		}
	} else if why := a.unmet(chain.Needs); why != "" {
		a.toast = name + " " + why
		return
	}
	switch name {
	case "remove-finding":
		f := a.selectedFinding()
		if f == nil {
			return
		}
		a.confirm = confirmState{kind: confirmChain, chain: chain, hasChain: true,
			question:  fmt.Sprintf("remove %s %s? y/n", f.ID, f.Title),
			expectVar: "REPORT_FINDING_ID", expectValue: f.ID}
	case "remove-page":
		p := a.selectedPage()
		if p == nil {
			return
		}
		a.confirm = confirmState{kind: confirmChain, chain: chain, hasChain: true,
			question:  fmt.Sprintf("remove %s %s? y/n", p.ID, p.Title),
			expectVar: "REPORT_PAGE_ID", expectValue: p.ID}
	case "remove-scope":
		id := a.selectedScopeID()
		var row *string
		for i := range a.Report.Scope {
			if a.Report.Scope[i].ID == id {
				row = &a.Report.Scope[i].Host
				break
			}
		}
		if row == nil {
			return
		}
		var by []string
		for _, at := range a.Report.FindingsOn(id) {
			if at >= 0 && at < len(a.Report.Findings) {
				by = append(by, a.Report.Findings[at].ID)
			}
		}
		question := fmt.Sprintf("remove %s (%s)? y/n", id, *row)
		if len(by) > 0 {
			question = fmt.Sprintf("remove %s (%s), cited by %s? y/n", id, *row, strings.Join(by, ", "))
		}
		a.confirm = confirmState{kind: confirmChain, chain: chain, hasChain: true,
			question: question, expectVar: "REPORT_SCOPE_ID", expectValue: id}
	case "prune-evidence":
		n := 0
		for _, e := range a.Report.EvidenceFiles() {
			if e.Owner == "" && e.Record.Exists {
				n++
			}
		}
		if n == 0 {
			a.toast = "no orphan evidence files"
			return
		}
		a.confirm = confirmState{kind: confirmChain, chain: chain, hasChain: true,
			question: fmt.Sprintf("delete %d orphan evidence %s? y/n", n, plural(n, "file"))}
	case "set-severity":
		f := a.selectedFinding()
		if f == nil {
			return
		}
		a.confirm = confirmState{}
		a.chooseChain(chain, []tui.KeyValue{{Name: "SEVERITY", Value: string(f.Severity)}})
	default:
		a.chooseChain(chain, nil)
	}
}

// confirmedChain runs a chain confirmed with y. A selection that moved off
// what the question named stops it.
func (a *App) confirmedChain(c confirmState) {
	if c.expectVar != "" {
		found := false
		for _, kv := range a.SelectionEnv() {
			if kv == c.expectVar+"="+c.expectValue {
				found = true
			}
		}
		if !found {
			a.toast = "the selection moved off " + c.expectValue + " while you were asked; nothing removed"
			return
		}
	}
	a.chooseChain(c.chain, nil)
}

// selectNewItems selects the finding or page a new-* run added.
func (a *App) selectNewItems(n *selectNew) {
	added := func(id string) bool {
		for _, before := range n.Before {
			if before == id {
				return false
			}
		}
		return true
	}
	if n.Pages {
		for i, p := range a.Report.Pages {
			if added(p.ID) {
				a.pagesSel = i
				a.setView(ViewPages)
				return
			}
		}
		return
	}
	for i, f := range a.Report.Findings {
		if added(f.ID) {
			a.findingsSel = i
			a.setView(ViewFindings)
			return
		}
	}
}

// toastIfStale reports a guarded built-in that wrote nothing because what it
// changed changed since it was read. A typed result is authoritative; the
// exit-code/transcript match is only for an older report with no result file.
func (a *App) toastIfStale(e *Entry) bool {
	if e.RevGuard == nil || e.Ended == nil || e.Ended.Status.State != run.Exited {
		return false
	}
	code := e.Ended.Status.Code
	stale := code == 3
	if e.StepResult != nil {
		stale = stale || e.StepResult.Stale
	} else if code != 0 && e.Run != nil {
		stale = stale || strings.Contains(e.Run.Transcript(), "error[rev]")
	}
	if !stale {
		return false
	}
	a.pushToast(fmt.Sprintf("%s: %s changed since it was read; refreshed, try again", e.RevGuard.Chain, e.RevGuard.ID))
	return true
}

// editAction is `e`: the user's edit chain or the built-in editor on the
// selected item.
func (a *App) editAction() {
	if a.current == ViewEvidence {
		a.editEvidence()
		return
	}
	if a.focus == tui.PanelPages {
		p := a.selectedPage()
		if p == nil {
			a.toast = "edit needs a page"
			return
		}
		a.editFile(filepath.Join(a.Root, p.Path), a.pageLine(p))
		return
	}
	if user, ok := config.FindChain(a.Chains, "edit"); ok && a.current != ViewScope {
		a.hotkey(user.Name)
		return
	}
	if a.current == ViewScope {
		line := 0
		id := a.selectedScopeID()
		for _, row := range a.Report.Scope {
			if row.ID == id && row.Lines != nil {
				line = row.Lines.Row
			}
		}
		a.editFile(filepath.Join(a.Root, "scope.csv"), line)
		return
	}
	if a.lastList == tui.PanelProblems {
		p := a.selectedProblem()
		if p == nil || p.Path == "" {
			a.toast = "edit needs a problem"
			return
		}
		a.editFile(filepath.Join(a.Root, p.Path), p.Line)
		return
	}
	f := a.selectedFinding()
	if f == nil {
		a.toast = "edit needs a finding"
		return
	}
	a.editFile(filepath.Join(a.Root, f.Path), a.findingLine(f))
}

// editTarget is what the built-in edit would open.
func (a *App) editTarget() (string, bool) {
	if a.current == ViewScope {
		return filepath.Join(a.Root, "scope.csv"), true
	}
	if a.focus == tui.PanelPages {
		if p := a.selectedPage(); p != nil {
			return filepath.Join(a.Root, p.Path), true
		}
		return "", false
	}
	if a.lastList == tui.PanelProblems {
		if p := a.selectedProblem(); p != nil && p.Path != "" {
			return filepath.Join(a.Root, p.Path), true
		}
		return "", false
	}
	if f := a.selectedFinding(); f != nil {
		return filepath.Join(a.Root, f.Path), true
	}
	return "", false
}

func (a *App) editEvidence() {
	e := a.selectedEvidence()
	if e == nil {
		a.toast = "edit needs an evidence file"
		return
	}
	if e.Record.File == "" {
		a.toast = e.Shown + ": missing"
		return
	}
	if !isTextFile(e.Record.File) {
		a.pushToast(e.Shown + ": not a text file")
		return
	}
	a.editFile(e.Record.File, 0)
}

func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".pdf", ".zip", ".gz", ".xz":
		return false
	}
	return true
}

// editorArgv chooses $VISUAL, $EDITOR, then an editor on PATH.
func editorArgv(visual, editor, path, file string, line int) ([]string, bool) {
	split := func(s string) []string { return strings.Fields(s) }
	argv := split(visual)
	if len(argv) == 0 {
		argv = split(editor)
	}
	if len(argv) == 0 {
		for _, name := range []string{"nvim", "vim", "vi", "nano"} {
			if found, err := exec.LookPath(name); err == nil {
				argv = []string{found}
				break
			}
		}
	}
	if len(argv) == 0 {
		return nil, false
	}
	program := filepath.Base(argv[0])
	takesLine := map[string]bool{"vi": true, "vim": true, "nvim": true, "nano": true, "micro": true, "emacs": true, "kak": true, "hx": true}
	if line > 0 && takesLine[program] {
		argv = append(argv, fmt.Sprintf("+%d", line))
	}
	return append(argv, file), true
}

func (a *App) editFile(file string, line int) {
	argv, ok := editorArgv(a.EditorVisual, a.EditorEditor, "", file, line)
	if !ok {
		a.toast = "no editor found: set $VISUAL or $EDITOR"
		return
	}
	rel, err := filepath.Rel(a.Root, file)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = file
	}
	a.used("chain edit")
	e, err := a.launch("edit "+rel, argv, TakeOver(Raw), nil)
	if err != nil {
		a.toast = err.Error()
		return
	}
	e.Ephemeral = true
	e.Editor = true
}

// pluginSettings asks which plugin, settings first then the other installed
// ones, and opens its x-<plugin> section in the editor.
func (a *App) pluginSettings() {
	if a.commands == nil || !a.commands.Ready || a.commands.Failed {
		a.toast = "report's plugins are still loading; try again in a moment"
		return
	}
	installed := a.commands.PluginNames()
	var configRead *reportConfig
	if a.Client != nil {
		cfg, err := a.Client.Config()
		if err != nil {
			a.toast = "plugin-settings: " + err.Error()
			return
		}
		configRead = &reportConfig{Config: cfg}
	}
	var options []string
	if configRead != nil {
		for key := range configRead.Config.Extra {
			if strings.HasPrefix(key, "x-") {
				options = append(options, strings.TrimPrefix(key, "x-"))
			}
		}
	}
	sortStrings(options)
	var others []string
	for _, p := range installed {
		if !contains(options, p) {
			others = append(others, p)
		}
	}
	sortStrings(others)
	options = append(options, others...)
	if len(options) == 0 {
		a.toast = "no plugins installed and no plugin settings in report.yaml"
		return
	}
	chain := config.Chain{Name: "plugin-settings", Ephemeral: true, Display: config.Takeover, Takeover: config.Raw,
		Params: []config.Param{{Name: "PLUGIN", Kind: config.KindChoice, Options: options, Default: options[0], HasDefault: true}}}
	form := newForm(chain)
	form.Then = formPluginSettings
	if configRead != nil {
		form.Rev = configRead.Config.Rev
	}
	if a.Palette == nil {
		a.Palette = &paletteState{P: tui.Palette{Prefix: "report"}}
	}
	a.Palette.Form = form
}

type reportConfig struct{ Config *sdkConfig }

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (a *App) editPluginSettings(name, rev string) {
	if a.Client == nil {
		a.toast = "plugin-settings needs report"
		return
	}
	read := func() (*sdkConfig, error) { return a.Client.Config() }
	cfg, err := read()
	if err != nil {
		a.toast = "plugin-settings: " + err.Error()
		return
	}
	section := "x-" + name
	has := false
	for key := range cfg.Extra {
		if key == section {
			has = true
		}
	}
	if !has {
		if err := a.Client.StartPluginSettings(name, rev); err != nil {
			a.toast = "plugin-settings: " + err.Error()
			return
		}
		cfg, err = read()
		if err != nil {
			a.toast = "plugin-settings: " + err.Error()
			return
		}
	}
	file := filepath.Join(a.Root, "report.yaml")
	line := 0
	if cfg.Lines != nil {
		if cfg.Lines.File != "" {
			file = cfg.Lines.File
		}
		if pos, ok := cfg.Lines.Keys[section]; ok {
			line = pos.Line
		}
	}
	a.editFile(file, line)
}
