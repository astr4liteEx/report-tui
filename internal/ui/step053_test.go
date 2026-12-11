package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report-tui/internal/run"
	"golang.org/x/sys/unix"
)

func TestRefreshKeepsLastGoodDataWhenAReadFails(t *testing.T) {
	f := newFixture(t)
	fail := filepath.Join(f.root, "fail")
	if err := os.WriteFile(fail, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.app.Client = step106Client(t, f, `if [ -e "`+fail+`" ] && [ "$1" = finding ]; then
  echo 'report: finding broke' >&2; exit 2
fi
case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["critical","high","low"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"Only now","severity":"low","sections":{"description":"d"},"rev":"rev1"}'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) echo '{"kind":"scope","schema_version":3,"id":"S-1","host":"10.0.0.1","rev":"s1"}'; exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.refresh()
	if len(f.app.Report.Findings) != 3 || f.app.Report.Findings[0].ID != "F-003" {
		t.Fatalf("findings were replaced: %+v", f.app.Report.Findings)
	}
	if len(f.app.Report.Scope) != 1 || f.app.Report.Scope[0].ID != "S-1" {
		t.Fatalf("a good read did not update: %+v", f.app.Report.Scope)
	}
	stale, ok := f.app.Report.Stale[report.PartFindings]
	if !ok || !stale.Kept || !strings.Contains(stale.Message, "finding broke") {
		t.Fatalf("stale = %+v", f.app.Report.Stale)
	}
	if !strings.Contains(screen(f.app), "findings stale") {
		t.Fatalf("stale banner missing:\n%s", screen(f.app))
	}

	// A complete refresh clears the stale state and takes the new data.
	if err := os.Remove(fail); err != nil {
		t.Fatal(err)
	}
	f.app.refresh()
	if len(f.app.Report.Stale) != 0 || len(f.app.Report.Findings) != 1 || f.app.Report.Findings[0].ID != "F-001" {
		t.Fatalf("stale = %+v findings = %+v", f.app.Report.Stale, f.app.Report.Findings)
	}
	if strings.Contains(screen(f.app), "findings stale") {
		t.Fatalf("stale banner outlived success:\n%s", screen(f.app))
	}
}

func TestAFirstFailedReadIsShownAsUnavailable(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Findings = nil
	f.app.Report.Stale = map[report.Part]report.StalePart{
		report.PartFindings: {Message: "finding get exited 2"},
	}
	out := screen(f.app)
	if !strings.Contains(out, "findings is unavailable") || strings.Contains(out, "No findings yet.") {
		t.Fatalf("empty state hides the failure:\n%s", out)
	}
}

func TestRefreshReadsTheWholeReportNotJustOnePanel(t *testing.T) {
	f := newFixture(t)
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("LOG", log)
	f.app.Client = step106Client(t, f, `printf '%s\n' "$*" >> "$LOG"
case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["high"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.refresh()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	for _, want := range []string{"config get", "finding get", "page get", "scope get", "evidence get", "validate", "version"} {
		if !strings.Contains(calls, want) {
			t.Errorf("refresh did not read %s:\n%s", want, calls)
		}
	}
}

func TestTypedStepResultBeatsTranscriptMatching(t *testing.T) {
	f := newFixture(t)
	guard := &revGuard{Chain: "set-severity", ID: "F-003"}
	e := &Entry{ID: 1, Label: "set-severity", RevGuard: guard,
		Ended: &Ended{Status: run.Status{State: run.Exited, Code: 1}}}
	// A typed result that is not stale: nothing to report, even though older
	// code would have looked for error[rev] in the transcript.
	e.StepResult = &run.StepResult{}
	if f.app.toastIfStale(e) || f.app.toast != "" {
		t.Fatalf("a non-stale typed result toasted: %q", f.app.toast)
	}
	e.Ended.Status.Code = 0
	e.StepResult = &run.StepResult{Stale: true}
	if !f.app.toastIfStale(e) || !strings.Contains(f.app.toast, "F-003 changed since it was read") {
		t.Fatalf("a stale typed result did not toast: %q", f.app.toast)
	}
}

func TestHistoryOffCreatesNoStateFolder(t *testing.T) {
	f := newFixture(t)
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("HOME", t.TempDir())
	f.app.Config.History.Off = true
	f.app.OpenHistoryFromConfig()
	if f.app.History != nil || !strings.Contains(f.app.HistoryOff, "history: off") {
		t.Fatalf("history = %+v, off = %q", f.app.History, f.app.HistoryOff)
	}
	if _, err := os.Stat(filepath.Join(state, "report-tui")); !os.IsNotExist(err) {
		t.Fatalf("history state exists: %v", err)
	}
}

func TestConfigEditsWaitForTheWriterLock(t *testing.T) {
	f := newFixture(t)
	path := writeConfig(t, f, "theme: charm\n")
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		f.app.editConfig(func(s string) (string, bool) {
			return strings.Replace(s, "theme: charm", "theme: light", 1), true
		}, "set theme: light")
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("the edit did not wait for the lock")
	case <-time.After(50 * time.Millisecond):
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the edit did not continue after unlock")
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "theme: light") {
		t.Fatalf("config = %q, %v", data, err)
	}
}

func TestRefreshRunsOffTheUpdateLoopAndANewerReadWins(t *testing.T) {
	f := newFixture(t)
	slow := filepath.Join(t.TempDir(), "slow")
	if err := os.WriteFile(slow, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLOW", slow)
	f.app.Client = step106Client(t, f, `if [ "$1" = validate ] && [ "$2" = --records ]; then
  echo '{"kind":"config","schema_version":3,"format":2,"severities":["high"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}'
  if [ -e "$SLOW" ]; then sleep 1; echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"Old","severity":"high","sections":{"description":"d"},"rev":"r1"}'; exit 0; fi
  echo '{"kind":"finding","schema_version":3,"id":"F-002","title":"New","severity":"high","sections":{"description":"d"},"rev":"r2"}'
  exit 0
fi
case "$*" in
*"version --json"*) echo '`+step106Version+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	f.app.startRefresh()
	if !f.app.refreshing {
		t.Fatal("the refresh did not start")
	}
	start := time.Now()
	f.app.Tick()
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Fatalf("the update loop waited for the read: %v", took)
	}
	if err := os.Remove(slow); err != nil {
		t.Fatal(err)
	}
	f.app.startRefresh()
	waitRefresh(t, f.app)
	if len(f.app.Report.Findings) != 1 || f.app.Report.Findings[0].ID != "F-002" {
		t.Fatalf("findings = %+v", f.app.Report.Findings)
	}
}
