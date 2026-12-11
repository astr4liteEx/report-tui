package run

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/astr4liteEx/report-tui/internal/config"
)

func TestReadStepResultTypesAStaleRefusal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "step.jsonl")
	line := `{"kind":"problem","path":"findings/a.md","line":3,"rule":"rev","level":"error","message":"changed since it was read","command":"finding set"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := ReadStepResult(path)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Stale || len(r.Problems) != 1 {
		t.Fatalf("result = %+v", r)
	}
	if _, err := ReadStepResult(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing result file did not fail")
	}
}

func TestTypedChainStepKeepsItsRecords(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "report"), []byte("#!/bin/sh\ncat >/dev/null\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	scratch, err := NewScratch()
	if err != nil {
		t.Fatal(err)
	}
	defer scratch.Remove()
	step := `printf '%s\n' '{"kind":"problem","path":"findings/a.md","line":3,"rule":"rev","level":"error","message":"changed since it was read"}'`
	launch := StepsLaunch([]config.Step{{Run: step, TypedResult: true}}, nil, t.TempDir(), scratch)
	if len(launch.ResultFiles) != 1 || launch.ResultFiles[0] == "" {
		t.Fatalf("result files = %v", launch.ResultFiles)
	}
	r, err := Spawn(*launch, Size{Rows: 20, Cols: 80})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	deadline := time.Now().Add(5 * time.Second)
	for r.Poll().IsLive() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	result, err := ReadStepResult(launch.ResultFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if !result.Stale {
		t.Fatalf("result = %+v", result)
	}
}
