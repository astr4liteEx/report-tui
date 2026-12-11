// Report discovery: find report, check its record schema, ask it which report
// the user is in, and list nearby reports when there is none.
package report

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/report-tui/internal/buildinfo"
	"github.com/astr4liteEx/report/sdk"
)

// MinimumVersion is the oldest report the Go TUI works with. The record
// schema, not the version string, decides: a development build's version
// says nothing reliable.
const MinimumVersion = "v0.2.0"

// SchemaVersion is the finding kind's record schema this TUI understands.
const SchemaVersion = 3

// Describe is report-tui's answer to `--describe`, one line of JSON.
type Describe struct {
	Summary  string        `json:"summary"`
	Usage    string        `json:"usage"`
	Version  string        `json:"version"`
	Requires *sdk.Requires `json:"requires,omitzero"`
}

// Requirements says which report output this TUI decodes: the five record
// kinds it reads and the report format, at the versions it knows.
func Requirements() *sdk.Requires {
	rangeOf := func(n int) sdk.Range { return sdk.Range{Min: n, Max: n} }
	return &sdk.Requires{
		SchemaVersions: map[string]sdk.Range{
			"config":   rangeOf(3),
			"finding":  rangeOf(3),
			"page":     rangeOf(3),
			"scope":    rangeOf(3),
			"evidence": rangeOf(3),
		},
		Format: &sdk.Range{Min: 2, Max: 2},
	}
}

// Description is the plugin protocol's one-line answer.
func Description() Describe {
	return Describe{
		Summary:  "Terminal UI for a report: run report, plugins and chains",
		Usage:    "report tui",
		Version:  buildinfo.Version(),
		Requires: Requirements(),
	}
}

// FindOnPath finds an executable named name in a PATH value, skipping empty
// and relative entries as report's plugin lookup does.
func FindOnPath(path, name string) string {
	for _, dir := range filepath.SplitList(path) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		bin := filepath.Join(dir, name)
		if info, err := os.Stat(bin); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return bin
		}
	}
	return ""
}

// Discoverer runs report outside any particular report.
type Discoverer struct {
	Bin       string
	Cwd       string
	ReportDir string // REPORT_REPORT_DIR as the user set it; "" when unset
	Path      string
	Timeout   time.Duration
}

// Resolved is a report the TUI can open.
type Resolved struct {
	Root    string
	Version Version
}

// Failure is a startup message for stderr, with exit code 2.
type Failure struct {
	Text string
	Code int
}

func (f *Failure) Error() string { return f.Text }

func (d Discoverer) env(includeReport bool) []string {
	env := stripEnv(os.Environ(), SelectionVars...)
	env = stripEnv(env, "REPORT_REPORT_DIR", "PATH")
	if includeReport && d.ReportDir != "" {
		env = append(env, "REPORT_REPORT_DIR="+d.ReportDir)
	}
	path := d.Path
	if path == "" {
		path = os.Getenv("PATH")
	}
	env = append(env, "PATH="+path)
	return env
}

func (d Discoverer) call(includeReport bool, args ...string) (sdk.Result, error) {
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = DiscoveryTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	res, err := sdk.Caller{
		Bin: d.Bin, Dir: d.Cwd, Env: d.env(includeReport), ProcessGroup: true,
	}.Call(ctx, nil, args...)
	command := strings.Join(args, " ")
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "context deadline exceeded") {
			return res, &Error{Command: command, TimedOut: true, Err: err}
		}
		return res, &Error{Command: command, Reason: "could not run", Err: err}
	}
	return res, nil
}

// Resolve finds the report the TUI should open. It returns a Failure whose
// Text is ready for stderr when report is missing, too old, or no report can be
// found.
func (d Discoverer) Resolve() (*Resolved, *Failure) {
	if d.Bin == "" {
		return nil, &Failure{Text: "report-tui: report not found on PATH", Code: 2}
	}
	version, err := d.version()
	if err != nil {
		return nil, &Failure{Text: "report-tui: " + err.Error(), Code: 2}
	}
	if version.FindingSchema < SchemaVersion {
		return nil, &Failure{Code: 2, Text: fmt.Sprintf(
			"report-tui: report-tui needs report %s or newer, with record schema %d (found %s, schema %d)",
			MinimumVersion, SchemaVersion, version.Version, version.FindingSchema)}
	}
	root, reason, fail := d.current()
	switch {
	case fail != nil:
		if fail.Code == 1 && d.ReportDir == "" {
			// report ls --current said there is no report; list any below.
			if text := d.listingMessage(); text != "" {
				return nil, &Failure{Text: text, Code: 2}
			}
			return nil, &Failure{Text: noReportMessage(), Code: 2}
		}
		return nil, fail
	case root == "":
		if d.ReportDir != "" {
			return nil, &Failure{Code: 2, Text: "report-tui: REPORT_REPORT_DIR is set, but report says: " + reason}
		}
		if text := d.listingMessage(); text != "" {
			return nil, &Failure{Text: text, Code: 2}
		}
		return nil, &Failure{Text: noReportMessage(), Code: 2}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return &Resolved{Root: abs, Version: version}, nil
}

func (d Discoverer) version() (Version, error) {
	res, err := d.call(false, "version", "--json")
	if err != nil {
		return Version{}, err
	}
	if res.Code != 0 {
		return Version{}, &Error{Command: "version", Code: res.Code, Stderr: res.Stderr}
	}
	for _, rec := range res.Records {
		if rec.Kind != record.KindVersion {
			continue
		}
		var info sdk.VersionInfo
		if err := json.Unmarshal(rec.Raw, &info); err != nil {
			return Version{}, &Error{Command: "version", Reason: "unexpected output", Err: err}
		}
		return versionOf(&info), nil
	}
	return Version{}, &Error{Command: "version", Reason: "unexpected output: no version record"}
}

// current asks report which report it would act on. A nonempty root is the
// report; otherwise reason says why there is none. A non-nil failure is a
// result other than report's normal "no report".
func (d Discoverer) current() (root, reason string, fail *Failure) {
	res, err := d.call(true, "ls", "--current", "--json")
	if err != nil {
		return "", "", &Failure{Text: "report-tui: " + err.Error(), Code: 2}
	}
	if res.Code == 1 {
		return "", strings.TrimSpace(res.Stderr), nil
	}
	if res.Code != 0 {
		return "", "", &Failure{Code: 2, Text: fmt.Sprintf(
			"report-tui: report ls --current exited %d: %s\n(report from before `ls --current` fails this way; it must be %s or newer)",
			res.Code, strings.TrimSpace(res.Stderr), MinimumVersion)}
	}
	var locations []sdk.Location
	var problems []sdk.Problem
	for _, rec := range res.Records {
		switch rec.Kind {
		case "location":
			var loc sdk.Location
			if json.Unmarshal(rec.Raw, &loc) != nil {
				return "", "", &Failure{Code: 2, Text: "report-tui: report ls --current: unexpected output: bad location record"}
			}
			locations = append(locations, loc)
		case record.KindProblem:
			var p sdk.Problem
			if json.Unmarshal(rec.Raw, &p) == nil {
				problems = append(problems, p)
			}
		}
	}
	if len(locations) == 0 {
		return "", "", &Failure{Code: 2, Text: "report-tui: report ls --current: unexpected output: no location record"}
	}
	loc := locations[0]
	if loc.Format == nil && loc.Findings == nil {
		if len(problems) > 0 {
			return "", problems[0].Message, nil
		}
		return "", fmt.Sprintf("%s is not a report", loc.Path), nil
	}
	return loc.Path, "", nil
}

// listingMessage lists up to ten reports below the working folder, as report
// finds them. It is empty when the listing fails or finds none.
func (d Discoverer) listingMessage() string {
	res, err := d.call(false, "ls", "--json")
	if err != nil || res.Code != 0 {
		return ""
	}
	var locations []sdk.Location
	for _, rec := range res.Records {
		if rec.Kind != "location" {
			continue
		}
		var loc sdk.Location
		if json.Unmarshal(rec.Raw, &loc) == nil {
			locations = append(locations, loc)
		}
	}
	if len(locations) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("report-tui: no report here. Reports under this folder:\n")
	shown := min(len(locations), 10)
	for _, loc := range locations[:shown] {
		line := "  " + loc.Path
		switch {
		case loc.Format == nil || loc.Findings == nil:
			line += "  report.yaml doesn't parse"
		default:
			line += fmt.Sprintf("  %d findings", *loc.Findings)
		}
		b.WriteString(line + "\n")
	}
	if len(locations) > shown {
		fmt.Fprintf(&b, "  … and %d more (report ls lists them all)\n", len(locations)-shown)
	}
	b.WriteString("set REPORT_REPORT_DIR to open one of them.\n")
	return b.String()
}

func noReportMessage() string {
	return "report-tui: no report: run inside a report (one holding report.yaml), " +
		"or create one with `report new <dir>` (`--like <report>` to copy one's setup)"
}
