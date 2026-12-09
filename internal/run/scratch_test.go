package run

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScratchRunTmpIsCreatedAndRemoved(t *testing.T) {
	s, err := NewScratch()
	if err != nil {
		t.Fatal(err)
	}
	tmp := s.RunTmp()
	if fi, err := os.Stat(tmp); err != nil || !fi.IsDir() {
		t.Fatalf("RUN_TMP = %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "records.jsonl"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("RUN_TMP survived: %v", err)
	}
}

func TestScratchRemembersTheFailingStep(t *testing.T) {
	s, err := NewScratch()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Remove()
	if _, ok := s.FailedStep(); ok {
		t.Fatal("failed step before it ran")
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "failed-step"), []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, ok := s.FailedStep(); !ok || n != 2 {
		t.Fatalf("failed step = %d, %v", n, ok)
	}
}
