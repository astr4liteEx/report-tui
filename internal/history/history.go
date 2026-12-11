// Package history keeps finished runs per report outside the report folder:
// each run is a folder with meta.json and transcript.ansi. It also keeps the
// commands used recently and the remembered chain values. Every write is
// atomic and every list is bounded.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/astr4liteEx/report-tui/internal/atomicfile"
	"github.com/astr4liteEx/report-tui/internal/lockfile"
	"github.com/astr4liteEx/report-tui/internal/run"
)

// Limits is how much history is kept.
type Limits struct {
	// MaxRuns is the newest runs kept per report.
	MaxRuns int
	// MaxDays is how many days a run is kept.
	MaxDays int
	// MaxTranscript is the bytes of transcript kept per run: the end of it.
	MaxTranscript int
}

// DefaultLimits returns the documented defaults.
func DefaultLimits() Limits {
	return Limits{MaxRuns: 200, MaxDays: 30, MaxTranscript: run.TranscriptCap}
}

// EndedKind is how a run ended.
type EndedKind string

const (
	EndedExited    EndedKind = "exited"
	EndedSignalled EndedKind = "signalled"
	EndedKilled    EndedKind = "killed"
)

// Ended is how a run ended, as history keeps it.
type Ended struct {
	Kind       EndedKind `json:"as"`
	Code       int       `json:"code,omitempty"`
	FailedStep int       `json:"failed_step,omitempty"`
	Signal     string    `json:"signal,omitempty"`
}

// EndedOf says how a run with status ended; nil while it lives.
func EndedOf(status run.Status, failedStep int) *Ended {
	switch status.State {
	case run.Exited:
		return &Ended{Kind: EndedExited, Code: status.Code, FailedStep: failedStep}
	case run.Signalled:
		return &Ended{Kind: EndedSignalled, Signal: status.Signal}
	case run.Killed:
		return &Ended{Kind: EndedKilled}
	default:
		return nil
	}
}

// Status is the run status the record describes.
func (e Ended) Status() run.Status {
	switch e.Kind {
	case EndedExited:
		return run.Status{State: run.Exited, Code: e.Code}
	case EndedSignalled:
		return run.Status{State: run.Signalled, Signal: e.Signal}
	default:
		return run.Status{State: run.Killed}
	}
}

// Invocation is what was run, enough to run it again.
type Invocation struct {
	// Command is the palette's id: `chain import`, `report scope`, `plugin greet`.
	Command string `json:"command"`
	// Params are a chain's parameter values, in its order.
	Params [][2]string `json:"params,omitempty"`
	// Args is a plugin's or report command's argument line, as typed.
	Args string `json:"args,omitempty"`
}

// Record is what is kept of a finished run besides its transcript.
type Record struct {
	Label      string     `json:"label"`
	Invocation Invocation `json:"invocation"`
	StartedMS  int64      `json:"started_ms"`
	DurationMS int64      `json:"duration_ms"`
	Ended      Ended      `json:"ended"`
	Takeover   bool       `json:"takeover,omitempty"`
}

// UnmarshalJSON also reads the Rust version's meta.json, which had command,
// params and args at the top rather than in an invocation object. Keeping
// those user files usable is better than counting them unreadable.
func (r *Record) UnmarshalJSON(data []byte) error {
	type wire struct {
		Label      string      `json:"label"`
		Invocation *Invocation `json:"invocation"`
		Command    string      `json:"command"`
		Params     [][2]string `json:"params"`
		Args       *string     `json:"args"`
		StartedMS  int64       `json:"started_ms"`
		DurationMS int64       `json:"duration_ms"`
		Ended      Ended       `json:"ended"`
		Takeover   bool        `json:"takeover"`
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	r.Label, r.StartedMS, r.DurationMS, r.Ended, r.Takeover = w.Label, w.StartedMS, w.DurationMS, w.Ended, w.Takeover
	if w.Invocation != nil {
		r.Invocation = *w.Invocation
	}
	if r.Invocation.Command == "" {
		r.Invocation.Command = w.Command
	}
	if len(r.Invocation.Params) == 0 {
		r.Invocation.Params = w.Params
	}
	if r.Invocation.Args == "" && w.Args != nil {
		r.Invocation.Args = *w.Args
	}
	return nil
}

// Saved is a run read back; Key names its folder.
type Saved struct {
	Key    string
	Record Record
}

// Listing is the runs read, newest first, and how many folders were skipped.
type Listing struct {
	Runs       []Saved
	Unreadable int
}

// Store is one report's history.
type Store struct {
	root   string
	limits Limits
	mu     sync.Mutex
}

const (
	metaName       = "meta.json"
	transcriptName = "transcript.ansi"
	recentName     = "recent.json"
	rememberedName = "remembered.json"
	maxRecent      = 50
	dayMS          = int64(24 * 60 * 60 * 1000)
)

var saveN atomic.Uint64

// Open returns the history of report (an absolute path) under dir.
func Open(dir, report string, limits Limits) (*Store, error) {
	if dir == "" {
		return nil, errors.New("history folder is empty")
	}
	if limits.MaxRuns <= 0 {
		limits.MaxRuns = DefaultLimits().MaxRuns
	}
	if limits.MaxDays <= 0 {
		limits.MaxDays = DefaultLimits().MaxDays
	}
	if limits.MaxTranscript <= 0 {
		limits.MaxTranscript = DefaultLimits().MaxTranscript
	}
	root := filepath.Join(dir, "reports", ReportID(report))
	runs := filepath.Join(root, "runs")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		return nil, err
	}
	reportFile := filepath.Join(root, "report.txt")
	if old, err := os.ReadFile(reportFile); err != nil || strings.TrimSpace(string(old)) != report {
		if err := atomicfile.WriteFile(reportFile, []byte(report+"\n"), 0o600); err != nil {
			return nil, err
		}
	}
	return &Store{root: root, limits: limits}, nil
}

// ReportID is the report's folder name: its folder and a hash of its path.
func ReportID(report string) string {
	const offset = uint64(14695981039346656037)
	const prime = uint64(1099511628211)
	h := offset
	for i := 0; i < len(report); i++ {
		h ^= uint64(report[i])
		h *= prime
	}
	name := filepath.Base(filepath.Clean(report))
	if name == "." || name == string(filepath.Separator) {
		name = "report"
	}
	return fmt.Sprintf("%s-%016x", name, h)
}

// Dir returns the folder holding every report's history: history.dir, else
// $XDG_STATE_HOME/report-tui, else ~/.local/state/report-tui. A leading ~/ in the
// configured folder means home. ok is false without either folder.
func Dir(configured, xdgState, home string) (string, bool) {
	expand := func(p string) string {
		if p == "~" {
			return home
		}
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(home, p[2:])
		}
		return p
	}
	if configured != "" {
		if configured != "~" && !strings.HasPrefix(configured, "~/") {
			return configured, true
		}
		if home != "" {
			return expand(configured), true
		}
		return "", false
	}
	if xdgState != "" {
		return filepath.Join(xdgState, "report-tui"), true
	}
	if home != "" {
		return filepath.Join(home, ".local", "state", "report-tui"), true
	}
	return "", false
}

// RunsDir is the folder holding one folder per saved run.
func (s *Store) runsDir() string { return filepath.Join(s.root, "runs") }

// Save keeps one finished run; it returns its key. The folder appears whole
// or not at all.
func (s *Store) Save(record Record, transcript string) (string, error) {
	key := fmt.Sprintf("%d-%d-%d", record.StartedMS, os.Getpid(), saveN.Add(1))
	tmp := filepath.Join(s.runsDir(), ".tmp-"+key)
	final := filepath.Join(s.runsDir(), key)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	text := run.Tail(transcript, s.limits.MaxTranscript)
	if err := atomicfile.WriteFile(filepath.Join(tmp, transcriptName), []byte(text), 0o600); err != nil {
		cleanup()
		return "", err
	}
	meta, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		cleanup()
		return "", err
	}
	if err := atomicfile.WriteFile(filepath.Join(tmp, metaName), append(meta, '\n'), 0o600); err != nil {
		cleanup()
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		cleanup()
		return "", err
	}
	syncDir(s.runsDir())
	return key, nil
}

// List returns saved runs newest first. A folder whose meta.json cannot be
// read is skipped, counted and left alone.
func (s *Store) List() Listing {
	var out Listing
	entries, err := os.ReadDir(s.runsDir())
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.runsDir(), entry.Name(), metaName))
		if err != nil {
			out.Unreadable++
			continue
		}
		var record Record
		if err := json.Unmarshal(data, &record); err != nil || record.Label == "" {
			out.Unreadable++
			continue
		}
		out.Runs = append(out.Runs, Saved{Key: entry.Name(), Record: record})
	}
	sort.Slice(out.Runs, func(i, j int) bool {
		a, b := out.Runs[i], out.Runs[j]
		if a.Record.StartedMS != b.Record.StartedMS {
			return a.Record.StartedMS > b.Record.StartedMS
		}
		return a.Key > b.Key
	})
	return out
}

// Transcript returns a saved run's coloured transcript, bounded to the
// transcript limit.
func (s *Store) Transcript(key string) (string, error) {
	if !safeKey(key) {
		return "", errors.New("not a run key")
	}
	f, err := os.Open(filepath.Join(s.runsDir(), key, transcriptName))
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(s.limits.MaxTranscript)+1))
	if err != nil {
		return "", err
	}
	if len(data) > s.limits.MaxTranscript {
		return run.Tail(string(data), s.limits.MaxTranscript), nil
	}
	return string(data), nil
}

// Delete removes a saved run. Only a run key names a folder; no path moves
// out of the runs folder.
func (s *Store) Delete(key string) error {
	if !safeKey(key) {
		return errors.New("not a run key")
	}
	return os.RemoveAll(filepath.Join(s.runsDir(), key))
}

// Prune keeps the newest MaxRuns runs younger than MaxDays; runs that cannot
// be read stay. It returns the keys removed.
func (s *Store) Prune(now time.Time) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	nowMS := now.UnixMilli()
	oldest := nowMS - int64(s.limits.MaxDays)*dayMS
	var gone []string
	for i, saved := range s.List().Runs {
		if i < s.limits.MaxRuns && saved.Record.StartedMS >= oldest {
			continue
		}
		if s.Delete(saved.Key) == nil {
			gone = append(gone, saved.Key)
		}
	}
	return gone
}

// Recent returns the commands used in this report, newest first, once each.
func (s *Store) Recent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var recent []string
	readJSON(filepath.Join(s.root, recentName), &recent)
	if len(recent) > maxRecent {
		recent = recent[:maxRecent]
	}
	return dedupe(recent)
}

// NoteUsed puts command id first in the recent list.
func (s *Store) NoteUsed(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = lockfile.With(filepath.Join(s.root, "state.lock"), func() error {
		var recent []string
		readJSON(filepath.Join(s.root, recentName), &recent)
		recent = append([]string{id}, dedupe(recent)...)
		recent = dedupe(recent)
		if len(recent) > maxRecent {
			recent = recent[:maxRecent]
		}
		return writeJSON(filepath.Join(s.root, recentName), recent)
	})
}

// Remembered returns the last value for a remember: true parameter.
func (s *Store) Remembered(chain, param string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.remembered()
	return all[chain][param]
}

// Remember keeps values as the last used for chain's parameters.
func (s *Store) Remember(chain string, values [][2]string) {
	if chain == "" || len(values) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = lockfile.With(filepath.Join(s.root, "state.lock"), func() error {
		all := s.remembered()
		if all[chain] == nil {
			all[chain] = map[string]string{}
		}
		for _, kv := range values {
			all[chain][kv[0]] = kv[1]
		}
		return writeJSON(filepath.Join(s.root, rememberedName), all)
	})
}

func (s *Store) remembered() map[string]map[string]string {
	all := map[string]map[string]string{}
	readJSON(filepath.Join(s.root, rememberedName), &all)
	if all == nil {
		all = map[string]map[string]string{}
	}
	return all
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func readJSON(path string, v any) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, v)
}

func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(path, append(data, '\n'), 0o600)
}

// safeKey is a folder name, not a path: no separators, no dot entries.
func safeKey(key string) bool {
	return key != "" && key != "." && key != ".." &&
		!strings.ContainsRune(key, filepath.Separator) && !strings.ContainsRune(key, '/') &&
		!strings.ContainsRune(key, '\\')
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// SignalNumber is the number at the end of a signal description, for
// RUN_EXIT 128+n. A numeric signal, as Go records it, is used as is.
func SignalNumber(signal string) (int, bool) {
	if n, err := strconv.Atoi(signal); err == nil && n > 0 {
		return n, true
	}
	names := map[string]int{
		"hangup": 1, "interrupt": 2, "quit": 3, "illegal instruction": 4,
		"aborted": 6, "bus error": 7, "floating point exception": 8,
		"killed": 9, "segmentation fault": 11, "broken pipe": 13,
		"alarm clock": 14, "terminated": 15,
	}
	n, ok := names[strings.ToLower(signal)]
	return n, ok
}
