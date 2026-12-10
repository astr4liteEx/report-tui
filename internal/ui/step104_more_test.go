package ui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/astr4liteEx/report/sdk"
)

func TestPaletteExecutionRunsAChainAndMovesItToRecents(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "chains:\n  run-me:\n    steps: ['echo palette-ran']\n")
	typeKey(f.app, '/', "/")
	selectRow(t, f.app, "run-me")
	sendKey(f.app, tea.KeyEnter)
	e := f.app.Selected()
	if e == nil || e.Label != "run-me" {
		t.Fatalf("run = %+v", e)
	}
	if f.app.Recent[0] != "chain run-me" {
		t.Fatalf("recents = %v", f.app.Recent)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	if !strings.Contains(e.Run.PlainTranscript(), "palette-ran") {
		t.Fatalf("output = %q", e.Run.PlainTranscript())
	}
	typeKey(f.app, '/', "/")
	rows := aRows(f.app)
	if len(rows) < 2 || rows[0].Header != "recent" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestFormPasteNeverRunsTheLineAndEscGoesBack(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  note:
    params:
      NOTE: { kind: text }
    steps: ['echo "$NOTE"']
`)
	f.app.hotkey("note")
	form := f.app.Palette.Form
	form.Form.Paste("first line\nsecond line")
	if got := form.Form.Value(0); got != "first line second line" {
		t.Fatalf("paste = %q", got)
	}
	if f.app.Selected() != nil {
		t.Fatal("paste ran the chain")
	}
	// esc from a key-opened form closes the palette.
	sendKey(f.app, tea.KeyEsc)
	if f.app.Palette != nil {
		t.Fatal("esc did not close the key-opened form")
	}
	// From the palette, esc goes back to the list.
	f.app.openPalette()
	selectRow(t, f.app, "note")
	sendKey(f.app, tea.KeyEnter)
	sendKey(f.app, tea.KeyEsc)
	if f.app.Palette == nil || f.app.Palette.Form != nil {
		t.Fatalf("esc did not return to the list: %+v", f.app.Palette)
	}
}

func TestFormChoiceFlagAndScopeKeys(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  pick:
    params:
      C: { kind: choice, options: [a, b, c], default: b }
      F: { kind: flag }
    steps: ['echo "$C $F"']
`)
	f.app.hotkey("pick")
	form := f.app.Palette.Form
	// left cycles backwards, space toggles the flag.
	sendKey(f.app, tea.KeyLeft)
	if got := form.Form.Value(0); got != "a" {
		t.Fatalf("choice = %q", got)
	}
	sendKey(f.app, tea.KeyTab)
	sendKey(f.app, tea.KeySpace)
	if got := form.Form.Value(1); got != "yes" {
		t.Fatalf("flag = %q", got)
	}
	sendKey(f.app, tea.KeySpace)
	if got := form.Form.Value(1); got != "no" {
		t.Fatalf("flag = %q", got)
	}
	// shift-tab moves back.
	f.app.formKey(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if f.app.Palette.Form.Form.Field() != 0 {
		t.Fatalf("field = %d", f.app.Palette.Form.Form.Field())
	}
}

func TestFzfPickerRunsInAPane(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  pick:
    params:
      FILE: { kind: file }
    steps: ['echo "$FILE"']
`)
	f.app.FilePicker = ""
	dir := t.TempDir()
	for _, name := range []string{"bash", "sh", "tail"} {
		target, err := execLookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	fzf := filepath.Join(dir, "fzf")
	if err := os.WriteFile(fzf, []byte("#!/bin/sh\nread line\nprintf '%s\\n' \"$line\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	f.app.hotkey("pick")
	pressCtrl(f.app, 'f')
	if f.app.picking == nil {
		t.Fatal("fzf did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if f.app.picking == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if f.app.picking != nil {
		t.Fatal("fzf picker did not finish")
	}
	if got := f.app.Palette.Form.Form.Value(0); got == "" {
		t.Fatal("fzf picked nothing")
	}
}

func TestDisplayTakeoverAndEphemeralReturnFocus(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  full:
    display: takeover
    steps: ['echo full']
  gone:
    ephemeral: true
    steps: ['echo gone']
`)
	f.app.hotkey("full")
	e := f.app.Selected()
	if e == nil || f.app.Runs.TakeoverID != e.ID {
		t.Fatalf("takeover = %+v", f.app.Runs.TakeoverID)
	}
	waitFinished(t, f.app, e, 5*time.Second)
	f.app.Tick()
	if f.app.Runs.TakeoverID != 0 {
		t.Fatal("takeover stayed after the run ended")
	}
	typeKey(f.app, '1', "1")
	f.app.hotkey("gone")
	e = f.app.Selected()
	if e == nil {
		t.Fatal("ephemeral did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if f.app.Runs.Entry(e.ID) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if f.app.Runs.Entry(e.ID) != nil {
		t.Fatal("ephemeral run stayed")
	}
	if f.app.Focus() != tui.PanelFindings {
		t.Fatalf("focus = %s", f.app.Focus())
	}
}

func TestEditorArgvAndPluginSettingsEmpty(t *testing.T) {
	argv, ok := editorArgv("vim -u NONE", "", "", "/r/f.md", 12)
	if !ok || strings.Join(argv, " ") != "vim -u NONE +12 /r/f.md" {
		t.Fatalf("argv = %v", argv)
	}
	argv, ok = editorArgv("", "nano", "", "scope.csv", 0)
	if !ok || strings.Join(argv, " ") != "nano scope.csv" {
		t.Fatalf("argv = %v", argv)
	}
	f := newFixture(t)
	f.app.commands = &commandListing{Ready: true}
	f.app.act(tui.ActionPluginSettings)
	if !strings.Contains(f.app.toast, "no plugins installed") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestUnsafeConfigEditStaysInTheSession(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "theme: [charm]\n")
	f.app.act(tui.ActionTheme)
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyDown})
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	data, _ := os.ReadFile(path)
	if string(data) != "theme: [charm]\n" {
		t.Fatalf("unsafe config was rewritten: %q", data)
	}
	if !strings.Contains(f.app.toast, "kept for this session") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if f.app.ThemeSetting == nil || f.app.ThemeSetting.Name != "terminal" {
		t.Fatalf("session theme = %+v", f.app.ThemeSetting)
	}
}

func TestConfigLoadErrorsStartWithAToastAndSkipBrokenChains(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "surprise: true\nchains:\n  broken:\n    steps: []\n  good:\n    steps: [echo]\n")
	if !strings.Contains(f.app.toast, "unknown key `surprise`") || !strings.Contains(f.app.toast, "steps: is empty") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if _, ok := config.FindChain(f.app.Chains, "broken"); ok {
		t.Fatal("broken chain loaded")
	}
	if _, ok := config.FindChain(f.app.Chains, "good"); !ok {
		t.Fatal("good chain skipped")
	}
}

func TestChainsDReloadAndOnlyConfigReplacesEdit(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "chains:\n  own:\n    steps: [echo]\n")
	dir := filepath.Join(f.root, "chains.d")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "tool.yaml"), []byte("chains:\n  from-tool:\n    steps: [echo]\n"), 0o644)
	f.app.reloadConfig()
	if _, ok := config.FindChain(f.app.Chains, "from-tool"); !ok {
		t.Fatalf("chains.d chain missing: %+v", f.app.Chains)
	}
	_ = os.WriteFile(path, []byte("chains:\n  own:\n    steps: [echo]\n  from-tool:\n    steps: [echo]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "tool.yaml"), []byte("chains:\n  own:\n    steps: [echo]\n"), 0o644)
	f.app.reloadConfig()
	// config.yaml's own chain wins over the included one.
	for _, c := range f.app.Chains {
		if c.Name == "from-tool" && c.Source != "" {
			t.Fatal("included chain replaced config.yaml's")
		}
	}
}

func TestPaletteGolden(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "chains:\n  jump:\n    description: Go somewhere\n    key: ctrl-j\n    steps: [echo]\n")
	f.app.commands = fakeCommands()
	typeKey(f.app, '/', "/")
	golden(t, "palette", maskRoot(screen(f.app), f.root))
}

func TestFormGolden(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  scan:
    params:
      SCAN: { kind: file, glob: "*.nessus" }
      STRICT: { kind: choice, options: [yes, no], default: no }
    steps: [echo]
`)
	f.app.hotkey("scan")
	golden(t, "form", maskRoot(screen(f.app), f.root))
}

func TestKeyGuideGolden(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "keys:\n  palette: q\n")
	if f.app.Guide == nil {
		t.Fatal("no guide")
	}
	golden(t, "keys-guide", maskRoot(screen(f.app), f.root))
}

func TestThemePickerGolden(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "theme: light\n")
	f.app.act(tui.ActionTheme)
	golden(t, "theme-picker", maskRoot(screen(f.app), f.root))
}

func TestRecentCommandStaysInItsGroup(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "chains:\n  jump:\n    steps: [echo]\n")
	f.app.Recent = []string{"chain jump"}
	f.app.commands = fakeCommands()
	f.app.openPalette()
	rows := aRows(f.app)
	recent := false
	inGroup := false
	group := ""
	for _, row := range rows {
		if row.Kind == tui.RowHeader {
			group = row.Header
			continue
		}
		if row.Kind != tui.RowEntry {
			continue
		}
		i, _ := row.Index()
		if i < 0 || i >= len(f.app.Palette.P.Entries) || f.app.Palette.P.Entries[i].Name != "jump" {
			continue
		}
		if group == "recent" {
			recent = true
		}
		if group == "chains" {
			inGroup = true
		}
	}
	if !recent || !inGroup {
		t.Fatalf("recent=%v inGroup=%v rows=%+v", recent, inGroup, rows)
	}
}

func TestThemeMapOverridesAndBadPreview(t *testing.T) {
	f := newFixture(t)
	f.app.Profile = tui.ProfileTrue
	dir := filepath.Join(f.root, "themes")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("base: charm\ncolors:\n  accent: nope\n"), 0o644)
	writeConfig(t, f, "theme:\n  base: charm\n  colors:\n    accent: '#ff0000'\n")
	f.app.act(tui.ActionTheme)
	// Select light: the map's overrides stay.
	for f.app.ThemePicker.Names[f.app.ThemePicker.Sel] != "light" {
		f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := f.app.Theme.Colour(tui.TokenAccent).String(); got != "#ff0000" {
		t.Fatalf("accent = %q", got)
	}
	data, _ := os.ReadFile(filepath.Join(f.root, "config.yaml"))
	if !strings.Contains(string(data), "base: light") || !strings.Contains(string(data), "accent: '#ff0000'") {
		t.Fatalf("config = %q", data)
	}
	// A bad colour in a theme file is previewed with a reason.
	f.app.act(tui.ActionTheme)
	for f.app.ThemePicker.Names[f.app.ThemePicker.Sel] != "bad" {
		f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if !strings.Contains(f.app.toast, "colors.accent") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	f.app.themePickerKey(tea.KeyPressMsg{Code: tea.KeyEsc})
}

func TestRevGuardToastAndSelectNew(t *testing.T) {
	f := newFixture(t)
	e := &Entry{ID: 99, Label: "set-severity", RevGuard: &revGuard{Chain: "set-severity", ID: "F-003"},
		Ended: &Ended{Status: run.Status{State: run.Exited, Code: 3}}}
	if !f.app.toastIfStale(e) || !strings.Contains(f.app.toast, "F-003 changed since it was read") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	f.app.toast = ""
	e.Ended.Status = run.Status{State: run.Exited, Code: 0}
	if f.app.toastIfStale(e) || f.app.toast != "" {
		t.Fatal("a successful run was called stale")
	}
	n := f.app.noteNewItems("new-finding")
	f.app.Report.Findings = append(f.app.Report.Findings, sdk.Finding{ID: "F-004", Title: "New", Severity: "info"})
	f.app.selectNewItems(n)
	if f.app.Current() != ViewFindings || f.app.selectedFinding() == nil || f.app.selectedFinding().ID != "F-004" {
		t.Fatalf("selection = %+v", f.app.selectedFinding())
	}
}

func TestConfigReloadsWhenAChangedFileIsSeenAfterARun(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "chains:\n  a:\n    steps: ['sleep 0.2']\n")
	f.app.hotkey("a")
	e := f.app.Selected()
	data, _ := os.ReadFile(path)
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "  a:", "  b:", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFinished(t, f.app, e, 5*time.Second)
	if _, ok := config.FindChain(f.app.Chains, "b"); !ok {
		t.Fatalf("chains = %+v", f.app.Chains)
	}
}

func TestFzfScopePickerAddsSeveral(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	for _, name := range []string{"bash", "sh"} {
		target, err := execLookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Symlink(target, filepath.Join(dir, name))
	}
	_ = os.WriteFile(filepath.Join(dir, "fzf"), []byte("#!/bin/sh\nprintf 'S-12  x\\nS-20  y\\n'\n"), 0o755)
	t.Setenv("PATH", dir)
	press(aOf(f), 'n', "n", 0)
	sendKey(f.app, tea.KeyTab)
	sendKey(f.app, tea.KeyTab)
	pressCtrl(f.app, 'f')
	if f.app.picking == nil {
		t.Fatal("fzf scope picker did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if f.app.picking == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.app.Palette.Form.Form.Value(2); got != "S-12, S-20" {
		t.Fatalf("targets = %q", got)
	}
}

func TestGuideFixOnAnUneditableFileStaysForTheSession(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "keys: {palette: q}\n")
	if f.app.Guide == nil {
		t.Fatal("no guide")
	}
	f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.app.guideKey(tea.KeyPressMsg{Code: tea.KeyF2})
	data, _ := os.ReadFile(path)
	if string(data) != "keys: {palette: q}\n" {
		t.Fatalf("unsafe keys config rewritten: %q", data)
	}
	if !strings.Contains(f.app.toast, "kept for this session") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if f.app.Bindings.Written(tui.ActionPalette) != "f2" {
		t.Fatalf("session binding = %q", f.app.Bindings.Written(tui.ActionPalette))
	}
}

func TestCopyUsesOSC52WithTextAndReference(t *testing.T) {
	f := newFixture(t)
	var out strings.Builder
	f.app.Clipboard = &out
	if !f.app.copySelected(false) {
		t.Fatalf("copy failed: %s", f.app.toast)
	}
	text := decodeOSC52(t, out.String())
	if !strings.Contains(text, "## Description") {
		t.Fatalf("finding copy = %q", text)
	}
	out.Reset()
	if !f.app.copySelected(true) || decodeOSC52(t, out.String()) != "F-003" {
		t.Fatalf("reference = %q", decodeOSC52(t, out.String()))
	}
	sendKey(f.app, tea.KeyTab)
	out.Reset()
	f.app.copySelected(false)
	if got := decodeOSC52(t, out.String()); !strings.Contains(got, "findings/tls-weak.md:5:") {
		t.Fatalf("problem copy = %q", got)
	}
	typeKey(f.app, '3', "3")
	write(f.root, "scope.csv", "id,host,port,protocol\nS-12,10.0.0.5,443,tcp\n")
	f.app.Report.Scope[0].Lines = &sdk.Lines{Row: 2}
	out.Reset()
	f.app.copySelected(false)
	if got := decodeOSC52(t, out.String()); !strings.Contains(got, "S-12") || !strings.Contains(got, "10.0.0.5") {
		t.Fatalf("scope copy = %q", got)
	}
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/notes.txt")
	out.Reset()
	f.app.copySelected(false)
	if decodeOSC52(t, out.String()) != "line one\nline two\n" {
		t.Fatalf("evidence copy = %q", decodeOSC52(t, out.String()))
	}
	out.Reset()
	f.app.copySelected(true)
	if decodeOSC52(t, out.String()) != filepath.Join(f.root, "findings/evidence/notes.txt") {
		t.Fatalf("evidence reference = %q", decodeOSC52(t, out.String()))
	}
}

func decodeOSC52(t *testing.T, s string) string {
	t.Helper()
	const prefix = "\x1b]52;c;"
	if !strings.HasPrefix(s, prefix) || !strings.HasSuffix(s, "\a") {
		t.Fatalf("not OSC 52: %q", s)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(s, prefix), "\a"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDocumentedExampleChainsRunWithParameters(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
case "$1" in
  validate) exit 1;;
  parse-nessus) printf 'parse:%s\n' "$*" >> "$LOG"; echo '{"kind":"finding","title":"Imported","severity":"high"}';;
  scope) printf 'scope\n' >> "$LOG"; cat;;
  finding) printf 'add\n' >> "$LOG"; cat;;
  assemble) printf 'the-report';;
  render-pdf) { printf 'render:%s\n' "$*"; wc -c; } >> "$LOG";;
  *) exit 2;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "report"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeConfig(t, f, `chains:
  import-nessus:
    description: Parse a Nessus scan, match scope, add findings
    key: ctrl-n
    params:
      SCAN:   { kind: file, glob: "*.nessus", remember: true }
      STRICT: { kind: choice, options: [yes, no], default: no }
    steps:
      - report parse-nessus "$SCAN" > "$RUN_TMP/records.jsonl"
      - report scope match < "$RUN_TMP/records.jsonl" > "$RUN_TMP/scoped.jsonl"
      - report finding add < "$RUN_TMP/scoped.jsonl"
  pdf-draft:
    description: Validate, assemble and render a draft PDF
    params: { CLIENT: { kind: text, default: Acme }, PERIOD: { kind: text } }
    steps:
      - { run: report validate, allow_failure: true }
      - report assemble | report render-pdf --client "$CLIENT" --period "$PERIOD"
  preview:
    description: Render the selected finding
    needs: finding
    ephemeral: true
    steps: ['glow -p "$REPORT_FINDING_FILE"']
`)
	f.app.Env = []string{"LOG=" + log}
	write(f.root, "scans/a.nessus", "10.0.0.5\n")
	f.app.hotkey("import-nessus")
	f.app.Palette.Form.Form.SetValue(0, "scans/a.nessus")
	f.app.formKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	e := f.app.Selected()
	e = waitFinished(t, f.app, e, 5*time.Second)
	if e.Ended == nil || e.Ended.Status.Code != 0 {
		t.Fatalf("import failed: %+v\n%s", e.Ended, e.Run.PlainTranscript())
	}
	glow := filepath.Join(dir, "glow")
	if err := os.WriteFile(glow, []byte("#!/bin/sh\nprintf 'glow:%s\\n' \"$*\" >> \"$LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(log)
	for _, want := range []string{"parse:parse-nessus scans/a.nessus", "scope", "add"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("log lacks %q: %s", want, data)
		}
	}
	f.app.hotkey("pdf-draft")
	f.app.Palette.Form.Form.SetValue(1, "2026-Q4")
	f.app.formKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	e = f.app.Selected()
	e = waitFinished(t, f.app, e, 5*time.Second)
	transcript := e.Run.PlainTranscript()
	if !strings.Contains(transcript, "step 1/2 failed (1), continuing") {
		t.Fatalf("transcript = %q", transcript)
	}
	data, _ = os.ReadFile(log)
	if !strings.Contains(string(data), "render:render-pdf --client Acme --period 2026-Q4") || strings.Contains(string(data), "render:render-pdf --client Acme --period 2026-Q4\n0\n") {
		t.Fatalf("render log = %s", data)
	}
	f.app.hotkey("preview")
	e = f.app.Selected()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if e != nil && f.app.Runs.Entry(e.ID) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, _ = os.ReadFile(log)
	if !strings.Contains(string(data), "glow:-p "+filepath.Join(f.root, "findings/sqli-login.md")) {
		t.Fatalf("glow log = %s", data)
	}
}
