// Checker plugins: `c` runs plugins whose --describe declares the checker
// role, joins their problems with report validate's, and keeps stale results
// visible rather than silently dropping them.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/report-tui/internal/report"
)

type checkerProblem struct {
	Problem report.Problem
	Checker string
	Size    int64
	ModTime int64
	Exists  bool
	Failed  bool
}

type checkerResult struct {
	Name   string
	Result report.CheckerResult
}

// checkerPlugins are the installed plugins with the checker role, except
// validate, which is report's own and runs on v.
func (a *App) checkerPlugins() []record.Command {
	if a.commands == nil || !a.commands.Ready || a.commands.Failed {
		return nil
	}
	var out []record.Command
	for _, p := range a.commands.Plugins {
		if p.Name == "validate" || p.Incompatible {
			continue
		}
		for _, role := range p.Roles {
			if role == record.RoleChecker {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// checkersSettingProblem names a checkers: entry that is not a checker
// plugin, or "".
func (a *App) checkersSettingProblem() string {
	if !a.Config.CheckersSet {
		return ""
	}
	plugins := a.checkerPlugins()
	var bad []string
	for _, name := range a.Config.Checkers {
		found := false
		for _, p := range plugins {
			if p.Name == name {
				found = true
				break
			}
		}
		if !found {
			bad = append(bad, fmt.Sprintf("checkers: %s isn't a checker plugin", name))
		}
	}
	return strings.Join(bad, "; ")
}

// warnCheckers says once per setting that a checkers: name is not a checker.
func (a *App) warnCheckers() {
	msg := a.checkersSettingProblem()
	if msg == "" || msg == a.CheckerWarned {
		return
	}
	a.CheckerWarned = msg
	a.pushToast(msg)
}

// activeCheckers is the checker plugins to run, narrowed by checkers:.
func (a *App) activeCheckers() []record.Command {
	all := a.checkerPlugins()
	if !a.Config.CheckersSet {
		return all
	}
	var out []record.Command
	for _, want := range a.Config.Checkers {
		for _, p := range all {
			if p.Name == want {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// runCheckers starts every active checker in the background. They never run
// as runs, so they cannot take the keys or change the report.
func (a *App) runCheckers() {
	if a.checking > 0 {
		a.toast = "checkers are still running"
		return
	}
	if a.commands == nil || !a.commands.Ready {
		a.toast = "report's plugins are still loading; try again in a moment"
		return
	}
	if a.commands.Failed {
		a.toast = "could not list report's plugins: " + a.commands.Error
		return
	}
	a.warnCheckers()
	checkers := a.activeCheckers()
	if len(checkers) == 0 {
		if len(a.checkerPlugins()) == 0 {
			a.toast = "no checker plugins: a plugin becomes one with roles: [checker] in its --describe"
		}
		a.dropInactiveCheckers(nil)
		return
	}
	if a.Client == nil {
		a.toast = "checkers need a report"
		return
	}
	a.dropInactiveCheckers(checkers)
	timeout := a.CheckerTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	a.checkerCh = make(chan checkerResult, len(checkers))
	a.checking = len(checkers)
	for _, p := range checkers {
		name := p.Name
		client := a.Client
		go func() {
			a.checkerCh <- checkerResult{Name: name, Result: client.Checker(name, timeout)}
		}()
	}
}

// dropInactiveCheckers forgets the results of checkers left out of the set;
// active ones keep theirs until their own result arrives.
func (a *App) dropInactiveCheckers(active []record.Command) {
	keep := map[string]bool{}
	for _, p := range active {
		keep[p.Name] = true
	}
	if active == nil && !a.Config.CheckersSet {
		keep = nil
	}
	var kept []checkerProblem
	for _, cp := range a.checkerProblems {
		if active == nil {
			if a.Config.CheckersSet {
				continue
			}
			kept = append(kept, cp)
			continue
		}
		if keep[cp.Checker] {
			kept = append(kept, cp)
		}
	}
	a.checkerProblems = kept
	a.mergeProblems()
}

// pollCheckers takes finished checker runs.
func (a *App) pollCheckers() bool {
	if a.checkerCh == nil || a.checking <= 0 {
		return false
	}
	changed := false
	for {
		select {
		case res := <-a.checkerCh:
			a.checking--
			a.applyChecker(res)
			changed = true
			if a.checking == 0 {
				a.checkerCh = nil
				a.mergeProblems()
			}
		default:
			return changed
		}
	}
}

func (a *App) applyChecker(res checkerResult) {
	name := res.Name
	if res.Result.Err != nil {
		first := firstLine(res.Result.Stderr)
		switch {
		case res.Result.TimedOut:
			a.pushNotice(name+" took too long and was stopped", true)
		case first != "":
			a.pushNotice(name+" failed: "+first, true)
		case res.Result.Code >= 2:
			a.pushNotice(fmt.Sprintf("%s failed: exit %d", name, res.Result.Code), true)
		default:
			a.pushNotice(name+" failed: "+res.Result.Err.Error(), true)
		}
		for i := range a.checkerProblems {
			if a.checkerProblems[i].Checker == name {
				a.checkerProblems[i].Failed = true
			}
		}
		return
	}
	var kept []checkerProblem
	for _, cp := range a.checkerProblems {
		if cp.Checker != name {
			kept = append(kept, cp)
		}
	}
	a.checkerProblems = kept
	for _, p := range res.Result.Problems {
		p.Rule = checkerRule(name, p.Rule)
		cp := checkerProblem{Problem: p, Checker: name}
		cp.stat(a.Root)
		a.checkerProblems = append(a.checkerProblems, cp)
	}
	if res.Result.Skipped > 0 {
		a.pushNotice(fmt.Sprintf("%s: skipped %d %s that weren't records",
			name, res.Result.Skipped, plural(res.Result.Skipped, "line")), false)
	}
}

// checkerRule names a checker's rule after it once.
func checkerRule(name, rule string) string {
	if rule == name || strings.HasPrefix(rule, name+"/") {
		return rule
	}
	return name + "/" + rule
}

func (cp *checkerProblem) stat(root string) {
	path := cp.Problem.Path
	if path == "" {
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	st, err := os.Stat(path)
	if err != nil {
		cp.Exists = false
		return
	}
	cp.Exists, cp.Size, cp.ModTime = true, st.Size(), st.ModTime().UnixNano()
}

// mergeProblems puts validate's problems first and checker problems after
// them once, then works out which checker results are stale.
func (a *App) mergeProblems() {
	if a.Report == nil {
		return
	}
	problems := append([]report.Problem(nil), a.baseProblems...)
	for _, cp := range a.checkerProblems {
		p := cp.Problem
		switch {
		case cp.Failed:
			p.Stale = fmt.Sprintf("%s failed at the last check", cp.Checker)
		case p.Path == "":
			p.Stale = ""
		default:
			path := p.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(a.Root, filepath.FromSlash(path))
			}
			st, err := os.Stat(path)
			switch {
			case err != nil:
				p.Stale = fmt.Sprintf("the file is gone since %s", cp.Checker)
			case !cp.Exists:
				p.Stale = fmt.Sprintf("the file is gone since %s", cp.Checker)
			case st.Size() != cp.Size || st.ModTime().UnixNano() != cp.ModTime:
				p.Stale = fmt.Sprintf("the file changed since %s", cp.Checker)
			default:
				p.Stale = ""
			}
		}
		duplicate := false
		for _, old := range problems {
			if old.Same(p) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			problems = append(problems, p)
		}
	}
	a.Report.Problems = problems
	a.clampSelections()
}

// CheckerCounts is the active checker runs, for tests and the footer.
func (a *App) CheckerCounts() (running, problems int) {
	return a.checking, len(a.checkerProblems)
}

func firstLine(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if at := strings.IndexByte(text, '\n'); at >= 0 {
		text = text[:at]
	}
	return strings.TrimSpace(text)
}
