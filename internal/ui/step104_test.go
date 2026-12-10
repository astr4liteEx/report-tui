package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/run"
)

func writeConfig(t *testing.T, f fixture, text string) string {
	t.Helper()
	path := filepath.Join(f.root, "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.installConfig(config.LoadFile(path), path)
	return path
}

func fakeCommands() *commandListing {
	return &commandListing{Ready: true, Commands: reportCommands()}
}

func reportCommands() report.Commands {
	return report.Commands{
		Builtins: []record.Command{
			{Name: "version", Source: "builtin", Description: record.Description{Summary: "Show the version", Usage: "report version"}},
			{Name: "finding", Source: "builtin", Description: record.Description{
				Summary: "Findings",
				Usage:   "report finding get <id> [--json], or report finding add < records.jsonl, or report finding set <id> severity <level>",
			}},
			{Name: "scope", Source: "builtin", Description: record.Description{Summary: "Scope", Usage: "report scope match < records.jsonl"}},
		},
		Plugins: []record.Command{{Name: "greet", Source: "extension", Description: record.Description{Summary: "Say hello", Usage: "report greet <name>"}}},
	}
}

func selectRow(t *testing.T, a *App, name string) {
	t.Helper()
	rows := a.paletteRows()
	sel := 0
	for _, row := range rows {
		if !row.Selectable() {
			continue
		}
		i, ok := row.Index()
		if ok && i < len(a.Palette.P.Entries) && a.Palette.P.Entries[i].Name == name {
			a.Palette.P.Sel = sel
			return
		}
		sel++
	}
	t.Fatalf("no palette row %q", name)
}

func TestPaletteGroupsFoldRankingAndRecents(t *testing.T) {
	f := newFixture(t)
	// Tall enough that every group is visible below the palette's own padding.
	f.app.SetSize(100, 30)
	writeConfig(t, f, "chains:\n  jump:\n    description: Go somewhere\n    steps: [echo jump]\n")
	f.app.commands = fakeCommands()
	typeKey(f.app, '/', "/")
	out := screen(f.app)
	for _, want := range []string{"chains", "jump", "plugins", "greet", "report", "finding", "TUI actions"} {
		if !strings.Contains(out, want) {
			t.Fatalf("palette lacks %q:\n%s", want, out)
		}
	}
	// Typing searches every action's name.
	typeKey(f.app, 'f', "f")
	typeKey(f.app, 's', "s")
	typeKey(f.app, 'e', "e")
	typeKey(f.app, 't', "t")
	rows := aRows(f.app)
	if len(rows) == 0 {
		t.Fatal("fset matched nothing")
	}
	entry, ok := f.app.Palette.P.Selected()
	if !ok || entry.Name != "finding set" {
		t.Fatalf("selected = %+v", entry)
	}
	// Empty query groups the report noun as one fold, unwrapping to its actions.
	f.app.Palette.P.Query = ""
	f.app.Palette.P.Sel = 0
	rows = aRows(f.app)
	foundFold := false
	sel := 0
	for _, row := range rows {
		if !row.Selectable() {
			continue
		}
		if row.Kind == tui.RowFold {
			i, _ := row.Index()
			if f.app.Palette.P.Entries[i].Fold == "finding" {
				foundFold = true
				f.app.Palette.P.Sel = sel
			}
		}
		sel++
	}
	if !foundFold {
		t.Fatalf("finding was not folded:\n%+v", rows)
	}
	if !f.app.paletteFold(rows, true) {
		t.Fatal("could not unfold finding")
	}
	rows = aRows(f.app)
	foundMember := false
	for _, row := range rows {
		if row.Kind == tui.RowMember {
			i, _ := row.Index()
			if f.app.Palette.P.Entries[i].Name == "finding set" {
				foundMember = true
			}
		}
	}
	if !foundMember {
		t.Fatal("finding set is not under the open fold")
	}
	// Recents come first, marked by the header.
	f.app.Palette.P.Query = ""
	f.app.Recent = []string{"chain jump"}
	rows = aRows(f.app)
	if len(rows) < 2 || rows[0].Header != "recent" || rows[1].Kind != tui.RowEntry {
		t.Fatalf("recent rows = %+v", rows)
	}
	// stdin-only report commands get no rows.
	for _, e := range f.app.Palette.P.Entries {
		if e.Kind == tui.RptKind && strings.Contains(e.Name, "scope") {
			t.Fatalf("stdin-only scope row offered: %+v", e)
		}
	}
}

func aRows(a *App) []tui.Row { return a.paletteRows() }

func TestPalettePluginLoadingAndHelpFailure(t *testing.T) {
	f := newFixture(t)
	f.app.commands = &commandListing{ch: make(chan commandResult, 1)}
	typeKey(f.app, '/', "/")
	if out := screen(f.app); !strings.Contains(out, "loading…") {
		t.Fatalf("no loading row:\n%s", out)
	}
	f.app.commands.ch <- commandResult{err: os.ErrPermission}
	f.app.pollCommands()
	if !strings.Contains(f.app.toast, "could not list") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if len(f.app.paletteEntries()) != 0 && f.app.commands.Ready {
		for _, e := range f.app.paletteEntries() {
			if e.Kind == tui.PluginKind || e.Kind == tui.RptKind {
				t.Fatalf("rows despite the failure: %+v", e)
			}
		}
	}
}

func TestPaletteArgumentLineAndPluginRun(t *testing.T) {
	f := newFixture(t)
	f.app.commands = fakeCommands()
	writeConfig(t, f, "")
	typeKey(f.app, '/', "/")
	selectRow(t, f.app, "greet")
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette == nil || f.app.Palette.Args == nil || f.app.Palette.Args.Hint != "<name>" {
		t.Fatalf("arg line = %+v", f.app.Palette)
	}
	for _, c := range "bob" {
		typeKey(f.app, c, string(c))
	}
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette != nil {
		t.Fatal("palette stayed open")
	}
	e := f.app.Selected()
	if e == nil || !strings.Contains(e.Label, "report greet bob") {
		t.Fatalf("run = %+v", e)
	}
	if f.app.Recent[0] != "plugin greet" {
		t.Fatalf("recent = %v", f.app.Recent)
	}
}

func TestChainFormValidationAndRun(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  greet:
    description: Greet someone
    params:
      WHO: { kind: text }
      LOUD: { kind: flag }
    steps: ['printf "%s %s\n" "$WHO" "$LOUD"']
`)
	typeKey(f.app, '/', "/")
	selectRow(t, f.app, "greet")
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette == nil || f.app.Palette.Form == nil {
		t.Fatal("no form")
	}
	sendKey(f.app, tea.KeyEnter)
	if out := screen(f.app); !strings.Contains(out, "WHO is required") {
		t.Fatalf("validation missing:\n%s", out)
	}
	for _, c := range "Ada" {
		typeKey(f.app, c, string(c))
	}
	sendKey(f.app, tea.KeyTab)
	typeKey(f.app, ' ', " ")
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette != nil {
		t.Fatal("palette stayed open")
	}
	e := f.app.Selected()
	if e == nil || e.Label != `greet WHO=Ada LOUD=yes` {
		t.Fatalf("label = %+v", e)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	if out := e.Run.PlainTranscript(); !strings.Contains(out, "Ada yes") {
		t.Fatalf("output = %q", out)
	}
}

func TestBuiltInRemoveConfirmsAndRefusesAMovedSelection(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "")
	press(aOf(f), 'd', "d", 0)
	first := f.app.selectedFinding()
	if f.app.ConfirmPrompt() == "" || !strings.Contains(f.app.ConfirmPrompt(), first.ID) {
		t.Fatalf("prompt = %q", f.app.ConfirmPrompt())
	}
	f.app.findingsSel = 1
	press(aOf(f), 'y', "y", 0)
	if f.app.toast == "" || !strings.Contains(f.app.toast, "selection moved") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if f.app.AnyLive() {
		t.Fatal("a run started after the selection moved")
	}
	// No does nothing.
	press(aOf(f), 'd', "d", 0)
	press(aOf(f), 'n', "n", 0)
	if f.app.AnyLive() || f.app.ConfirmPrompt() != "" {
		t.Fatal("n did not cancel")
	}
	// Yes starts the chain.
	f.app.findingsSel = 0
	press(aOf(f), 'd', "d", 0)
	press(aOf(f), 'y', "y", 0)
	if !f.app.AnyLive() {
		t.Fatal("y did not start remove-finding")
	}
	if e := f.app.Selected(); e == nil || e.Label != "remove-finding" {
		t.Fatalf("run = %+v", e)
	}
}

func aOf(f fixture) *App { return f.app }

func TestChainFailuresHeadersAllowFailureAndEphemeral(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  bad:
    steps: ['false']
  steps:
    steps:
      - 'echo one'
      - { run: 'false', allow_failure: true }
      - 'echo three'
  stops:
    steps: ['echo one', 'false', 'echo never']
  gone:
    ephemeral: true
    steps: ['echo bye']
`)
	for _, name := range []string{"bad", "steps", "stops"} {
		f.app.hotkey(name)
		e := f.app.Selected()
		if e == nil {
			t.Fatalf("%s did not start", name)
		}
		e = waitFinished(t, f.app, e, 5*time.Second)
		transcript := e.Run.PlainTranscript()
		switch name {
		case "bad":
			if got := MarkOf(e).Text; got != "✘ 1" {
				t.Fatalf("bad mark = %q", got)
			}
		case "steps":
			if !strings.Contains(transcript, "── step 1/3: echo one") || !strings.Contains(transcript, "── step 2/3 failed (1), continuing") || !strings.Contains(transcript, "three") {
				t.Fatalf("allow-failure transcript = %q", transcript)
			}
		case "stops":
			if got := MarkOf(e).Text; got != "✘ step 2: 1" {
				t.Fatalf("stops mark = %q", got)
			}
			if strings.Contains(transcript, "never") {
				t.Fatalf("chain continued: %q", transcript)
			}
		}
	}
	f.app.hotkey("gone")
	e := f.app.Selected()
	if e == nil || !e.Ephemeral {
		t.Fatal("ephemeral run not started")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if f.app.Runs.Entry(e.ID) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ephemeral run stayed")
}

func TestNeedsDisablesChainAndHotkey(t *testing.T) {
	a := New(t.TempDir())
	writeConfig(t, fixture{app: a, root: a.Root}, `chains:
  needs-finding:
    needs: finding
    key: ctrl-y
    steps: ['echo yes']
`)
	if a.unmet(config.NeedsFinding) == "" {
		t.Fatal("empty report met needs: finding")
	}
	a.openPalette()
	entries := a.paletteEntries()
	found := false
	for _, e := range entries {
		if e.Name == "needs-finding" {
			found = true
			if e.Disabled == "" {
				t.Fatal("chain not greyed out")
			}
		}
	}
	if !found {
		t.Fatal("chain missing")
	}
	a.Palette = nil
	press(a, 'y', "y", tea.ModCtrl+tea.ModAlt) // not the hotkey
	if a.AnyLive() {
		t.Fatal("a bad hotkey ran")
	}
}

func TestPickerMatchingGlobAndBuiltInList(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  pick:
    params:
      FILE: { kind: file, glob: "*.txt" }
    steps: ['echo "$FILE"']
`)
	all := matchingFiles(f.root, "")
	for _, want := range []string{"findings/evidence/notes.txt", "pages/evidence/nmap.txt"} {
		found := false
		for _, got := range all {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("matchingFiles lacks %q", want)
		}
	}
	if len(matchingFiles(f.root, "*.txt")) != 3 {
		t.Fatalf("glob txt = %v", matchingFiles(f.root, "*.txt"))
	}
	_ = os.MkdirAll(filepath.Join(f.root, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(f.root, ".git", "secret.txt"), []byte("x"), 0o644)
	if got := matchingFiles(f.root, "*.txt"); len(got) != 3 {
		t.Fatalf(".git was walked: %v", got)
	}
	// The built-in list filters as you type and escapes without a change.
	t.Setenv("PATH", tempPath(t))
	f.app.FilePicker = ""
	choosePickChain(f)
	pressCtrl(f.app, 'f')
	if f.app.ListPicker == nil {
		t.Fatal("ctrl-f did not open the built-in list")
	}
	for _, c := range "notes" {
		typeKey(f.app, c, string(c))
	}
	if len(f.app.ListPicker.shown()) != 1 {
		t.Fatalf("filtered = %v", f.app.ListPicker.shown())
	}
	sendKey(f.app, tea.KeyEnter)
	form := f.app.Palette.Form.Form
	if got := form.Value(0); got != "findings/evidence/notes.txt" {
		t.Fatalf("picked = %q", got)
	}
	pressCtrl(f.app, 'f')
	for _, c := range "zzz" {
		typeKey(f.app, c, string(c))
	}
	sendKey(f.app, tea.KeyEsc)
	if got := form.Value(0); got != "findings/evidence/notes.txt" {
		t.Fatalf("esc changed the field to %q", got)
	}
}

func choosePickChain(f fixture) {
	f.app.hotkey("pick")
	if f.app.Palette == nil || f.app.Palette.Form == nil {
		panic("pick chain did not open its form")
	}
}

func tempPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"bash", "sh"} {
		target, err := execLookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func execLookPath(name string) (string, error) {
	for _, dir := range strings.Split(os.Getenv("PATH"), string(os.PathListSeparator)) {
		path := filepath.Join(dir, name)
		if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
			return path, nil
		}
	}
	return "", os.ErrNotExist
}

func TestScopePickerAddsRowsOnceAndRejectsTypedText(t *testing.T) {
	f := newFixture(t)
	f.app.FilePicker = ""
	t.Setenv("PATH", tempPath(t))
	press(aOf(f), 'n', "n", 0)
	if f.app.Palette == nil || f.app.Palette.Form == nil {
		t.Fatal("new-finding did not open its form")
	}
	// Move to TARGETS and pick S-12 twice.
	sendKey(f.app, tea.KeyTab)
	sendKey(f.app, tea.KeyTab)
	pressCtrl(f.app, 'f')
	if f.app.ListPicker == nil || !f.app.ListPicker.picksScope() {
		t.Fatal("no scope list")
	}
	sendKey(f.app, tea.KeyEnter)
	form := f.app.Palette.Form.Form
	if got := form.Value(2); got != "S-12" {
		t.Fatalf("targets = %q", got)
	}
	pressCtrl(f.app, 'f')
	sendKey(f.app, tea.KeyEnter)
	if got := form.Value(2); got != "S-12" {
		t.Fatalf("duplicate target = %q", got)
	}
	pressCtrl(f.app, 'f')
	for _, c := range "NOPE" {
		typeKey(f.app, c, string(c))
	}
	sendKey(f.app, tea.KeyEnter)
	if got := form.Value(2); got != "S-12" {
		t.Fatalf("typed unmatched ID accepted: %q", got)
	}
}

func TestCustomFilePickerAndQuoting(t *testing.T) {
	f := newFixture(t)
	f.app.FilePicker = "echo 'my pick.txt'"
	a := f.app
	a.openPalette()
	a.Palette.Args = tui.NewArgLine(tui.Entry{Kind: tui.PluginKind, Name: "x"}, "report")
	a.pickFile(pickArgs)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.Tick()
		if a.picking == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.picking != nil {
		t.Fatal("picker did not finish")
	}
	if got := a.Palette.Args.Text; got != "'my pick.txt'" {
		t.Fatalf("arg line = %q", got)
	}
	if got := shellQuote("it's"); got != `'it'\''s'` {
		t.Fatalf("quote = %q", got)
	}
}

func TestThemePickerWritesOnlyTheThemeLine(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "# keep this\ntheme: light # mine\nchains:\n  x:\n    steps: [echo]\n")
	f.app.act(tui.ActionTheme)
	if f.app.ThemePicker == nil {
		t.Fatal("no theme picker")
	}
	// Move from light to terminal: j/k previews without writing.
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyUp})
	if f.app.Theme.Name != "terminal" {
		t.Fatalf("preview = %s", f.app.Theme.Name)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "theme: terminal") {
		t.Fatal("preview wrote the file")
	}
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "theme: terminal # mine") || !strings.Contains(string(data), "# keep this") {
		t.Fatalf("config = %q", data)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("no backup")
	}
	if f.app.Theme.Name != "terminal" {
		t.Fatalf("theme = %s", f.app.Theme.Name)
	}
	// esc restores the configured theme.
	f.app.act(tui.ActionTheme)
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyDown})
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if f.app.Theme.Name != "terminal" {
		t.Fatalf("esc left %s", f.app.Theme.Name)
	}
}

func TestThemeBackgroundAndNoColour(t *testing.T) {
	f := newFixture(t)
	f.app.Profile = tui.ProfileTrue
	writeConfig(t, f, "theme: light\n")
	colours := f.app.runColors()
	if colours.BG != (run.RGB{R: 0xfa, G: 0xfa, B: 0xfa}) {
		t.Fatalf("light background = %+v", colours.BG)
	}
	a := New(t.TempDir())
	a.Profile = tui.ProfileNone
	a.installConfig(config.Load("theme: charm\n"), "")
	if !strings.Contains(a.Theme.Selected().Render("x"), "\x1b[7m") {
		t.Fatalf("selection is not reverse video: %q", a.Theme.Selected().Render("x"))
	}
}

func TestKeyGuideRebindsAndSaves(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "keys:\n  palette: q # clash with quit\nchains:\n  x:\n    steps: [echo]\n")
	if f.app.Guide == nil {
		t.Fatal("a clash did not open the guide")
	}
	f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if f.app.Guide.Pressing == nil {
		t.Fatal("rebind did not wait for a key")
	}
	f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyF2})
	if f.app.Guide != nil {
		t.Fatalf("guide still open: %+v", f.app.Guide)
	}
	if got := f.app.Bindings.Written(tui.ActionPalette); got != "f2" {
		t.Fatalf("palette keys = %q", got)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "palette: f2 # clash with quit") {
		t.Fatalf("config = %q", data)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("no backup")
	}
}

func TestKeyGuideEscSkipsAndChainClashKeepsTheChain(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  first:
    key: ctrl-y
    steps: [echo first]
  second:
    key: ctrl-y
    steps: [echo second]
`)
	if f.app.Guide == nil {
		t.Fatal("no guide for the chain clash")
	}
	f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if f.app.Guide != nil {
		t.Fatal("esc did not skip the only problem")
	}
	if _, ok := f.app.hotkeyNamed("first"); !ok {
		t.Fatal("first chain lost its key")
	}
	if _, ok := f.app.hotkeyNamed("second"); ok {
		t.Fatal("second chain kept a clashing key")
	}
	if _, ok := config.FindChain(f.app.Chains, "second"); !ok {
		t.Fatal("second chain was dropped")
	}
	if f.app.Bindings.Written(tui.ActionPalette) != "/, ctrl-p" {
		t.Fatalf("skipped action lost its defaults: %q", f.app.Bindings.Written(tui.ActionPalette))
	}
}

func TestRebindingFreesOldKeysAndSwapsWork(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `keys:
  help: f1
  down: k
  up: j
chains:
  jump:
    key: '?'
    steps: [echo]
`)
	if f.app.Guide != nil {
		t.Fatalf("guide = %+v", f.app.Guide)
	}
	if got := f.app.Bindings.Written(tui.ActionHelp); got != "f1" {
		t.Fatalf("help = %q", got)
	}
	if got := f.app.Bindings.Written(tui.ActionDown); got != "k" {
		t.Fatalf("down = %q", got)
	}
	if got := f.app.Bindings.Written(tui.ActionUp); got != "j" {
		t.Fatalf("up = %q", got)
	}
	if _, ok := f.app.hotkeyNamed("jump"); !ok {
		t.Fatal("the freed ? did not reach the chain")
	}
	// A chain hotkey on a panel key is dropped; the chain stays.
	writeConfig(t, f, "chains:\n  jump:\n    key: n\n    steps: [echo]\n")
	if f.app.Guide == nil {
		t.Fatal("no guide for the panel-key clash")
	}
	if _, ok := f.app.hotkeyNamed("jump"); ok {
		t.Fatal("panel-key hotkey survived")
	}
	if _, ok := config.FindChain(f.app.Chains, "jump"); !ok {
		t.Fatal("chain dropped with its key")
	}
}

func TestBadKeysAndUnknownActions(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "keys:\n  help: f99\n  made-up: ctrl-n\nchains:\n  x:\n    key: ctrl-\n    steps: [echo]\n")
	// The chain's unreadable key is fixable, so the guide opens; unknown
	// actions are only toasts.
	for i := 0; f.app.Guide != nil && i < 5; i++ {
		f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	}
	if got := f.app.Bindings.Written(tui.ActionHelp); got != "?" {
		t.Fatalf("bad help key = %q", got)
	}
	if _, ok := f.app.hotkeyNamed("x"); ok {
		t.Fatal("bad chain hotkey was kept")
	}
	if _, ok := config.FindChain(f.app.Chains, "x"); !ok {
		t.Fatal("bad hotkey dropped the chain")
	}
	found := false
	for _, tr := range f.app.Bindings.Troubles {
		if tr.Kind == tui.TroubleUnknownAction && tr.Action == "made-up" {
			found = true
		}
	}
	if !found {
		t.Fatalf("troubles = %+v", f.app.Bindings.Troubles)
	}
}

func TestHelpListsBoundKeysAndChainHotkeys(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `keys:
  help: f1
chains:
  jump:
    key: ctrl-y
    steps: [echo]
`)
	f.app.HandleKey(tea.KeyPressMsg{Code: tea.KeyF1})
	if !f.app.HelpOpen {
		t.Fatal("f1 did not open help")
	}
	out := screen(f.app)
	for _, want := range []string{"global", "*  help", "f1", "palette"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help lacks %q:\n%s", want, out)
		}
	}
	f.app.HelpScroll = 100
	out = screen(f.app)
	for _, want := range []string{"chain hotkeys", "jump", "ctrl-y"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help's end lacks %q:\n%s", want, out)
		}
	}
	f.app.HandleKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if f.app.HelpOpen {
		t.Fatal("esc did not close help")
	}
}

func TestReloadConfigBringsInChainsAndWarnsAboutHistory(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "history: { max_runs: 200 }\nchains:\n  a:\n    steps: [echo]\n")
	if err := os.WriteFile(path, []byte("history: { max_runs: 5 }\nchains:\n  b:\n    steps: [echo]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.reloadConfig()
	if _, ok := config.FindChain(f.app.Chains, "b"); !ok {
		t.Fatalf("b not loaded: %+v", f.app.Chains)
	}
	if !strings.Contains(f.app.toast, "history: changes apply at the next start") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestThemeFilesAndBadColours(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.root, "themes")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "local.yaml"), []byte("base: terminal\ncolors:\n  accent: red\n"), 0o644)
	writeConfig(t, f, "theme: local\n")
	if f.app.ThemeSetting == nil || f.app.ThemeSetting.Name != "local" || f.app.toast != "" {
		t.Fatalf("theme = %+v toast = %q", f.app.ThemeSetting, f.app.toast)
	}
	_ = os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("base: charm\ncolors:\n  accent: notacolour\n"), 0o644)
	writeConfig(t, f, "theme: bad\n")
	if !strings.Contains(f.app.toast, "colors.accent") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if f.app.Theme.Name != "charm" {
		t.Fatalf("bad theme base = %s", f.app.Theme.Name)
	}
}

func TestPluginSettingsOffersInstalledPlugins(t *testing.T) {
	f := newFixture(t)
	bin := fakeUIRpt(t, `case "$*" in
*"help --json"*) echo '{"kind":"command","name":"greet","source":"extension","description":{"summary":"Say hello","usage":"report greet <name>"}}'; exit 0;;
*"config get --lines --json"*) echo '{"kind":"config","rev":"r1","x-greet":{},"lines":{"file":"`+f.root+`/report.yaml","keys":{"x-greet":{"line":4,"column":1}}}}'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.Client = report.NewClient(bin, f.root)
	f.app.Client.Timeout = time.Second
	f.app.startCommandListing()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.pollCommands()
		if f.app.commands.Ready {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !f.app.commands.Ready || len(f.app.commands.Plugins) != 1 {
		t.Fatalf("commands = %+v", f.app.commands)
	}
	f.app.act(tui.ActionPluginSettings)
	if f.app.Palette == nil || f.app.Palette.Form == nil {
		t.Fatal("no plugin form")
	}
	form := f.app.Palette.Form
	if form.Chain.Params[0].Options[0] != "greet" {
		t.Fatalf("options = %v", form.Chain.Params[0].Options)
	}
	f.app.EditorVisual = "true"
	f.app.formKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	e := f.app.Selected()
	if e == nil || !strings.Contains(e.Label, "edit ") || !strings.Contains(e.Label, "report.yaml") {
		t.Fatalf("editor run = %+v", e)
	}
}

func fakeUIRpt(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "report")
	script := "#!/bin/sh\n" + body
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunIsToldTheThemesBackground(t *testing.T) {
	f := newFixture(t)
	f.app.Profile = tui.ProfileTrue
	writeConfig(t, f, "theme: light\n")
	e, err := f.app.Launch("bg", []string{"bash", "-c",
		`printf '\033]11;?\033\\'; IFS= read -r -d $'\033' reply; printf 'BG:%s\n' "$reply"`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	out := e.Run.PlainTranscript()
	if !strings.Contains(out, "]11;rgb:fafa/fafa/fafa") {
		t.Fatalf("reply = %q", out)
	}
}

func TestPaletteRunsANoArgumentCommandAtOnce(t *testing.T) {
	f := newFixture(t)
	f.app.commands = fakeCommands()
	typeKey(f.app, '/', "/")
	selectRow(t, f.app, "version")
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette != nil {
		t.Fatal("palette opened an argument line for a bare command")
	}
	if e := f.app.Selected(); e == nil || e.Label != "report version" {
		t.Fatalf("run = %+v", e)
	}
}

func TestBuiltInFormFromThePaletteEscapesBackToTheList(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '/', "/")
	selectRow(t, f.app, "new-finding")
	sendKey(f.app, tea.KeyEnter)
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.FormAlone {
		t.Fatalf("form = %+v", f.app.Palette)
	}
	sendKey(f.app, tea.KeyEsc)
	if f.app.Palette == nil || f.app.Palette.Form != nil {
		t.Fatalf("esc did not return to the list: %+v", f.app.Palette)
	}
	f.app.paletteKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if f.app.Palette != nil {
		t.Fatal("second esc did not close the palette")
	}
}
