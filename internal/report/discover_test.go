package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRpt writes an executable shell script standing in for report.
func fakeRpt(t *testing.T, script string) (dir, bin string) {
	t.Helper()
	dir = t.TempDir()
	bin = filepath.Join(dir, "report")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, bin
}

const versionJSON = `{"kind":"version","schema_version":1,"version":"v0.2.2","schema_versions":{"finding":3,"page":3,"scope":3,"config":3,"evidence":3,"problem":1,"version":1},"format":2}`

func resolved(t *testing.T, script string) (*Resolved, *Failure) {
	t.Helper()
	_, bin := fakeRpt(t, script)
	d := Discoverer{Bin: bin, Cwd: t.TempDir(), Path: os.Getenv("PATH"), Timeout: time.Second}
	return d.Resolve()
}

func TestFindOnPathSkipsRelativeEntries(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "report")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindOnPath(".:relative:"+dir, "report"); got != bin {
		t.Fatalf("FindOnPath = %q, want %q", got, bin)
	}
	if got := FindOnPath(dir, "nope"); got != "" {
		t.Fatalf("missing program found: %q", got)
	}
}

func TestMissingRptIsAnExitTwoMessage(t *testing.T) {
	d := Discoverer{Cwd: t.TempDir(), Path: "/nonexistent", Timeout: time.Second}
	_, fail := d.Resolve()
	if fail == nil || fail.Code != 2 || fail.Text != "report-tui: report not found on PATH" {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestOldRptIsRefusedWithBothValues(t *testing.T) {
	_, fail := resolved(t, `echo '{"kind":"version","schema_version":1,"version":"v0.1.2","format":1}'; exit 0`)
	want := "report-tui: report-tui needs report v0.2.0 or newer, with record schema 3 (found v0.1.2, schema 1)"
	if fail == nil || fail.Code != 2 || fail.Text != want {
		t.Fatalf("failure = %+v, want %q", fail, want)
	}
}

func TestVersionIsAskedWithoutRptReportDir(t *testing.T) {
	dir, bin := fakeRpt(t, `if [ -n "$REPORT_REPORT_DIR" ]; then echo 'refused' >&2; exit 3; fi
echo '`+versionJSON+`'`)
	d := Discoverer{Bin: bin, Cwd: dir, ReportDir: dir, Path: os.Getenv("PATH"), Timeout: time.Second}
	// The version call must succeed even though REPORT_REPORT_DIR is set for the
	// current-report call.
	if _, err := d.version(); err != nil {
		t.Fatalf("version with REPORT_REPORT_DIR: %v", err)
	}
}

func TestResolveFoundReport(t *testing.T) {
	root := t.TempDir()
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*"ls --current --json"*) echo '{"kind":"location","schema_version":3,"path":"`+root+`","format":2,"findings":2}'; exit 0;;
*) exit 2;;
esac`)
	d := Discoverer{Bin: bin, Cwd: root, Path: os.Getenv("PATH"), Timeout: time.Second}
	got, fail := d.Resolve()
	if fail != nil || got == nil || got.Root != root {
		t.Fatalf("resolved = %+v, failure = %+v", got, fail)
	}
}

func TestResolveReportsNoReportAndListsNearby(t *testing.T) {
	dir := t.TempDir()
	root1 := filepath.Join(dir, "report-01")
	root2 := filepath.Join(dir, "report-02")
	for _, r := range []string{root1, root2} {
		if err := os.Mkdir(r, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*"ls --current --json"*) echo 'report: no report: run inside' >&2; exit 1;;
*"ls --json"*) echo '{"kind":"location","schema_version":3,"path":"`+root1+`","format":2,"findings":3}'; echo '{"kind":"location","schema_version":3,"path":"`+root2+`"}'; exit 0;;
*) exit 2;;
esac`)
	d := Discoverer{Bin: bin, Cwd: dir, Path: os.Getenv("PATH"), Timeout: time.Second}
	_, fail := d.Resolve()
	if fail == nil || fail.Code != 2 {
		t.Fatalf("failure = %+v", fail)
	}
	for _, want := range []string{"no report here", root1, "3 findings", root2, "report.yaml doesn't parse", "set REPORT_REPORT_DIR"} {
		if !strings.Contains(fail.Text, want) {
			t.Errorf("message lacks %q:\n%s", want, fail.Text)
		}
	}
}

func TestResolvePlainNoReportWhenListingFails(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*"ls --current --json"*) echo 'report: no report' >&2; exit 1;;
*) echo 'report: ls broke' >&2; exit 2;;
esac`)
	d := Discoverer{Bin: bin, Cwd: t.TempDir(), Path: os.Getenv("PATH"), Timeout: time.Second}
	_, fail := d.Resolve()
	if fail == nil || !strings.HasPrefix(fail.Text, "report-tui: no report: run inside") {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestResolveRptReportDirRejectionShowsReason(t *testing.T) {
	dir := t.TempDir()
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*"ls --current --json"*) echo '{"kind":"location","schema_version":3,"path":"`+dir+`"}'; echo '{"kind":"problem","path":"`+dir+`","rule":"readable","level":"warning","message":"not a report: no report.yaml","command":"ls"}'; exit 0;;
*) exit 2;;
esac`)
	d := Discoverer{Bin: bin, Cwd: dir, ReportDir: dir, Path: os.Getenv("PATH"), Timeout: time.Second}
	_, fail := d.Resolve()
	want := "report-tui: REPORT_REPORT_DIR is set, but report says: not a report: no report.yaml"
	if fail == nil || fail.Text != want {
		t.Fatalf("failure = %+v, want %q", fail, want)
	}
}

func TestResolveCurrentFailureNamesOldRpt(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) echo 'report: something broke' >&2; exit 2;;
esac`)
	d := Discoverer{Bin: bin, Cwd: t.TempDir(), Path: os.Getenv("PATH"), Timeout: time.Second}
	_, fail := d.Resolve()
	if fail == nil || !strings.HasPrefix(fail.Text, "report-tui: report ls --current exited 2: report: something broke") ||
		!strings.Contains(fail.Text, "from before `ls --current`") {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestStuckRptIsStoppedAtTheDeadline(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) sleep 30;;
esac`)
	d := Discoverer{Bin: bin, Cwd: t.TempDir(), Path: os.Getenv("PATH"), Timeout: 150 * time.Millisecond}
	start := time.Now()
	_, fail := d.Resolve()
	if fail == nil || !strings.Contains(fail.Text, "took too long") {
		t.Fatalf("failure = %+v", fail)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("deadline did not stop report promptly: %s", time.Since(start))
	}
}
