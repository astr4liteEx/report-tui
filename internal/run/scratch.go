package run

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

// Scratch is a run's private folder: RUN_TMP for its steps, an output file
// outside RUN_TMP, and the chain driver's note of the failing step. Remove it
// when the run ends.
type Scratch struct {
	dir string
}

var scratchNext atomic.Uint64

// NewScratch creates a folder readable only by this user under the system
// temporary folder.
func NewScratch() (*Scratch, error) {
	n := scratchNext.Add(1)
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("report-tui-%d-%d", os.Getpid(), n))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(filepath.Join(dir, "tmp"), 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return &Scratch{dir: dir}, nil
}

// Dir is the folder outside RUN_TMP.
func (s *Scratch) Dir() string { return s.dir }

// RunTmp is the steps' scratch folder, $RUN_TMP.
func (s *Scratch) RunTmp() string { return filepath.Join(s.dir, "tmp") }

// Output is where a run may put a file to be read after it.
func (s *Scratch) Output() string { return filepath.Join(s.dir, "output") }

// FailedStep is the number, from 1, of the step a chain stopped at.
func (s *Scratch) FailedStep() (int, bool) {
	b, err := os.ReadFile(filepath.Join(s.dir, "failed-step"))
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return n, err == nil && n > 0
}

// Remove deletes the folder and everything in it.
func (s *Scratch) Remove() error {
	if s == nil || s.dir == "" {
		return nil
	}
	return os.RemoveAll(s.dir)
}
