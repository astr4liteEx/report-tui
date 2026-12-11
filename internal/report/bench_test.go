package report

import (
	"os"
	"testing"
	"time"
)

// BenchmarkSnapshot measures the seven-call read path against a real report
// binary and report folder. It is opt-in because the normal test run has no
// built report; evidence for Q3/S1 is recorded in handoff/06.1.md.
//
//	REPORT_TUI_BENCH_REPORT=/path/to/report go test ./internal/report \
//	  -run '^$' -bench BenchmarkSnapshot -benchtime 20x
func BenchmarkSnapshot(b *testing.B) {
	bin := os.Getenv("REPORT_TUI_BENCH_REPORT")
	root := os.Getenv("REPORT_TUI_BENCH_ROOT")
	if bin == "" || root == "" {
		b.Skip("set REPORT_TUI_BENCH_REPORT and REPORT_TUI_BENCH_ROOT")
	}
	c := NewClient(bin, root)
	c.Timeout = 30 * time.Second
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := c.Snapshot()
		if len(s.Failed) != 0 {
			b.Fatalf("snapshot failed: %v", s.Failed)
		}
	}
}

// BenchmarkValidateRecords measures the existing one-read batch plus the
// version call. It is the option-B comparison for the same report.
func BenchmarkValidateRecords(b *testing.B) {
	bin := os.Getenv("REPORT_TUI_BENCH_REPORT")
	root := os.Getenv("REPORT_TUI_BENCH_ROOT")
	if bin == "" || root == "" {
		b.Skip("set REPORT_TUI_BENCH_REPORT and REPORT_TUI_BENCH_ROOT")
	}
	c := NewClient(bin, root)
	c.Timeout = 30 * time.Second
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := c.call(true, "validate", "--records", "--json")
		if err != nil {
			b.Fatalf("validate --records: %v", err)
		}
		if len(res.Records) == 0 {
			b.Fatal("validate --records returned no records")
		}
		if _, err := c.Version(); err != nil {
			b.Fatalf("version: %v", err)
		}
	}
}
