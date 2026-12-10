package history

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astr4liteEx/report-tui/internal/run"
)

func record(label string, ms int64) Record {
	return Record{
		Label: label, StartedMS: ms, DurationMS: 2000,
		Ended:      Ended{Kind: EndedExited},
		Invocation: Invocation{Command: "chain " + label, Params: [][2]string{{"SCAN", "a.nessus"}}},
	}
}

func storeAt(t *testing.T, dir, report string, limits Limits) *Store {
	t.Helper()
	s, err := Open(dir, report, limits)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestASavedRunIsReadBackByALaterSession(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	rec := record("import", time.Now().UnixMilli())
	key, err := storeAt(t, dir, report, DefaultLimits()).Save(rec, "\x1b[31mred\x1b[m line\nsecond")
	if err != nil {
		t.Fatal(err)
	}

	later := storeAt(t, dir, report, DefaultLimits())
	listing := later.List()

	if listing.Unreadable != 0 || len(listing.Runs) != 1 {
		t.Fatalf("listing = %+v", listing)
	}
	if listing.Runs[0].Key != key || !reflect.DeepEqual(listing.Runs[0].Record, rec) {
		t.Fatalf("saved = %+v", listing.Runs[0])
	}
	text, err := later.Transcript(key)
	if err != nil || text != "\x1b[31mred\x1b[m line\nsecond" {
		t.Fatalf("transcript = %q, %v", text, err)
	}
}

func TestRunsAreListedNewestFirst(t *testing.T) {
	s := storeAt(t, t.TempDir(), t.TempDir(), DefaultLimits())
	now := time.Now().UnixMilli()
	for _, r := range []Record{record("middle", now-2000), record("newest", now), record("oldest", now-4000)} {
		if _, err := s.Save(r, ""); err != nil {
			t.Fatal(err)
		}
	}
	var labels []string
	for _, r := range s.List().Runs {
		labels = append(labels, r.Record.Label)
	}
	if strings.Join(labels, ",") != "newest,middle,oldest" {
		t.Fatalf("labels = %v", labels)
	}
}

func TestEachReportHasItsOwnHistory(t *testing.T) {
	dir, reports := t.TempDir(), t.TempDir()
	a, b := filepath.Join(reports, "acme"), filepath.Join(reports, "other", "acme")
	if _, err := storeAt(t, dir, a, DefaultLimits()).Save(record("in-a", time.Now().UnixMilli()), ""); err != nil {
		t.Fatal(err)
	}

	if len(storeAt(t, dir, b, DefaultLimits()).List().Runs) != 0 {
		t.Fatal("another report saw the run")
	}
	id := ReportID(a)
	if !strings.HasPrefix(id, "acme-") || len(id) != len("acme-")+16 {
		t.Fatalf("id = %q", id)
	}
	if id == ReportID(b) {
		t.Fatal("same folder name gave the same history")
	}
	beside, err := os.ReadFile(filepath.Join(dir, "reports", id, "report.txt"))
	if err != nil || strings.TrimSpace(string(beside)) != a {
		t.Fatalf("report.txt = %q, %v", beside, err)
	}
}

func TestPruningKeepsNewestRunsYoungerThanMaxDays(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	s := storeAt(t, dir, report, Limits{MaxRuns: 2, MaxDays: 3, MaxTranscript: run.TranscriptCap})
	now := time.Now().UnixMilli()
	day := int64(24 * 60 * 60 * 1000)
	for _, r := range []Record{
		record("old", now-4*day), record("a", now-3000), record("b", now-2000), record("c", now-1000),
	} {
		if _, err := s.Save(r, ""); err != nil {
			t.Fatal(err)
		}
	}

	s.Prune(time.Now())

	var labels []string
	for _, r := range s.List().Runs {
		labels = append(labels, r.Record.Label)
	}
	if strings.Join(labels, ",") != "c,b" {
		t.Fatalf("labels = %v", labels)
	}
}

func TestTranscriptOverTheCapKeepsItsEndAndItsColour(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	s := storeAt(t, dir, report, Limits{MaxRuns: 10, MaxDays: 3, MaxTranscript: 30})
	key, err := s.Save(record("red", time.Now().UnixMilli()), "\x1b[31mfirst red line\nsecond red line\nthird")
	if err != nil {
		t.Fatal(err)
	}

	text, err := s.Transcript(key)
	if err != nil || !strings.HasPrefix(text, "\x1b[31m") || !strings.HasSuffix(text, "second red line\nthird") {
		t.Fatalf("transcript = %q, %v", text, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "reports", ReportID(report), "runs"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") || strings.HasPrefix(e.Name(), ".") {
			t.Fatalf("temporary folder left behind: %s", e.Name())
		}
	}
}

func TestUnreadableRunIsSkippedCountedAndKept(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	s := storeAt(t, dir, report, DefaultLimits())
	key, _ := s.Save(record("good", time.Now().UnixMilli()), "")
	runs := filepath.Join(dir, "reports", ReportID(report), "runs")
	if err := os.Mkdir(runs+"/123-1-0", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runs+"/123-1-0/meta.json", []byte("{ not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	listing := s.List()
	s.Prune(time.Now().Add(365 * 24 * time.Hour))

	if listing.Unreadable != 1 || len(listing.Runs) != 1 || listing.Runs[0].Key != key {
		t.Fatalf("listing = %+v", listing)
	}
	if _, err := os.Stat(runs + "/123-1-0"); err != nil {
		t.Fatal("an unreadable run was deleted")
	}
}

func TestDeleteAndRecentAndRemembered(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	s := storeAt(t, dir, report, DefaultLimits())
	now := time.Now().UnixMilli()
	a, _ := s.Save(record("a", now), "")
	s.Save(record("b", now-1000), "")
	s.Save(record("c", now-2000), "")
	if err := s.Delete(a); err != nil || len(s.List().Runs) != 2 {
		t.Fatalf("delete = %v, %+v", err, s.List())
	}
	if _, err := s.Transcript(a); err == nil {
		t.Fatal("deleted transcript still read")
	}
	if err := s.Delete("../escape"); err == nil {
		t.Fatal("a path key was accepted")
	}

	for i := 0; i < 60; i++ {
		s.NoteUsed("chain c" + string(rune('0'+i/10)) + string(rune('0'+i%10)))
	}
	s.NoteUsed("chain c55")
	recent := storeAt(t, dir, report, DefaultLimits()).Recent()
	if len(recent) != 50 || recent[0] != "chain c55" || recent[1] != "chain c59" {
		t.Fatalf("recent len=%d = %v", len(recent), recent)
	}

	s.Remember("import", [][2]string{{"SCAN", "a.nessus"}})
	s.Remember("other", [][2]string{{"SCAN", "b.nessus"}})
	s.Remember("import", [][2]string{{"STRICT", "yes"}})
	later := storeAt(t, dir, report, DefaultLimits())
	if later.Remembered("import", "SCAN") != "a.nessus" || later.Remembered("import", "STRICT") != "yes" ||
		later.Remembered("other", "SCAN") != "b.nessus" || later.Remembered("nope", "SCAN") != "" {
		t.Fatal("remembered values did not survive")
	}
}

func TestARustHistoryRecordStillReads(t *testing.T) {
	dir, report := t.TempDir(), t.TempDir()
	s := storeAt(t, dir, report, DefaultLimits())
	runs := filepath.Join(dir, "reports", ReportID(report), "runs", "1-1-0")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"label":"import","command":"chain import","params":[["SCAN","a.nessus"]],"args":null,` +
		`"started_ms":1000,"duration_ms":2000,"ended":{"as":"exited","code":0},"takeover":false}`
	if err := os.WriteFile(filepath.Join(runs, "meta.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "transcript.ansi"), []byte("old output"), 0o600); err != nil {
		t.Fatal(err)
	}

	listing := s.List()
	if len(listing.Runs) != 1 || listing.Runs[0].Record.Invocation.Command != "chain import" ||
		len(listing.Runs[0].Record.Invocation.Params) != 1 {
		t.Fatalf("rust record = %+v, listing = %+v", listing.Runs, listing)
	}
	if text, err := s.Transcript("1-1-0"); err != nil || text != "old output" {
		t.Fatalf("rust transcript = %q, %v", text, err)
	}
}

func TestDirFallbacksAndEndedStatus(t *testing.T) {
	if d, ok := Dir("~/state", "", "/home/u"); !ok || d != "/home/u/state" {
		t.Fatalf("tilde dir = %q %v", d, ok)
	}
	if d, ok := Dir("", "/state", "/home/u"); !ok || d != "/state/report-tui" {
		t.Fatalf("xdg dir = %q %v", d, ok)
	}
	if d, ok := Dir("", "", "/home/u"); !ok || d != "/home/u/.local/state/report-tui" {
		t.Fatalf("home dir = %q %v", d, ok)
	}
	if _, ok := Dir("", "", ""); ok {
		t.Fatal("history was on without a folder")
	}

	for _, st := range []run.Status{
		{State: run.Exited, Code: 0}, {State: run.Exited, Code: 3},
		{State: run.Signalled, Signal: "11"}, {State: run.Killed},
	} {
		ended := EndedOf(st, 2)
		if ended == nil || ended.Status() != st {
			t.Fatalf("%v round trip = %+v", st, ended)
		}
	}
}
