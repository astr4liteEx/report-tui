package report

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSnapshotReadsEveryPartAndMergesProblemsOnce(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["high","low"],"sections":{"description":"What"},"required_sections":["description","Risk"],"required_pages":["P-001"],"pages":["P-001","findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"problem","path":"findings/a.md","line":3,"rule":"r","level":"warning","message":"m","command":"finding"}'; echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"A","severity":"low","targets":[{"scope":"S-1"}],"sections":{"description":"d"},"rev":"r1","lines":{"sections":{"description":{"heading":9}}}}'; exit 0;;
*"page get --lines --json"*) echo '{"kind":"page","schema_version":3,"id":"P-001","title":"Summary","path":"pages/P-001.md","body":"body","rev":"p1","lines":{"body":6}}'; exit 0;;
*"scope get --lines --json"*) echo '{"kind":"scope","schema_version":3,"id":"S-1","host":"10.0.0.1","rev":"s1","lines":{"row":2}}'; exit 0;;
*"evidence get --orphans --json"*) echo '{"kind":"evidence","schema_version":3,"finding":"F-001","ref":"evidence/a.txt","path":"findings/evidence/a.txt","file":"/tmp/a.txt","exists":true}'; exit 0;;
*"validate --json"*) echo '{"kind":"problem","path":"findings/a.md","line":3,"rule":"r","level":"warning","message":"m","command":"validate"}'; echo '{"kind":"problem","path":"findings/b.md","line":4,"rule":"x","level":"error","message":"bad","command":"validate"}'; exit 1;;
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	s := c.Snapshot()
	if s.Config == nil || string(s.Config.Severities[0]) != "high" {
		t.Fatalf("config = %+v", s.Config)
	}
	if len(s.Findings) != 1 || s.Findings[0].ID != "F-001" || len(s.Pages) != 1 || len(s.Scope) != 1 || len(s.Evidence) != 1 {
		t.Fatalf("snapshot = %+v", s)
	}
	if len(s.Problems) != 2 {
		t.Fatalf("problems = %+v", s.Problems)
	}
	if s.Version == nil || s.Version.FindingSchema != 3 {
		t.Fatalf("version = %+v", s.Version)
	}
	if len(s.Errors) != 0 {
		t.Fatalf("errors = %v", s.Errors)
	}
}

func TestSnapshotKeepsGoingWhenOneReadFails(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"config get"*) echo 'report: config broke' >&2; exit 2;;
*"finding get"*) echo '{"kind":"finding","id":"F-001","title":"A","severity":"high"}'; exit 0;;
*"page get"*) exit 0;;
*"scope get"*) exit 0;;
*"evidence get"*) exit 0;;
*"validate"*) exit 0;;
*"version"*) echo '`+versionJSON+`'; exit 0;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	s := c.Snapshot()
	if s.Config != nil || len(s.Findings) != 1 {
		t.Fatalf("snapshot = %+v", s)
	}
	if len(s.Errors) != 1 || !strings.Contains(s.Errors[0], "config broke") {
		t.Fatalf("errors = %v", s.Errors)
	}
}

func TestExitThreeIsAskedOnceMore(t *testing.T) {
	root := t.TempDir()
	_, bin := fakeRpt(t, `if [ "$1" = finding ] && [ ! -e "`+root+`/.busy" ]; then
  touch "`+root+`/.busy"
  exit 3
fi
case "$*" in
*"config get"*) echo '{"kind":"config","severity":["high"]}'; exit 0;;
*"finding get"*) echo '{"kind":"finding","id":"F-001","title":"A","severity":"high"}'; exit 0;;
*"page get"*) exit 0;;
*"scope get"*) exit 0;;
*"evidence get"*) exit 0;;
*"validate"*) exit 0;;
*"version"*) echo '`+versionJSON+`'; exit 0;;
esac`)
	c := NewClient(bin, root)
	c.Timeout = time.Second
	s := c.Snapshot()
	if len(s.Errors) != 0 {
		t.Fatalf("first exit 3 was not retried: %v", s.Errors)
	}
	if len(s.Findings) != 1 || s.Findings[0].ID != "F-001" {
		t.Fatalf("findings = %+v", s.Findings)
	}

	// A second exit 3 is an error, not silent success.
	_, bin2 := fakeRpt(t, `if [ "$1" = finding ]; then exit 3; fi
case "$*" in
*"version"*) echo '`+versionJSON+`'; exit 0;;
*) exit 0;;
esac`)
	c2 := NewClient(bin2, root)
	c2.Timeout = time.Second
	s = c2.Snapshot()
	found := false
	for _, e := range s.Errors {
		found = found || strings.Contains(e, "exited 3")
	}
	if len(s.Errors) == 0 || !found {
		t.Fatalf("a persistent exit 3 was not an error: %+v", s.Errors)
	}
}

func TestSnapshotNamesThePartThatFailed(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"config get"*) echo 'report: config broke' >&2; exit 2;;
*"finding get"*) echo '{"kind":"finding","id":"F-001","title":"A","severity":"high"}'; exit 0;;
*"version"*) echo '`+versionJSON+`'; exit 0;;
*) exit 0;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	s := c.Snapshot()
	if s.Failed[PartConfig] == "" || !strings.Contains(s.Failed[PartConfig], "config broke") {
		t.Fatalf("failed = %v", s.Failed)
	}
	if _, ok := s.Failed[PartFindings]; ok {
		t.Fatalf("a good read was marked failed: %v", s.Failed)
	}
}

// The batch fixture is the same report state the seven get commands print.
const batchRecords = `echo '{"kind":"config","schema_version":3,"format":2,"severities":["high","low"],"sections":{"description":"What"},"required_sections":["description"],"pages":["P-001","findings"]}'
echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"A","severity":"low","targets":[{"scope":"S-1"}],"sections":{"description":"d"},"rev":"r1","lines":{"sections":{"description":{"heading":9}}}}'
echo '{"kind":"page","schema_version":3,"id":"P-001","title":"Summary","path":"pages/P-001.md","body":"body","rev":"p1","lines":{"body":6}}'
echo '{"kind":"scope","schema_version":3,"id":"S-1","host":"10.0.0.1","rev":"s1","lines":{"row":2}}'
echo '{"kind":"evidence","schema_version":3,"finding":"F-001","ref":"evidence/a.txt","path":"findings/evidence/a.txt","file":"/tmp/a.txt","exists":true}'
echo '{"kind":"problem","path":"findings/b.md","line":4,"rule":"x","level":"error","message":"bad","command":"validate"}'
exit 1`

func TestSnapshotUsesOneBatchRead(t *testing.T) {
	log := t.TempDir() + "/calls"
	t.Setenv("LOG", log)
	_, bin := fakeRpt(t, `printf '%s\n' "$*" >> "$LOG"
if [ "$1" = validate ] && [ "$2" = --records ]; then
`+batchRecords+`
fi
case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	s := c.Snapshot()
	if s.Config == nil || len(s.Findings) != 1 || len(s.Pages) != 1 || len(s.Scope) != 1 || len(s.Evidence) != 1 {
		t.Fatalf("snapshot = %+v", s)
	}
	if len(s.Problems) != 1 || s.Problems[0].Message != "bad" {
		t.Fatalf("problems = %+v", s.Problems)
	}
	if len(s.Errors) != 0 || s.Version == nil {
		t.Fatalf("errors = %v version = %+v", s.Errors, s.Version)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(calls) != 2 || calls[0] != "validate --records --json" || calls[1] != "version --json" {
		t.Fatalf("calls = %q", calls)
	}
}

func TestSnapshotBatchMatchesTheSevenReads(t *testing.T) {
	legacy := `case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["high","low"],"sections":{"description":"What"},"required_sections":["description"],"pages":["P-001","findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"A","severity":"low","targets":[{"scope":"S-1"}],"sections":{"description":"d"},"rev":"r1","lines":{"sections":{"description":{"heading":9}}}}'; exit 0;;
*"page get --lines --json"*) echo '{"kind":"page","schema_version":3,"id":"P-001","title":"Summary","path":"pages/P-001.md","body":"body","rev":"p1","lines":{"body":6}}'; exit 0;;
*"scope get --lines --json"*) echo '{"kind":"scope","schema_version":3,"id":"S-1","host":"10.0.0.1","rev":"s1","lines":{"row":2}}'; exit 0;;
*"evidence get --orphans --json"*) echo '{"kind":"evidence","schema_version":3,"finding":"F-001","ref":"evidence/a.txt","path":"findings/evidence/a.txt","file":"/tmp/a.txt","exists":true}'; exit 0;;
*"validate --json"*) echo '{"kind":"problem","path":"findings/b.md","line":4,"rule":"x","level":"error","message":"bad","command":"validate"}'; exit 1;;
*"version --json"*) echo '` + versionJSON + `'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`
	_, oldBin := fakeRpt(t, legacy)
	oldClient := NewClient(oldBin, t.TempDir())
	oldClient.Timeout = time.Second
	want := oldClient.snapshotSeven(t.Context())

	_, newBin := fakeRpt(t, `if [ "$1" = validate ] && [ "$2" = --records ]; then
`+batchRecords+`
fi
case "$*" in
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	newClient := NewClient(newBin, t.TempDir())
	newClient.Timeout = time.Second
	got := newClient.Snapshot()
	if !reflect.DeepEqual(got.Config, want.Config) ||
		!reflect.DeepEqual(got.Findings, want.Findings) ||
		!reflect.DeepEqual(got.Pages, want.Pages) ||
		!reflect.DeepEqual(got.Scope, want.Scope) ||
		!reflect.DeepEqual(got.Evidence, want.Evidence) ||
		!reflect.DeepEqual(got.Problems, want.Problems) ||
		!reflect.DeepEqual(got.Version, want.Version) {
		t.Fatalf("batch snapshot differs\n got: %+v\nwant: %+v", got, want)
	}
}

func TestSnapshotFallsBackToSevenReadsWhenTheBatchIsUnavailable(t *testing.T) {
	log := t.TempDir() + "/calls"
	t.Setenv("LOG", log)
	_, bin := fakeRpt(t, `printf '%s\n' "$*" >> "$LOG"
if [ "$1" = validate ] && [ "$2" = --records ]; then echo "no --records" >&2; exit 2; fi
case "$*" in
*"config get --lines --json"*) echo '{"kind":"config","schema_version":3,"format":2,"severities":["high"],"sections":{"description":"What"},"required_sections":["description"],"pages":["findings"]}'; exit 0;;
*"finding get --lines --json"*) echo '{"kind":"finding","schema_version":3,"id":"F-001","title":"A","severity":"high","sections":{"description":"d"},"rev":"r1","lines":{"sections":{"description":{"heading":9}}}}'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"version --json"*) echo '`+versionJSON+`'; exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	s := c.Snapshot()
	if s.Config == nil || len(s.Findings) != 1 || len(s.Errors) != 0 {
		t.Fatalf("snapshot = %+v", s)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	if !strings.Contains(calls, "validate --records --json") || !strings.Contains(calls, "finding get --lines --json") {
		t.Fatalf("fallback calls = %q", calls)
	}
}

func TestSnapshotContextStopsTheRead(t *testing.T) {
	_, bin := fakeRpt(t, `sleep 5`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = 10 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	s := c.SnapshotContext(ctx)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("cancelled read took %v", time.Since(start))
	}
	if s.Failed[PartConfig] == "" || !strings.Contains(s.Failed[PartConfig], "stopped") {
		t.Fatalf("failed = %v", s.Failed)
	}
}
