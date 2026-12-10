package ui

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestScopeListsRowsColumnsThenMissingIDs(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Scope[0].Extra = map[string]jsontext.Value{"env": jsontext.Value(`"prod"`)}
	typeKey(f.app, '3', "3")
	out := screen(f.app)
	row := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "S-12") && strings.Contains(line, "10.0.0.5") {
			row = line
		}
	}
	if !strings.Contains(row, "443") || !strings.Contains(row, "prod") {
		t.Fatalf("scope row lacks columns: %q\n%s", row, out)
	}
	ghost := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "✘ S-99") {
			ghost = line
		}
	}
	if !strings.Contains(ghost, "not a scope row") || !strings.Contains(ghost, "F-002") {
		t.Fatalf("missing ID row = %q\n%s", ghost, out)
	}
	if strings.Index(out, "S-20") > strings.Index(out, "S-99") {
		t.Fatalf("missing IDs are not after the rows:\n%s", out)
	}
	if !strings.Contains(out, "3 rows · 1 missing") {
		t.Fatalf("scope counts missing:\n%s", out)
	}
	if strings.Contains(out, "╭─ Findings") || !strings.Contains(out, "╭─ Runs") {
		t.Fatalf("Scope view panels wrong:\n%s", out)
	}
}

func TestScopePreviewShowsTheRowAndItsFindings(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	first := screen(f.app)
	if !strings.Contains(first, "Findings on it") || !strings.Contains(first, "F-003") {
		t.Fatalf("first scope preview missing:\n%s", first)
	}
	typeKey(f.app, 'j', "j")
	second := screen(f.app)
	if !strings.Contains(second, "F-003") || !strings.Contains(second, "F-001") {
		t.Fatalf("second scope preview missing both findings:\n%s", second)
	}
	if !strings.Contains(second, "8443") || !strings.Contains(second, "on :8443/tcp") {
		t.Fatalf("target place missing:\n%s", second)
	}
}

func TestMissingScopeIDPreviewNamesTheFindings(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	typeKey(f.app, 'G', "G")
	out := screen(f.app)
	if !strings.Contains(out, "S-99 isn't a scope row") || !strings.Contains(out, "F-002") {
		t.Fatalf("missing preview:\n%s", out)
	}
}

func TestScopeVariablesOnlyAfterTheViewAndOnlyForARealRow(t *testing.T) {
	f := newFixture(t)
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if strings.Contains(env, "REPORT_SCOPE_ID") {
		t.Fatalf("scope variables before the view: %s", env)
	}
	typeKey(f.app, '3', "3")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_SCOPE_ID=S-12") || !strings.Contains(env, "REPORT_SCOPE_REV=srev12") {
		t.Fatalf("first scope env: %s", env)
	}
	typeKey(f.app, 'j', "j")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_SCOPE_ID=S-14") {
		t.Fatalf("second scope env: %s", env)
	}
	typeKey(f.app, 'G', "G")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if strings.Contains(env, "REPORT_SCOPE_ID") || strings.Contains(env, "REPORT_SCOPE_REV") {
		t.Fatalf("a missing ID set scope variables: %s", env)
	}
}

func TestEnterExpandsTheScopeRow(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '3', "3")
	sendKey(f.app, tea.KeyEnter)
	out := screen(f.app)
	if !strings.Contains(out, "Findings on it") || strings.Contains(out, "╭─ Scope") {
		t.Fatalf("scope row did not expand:\n%s", out)
	}
	sendKey(f.app, tea.KeyEsc)
	if !strings.Contains(screen(f.app), "╭─ Scope") {
		t.Fatalf("esc did not return to the Scope view:\n%s", screen(f.app))
	}
}

func TestScopeGolden(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Scope[0].Extra = map[string]jsontext.Value{"env": jsontext.Value(`"prod"`)}
	typeKey(f.app, '3', "3")
	f.app.Root = "/report"
	golden(t, "scope", screen(f.app))
}
