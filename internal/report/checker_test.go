package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeChecker(t *testing.T, body string) *Client {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "report")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return NewClient(bin, dir)
}

func TestACheckerRunReadsProblemRecordsAndCountsOtherLines(t *testing.T) {
	c := fakeChecker(t, `echo 'not json'
echo '{"kind":"problem","path":"findings/x.md","line":3,"rule":"MD025","level":"warning","message":"Multiple headings"}'
echo '{"kind":"command","name":"other"}'
exit 1`)
	res := c.Checker("lint", time.Second)

	if res.Err != nil || res.Code != 1 || res.Skipped != 2 || len(res.Problems) != 1 {
		t.Fatalf("result = %+v", res)
	}
	if res.Problems[0].Rule != "MD025" || res.Problems[0].Level != "warning" || res.Problems[0].Line != 3 {
		t.Fatalf("problem = %+v", res.Problems[0])
	}
}

func TestAFailingCheckerKeepsItsErrorTextAndARunawayOneIsStopped(t *testing.T) {
	c := fakeChecker(t, `echo 'lint: config broken' >&2; exit 2`)
	res := c.Checker("lint", time.Second)
	if res.Err == nil || res.Code != 2 || strings.TrimSpace(res.Stderr) != "lint: config broken" {
		t.Fatalf("failure = %+v", res)
	}

	c = fakeChecker(t, `sleep 5`)
	start := time.Now()
	res = c.Checker("slow", 50*time.Millisecond)
	if !res.TimedOut || res.Err == nil {
		t.Fatalf("timeout = %+v", res)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("the deadline did not stop the checker")
	}
}

func TestACheckerThatCannotStartIsAnError(t *testing.T) {
	c := NewClient(filepath.Join(t.TempDir(), "missing-report"), t.TempDir())
	res := c.Checker("lint", time.Second)
	if res.Err == nil {
		t.Fatal("missing report was not an error")
	}
}
