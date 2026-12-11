package ui

import (
	"bytes"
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
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

const step106Version = `{"kind":"version","schema_version":1,"version":"v0.2.2","schema_versions":{"finding":3,"page":3,"scope":3,"config":3,"evidence":3,"problem":1,"version":1},"format":2}`

func step106Client(t *testing.T, f fixture, body string) *report.Client {
	t.Helper()
	bin := fakeUIRpt(t, body)
	c := report.NewClient(bin, f.root)
	c.Timeout = 2 * time.Second
	return c
}

func TestNeedsPageWaitsUntilThePagesViewIsShown(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "chains:\n  pg:\n    key: Z\n    needs: page\n    steps: ['echo got']\n")
	typeKey(f.app, 'Z', "Z")
	if f.app.AnyLive() || !strings.Contains(f.app.toast, "pg needs a page") {
		t.Fatalf("needs page before the view: live=%v toast=%q", f.app.AnyLive(), f.app.toast)
	}
	f.app.toast = ""
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'Z', "Z")
	if !f.app.AnyLive() {
		t.Fatal("needs page did not run once Pages was shown")
	}
	f.app.Selected().Run.Kill()
}

func TestAddEvidenceOnAnOrphanNeedsAnOwner(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/old-scan.txt")
	typeKey(f.app, 'a', "a")
	if f.app.Palette != nil && f.app.Palette.Form != nil {
		t.Fatal("an orphan opened the add-evidence form")
	}
	if !strings.Contains(f.app.toast, "add-evidence needs a finding or page") {
		t.Fatalf("toast = %q", f.app.toast)
	}

	f.app.evidenceSel = 0
	selectEvidence(t, f.app, "evidence/nmap.txt")
	f.app.toast = ""
	typeKey(f.app, 'a', "a")
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.Form.Chain.Name != "add-evidence" {
		t.Fatalf("page evidence did not open its form: %+v", f.app.Palette)
	}
}

func TestPagesAndScopeBuiltinsAskAndNameWhatTheyChange(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'n', "n")
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.Form.Chain.Name != "new-page" {
		t.Fatal("n in Pages did not open new-page")
	}
	sendKey(f.app, tea.KeyEsc)

	typeKey(f.app, 'd', "d")
	if !strings.Contains(f.app.ConfirmPrompt(), "remove P-001 Executive summary? y/n") {
		t.Fatalf("page remove prompt = %q", f.app.ConfirmPrompt())
	}
	sendKey(f.app, tea.KeyEsc)

	typeKey(f.app, '3', "3")
	typeKey(f.app, 'n', "n")
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.Form.Chain.Name != "add-scope" {
		t.Fatal("n in Scope did not open add-scope")
	}
	if got := len(f.app.Palette.Form.Chain.Params); got != 3 {
		t.Fatalf("scope params = %d", got)
	}
	sendKey(f.app, tea.KeyEsc)

	typeKey(f.app, 'd', "d")
	if !strings.Contains(f.app.ConfirmPrompt(), "cited by F-003") {
		t.Fatalf("scope remove prompt = %q", f.app.ConfirmPrompt())
	}
	sendKey(f.app, tea.KeyEsc)

	typeKey(f.app, '4', "4")
	typeKey(f.app, 'P', "P")
	if !strings.Contains(f.app.ConfirmPrompt(), "1 orphan evidence file? y/n") {
		t.Fatalf("prune prompt = %q", f.app.ConfirmPrompt())
	}
	sendKey(f.app, tea.KeyEsc)
}

func TestSharedEvidenceKeepsTheSameCopyAfterAChange(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	f.app.evidenceSel = 4
	before := f.app.selectedEvidence()
	if before == nil || before.Owner != "F-001" {
		t.Fatalf("selected copy = %+v", before)
	}
	f.app.Client = step106Client(t, f, `case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["critical","high","low"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"finding","schema_version":3,"id":"F-003","title":"SQL injection in login","severity":"critical","targets":[{"scope":"S-12"}],"sections":{"description":"d"},"rev":"rev3","lines":{"sections":{"description":{"heading":9}}}}'; echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"Reflected XSS","severity":"low","targets":[{"scope":"S-14"}],"sections":{"description":"d"},"rev":"rev1","lines":{"sections":{"description":{"heading":9}}}}'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) exit 0;;
*"evidence get --orphans --json"*) echo '{"kind":"evidence","schema_version":3,"finding":"F-003","ref":"evidence/login.png","path":"findings/evidence/login.png","file":"`+f.root+`/findings/evidence/login.png","exists":true}'; echo '{"kind":"evidence","schema_version":3,"finding":"F-003","ref":"evidence/extra.png","path":"findings/evidence/extra.png","file":"`+f.root+`/findings/evidence/extra.png","exists":true}'; echo '{"kind":"evidence","schema_version":3,"finding":"F-001","ref":"evidence/login.png","path":"findings/evidence/login.png","file":"`+f.root+`/findings/evidence/login.png","exists":true}'; exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.refresh()
	after := f.app.selectedEvidence()
	if after == nil || after.Owner != "F-001" || after.Shown != "evidence/login.png" {
		t.Fatalf("the selected copy moved: %+v (index %d)", after, f.app.evidenceSel)
	}
	if f.app.evidenceSel != 2 {
		t.Fatalf("the selection did not follow the new index: %d", f.app.evidenceSel)
	}
}

func TestARowAddedByARunKeepsAMissingScopeIDSelected(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	typeKey(f.app, 'G', "G")
	if got := f.app.selectedScopeID(); got != "S-99" {
		t.Fatalf("selected missing ID = %q", got)
	}
	f.app.Client = step106Client(t, f, `case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["critical","high","low"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"finding","schema_version":3,"id":"F-002","title":"Weak TLS","severity":"high","targets":[{"scope":"S-99"}],"sections":{"description":"d"},"rev":"rev2","lines":{"sections":{"description":{"heading":9}}}}'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) echo '{"kind":"scope","schema_version":3,"id":"S-99","host":"10.0.0.9","rev":"srev99","lines":{"row":4}}'; exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.refresh()
	if got := f.app.selectedScopeID(); got != "S-99" {
		t.Fatalf("the selected missing ID moved: %q", got)
	}
	if len(f.app.Report.Scope) != 1 || f.app.Report.Scope[0].ID != "S-99" {
		t.Fatalf("the added row did not appear: %+v", f.app.Report.Scope)
	}
	if env := strings.Join(f.app.SelectionEnv(), "\n"); !strings.Contains(env, "REPORT_SCOPE_REV=srev99") {
		t.Fatalf("the new row's rev did not reach runs: %s", env)
	}
}

func TestProofLeavingImagesHideUnderToastsAndTheRunPane(t *testing.T) {
	f := newFixture(t)
	f.app.setView(ViewEvidence)
	selectEvidence(t, f.app, "evidence/login.png")
	f.app.ImageCell = images.CellSize{Width: 9, Height: 18}
	f.app.ImageCellSet = true
	f.app.Config.Images = "kitty"
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-kitty", "KITTY_WINDOW_ID": "1"}[k] }
	show := func() string {
		f.app.FullRedraw = false
		return f.app.View()
	}
	if raw := show(); !strings.Contains(raw, "\x1b_G") {
		t.Fatal("the image was not drawn")
	}
	f.app.toast = "report: config broke"
	if raw := show(); strings.Contains(raw, "\x1b_G") {
		t.Fatal("a toast did not hide the image")
	}
	f.app.toast = ""
	if raw := show(); !strings.Contains(raw, "\x1b_G") {
		t.Fatal("the image did not return after the toast")
	}
	f.app.setFocus(tui.PanelRuns)
	if raw := show(); strings.Contains(raw, "\x1b_G") {
		t.Fatal("the run pane drew the evidence image")
	}
	f.app.setFocus(tui.PanelEvidence)
	if raw := show(); !strings.Contains(raw, "\x1b_G") {
		t.Fatal("the image did not return after the run pane")
	}
}

func TestSixelUnderAToastHidesAndRedraws(t *testing.T) {
	f := newFixture(t)
	f.app.setView(ViewEvidence)
	selectEvidence(t, f.app, "evidence/login.png")
	f.app.ImageCell = images.CellSize{Width: 9, Height: 18}
	f.app.ImageCellSet = true
	f.app.Config.Images = "sixel"
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-256color"}[k] }
	if raw := f.app.View(); !strings.Contains(raw, "\x1bPq") {
		t.Fatal("sixel did not draw")
	}
	f.app.TakeFullRedraw()
	f.app.toast = "covered"
	if raw := f.app.View(); strings.Contains(raw, "\x1bPq") {
		t.Fatal("a toast did not hide sixel")
	}
	if !f.app.TakeFullRedraw() {
		t.Fatal("hiding sixel did not ask for a full redraw")
	}
	f.app.toast = ""
	if raw := f.app.View(); !strings.Contains(raw, "\x1bPq") {
		t.Fatal("sixel did not return")
	}
	if !f.app.TakeFullRedraw() {
		t.Fatal("showing sixel did not ask for a full redraw")
	}
	// A new version of the file leaves the old, wider pixels behind.
	shot := filepath.Join(f.root, "findings", "evidence", "login.png")
	writePNG(t, shot)
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(shot, future, future); err != nil {
		t.Fatal(err)
	}
	if raw := f.app.View(); !strings.Contains(raw, "\x1bPq") {
		t.Fatal("the new sixel image did not draw")
	}
	if !f.app.TakeFullRedraw() {
		t.Fatal("a new version of sixel did not ask for a full redraw")
	}
}

func TestAWrappedCaptionPushesTheImageDown(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(50, 30)
	f.app.setView(ViewEvidence)
	selectEvidence(t, f.app, "evidence/login.png")
	f.app.ImageCell = images.CellSize{Width: 9, Height: 18}
	f.app.ImageCellSet = true
	f.app.Config.Images = "kitty"
	f.app.ImageEnv = func(k string) string { return map[string]string{"TERM": "xterm-kitty", "KITTY_WINDOW_ID": "1"}[k] }
	raw := f.app.View()
	rows := strings.Split(raw, "\n")
	at := func(text string) int {
		for i, row := range rows {
			if strings.Contains(row, text) {
				return i
			}
		}
		t.Fatalf("missing %q in:\n%s", text, raw)
		return -1
	}
	refs := at("Referenced by")
	image := at("\x1b_G")
	if at("modified") == -1 || at("modified") > image {
		t.Fatalf("the caption's wrapped end was covered:\n%s", raw)
	}
	if image <= refs+1 {
		t.Fatalf("the image did not follow the references and a blank row:\n%s", raw)
	}
}

func TestPruneAfterASaveKeepsTheTakenOverRun(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	store, err := history.Open(hist, f.root, history.Limits{MaxRuns: 1, MaxDays: 30, MaxTranscript: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	old := history.Record{Label: "older", StartedMS: time.Now().Add(-time.Hour).UnixMilli(), DurationMS: 1000,
		Ended: history.Ended{Kind: history.EndedExited}, Invocation: history.Invocation{Command: "chain older"}}
	if _, err := store.Save(old, "old"); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, f, `history: { max_runs: 1 }
chains:
  full: { display: takeover, steps: ['sleep 30'] }
  short: { steps: ['true'] }
`)
	f.app.OpenHistory(hist)
	f.app.hotkey("full")
	full := f.app.Selected()
	if full == nil || f.app.Runs.TakeoverID != full.ID {
		t.Fatalf("full did not take over: %+v", f.app.Runs.TakeoverID)
	}
	f.app.hotkey("short")
	short := f.app.Selected()
	if short == nil {
		t.Fatal("short did not start")
	}
	waitFinished(t, f.app, short, 5*time.Second)
	if f.app.Runs.Entry(full.ID) == nil || f.app.Runs.TakeoverID != full.ID {
		t.Fatalf("pruning removed the taken-over run: entries=%+v takeover=%d", f.app.Runs.Entries, f.app.Runs.TakeoverID)
	}
	for _, e := range f.app.Runs.Entries {
		if e.Label == "older" {
			t.Fatal("the old run was not pruned")
		}
	}
	full.Run.Kill()
	waitFinished(t, f.app, full, 5*time.Second)
}

func TestCheckersSeeNoSelectionAndARefreshDoesNotRerunThem(t *testing.T) {
	f := newFixture(t)
	log := filepath.Join(t.TempDir(), "checks.log")
	t.Setenv("LOG", log)
	bin := fakeUIRpt(t, `case "$1" in
lint) printf 'f=%s p=%s page=%s scope=%s ev=%s\n' "${REPORT_FINDING_ID-unset}" "${REPORT_PROBLEM_FILE-unset}" "${REPORT_PAGE_ID-unset}" "${REPORT_SCOPE_ID-unset}" "${REPORT_EVIDENCE_FILE-unset}" >> "$LOG"; echo '{"kind":"problem","path":"findings/xss-search.md","line":3,"rule":"L1","level":"warning","message":"checked"}'; exit 0;;
version) echo '`+step106Version+`'; exit 0;;
config) echo '{"kind":"config","schema_version":3,"format":2,"severities":["high"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
validate) exit 0;;
*) exit 0;;
esac`)
	f.app.Client = report.NewClient(bin, f.root)
	f.app.Client.Timeout = 2 * time.Second
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{Plugins: []record.Command{
		{Name: "lint", Source: "extension", Description: record.Description{Roles: []string{record.RoleChecker}}},
	}}}
	typeKey(f.app, 'c', "c")
	waitCheckers(t, f.app)
	if got := strings.Count(readFile(t, log), "lint") + strings.Count(readFile(t, log), "f="); got != 1 {
		t.Fatalf("checker ran %d times: %q", got, readFile(t, log))
	}
	if !strings.Contains(readFile(t, log), "f=unset p=unset page=unset scope=unset ev=unset") {
		t.Fatalf("checker saw a selection: %q", readFile(t, log))
	}

	e, err := f.app.Launch("true", []string{"true"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, f.app, e, 5*time.Second)
	f.app.Tick()
	if strings.Contains(readFile(t, log), "f=unset") && strings.Count(readFile(t, log), "\n") != 1 {
		t.Fatalf("a refresh ran the checker again: %q", readFile(t, log))
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCopyRefusesMoreThanOneMiB(t *testing.T) {
	f := newFixture(t)
	write(f.root, "findings/sqli-login.md", strings.Repeat("x", tui.MaxCopy+1))
	var out bytes.Buffer
	f.app.Clipboard = &out
	if f.app.copySelected(false) {
		t.Fatal("a copy over 1 MiB succeeded")
	}
	if out.Len() != 0 {
		t.Fatalf("a refused copy wrote %d bytes", out.Len())
	}
	if !strings.Contains(f.app.toast, "too big to copy") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestRunsBackStaysInTheCurrentView(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	sendKey(f.app, tea.KeyTab)
	if f.app.Focus() != tui.PanelRuns {
		t.Fatalf("focus = %s", f.app.Focus())
	}
	sendKey(f.app, tea.KeyEsc)
	if f.app.Current() != ViewScope || f.app.Focus() != tui.PanelScope {
		t.Fatalf("back left %s/%s", f.app.Current(), f.app.Focus())
	}
	if strings.Contains(screen(f.app), "╭─ Findings") {
		t.Fatal("back switched to Findings")
	}
}

func TestNarrowAndWideNoColourScreensDoNotCrash(t *testing.T) {
	f := newFixture(t)
	f.app.Profile = tui.ProfileNone
	for _, size := range [][2]int{{32, 18}, {200, 40}} {
		f.app.SetSize(size[0], size[1])
		for _, view := range []rune{'1', '2', '3', '4'} {
			typeKey(f.app, view, string(view))
			out := screen(f.app)
			for _, line := range strings.Split(out, "\n") {
				if termWidth(line) > size[0] {
					t.Fatalf("%dx%d line is %d cells: %q", size[0], size[1], termWidth(line), line)
				}
			}
		}
	}
}

func TestThePathRunsGetPutsThisRptFirst(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "report")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.app.Client = report.NewClient(bin, f.root)
	f.app.Client.Timeout = time.Second
	e, err := f.app.Launch("path", []string{"sh", "-c", `printf '%s\n' "$PATH"`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	if !strings.HasPrefix(e.Run.PlainTranscript(), dir+string(os.PathListSeparator)) {
		t.Fatalf("PATH = %q", e.Run.PlainTranscript())
	}
}

func TestOldFormatFindingStaysOutAndItsProblemShows(t *testing.T) {
	f := newFixture(t)
	f.app.Client = step106Client(t, f, `case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["critical","high","low"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"problem","path":"findings/tls-weak.md","line":5,"rule":"legacy","level":"error","message":"the key \\"scope\\" is reserved"}'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.refresh()
	if len(f.app.Report.Findings) != 0 {
		t.Fatalf("an old-format finding was listed: %+v", f.app.Report.Findings)
	}
	found := false
	for _, p := range f.app.Report.Problems {
		if p.Path == "findings/tls-weak.md" && p.Line == 5 && strings.Contains(p.Message, "scope") {
			found = true
		}
	}
	if !found {
		t.Fatalf("report's reason did not become a problem: %+v", f.app.Report.Problems)
	}
}

func TestPluginSettingsStartsNoSectionWhenRptYamlChanged(t *testing.T) {
	f := newFixture(t)
	f.app.commands = &commandListing{Ready: true, Commands: report.Commands{Plugins: []record.Command{
		{Name: "greet", Source: "extension", Description: record.Description{Summary: "Say hello"}},
	}}}
	f.app.Client = step106Client(t, f, `case "$*" in
*"help --json"*) echo '{"kind":"command","name":"greet","source":"extension","description":{"summary":"Say hello"}}'; exit 0;;
*"config get --lines --json"*) echo '{"kind":"config","rev":"r1","lines":{"file":"`+f.root+`/report.yaml"}}'; exit 0;;
*"config set --json --if-rev r1 x-greet {}"*) echo '{"kind":"problem","level":"error","rule":"rev","message":"report.yaml changed since it was read","command":"config set"}'; exit 1;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.editPluginSettings("greet", "r1")
	if !strings.Contains(f.app.toast, "changed since it was read") {
		t.Fatalf("toast = %q", f.app.toast)
	}
	if e := f.app.Selected(); e != nil {
		t.Fatalf("an editor opened anyway: %+v", e)
	}
}

func TestConfigFailureFallsBackToDefaultsWithAToast(t *testing.T) {
	f := newFixture(t)
	f.app.Client = step106Client(t, f, `case "$*" in
*"config get"*) echo 'report: config broke' >&2; exit 2;;
*"finding get"*) exit 0;;
*"page get"*) exit 0;;
*"scope get"*) exit 0;;
*"evidence get"*) exit 0;;
*"validate"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
esac`)
	f.app.refresh()
	if len(f.app.Report.Severities) != 5 || f.app.Report.Severities[0] != "critical" {
		t.Fatalf("severities = %v", f.app.Report.Severities)
	}
	if !strings.Contains(f.app.toast, "config broke") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestFindingWriteFormsAndNThenEsc(t *testing.T) {
	f := newFixture(t)
	f.app.findingsSel = 1 // F-002
	typeKey(f.app, 'n', "n")
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.Form.Chain.Name != "new-finding" {
		t.Fatal("n did not open new-finding")
	}
	sendKey(f.app, tea.KeyEsc)
	if f.app.Palette != nil {
		t.Fatal("esc did not leave the form")
	}
	f.app.Report.Findings = append(f.app.Report.Findings, sdkFinding("F-099", "Late", "info"))
	f.app.clampSelections()
	if f.app.findingsSel != 1 || f.app.selectedFinding().ID != "F-002" {
		t.Fatalf("the selection moved: %d %+v", f.app.findingsSel, f.app.selectedFinding())
	}

	f.app.findingsSel = 1
	typeKey(f.app, 's', "s")
	if f.app.Palette == nil || f.app.Palette.Form == nil || f.app.Palette.Form.Chain.Name != "set-severity" {
		t.Fatal("s did not open set-severity")
	}
	if got := f.app.Palette.Form.Form.Value(0); got != "high" {
		t.Fatalf("severity form = %q", got)
	}
	sendKey(f.app, tea.KeyEsc)
}

func TestNewPageSelectsThePageItAdded(t *testing.T) {
	f := newFixture(t)
	n := f.app.noteNewItems("new-page")
	f.app.Report.Pages = append(f.app.Report.Pages, sdkPage("P-003", "New page"))
	f.app.selectNewItems(n)
	if f.app.Current() != ViewPages || f.app.selectedPage() == nil || f.app.selectedPage().ID != "P-003" {
		t.Fatalf("new page selection = view %s page %+v", f.app.Current(), f.app.selectedPage())
	}
}

func TestEditOpensTheSelectedItemAtItsPlace(t *testing.T) {
	f := newFixture(t)
	f.app.EditorVisual = "true"
	typeKey(f.app, 'e', "e")
	if e := f.app.Selected(); e == nil || !strings.Contains(e.Label, "edit findings/sqli-login.md") {
		t.Fatalf("finding edit = %+v", e)
	}
	f.app.Selected().Run.Kill()
	waitFinished(t, f.app, f.app.Selected(), 5*time.Second)

	f.app.SetSize(100, 24)
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'e', "e")
	if e := f.app.Selected(); e == nil || !strings.Contains(e.Label, "edit pages/P-001-summary.md") {
		t.Fatalf("page edit = %+v", e)
	}
	f.app.Selected().Run.Kill()
	waitFinished(t, f.app, f.app.Selected(), 5*time.Second)
	typeKey(f.app, '3', "3")
	typeKey(f.app, 'e', "e")
	if e := f.app.Selected(); e == nil || !strings.Contains(e.Label, "edit scope.csv") {
		t.Fatalf("scope edit = %+v", e)
	}
	f.app.Selected().Run.Kill()
	waitFinished(t, f.app, f.app.Selected(), 5*time.Second)
}

func TestEditRefusesAnImageEvidenceFile(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/login.png")
	typeKey(f.app, 'e', "e")
	if f.app.AnyLive() {
		t.Fatal("an image opened the editor")
	}
	if !strings.Contains(f.app.toast, "not a text file") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestRemoveScopeOnAMissingIDSaysThereIsNoRow(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	typeKey(f.app, 'G', "G")
	typeKey(f.app, 'd', "d")
	if f.app.AnyLive() || !strings.Contains(f.app.toast, "isn't in scope.csv") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestAnUnknownOldFocusActionIsNamed(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "keys:\n  focus_runs: R\n")
	if !strings.Contains(f.app.toast, "focus_runs") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func sdkFinding(id, title, severity string) sdk.Finding {
	return sdk.Finding{Kind: "finding", ID: id, Title: title, Severity: sdk.Severity(severity),
		Path: "findings/" + id + ".md", Rev: "rev" + id}
}

func sdkPage(id, title string) sdk.Page {
	return sdk.Page{Kind: "page", ID: id, Title: title, Path: "pages/" + id + ".md", Rev: "rev" + id}
}

func TestPluginSettingsStartsAMissingSectionThenOpensIt(t *testing.T) {
	f := newFixture(t)
	marker := filepath.Join(t.TempDir(), "started")
	t.Setenv("MARKER", marker)
	f.app.Client = step106Client(t, f, `case "$*" in
*"config get --lines --json"*) if [ -e "$MARKER" ]; then echo '{"kind":"config","rev":"r2","x-greet":{},"lines":{"file":"`+f.root+`/report.yaml","keys":{"x-greet":{"line":4,"column":1}}}}'; else echo '{"kind":"config","rev":"r1","lines":{"file":"`+f.root+`/report.yaml"}}'; fi; exit 0;;
*"config set --json --if-rev r1 x-greet {}"*) touch "$MARKER"; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.EditorVisual = "true"
	f.app.editPluginSettings("greet", "r1")
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("report config set was not asked to start the section")
	}
	e := f.app.Selected()
	if e == nil || !strings.Contains(e.Label, "report.yaml") {
		t.Fatalf("editor run = %+v", e)
	}
	e.Run.Kill()
	waitFinished(t, f.app, e, 5*time.Second)
}

func TestValidateRunsInThePaneAndRefreshesAfterIt(t *testing.T) {
	f := newFixture(t)
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("LOG", log)
	f.app.Client = step106Client(t, f, `case "$*" in
validate) echo "validate $*" >> "$LOG"; exit 0;;
*"config get --lines --json"*) echo "snapshot config" >> "$LOG"; echo '{"kind":"config","schema_version":3,"format":2,"severities":["high"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo "snapshot finding" >> "$LOG"; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) echo "snapshot validate" >> "$LOG"; exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	typeKey(f.app, 'v', "v")
	e := f.app.Selected()
	if e == nil || e.Label != "report validate" {
		t.Fatalf("v run = %+v", e)
	}
	waitFinished(t, f.app, e, 5*time.Second)
	waitRefresh(t, f.app)
	data := readFile(t, log)
	if !strings.Contains(data, "validate validate") || !strings.Contains(data, "snapshot finding") {
		t.Fatalf("validate did not refresh the report: %q", data)
	}
}

func TestCtrlCQuitsAndAsksWithLiveRuns(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	pressCtrl(a, 'c')
	if !a.ShouldQuit() {
		t.Fatal("ctrl-c did not quit with nothing live")
	}
	a2 := New(t.TempDir())
	defer a2.Close()
	e, err := a2.Launch("live", []string{"sleep", "30"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	pressCtrl(a2, 'g')
	pressCtrl(a2, 'c')
	if a2.ShouldQuit() || !strings.Contains(a2.ConfirmPrompt(), "quit") {
		t.Fatalf("ctrl-c did not ask: %q", a2.ConfirmPrompt())
	}
	press(a2, 'n', "n", 0)
	if a2.ShouldQuit() {
		t.Fatal("n still quit")
	}
	e.Run.Kill()
	waitFinished(t, a2, e, 5*time.Second)
}

func TestAnIncludedChainsClashingHotkeyIsDroppedWithAToast(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, "chains:\n  own:\n    steps: ['true']\n")
	dir := filepath.Join(f.root, "chains.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tool.yaml"), []byte("chains:\n  from-tool:\n    key: n\n    steps: ['true']\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.reloadConfig()
	if _, ok := config.FindChain(f.app.Chains, "from-tool"); !ok {
		t.Fatal("the included chain was dropped with its key")
	}
	if _, ok := f.app.hotkeyNamed("from-tool"); ok {
		t.Fatal("a panel-key hotkey from chains.d was kept")
	}
	if !strings.Contains(f.app.toast, "from-tool") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestCopyOnAFinishedRunUsesItsPlainTranscript(t *testing.T) {
	f := newFixture(t)
	e, err := f.app.Launch("copy", []string{"sh", "-c", `printf 'copy-text\n'`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	f.app.setFocus(tui.PanelRuns)
	var out bytes.Buffer
	f.app.Clipboard = &out
	if !f.app.copySelected(false) {
		t.Fatalf("copy failed: %s", f.app.toast)
	}
	if got := decodeOSC52(t, out.String()); !strings.Contains(got, "copy-text") {
		t.Fatalf("copy = %q", got)
	}
}

func TestARunKilledOnQuitIsSavedAsKilledWithItsOutput(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	writeConfig(t, f, `history: { max_runs: 20 }
chains:
  waits: { steps: ['echo before-kill; sleep 30'] }
`)
	f.app.OpenHistory(hist)
	f.app.hotkey("waits")
	e := f.app.Selected()
	if e == nil {
		t.Fatal("waits did not start")
	}
	waitContents(t, f.app, e, "before-kill", 5*time.Second)
	f.app.KillAll()
	if e.IsLive() {
		t.Fatal("KillAll left the run live")
	}
	listing := f.app.History.List()
	if len(listing.Runs) != 1 || listing.Runs[0].Record.Ended.Kind != history.EndedKilled {
		t.Fatalf("saved = %+v", listing.Runs)
	}
	text, err := f.app.History.Transcript(listing.Runs[0].Key)
	if err != nil || !strings.Contains(text, "before-kill") {
		t.Fatalf("transcript = %q, %v", text, err)
	}
}

func TestAFailingEditorLeavesAToastAndNoRun(t *testing.T) {
	f := newFixture(t)
	f.app.EditorVisual = "false"
	typeKey(f.app, 'e', "e")
	e := f.app.Selected()
	if e == nil {
		t.Fatal("the failing editor did not start its run")
	}
	waitFinished(t, f.app, e, 5*time.Second)
	if !strings.Contains(f.app.toast, "editor exited 1") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestAnUnreadableHistoryRunIsCountedInAToast(t *testing.T) {
	f := newFixture(t)
	hist := t.TempDir()
	store, err := history.Open(hist, f.root, history.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	_ = store
	runs := filepath.Join(hist, "reports", history.ReportID(f.root), "runs", "bad-1-0")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "meta.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.app.OpenHistory(hist)
	if !strings.Contains(f.app.toast, "could not be read") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}

func TestNoEditorAtAllIsNone(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, ok := editorArgv("", "", "", "/tmp/x", 0); ok {
		t.Fatal("found an editor with an empty PATH")
	}
}

func TestEvidenceSizesRoundIntoTheNextUnit(t *testing.T) {
	cases := map[int64]string{
		1023: "1023 B", 10239: "10 KiB", 1048575: "1.0 MiB", 1536: "1.5 KiB",
	}
	for n, want := range cases {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestViewingTheReportWritesNoReportFiles(t *testing.T) {
	f := newFixture(t)
	before := map[string]string{}
	err := filepath.WalkDir(f.root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		before[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []rune{'1', '2', '3', '4'} {
		typeKey(f.app, view, string(view))
		typeKey(f.app, 'j', "j")
		sendKey(f.app, tea.KeyEnter)
		sendKey(f.app, tea.KeyEsc)
	}
	after := map[string]string{}
	err = filepath.WalkDir(f.root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		after[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("files changed: before %d after %d", len(before), len(after))
	}
	for path, data := range before {
		if after[path] != data {
			t.Fatalf("%s changed while viewing", path)
		}
	}
}

func TestTheFilePickerOffersASymlink(t *testing.T) {
	f := newFixture(t)
	target := filepath.Join(f.root, "target.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(f.root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, name := range matchingFiles(f.root, "*.txt") {
		if name == "link.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("symlink missing from %v", matchingFiles(f.root, "*.txt"))
	}
}

func TestMouseIsOnOnlyWhileTheRunHasKeysAndAsked(t *testing.T) {
	f := newFixture(t)
	quiet, err := f.app.Launch("quiet", []string{"sh", "-c", `sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	if quiet.Run.WantsMouse() {
		t.Fatal("a run that never asked wants the mouse")
	}
	if got := f.app.MouseMode(); got != tea.MouseModeNone {
		t.Fatalf("quiet mouse mode = %v", got)
	}
	e, err := f.app.Launch("mouse", []string{"sh", "-c", `printf '\033[?1002;1006h'; sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !e.Run.WantsMouse() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.app.MouseMode(); got != tea.MouseModeCellMotion {
		t.Fatalf("mouse mode with the keys = %v", got)
	}
	f.app.LeaveRun()
	if got := f.app.MouseMode(); got != tea.MouseModeNone {
		t.Fatalf("mouse mode after leaving the run = %v", got)
	}
	quiet.Run.Kill()
	e.Run.Kill()
}

func TestARunIsToldTheThemesForegroundAndBackground(t *testing.T) {
	f := newFixture(t)
	f.app.Profile = tui.ProfileTrue
	writeConfig(t, f, "theme: light\n")
	e, err := f.app.Launch("fg", []string{"bash", "-c",
		`printf '\033]10;?\033\\'; IFS= read -r -d $'\033' one; printf 'FG:%s\n' "$one"`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	e = waitFinished(t, f.app, e, 5*time.Second)
	if out := e.Run.PlainTranscript(); !strings.Contains(out, "]10;rgb:2a2a/2a2a/3a3a") {
		t.Fatalf("foreground reply = %q", out)
	}
}
