// Package report reads one report through report itself. Every record comes
// from a report command's JSON Lines output; the TUI never reads report files to
// learn what is in a report.
package report

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/report/sdk"
)

// ClientTimeout bounds one of the TUI's own report commands. report validate reads
// the whole report, so it is generous; a hung report still cannot freeze the TUI
// forever.
const ClientTimeout = 30 * time.Second

// DiscoveryTimeout bounds report discovery and the version check.
const DiscoveryTimeout = 10 * time.Second

// SelectionVars are the variables report-tui sets for its own views. They are
// removed from every child's environment before the current selection is set.
var SelectionVars = []string{
	"REPORT_FINDING_ID", "REPORT_FINDING_FILE", "REPORT_FINDING_LINE", "REPORT_FINDING_REV",
	"REPORT_PROBLEM_FILE", "REPORT_PROBLEM_LINE",
	"REPORT_PAGE_ID", "REPORT_PAGE_FILE", "REPORT_PAGE_LINE", "REPORT_PAGE_REV",
	"REPORT_SCOPE_ID", "REPORT_SCOPE_REV", "REPORT_EVIDENCE_FILE",
}

// Error says why one report command could not be used. Its text is what the TUI
// shows; Code is the exit status report gave, when it ran.
type Error struct {
	Command  string
	Code     int
	Stderr   string
	TimedOut bool
	Canceled bool
	Reason   string
	Err      error
}

func (e *Error) Error() string {
	switch {
	case e.Canceled:
		return fmt.Sprintf("report %s was stopped", e.Command)
	case e.TimedOut:
		return fmt.Sprintf("report %s took too long and was stopped", e.Command)
	case e.Err != nil && e.Reason != "":
		return fmt.Sprintf("report %s: %s: %v", e.Command, e.Reason, e.Err)
	case e.Err != nil:
		return fmt.Sprintf("report %s: %v", e.Command, e.Err)
	case e.Reason != "":
		return fmt.Sprintf("report %s: %s", e.Command, e.Reason)
	case e.Code != 0:
		return fmt.Sprintf("report %s exited %d: %s", e.Command, e.Code, strings.TrimSpace(e.Stderr))
	default:
		return fmt.Sprintf("report %s: unexpected output", e.Command)
	}
}

func (e *Error) Unwrap() error { return e.Err }

// Client runs report commands in one report.
type Client struct {
	Bin     string
	Root    string
	Timeout time.Duration
	Path    string
}

// NewClient returns a client for bin and root. The PATH report gets puts this
// report's folder first, then the current process's PATH.
func NewClient(bin, root string) *Client {
	c := &Client{Bin: bin, Root: root, Timeout: ClientTimeout}
	c.Path = PathWith(bin, os.Getenv("PATH"))
	return c
}

// PathWith puts bin's folder first in a PATH value.
func PathWith(bin, base string) string {
	if bin == "" {
		return base
	}
	dir := filepath.Dir(bin)
	if base == "" {
		return dir
	}
	return dir + string(os.PathListSeparator) + base
}

// env is the environment for report: the report folder and PATH are set, and
// stale selection variables are removed.
func (c *Client) env(includeReport bool) []string {
	env := stripEnv(os.Environ(), SelectionVars...)
	env = stripEnv(env, "REPORT_REPORT_DIR", "PATH")
	if includeReport {
		env = append(env, "REPORT_REPORT_DIR="+c.Root)
	}
	path := c.Path
	if path == "" {
		path = os.Getenv("PATH")
	}
	env = append(env, "PATH="+path)
	return env
}

func stripEnv(env []string, names ...string) []string {
	drop := make(map[string]bool, len(names))
	for _, n := range names {
		drop[n] = true
	}
	out := env[:0]
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !drop[name] {
			out = append(out, kv)
		}
	}
	return out
}

func ctxTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = ClientTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

// call runs report with args. Exit 0 and 1 are results; anything else is an
// error. Exit 3 means a file changed while report read or wrote and nothing was
// written, so the command is safe to ask once more.
func (c *Client) call(includeReport bool, args ...string) (sdk.Result, error) {
	return c.callCtx(context.Background(), includeReport, args...)
}

func (c *Client) callCtx(parent context.Context, includeReport bool, args ...string) (sdk.Result, error) {
	res, err := c.callOnceCtx(parent, includeReport, args...)
	if err == nil && res.Code == 3 {
		res, err = c.callOnceCtx(parent, includeReport, args...)
	}
	if err != nil {
		return res, err
	}
	if res.Code != 0 && res.Code != 1 {
		return res, &Error{Command: strings.Join(args, " "), Code: res.Code, Stderr: res.Stderr}
	}
	return res, nil
}

func (c *Client) callOnceCtx(parent context.Context, includeReport bool, args ...string) (sdk.Result, error) {
	ctx, cancel := ctxTimeout(parent, c.Timeout)
	defer cancel()
	res, err := sdk.Caller{
		Bin: c.Bin, Dir: c.Root, Env: c.env(includeReport), ProcessGroup: true,
	}.Call(ctx, nil, args...)
	command := strings.Join(args, " ")
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "context deadline exceeded") {
			stopped := &Error{Command: command, Err: err}
			if errors.Is(ctx.Err(), context.Canceled) {
				stopped.Canceled = true
			} else {
				stopped.TimedOut = true
			}
			return res, stopped
		}
		return res, &Error{Command: command, Reason: "could not run", Err: err}
	}
	return res, nil
}

// get reads the records of kind from report <args>, along with any problem
// records in the same stream.
func (c *Client) get(args []string, kind string) ([]sdk.Rec, []sdk.Problem, error) {
	return c.getCtx(context.Background(), args, kind)
}

func (c *Client) getCtx(ctx context.Context, args []string, kind string) ([]sdk.Rec, []sdk.Problem, error) {
	res, err := c.callCtx(ctx, true, append(append([]string(nil), args...), "--json")...)
	if err != nil {
		return nil, nil, err
	}
	var problems []sdk.Problem
	for _, rec := range res.Records {
		if rec.Kind != record.KindProblem {
			continue
		}
		var p sdk.Problem
		if json.Unmarshal(rec.Raw, &p) == nil {
			problems = append(problems, p)
		}
	}
	return res.Records, problems, nil
}

func decodeKind[T any](records []sdk.Rec, kind string) []T {
	var out []T
	for _, rec := range records {
		if rec.Kind != kind {
			continue
		}
		var v T
		if json.Unmarshal(rec.Raw, &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// Version is the part of a version record the TUI decides compatibility
// from. FindingSchema is the finding kind's output version: report's own
// schema_version for an older report, else the per-kind version added in Q8.
type Version struct {
	Version       string
	FindingSchema int
	RecordSchema  int
	Schemas       map[string]int
}

func versionOf(info *sdk.VersionInfo) Version {
	v := Version{Version: info.Version, RecordSchema: info.SchemaVersion, Schemas: info.SchemaVersions}
	if n, ok := info.SchemaVersions["finding"]; ok {
		v.FindingSchema = n
	} else {
		v.FindingSchema = info.SchemaVersion
	}
	return v
}

// Version asks report for its version outside any report. REPORT_REPORT_DIR must
// not be set: an old report would otherwise refuse the question.
func (c *Client) Version() (Version, error) {
	return c.VersionContext(context.Background())
}

func (c *Client) VersionContext(ctx context.Context) (Version, error) {
	res, err := c.callCtx(ctx, false, "version", "--json")
	if err != nil {
		return Version{}, err
	}
	for _, rec := range res.Records {
		if rec.Kind != record.KindVersion {
			continue
		}
		var info sdk.VersionInfo
		if json.Unmarshal(rec.Raw, &info) != nil {
			return Version{}, &Error{Command: "version", Reason: "unexpected output: bad version record"}
		}
		return versionOf(&info), nil
	}
	return Version{}, &Error{Command: "version", Reason: "unexpected output: no version record"}
}

// Commands is report's built-in commands and the plugins it found.
type Commands struct {
	Builtins []record.Command
	Plugins  []record.Command
}

// Commands asks `report help --json`; a shadowed plugin is left out. This is
// slow when plugins answer --describe, so callers run it in the background.
func (c *Client) Commands() (Commands, error) {
	res, err := c.call(true, "help", "--json")
	if err != nil {
		return Commands{}, err
	}
	var out Commands
	for _, rec := range res.Records {
		if rec.Kind != record.KindCommand {
			continue
		}
		var cmd record.Command
		if json.Unmarshal(rec.Raw, &cmd) != nil {
			continue
		}
		if cmd.Source == record.SourceBuiltin {
			out.Builtins = append(out.Builtins, cmd)
		} else if !cmd.Shadowed {
			out.Plugins = append(out.Plugins, cmd)
		}
	}
	return out, nil
}

// Config asks for report.yaml as report reads it, with where its keys are.
func (c *Client) Config() (*sdk.Config, error) {
	records, problems, err := c.get([]string{"config", "get", "--lines"}, "config")
	if err != nil {
		return nil, err
	}
	configs := decodeKind[sdk.Config](records, "config")
	if len(configs) == 0 {
		why := "no config record"
		if len(problems) > 0 {
			why = problems[0].Message
		}
		return nil, &Error{Command: "config get", Reason: why}
	}
	return &configs[0], nil
}

// StartPluginSettings writes an empty x-<name> section through
// `report config set --if-rev`, so the editor has somewhere to land.
func (c *Client) StartPluginSettings(name, rev string) error {
	res, err := c.call(true, "config", "set", "--json", "--if-rev", rev, "x-"+name, "{}")
	if err != nil {
		return err
	}
	if res.Code == 0 {
		return nil
	}
	for _, rec := range res.Records {
		if rec.Kind != record.KindProblem {
			continue
		}
		var p sdk.Problem
		if json.Unmarshal(rec.Raw, &p) == nil && p.Level == record.Error {
			return &Error{Command: "config set", Reason: p.Message}
		}
	}
	return &Error{Command: "config set", Code: res.Code, Stderr: res.Stderr}
}

// Problem is one validation problem shown in Problems.
type Problem struct {
	Path    string
	Line    int
	Rule    string
	Level   string
	Message string
	Stale   string

	Column int
	Rev    string
}

func problemOf(p sdk.Problem) Problem {
	return Problem{
		Path: p.Path, Line: p.Line, Rule: p.Rule, Level: string(p.Level),
		Message: p.Message, Column: p.Column, Rev: p.Rev,
	}
}

func (p Problem) IsError() bool { return p.Level == string(record.Error) }

// Same reports whether two problems are the same rule at the same place.
func (p Problem) Same(q Problem) bool {
	return p.Path == q.Path && p.Line == q.Line && p.Rule == q.Rule && p.Level == q.Level && p.Message == q.Message
}

// CheckerResult is one checker plugin's run: its problems, skipped lines and
// why it failed, if it did.
type CheckerResult struct {
	Problems []Problem
	Stderr   string
	Code     int
	Skipped  int
	TimedOut bool
	Err      error
}

// Checker runs the checker plugin name as `report <name>` with no selection. A
// line on stdout that is not a problem record is counted and left out. Exit
// 0 and 1 are results; 2 and above, a missing binary or the deadline are
// errors. It never writes to the report.
func (c *Client) Checker(name string, timeout time.Duration) CheckerResult {
	var out CheckerResult
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Bin, name)
	cmd.Dir = c.Root
	cmd.Env = c.env(true)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err := cmd.Start(); err != nil {
		out.Err = &Error{Command: name, Reason: "could not run", Err: err}
		return out
	}
	err := cmd.Wait()
	out.Stderr = stderr.String()
	out.Code = cmd.ProcessState.ExitCode()
	if ctx.Err() != nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out.TimedOut = true
		out.Err = &Error{Command: name, TimedOut: true}
		return out
	}
	for _, line := range strings.Split(strings.ReplaceAll(stdout.String(), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var head struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal([]byte(line), &head) != nil || head.Kind != record.KindProblem {
			out.Skipped++
			continue
		}
		var p sdk.Problem
		if json.Unmarshal([]byte(line), &p) != nil {
			out.Skipped++
			continue
		}
		out.Problems = append(out.Problems, problemOf(p))
	}
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			out.Err = &Error{Command: name, Reason: "could not run", Err: err}
			return out
		}
	}
	if out.Code >= 2 {
		out.Err = &Error{Command: name, Code: out.Code, Stderr: out.Stderr}
	}
	return out
}

// Part names one read in a snapshot.
type Part string

const (
	PartConfig   Part = "config"
	PartFindings Part = "findings"
	PartPages    Part = "pages"
	PartScope    Part = "scope"
	PartEvidence Part = "evidence"
	PartProblems Part = "problems"
	PartVersion  Part = "version"
)

// Parts is every read a snapshot makes, in the order it makes them.
var Parts = []Part{PartConfig, PartFindings, PartPages, PartScope, PartEvidence, PartProblems, PartVersion}

// Snapshot is the report as report read it in one refresh.
type Snapshot struct {
	Version  *Version
	Config   *sdk.Config
	Findings []sdk.Finding
	Pages    []sdk.Page
	Scope    []sdk.ScopeRow
	Evidence []sdk.Evidence
	Problems []Problem
	// Failed names each part that could not be read, by its message. The
	// other parts still hold what was read.
	Failed map[Part]string
	Errors []string
}

// Snapshot reads the whole report: its config, findings, pages, scope rows,
// evidence and validation problems. What cannot be read is kept in Failed
// and Errors and does not stop the rest.
func (c *Client) Snapshot() Snapshot {
	return c.SnapshotContext(context.Background())
}

// SnapshotContext is Snapshot with a context: cancelling it stops the report
// processes it started. A refresh passes its own context so a newer refresh
// can cancel an older one.
func (c *Client) SnapshotContext(ctx context.Context) Snapshot {
	if s, ok := c.snapshotBatch(ctx); ok {
		return c.withVersion(ctx, s)
	}
	if ctx.Err() != nil {
		var s Snapshot
		fail := func(part Part, err error) {
			if s.Failed == nil {
				s.Failed = map[Part]string{}
			}
			s.Failed[part] = err.Error()
			s.Errors = append(s.Errors, err.Error())
		}
		fail(PartConfig, &Error{Command: "validate --records", Canceled: true, Err: ctx.Err()})
		return s
	}
	return c.snapshotSeven(ctx)
}

// snapshotBatch reads the whole report through validate --records, the
// existing one-read batch. It returns false when report printed no config
// record, which keeps the per-part path (and older reports) unchanged.
func (c *Client) snapshotBatch(ctx context.Context) (Snapshot, bool) {
	res, err := c.callCtx(ctx, true, "validate", "--records", "--json")
	if err != nil {
		return Snapshot{}, false
	}
	var s Snapshot
	configs := decodeKind[sdk.Config](res.Records, "config")
	if len(configs) == 0 {
		return Snapshot{}, false
	}
	s.Config = &configs[0]
	s.Findings = decodeKind[sdk.Finding](res.Records, "finding")
	s.Pages = decodeKind[sdk.Page](res.Records, "page")
	s.Scope = decodeKind[sdk.ScopeRow](res.Records, "scope")
	s.Evidence = decodeKind[sdk.Evidence](res.Records, "evidence")
	for _, rec := range res.Records {
		if rec.Kind != record.KindProblem {
			continue
		}
		var p sdk.Problem
		if json.Unmarshal(rec.Raw, &p) == nil {
			problem := problemOf(p)
			if !containsProblem(s.Problems, problem) {
				s.Problems = append(s.Problems, problem)
			}
		}
	}
	return s, true
}

// withVersion adds the version read every snapshot still needs. The batch
// does not print it; version runs outside the report folder.
func (c *Client) withVersion(ctx context.Context, s Snapshot) Snapshot {
	v, err := c.VersionContext(ctx)
	if err != nil {
		if s.Failed == nil {
			s.Failed = map[Part]string{}
		}
		s.Failed[PartVersion] = err.Error()
		s.Errors = append(s.Errors, err.Error())
		return s
	}
	s.Version = &v
	return s
}

// snapshotSeven is the seven-call read path: one report process per part,
// kept as the fallback when the batch is unavailable.
func (c *Client) snapshotSeven(ctx context.Context) Snapshot {
	var s Snapshot
	var getProblems []sdk.Problem
	fail := func(part Part, err error) {
		if s.Failed == nil {
			s.Failed = map[Part]string{}
		}
		s.Failed[part] = err.Error()
		s.Errors = append(s.Errors, err.Error())
	}
	read := func(part Part, args []string, kind string, dst any) {
		records, problems, err := c.getCtx(ctx, args, kind)
		if err != nil {
			fail(part, err)
			return
		}
		getProblems = append(getProblems, problems...)
		switch d := dst.(type) {
		case *sdk.Config:
			if v := decodeKind[sdk.Config](records, kind); len(v) > 0 {
				*d = v[0]
			}
		case *[]sdk.Finding:
			*d = decodeKind[sdk.Finding](records, kind)
		case *[]sdk.Page:
			*d = decodeKind[sdk.Page](records, kind)
		case *[]sdk.ScopeRow:
			*d = decodeKind[sdk.ScopeRow](records, kind)
		case *[]sdk.Evidence:
			*d = decodeKind[sdk.Evidence](records, kind)
		}
	}
	var config sdk.Config
	read(PartConfig, []string{"config", "get", "--lines"}, "config", &config)
	if config.Kind != "" {
		s.Config = &config
	} else if _, failed := s.Failed[PartConfig]; !failed {
		fail(PartConfig, &Error{Command: "config get", Reason: "no config record"})
	}
	read(PartFindings, []string{"finding", "get", "--lines"}, "finding", &s.Findings)
	read(PartPages, []string{"page", "get", "--lines"}, "page", &s.Pages)
	read(PartScope, []string{"scope", "get", "--lines"}, "scope", &s.Scope)
	read(PartEvidence, []string{"evidence", "get", "--orphans"}, "evidence", &s.Evidence)

	res, err := c.callCtx(ctx, true, "validate", "--json")
	if err != nil {
		fail(PartProblems, err)
	} else {
		for _, rec := range res.Records {
			if rec.Kind != record.KindProblem {
				continue
			}
			var p sdk.Problem
			if json.Unmarshal(rec.Raw, &p) == nil {
				s.Problems = append(s.Problems, problemOf(p))
			}
		}
	}
	for _, p := range getProblems {
		problem := problemOf(p)
		if !containsProblem(s.Problems, problem) {
			s.Problems = append(s.Problems, problem)
		}
	}
	if v, err := c.VersionContext(ctx); err == nil {
		s.Version = &v
	} else {
		fail(PartVersion, err)
	}
	return s
}

func containsProblem(problems []Problem, p Problem) bool {
	for _, q := range problems {
		if q.Same(p) {
			return true
		}
	}
	return false
}
