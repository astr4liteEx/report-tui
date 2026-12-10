package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/history"
	"github.com/astr4liteEx/report-tui/internal/images"
	"github.com/astr4liteEx/report-tui/internal/notify"
	"github.com/astr4liteEx/report-tui/internal/report"
)

func startNamedChain(t *testing.T, a *App, name string) *Entry {
	t.Helper()
	c, ok := config.FindChain(a.Chains, name)
	if !ok {
		t.Fatalf("no chain %q", name)
	}
	a.chooseChain(c, nil)
	e := a.Selected()
	if e == nil {
		t.Fatalf("chain %s did not start", name)
	}
	return e
}

func finishNamed(t *testing.T, a *App, e *Entry) *Entry {
	t.Helper()
	return waitFinished(t, a, e, 5*time.Second)
}

// reopen makes a new app over the same report and config, as a new session.
func reopen(t *testing.T, f fixture, configPath, hist string) fixture {
	t.Helper()
	a := NewWithReport(f.root, f.app.Report, nil)
	a.installConfig(config.LoadFile(configPath), configPath)
	a.OpenHistory(hist)
	setPlain(a)
	return fixture{app: a, root: f.root}
}

func TestHistorySavesRunsAndALaterSessionReadsThemBack(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  later:\n    steps: ['echo later-output']\n")
	f.app.OpenHistory(hist)

	e := startNamedChain(t, f.app, "later")
	finishNamed(t, f.app, e)
	if e.SavedKey == "" {
		t.Fatal("the run was not saved")
	}
	store, err := history.Open(hist, f.root, history.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	saved := store.List().Runs
	if len(saved) != 1 || saved[0].Record.Label != "later" {
		t.Fatalf("saved = %+v", saved)
	}
	if text, _ := store.Transcript(saved[0].Key); !strings.Contains(text, "later-output") {
		t.Fatalf("transcript = %q", text)
	}

	again := reopen(t, f, path, hist)
	if len(again.app.Runs.Entries) != 1 || !again.app.Runs.Entries[0].Earlier {
		t.Fatalf("earlier runs = %+v", again.app.Runs.Entries)
	}
	again.app.setView(ViewFindings)
	out := screen(again.app)
	if !strings.Contains(out, "later") || !strings.Contains(out, "✔ 0") {
		t.Fatalf("history row missing:\n%s", out)
	}
	rawHome := again.app.View()
	if line := lineWith(rawHome, "later"); !strings.Contains(line, "\x1b[2m") {
		t.Fatalf("an earlier session's run is not dimmed:\n%q", line)
	}
	again.app.setFocus(tui.PanelRuns)
	out = again.app.View()
	if !strings.Contains(out, "later-output") {
		t.Fatalf("saved transcript not shown:\n%s", out)
	}
	if again.app.Runs.Selected().Meta(time.Now()) == "" {
		t.Fatal("history row has no time")
	}
}

func TestRerunOpensAChainFormWithTheValuesTheRunUsed(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, `history: { max_runs: 20 }
chains:
  ask:
    params: { WHO: { kind: text, remember: true } }
    steps: ['echo hi $WHO']
`)
	f.app.OpenHistory(hist)
	c, _ := config.FindChain(f.app.Chains, "ask")
	f.app.chooseChain(c, nil)
	if f.app.Palette == nil || f.app.Palette.Form == nil {
		t.Fatal("no form")
	}
	f.app.Palette.Form.Form.SetValue(0, "bob")
	f.app.runChain(f.app.Palette.Form)
	e := f.app.Selected()
	finishNamed(t, f.app, e)

	again := reopen(t, f, path, hist)
	again.app.setFocus(tui.PanelRuns)
	again.app.rerunSelected()
	if again.app.Palette == nil || again.app.Palette.Form == nil {
		t.Fatal("rerun did not open the form")
	}
	if got := again.app.Palette.Form.Form.Value(0); got != "bob" {
		t.Fatalf("form value = %q", got)
	}
	again.app.runChain(again.app.Palette.Form)
	finishNamed(t, again.app, again.app.Selected())
	if again.app.Selected().Label != "ask WHO=bob" {
		t.Fatalf("rerun label = %q", again.app.Selected().Label)
	}
}

func TestRerunExplainsALiveRunOrAChainThatIsGone(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  waits:\n    steps: ['sleep 30']\n")
	f.app.OpenHistory(hist)
	e := startNamedChain(t, f.app, "waits")
	f.app.setFocus(tui.PanelRuns)
	f.app.rerunSelected()
	if !strings.Contains(f.app.toast, "still running") {
		t.Fatalf("live rerun toast = %q", f.app.toast)
	}
	e.Run.Kill()
	waitFinished(t, f.app, e, 3*time.Second)

	store := f.app.History
	rec := history.Record{Label: "gone", StartedMS: time.Now().UnixMilli(), DurationMS: 1000,
		Ended: history.Ended{Kind: history.EndedExited}, Invocation: history.Invocation{Command: "chain gone"}}
	if _, err := store.Save(rec, "gone"); err != nil {
		t.Fatal(err)
	}
	again := reopen(t, f, path, hist)
	again.app.setFocus(tui.PanelRuns)
	for _, entry := range again.app.Runs.Entries {
		if entry.Chain == "gone" {
			again.app.Runs.SelectID(entry.ID)
		}
	}
	again.app.rerunSelected()
	if !strings.Contains(again.app.toast, "chain gone is no longer in the config") {
		t.Fatalf("gone toast = %q", again.app.toast)
	}
}

func TestRerunRestoresAPluginsArgumentLine(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, "")
	f.app.OpenHistory(hist)
	f.app.commands = fakeCommands()
	f.app.runLine("plugin greet", "report greet world", "greet", "world")
	e := finishNamed(t, f.app, f.app.Selected())
	if e.SavedKey == "" {
		t.Fatal("plugin run not saved")
	}
	f.app.setFocus(tui.PanelRuns)
	f.app.rerunSelected()
	if f.app.Palette == nil || f.app.Palette.Args == nil || f.app.Palette.Args.Text != "world" {
		t.Fatalf("argument line = %+v", f.app.Palette)
	}
}

func TestClearHistoryRemovesSavedRunsAndLeavesALiveRun(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  one:\n    steps: ['true']\n  waits:\n    steps: ['sleep 30']\n")
	f.app.OpenHistory(hist)
	e := startNamedChain(t, f.app, "one")
	finishNamed(t, f.app, e)
	e2 := startNamedChain(t, f.app, "waits")
	if !e2.IsLive() {
		t.Fatal("waits did not start")
	}

	f.app.askClearHistory()
	if !strings.Contains(f.app.ConfirmPrompt(), "clear 1 finished run") {
		t.Fatalf("question = %q", f.app.ConfirmPrompt())
	}
	f.app.clearHistory()
	if len(f.app.History.List().Runs) != 0 {
		t.Fatal("history was not cleared")
	}
	if f.app.Runs.Entry(e2.ID) == nil || !f.app.Runs.Entry(e2.ID).IsLive() {
		t.Fatal("the live run was removed")
	}

	// Another session's new run is not deleted by this one's clear.
	rec := history.Record{Label: "elsewhere", StartedMS: time.Now().UnixMilli(), DurationMS: 1000,
		Ended: history.Ended{Kind: history.EndedExited}, Invocation: history.Invocation{Command: "chain one"}}
	if _, err := f.app.History.Save(rec, "x"); err != nil {
		t.Fatal(err)
	}
	f.app.askClearHistory()
	if f.app.ConfirmPrompt() != "" || !strings.Contains(f.app.toast, "history is empty") {
		t.Fatalf("clear with no listed runs: prompt=%q toast=%q", f.app.ConfirmPrompt(), f.app.toast)
	}
	if len(f.app.History.List().Runs) != 1 {
		t.Fatalf("another session's run was removed: %+v", f.app.History.List())
	}
	e2.Run.Kill()
	waitFinished(t, f.app, e2, 3*time.Second)
}

func TestExportWritesPlainTextAndAsksBeforeOverwrite(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, "")
	f.app.OpenHistory(hist)
	f.app.runLine("report echo", "printf 'line-1\\nline-2\\n'", "echo", "")
	e := finishNamed(t, f.app, f.app.Selected())
	if e == nil {
		t.Fatal("run missing")
	}
	f.app.setFocus(tui.PanelRuns)
	out := t.TempDir()
	file := filepath.Join(out, "listing.txt")
	f.app.askExport()
	if f.app.Export == nil {
		t.Fatal("no export prompt")
	}
	if !strings.HasPrefix(f.app.Export.Text, "~/") || !strings.HasSuffix(f.app.Export.Text, ".txt") {
		t.Fatalf("prefill = %q", f.app.Export.Text)
	}
	f.app.export(e.ID, file)
	if !strings.Contains(f.app.Notices[len(f.app.Notices)-1].Text, "saved the transcript") {
		t.Fatalf("notice = %+v", f.app.Notices)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "line-1\nline-2\n" {
		t.Fatalf("export = %q, %v", data, err)
	}

	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.app.export(e.ID, file)
	if f.app.confirm.kind != confirmOverwrite || !strings.Contains(f.app.ConfirmPrompt(), "overwrite") {
		t.Fatalf("overwrite question = %+v", f.app.confirm)
	}
	f.app.confirmKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if data, _ := os.ReadFile(file); string(data) != "keep" {
		t.Fatal("n overwrote the file")
	}
	f.app.export(e.ID, file)
	f.app.confirmKey(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if data, _ := os.ReadFile(file); !strings.HasPrefix(string(data), "line-1\n") {
		t.Fatalf("overwrite = %q", data)
	}
}

func TestExportRefusesTheReportAndWithoutARunSaysSo(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "")
	f.app.OpenHistory(t.TempDir())
	f.app.askExport()
	if !strings.Contains(f.app.toast, "no run selected") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	f.app.runLine("report echo", "echo hi", "echo", "")
	e := finishNamed(t, f.app, f.app.Selected())
	f.app.export(e.ID, filepath.Join(f.root, "findings", "out.txt"))
	if !strings.Contains(f.app.toast, "inside the report") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	f.app.Close()
}

func TestRunEndNotificationsToastFailuresAndMarkNewRuns(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, `history: { max_runs: 20 }
notify: { after_secs: 0 }
chains:
  ok:
    steps: ['true']
  bad:
    steps: ['true', 'exit 1']
`)
	f.app.OpenHistory(hist)
	var out bytes.Buffer
	f.app.NotifyOut = &out
	f.app.NotifyTerminal = notify.Plain()
	base := time.Now()
	now := base
	f.app.Now = func() time.Time { return now }

	ok := startNamedChain(t, f.app, "ok")
	f.app.LeaveRun()
	f.app.setView(ViewFindings)
	finishNamed(t, f.app, ok)
	if !ok.New {
		t.Fatal("an unwatched run got no new dot")
	}
	if !strings.Contains(out.String(), "\x1b]9;✔ ok done in 0s\x1b\\") {
		t.Fatalf("success notification = %q", out.String())
	}
	msg := f.app.endMessage(ok)
	if !strings.Contains(msg, "✔ ok done in 0s") {
		t.Fatalf("message = %q", msg)
	}
	now = base.Add(5 * time.Second)
	f.app.Tick()
	if len(f.app.Notices) != 0 {
		t.Fatalf("success toast outlived four seconds: %+v", f.app.Notices)
	}

	bad := startNamedChain(t, f.app, "bad")
	f.app.LeaveRun()
	f.app.setView(ViewFindings)
	finishNamed(t, f.app, bad)
	msg = f.app.endMessage(bad)
	if !strings.Contains(msg, "✘ bad failed at step 2") {
		t.Fatalf("failure message = %q", msg)
	}
	now = base.Add(10 * time.Second)
	f.app.Tick()
	if len(f.app.Notices) != 1 {
		t.Fatalf("failure toast did not last ten seconds: %+v", f.app.Notices)
	}
	now = base.Add(16 * time.Second)
	f.app.Tick()
	if len(f.app.Notices) != 0 {
		t.Fatalf("failure toast did not expire: %+v", f.app.Notices)
	}
}

func TestARunInViewIsNotANewToastAndTheDesktopRingsWhenAsked(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, `history: { max_runs: 20 }
notify: { after_secs: 0, bell: true }
chains:
  ok:
    steps: ['true']
`)
	f.app.OpenHistory(hist)
	var out bytes.Buffer
	f.app.NotifyOut = &out
	f.app.NotifyTerminal = notify.Plain()
	e := startNamedChain(t, f.app, "ok")
	finishNamed(t, f.app, e)
	if e.New || len(f.app.Notices) != 0 {
		t.Fatalf("a watched run raised new=%v notices=%+v", e.New, f.app.Notices)
	}
	if out.Len() != 0 {
		t.Fatalf("a watched run notified: %q", out.String())
	}

	e2 := startNamedChain(t, f.app, "ok")
	f.app.LeaveRun()
	f.app.setView(ViewFindings)
	finishNamed(t, f.app, e2)
	if !e2.New || len(f.app.Notices) != 1 {
		t.Fatalf("an unwatched run: new=%v notices=%+v", e2.New, f.app.Notices)
	}
	if !strings.Contains(out.String(), "\x1b]9;✔ ok done in 0s\x1b\\") || !strings.Contains(out.String(), "\x07") {
		t.Fatalf("desktop/bell = %q", out.String())
	}
}

func TestNotifyCommandReplacesTheDesktopNotificationAndItsFailureIsVisible(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	told := filepath.Join(t.TempDir(), "told")
	writeConfig(t, f, "history: { max_runs: 20 }\nnotify: { after_secs: 0, command: 'echo \"$RUN_NAME $RUN_STATUS $RUN_EXIT\" > "+told+"; exit 3' }\nchains:\n  bad:\n    steps: ['exit 1']\n")
	f.app.OpenHistory(hist)
	var out bytes.Buffer
	f.app.NotifyOut = &out
	e := startNamedChain(t, f.app, "bad")
	f.app.LeaveRun()
	f.app.setView(ViewFindings)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.app.Tick()
		if !e.IsLive() && len(f.app.notifyResults) == 0 && len(f.app.Notices) >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if out.Len() != 0 {
		t.Fatalf("notify.command did not replace the desktop notification: %q", out.String())
	}
	data, err := os.ReadFile(told)
	if err != nil || string(data) != "bad failed 1\n" {
		t.Fatalf("command env = %q, %v", data, err)
	}
	found := false
	for _, n := range f.app.Notices {
		if strings.Contains(n.Text, "notify.command: exited 3") {
			found = true
		}
	}
	if !found {
		t.Fatalf("notify.command failure not visible: %+v", f.app.Notices)
	}
}

func TestCheckerKeyRunsCheckersInTheBackgroundAndJoinsTheirProblems(t *testing.T) {
	f := newFixture(t)
	script := `case "$1" in
lint) echo "lint" >> "$LOG"; cat <<'EOF'
{"kind":"problem","path":"findings/xss-search.md","line":3,"rule":"MD025","level":"warning","message":"Multiple top-level headings"}
EOF
exit 0;;
secrets) echo "secrets" >> "$LOG"; cat <<'EOF'
{"kind":"problem","path":"findings/sqli-login.md","line":12,"rule":"aws-key","level":"error","message":"An AWS key in the text"}
EOF
exit 0;;
a) exit 0;;
*) echo unexpected >&2; exit 2;;
esac`
	log := filepath.Join(t.TempDir(), "runs.log")
	t.Setenv("LOG", log)
	bin := fakeUIRpt(t, script)
	f.app.Client = report.NewClient(bin, f.root)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{Plugins: []record.Command{
		{Name: "lint", Source: "extension", Description: record.Description{Roles: []string{record.RoleChecker}}},
		{Name: "secrets", Source: "extension", Description: record.Description{Roles: []string{record.RoleChecker}}},
		{Name: "redact", Source: "extension", Description: record.Description{Roles: []string{record.RoleFilter}}},
	}}}
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	if got := len(f.app.Runs.Entries); got != 0 {
		t.Fatalf("checkers created %d runs", got)
	}
	if data, _ := os.ReadFile(log); strings.Count(string(data), "\n") != 2 || strings.Contains(string(data), "redact") {
		t.Fatalf("checkers ran = %q", data)
	}
	if f.app.Report.Problems[0].Path != "findings/tls-weak.md" {
		t.Fatalf("validate's problems lost: %+v", f.app.Report.Problems)
	}
	found := map[string]bool{}
	for _, p := range f.app.Report.Problems {
		found[p.Rule] = true
	}
	if !found["lint/MD025"] || !found["secrets/aws-key"] {
		t.Fatalf("checker problems joined without their names: %+v", f.app.Report.Problems)
	}
}

func TestCheckersComplainAboutNamesFailVisiblyAndKeepStaleResults(t *testing.T) {
	f := newFixture(t)
	flag := filepath.Join(t.TempDir(), "fail")
	log := filepath.Join(t.TempDir(), "runs.log")
	t.Setenv("FLAG", flag)
	t.Setenv("LOG", log)
	script := `if [ -e "$FLAG" ]; then echo 'lint: config broken' >&2; exit 2; fi
echo lint >> "$LOG"
echo 'debug: starting'
echo '{"kind":"problem","path":"findings/xss-search.md","line":3,"rule":"MD025","level":"warning","message":"Multiple top-level headings"}'
exit 0`
	bin := fakeUIRpt(t, script)
	f.app.Client = report.NewClient(bin, f.root)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{Plugins: []record.Command{
		{Name: "lint", Source: "extension", Description: record.Description{Roles: []string{record.RoleChecker}}},
	}}}
	f.app.Config.Checkers, f.app.Config.CheckersSet = []string{"lint", "nope"}, true
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	if !strings.Contains(f.app.toast, "checkers: nope isn't a checker plugin") {
		t.Fatalf("setting toast = %q", f.app.toast)
	}
	if !hasNotice(f.app, "lint: skipped 1 line that weren't records") {
		t.Fatalf("skipped line toast = %+v", f.app.Notices)
	}
	if len(f.app.Report.Problems) == 0 || f.app.Report.Problems[len(f.app.Report.Problems)-1].Stale != "" {
		t.Fatalf("fresh problem = %+v", f.app.Report.Problems)
	}

	if err := os.WriteFile(flag, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	if !hasNotice(f.app, "lint failed: lint: config broken") {
		t.Fatalf("failure not visible: %+v", f.app.Notices)
	}
	stale := false
	for _, p := range f.app.Report.Problems {
		if p.Rule == "lint/MD025" && strings.Contains(p.Stale, "failed") {
			stale = true
		}
	}
	if !stale {
		t.Fatalf("old checker problem not stale: %+v", f.app.Report.Problems)
	}
}

func TestAChangedOrGoneFileMakesACheckerProblemStaleAndAForgottenCheckerIsDropped(t *testing.T) {
	f := newFixture(t)
	gone := filepath.Join(f.root, "findings", "sqli-login.md")
	script := `cat <<'EOF'
{"kind":"problem","path":"findings/sqli-login.md","line":3,"rule":"one","level":"warning","message":"gone soon"}
{"kind":"problem","path":"findings/xss-search.md","line":3,"rule":"two","level":"warning","message":"changes soon"}
EOF`
	bin := fakeUIRpt(t, script)
	f.app.Client = report.NewClient(bin, f.root)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{Plugins: []record.Command{
		{Name: "lint", Source: "extension", Description: record.Description{Roles: []string{record.RoleChecker}}},
	}}}
	f.app.Config.Checkers, f.app.Config.CheckersSet = []string{"lint"}, true
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	xss := filepath.Join(f.root, "findings", "xss-search.md")
	if err := os.WriteFile(xss, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.app.mergeProblems()
	for _, p := range f.app.Report.Problems {
		if p.Rule == "lint/one" && !strings.Contains(p.Stale, "gone since lint") {
			t.Fatalf("gone stale = %+v", p)
		}
		if p.Rule == "lint/two" && !strings.Contains(p.Stale, "changed since lint") {
			t.Fatalf("changed stale = %+v", p)
		}
	}
	f.app.Config.Checkers, f.app.Config.CheckersSet = []string{}, true
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	for _, p := range f.app.Report.Problems {
		if strings.HasPrefix(p.Rule, "lint/") {
			t.Fatalf("a checker left out was kept: %+v", p)
		}
	}
}

func TestCheckersWithoutPluginsSayHowToBecomeOne(t *testing.T) {
	f := newFixture(t)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{}}
	typeKey(f.app, 'c', "c")
	if !strings.Contains(f.app.toast, "no checker plugins") || !strings.Contains(f.app.toast, "roles: [checker]") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestEvidenceImageFallsBackToTheCaptionWithoutATerminalProtocol(t *testing.T) {
	f := newFixture(t)
	f.app.setView(ViewEvidence)
	f.app.ImageCell = images.CellSize{Width: 9, Height: 18}
	f.app.ImageCellSet = true
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-256color"}[k] }
	setPlain(f.app)
	shot := filepath.Join(f.root, "findings", "evidence", "login.png")
	stamp := time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)
	if err := os.Chtimes(shot, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	f.app.Root = "/report"
	raw := f.app.View()
	if strings.Contains(raw, "\x1b_G") || strings.Contains(raw, "\x1b]1337") {
		t.Fatalf("an unsupported terminal drew an image:\n%s", raw)
	}
	out := screen(f.app)
	if !strings.Contains(out, "PNG image") {
		t.Fatalf("caption missing:\n%s", out)
	}
	golden(t, "evidence_image_caption", maskRoot(out, f.root))

	f.app.Config.Images = "kitty"
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-kitty"}[k] }
	raw = f.app.View()
	if !strings.Contains(raw, "\x1b_G") {
		t.Fatalf("kitty drew no image:\n%s", raw)
	}
	typeKey(f.app, '/', "/")
	if strings.Contains(f.app.View(), "\x1b_G") {
		t.Fatal("an image was drawn under the palette")
	}
	sendKey(f.app, tea.KeyEsc)
	if !strings.Contains(f.app.View(), "\x1b_G") {
		t.Fatal("the image did not return after the palette closed")
	}
}

func TestUnviewedEndsCountInTheRunsTitleUntilSeen(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `notify: { after_secs: 0 }
chains:
  ok: { steps: ['true'] }
  bad: { steps: ['true', 'exit 1'] }
`)
	f.app.OpenHistory(t.TempDir())
	f.app.NotifyOut = &bytes.Buffer{}
	for _, name := range []string{"ok", "bad"} {
		e := startNamedChain(t, f.app, name)
		f.app.LeaveRun()
		f.app.setView(ViewFindings)
		finishNamed(t, f.app, e)
	}
	if out := screen(f.app); !strings.Contains(out, "Runs · 2 new · 1 ✘") {
		t.Fatalf("title missing dots:\n%s", out)
	}
	f.app.setFocus(tui.PanelRuns)
	out := screen(f.app)
	if !strings.Contains(out, "Runs · 1 new") {
		t.Fatalf("the selected run was not seen:\n%s", out)
	}
	if strings.Count(out, "● ✔")+strings.Count(out, "● ✘") != 1 {
		t.Fatalf("dots left = %d:\n%s", strings.Count(out, "● ✔")+strings.Count(out, "● ✘"), out)
	}
	f.app.move(1)
	out = screen(f.app)
	if strings.Contains(out, " new") || strings.Contains(out, "● ✔") || strings.Contains(out, "● ✘") {
		t.Fatalf("moving did not view both runs:\n%s", out)
	}
}

func TestXDeletesAFinishedRunFromTheListAndHistory(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  one: { steps: ['true'] }\n")
	f.app.OpenHistory(t.TempDir())
	e := startNamedChain(t, f.app, "one")
	finishNamed(t, f.app, e)
	f.app.setFocus(tui.PanelRuns)
	typeKey(f.app, 'x', "x")
	if !strings.Contains(f.app.ConfirmPrompt(), "delete run") {
		t.Fatalf("prompt = %q", f.app.ConfirmPrompt())
	}
	typeKey(f.app, 'y', "y")
	if f.app.Runs.Entry(e.ID) != nil || len(f.app.History.List().Runs) != 0 {
		t.Fatalf("run not deleted: %+v", f.app.History.List())
	}
}

func TestRecentCommandsAndRememberedValuesLoadInALaterSession(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  one: { steps: ['true'] }\n")
	f.app.OpenHistory(hist)
	e := startNamedChain(t, f.app, "one")
	finishNamed(t, f.app, e)
	f.app.History.NoteUsed("chain one")
	f.app.History.Remember("one", [][2]string{{"WHO", "carol"}})

	again := reopen(t, f, path, hist)
	if len(again.app.Recent) == 0 || again.app.Recent[0] != "chain one" {
		t.Fatalf("recent = %v", again.app.Recent)
	}
	again.app.openPalette()
	rows := again.app.paletteRows()
	if len(rows) == 0 {
		t.Fatal("palette has no rows")
	}
	foundRecent := false
	for _, row := range rows {
		if row.Kind == tui.RowHeader && row.Header == "recent" {
			foundRecent = true
			break
		}
	}
	if !foundRecent {
		t.Fatalf("recent group missing: %+v", rows)
	}
	if got := again.app.History.Remembered("one", "WHO"); got != "carol" {
		t.Fatalf("remembered = %q", got)
	}

	old := history.Record{Label: "older", StartedMS: time.Now().Add(-48 * time.Hour).UnixMilli(),
		DurationMS: 1000, Ended: history.Ended{Kind: history.EndedExited},
		Invocation: history.Invocation{Command: "chain one"}}
	if _, err := again.app.History.Save(old, "old"); err != nil {
		t.Fatal(err)
	}
	third := reopen(t, f, path, hist)
	for _, e := range third.app.Runs.Entries {
		if e.Label == "older" {
			meta := e.Meta(time.Now())
			if len(meta) != len("2006-01-02 15:04:05") || !strings.Contains(meta, " ") {
				t.Fatalf("another day's meta = %q", meta)
			}
		}
	}
}

func TestHistoryOffSaysWhyAndRawTakeoverHoldsNotificationsBack(t *testing.T) {
	f := newFixture(t)
	f.app.OpenHistory("")
	if !strings.Contains(f.app.toast, "run history is off") {
		t.Fatalf("off toast = %q", f.app.toast)
	}
	f.app.toast = ""

	writeConfig(t, f, `notify: { after_secs: 0 }
chains:
  short: { steps: ['true'] }
  full:
    display: takeover
    takeover: raw
    steps: ['sleep 30']
`)
	f.app.OpenHistory(t.TempDir())
	f.app.NotifyOut = &bytes.Buffer{}
	full := startNamedChain(t, f.app, "full")
	if f.app.Runs.TakeoverID != full.ID {
		t.Fatal("full did not take over")
	}
	short := startNamedChain(t, f.app, "short")
	finishNamed(t, f.app, short)
	if len(f.app.Notices) != 0 {
		t.Fatalf("a toast appeared during raw takeover: %+v", f.app.Notices)
	}
	if f.app.NotifyOut.(*bytes.Buffer).Len() != 0 {
		t.Fatal("a notification appeared during raw takeover")
	}
	f.app.LeaveTakeover()
	if len(f.app.Notices) != 1 {
		t.Fatalf("the held toast did not arrive: %+v", f.app.Notices)
	}
	if f.app.NotifyOut.(*bytes.Buffer).Len() == 0 {
		t.Fatal("the held notification did not arrive")
	}
	full.Run.Kill()
	waitFinished(t, f.app, full, 4*time.Second)
}

func TestToastsStackAtMostThreeAndExpireFromTheirOwnEnd(t *testing.T) {
	a := New(t.TempDir())
	now := time.Now()
	a.Now = func() time.Time { return now }
	for _, text := range []string{"one", "two", "three", "four"} {
		a.pushNotice(text, false)
	}
	if len(a.Notices) != 3 || a.Notices[0].Text != "two" || a.Notices[2].Text != "four" {
		t.Fatalf("toasts = %+v", a.Notices)
	}
	now = now.Add(5 * time.Second)
	a.Tick()
	if len(a.Notices) != 0 {
		t.Fatalf("toasts outlived four seconds: %+v", a.Notices)
	}
}

func TestAnInViewRunNotifiesWhenTheTerminalIsUnfocused(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "notify: { after_secs: 0 }\nchains:\n  ok: { steps: ['true'] }\n")
	f.app.OpenHistory(t.TempDir())
	var out bytes.Buffer
	f.app.NotifyOut = &out
	e := startNamedChain(t, f.app, "ok")
	f.app.Focused = false
	finishNamed(t, f.app, e)
	if !e.New || out.Len() == 0 {
		t.Fatalf("unfocused in-view run: new=%v output=%q", e.New, out.String())
	}
}

func TestReloadBringsInNotifyImagesAndCheckers(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "notify: { bell: false }\nimages: auto\ncheckers: [lint]\n")
	path := f.app.ConfigPath
	if err := os.WriteFile(path, []byte("notify: { bell: true, after_secs: 0 }\nimages: kitty\ncheckers: [lint, secrets]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.reloadConfig()
	if !f.app.Config.Notify.Bell || f.app.Config.Notify.AfterSecs != 0 || f.app.Config.Images != "kitty" {
		t.Fatalf("reloaded config = %+v", f.app.Config)
	}
	if got := strings.Join(f.app.Config.Checkers, ","); got != "lint,secrets" {
		t.Fatalf("checkers = %q", got)
	}
}

func TestAnEarlierRunsPaneShowsTheEndOfItsTranscript(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, "")
	f.app.OpenHistory(hist)
	var text strings.Builder
	for i := 1; i <= 300; i++ {
		text.WriteString("line-" + fmt.Sprint(i) + "\n")
	}
	rec := history.Record{Label: "listing", StartedMS: time.Now().UnixMilli(), DurationMS: 1000,
		Ended: history.Ended{Kind: history.EndedExited}, Invocation: history.Invocation{Command: "chain listing"}}
	if _, err := f.app.History.Save(rec, text.String()); err != nil {
		t.Fatal(err)
	}
	again := reopen(t, f, path, hist)
	again.app.setFocus(tui.PanelRuns)
	out := screen(again.app)
	if !strings.Contains(out, "line-300") || strings.Contains(out, "line-1 ") {
		t.Fatalf("pane did not show the transcript's end:\n%s", out)
	}
	again.app.open()
	full := screen(again.app)
	if !strings.Contains(full, "line-1") {
		t.Fatalf("full transcript does not start at the top:\n%s", full)
	}
	again.app.moveTo(1)
	full = screen(again.app)
	if !strings.Contains(full, "line-300") {
		t.Fatalf("full transcript does not reach the end:\n%s", full)
	}
}

func TestHistoryRowsGolden(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	path := writeConfig(t, f, "history: { max_runs: 20 }\nchains:\n  later: { steps: ['true'] }\n")
	f.app.OpenHistory(hist)
	now := time.Now()
	for i, label := range []string{"later", "older"} {
		at := time.Date(now.Year(), now.Month(), now.Day(), 9-i, 30, 0, 0, time.Local)
		rec := history.Record{Label: label, StartedMS: at.UnixMilli(), DurationMS: 2000,
			Ended: history.Ended{Kind: history.EndedExited}, Invocation: history.Invocation{Command: "chain " + label}}
		if _, err := f.app.History.Save(rec, label+" output"); err != nil {
			t.Fatal(err)
		}
	}
	again := reopen(t, f, path, hist)
	again.app.setView(ViewFindings)
	setPlain(again.app)
	again.app.Root = "/report"
	golden(t, "history_rows", screen(again.app))
}

func TestSixelImagesAskForAFullRedrawWhenHiddenOrShown(t *testing.T) {
	f := newFixture(t)
	f.app.setView(ViewEvidence)
	f.app.ImageCell = images.CellSize{Width: 9, Height: 18}
	f.app.ImageCellSet = true
	f.app.Config.Images = "sixel"
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-256color"}[k] }
	if !strings.Contains(f.app.View(), "\x1bPq") {
		t.Fatal("sixel drew no image")
	}
	if !f.app.TakeFullRedraw() {
		t.Fatal("drawing a sixel image did not ask for a full redraw")
	}
	typeKey(f.app, '/', "/")
	f.app.View()
	if !f.app.TakeFullRedraw() {
		t.Fatal("hiding a sixel image under a popup did not ask for a full redraw")
	}
	sendKey(f.app, tea.KeyEsc)
	f.app.View()
	if !f.app.TakeFullRedraw() {
		t.Fatal("showing the sixel image again did not ask for a full redraw")
	}
}

func TestCheckerAndRerunKeysAreBoundAndNotInert(t *testing.T) {
	f := newFixture(t)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{}}
	if act, ok := f.app.Bindings.Action(tui.KeyFrom(tea.KeyPressMsg{Code: 'c', Text: "c"}), tui.PanelFindings); !ok || act != tui.ActionCheck {
		t.Fatalf("c = %v %v", act, ok)
	}
	typeKey(f.app, 'c', "c")
	if !strings.Contains(f.app.toast, "no checker plugins") {
		t.Fatalf("c was inert: %q", f.app.toast)
	}
	f.app.setFocus(tui.PanelRuns)
	if act, ok := f.app.Bindings.Action(tui.KeyFrom(tea.KeyPressMsg{Code: 'r', Text: "r"}), tui.PanelRuns); !ok || act != tui.ActionRerun {
		t.Fatalf("r = %v %v", act, ok)
	}
}

func waitCheckers(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.Tick()
		running, _ := a.CheckerCounts()
		if running == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("checkers did not finish")
}

func hasNotice(a *App, text string) bool {
	for _, n := range a.Notices {
		if strings.Contains(n.Text, text) {
			return true
		}
	}
	return false
}

func lineWith(text, wanted string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, wanted) {
			return line
		}
	}
	return ""
}
