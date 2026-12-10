package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
)

func TestFindingsViewShowsHeaderPanelsProblemsAndPreview(t *testing.T) {
	f := newFixture(t)
	out := screen(f.app)

	for _, want := range []string{
		"1 Findings  2 Pages  3 Scope  4 Evidence",
		"╭─ Findings", "╭─ Problems", "╭─ Runs",
		"F-003", "SQL injection in login",
		"● critical", "1 critical", "1 high", "1 low",
		"1 error", "1 warning",
		"✘ error", "findings/tls-weak.md:5",
		"The user parameter of /login",
		"targets S-12, S-14",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("screen lacks %q:\n%s", want, out)
		}
	}
}

func TestFindingsSortBySeverityAndSelectionFollows(t *testing.T) {
	f := newFixture(t)
	out := screen(f.app)
	pos := func(s string) int { return strings.Index(out, s) }
	if !(pos("F-003") < pos("F-002") && pos("F-002") < pos("F-001")) {
		t.Fatalf("findings are not most severe first:\n%s", out)
	}

	typeKey(f.app, 'j', "j")
	out = screen(f.app)
	if !strings.Contains(out, "TLS 1.0 is still enabled.") || strings.Contains(out, "The user parameter of /login") {
		t.Fatalf("preview did not follow j:\n%s", out)
	}
	typeKey(f.app, 'G', "G")
	if !strings.Contains(screen(f.app), "The q parameter is reflected unescaped.") {
		t.Fatalf("G did not go to the last finding:\n%s", screen(f.app))
	}
	typeKey(f.app, 'k', "k")
	typeKey(f.app, 'g', "g")
	if !strings.Contains(screen(f.app), "The user parameter of /login") {
		t.Fatalf("g did not go to the top:\n%s", screen(f.app))
	}
}

func TestProblemsFocusShowsProblemAndFooterHintsFollow(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyTab)
	out := screen(f.app)
	if !strings.Contains(out, "S-99 is not in scope.csv") || !strings.Contains(out, "findings/tls-weak.md:5") {
		t.Fatalf("problem preview missing:\n%s", out)
	}
	if last := lastLine(out); !strings.Contains(last, "j/k move") || !strings.Contains(last, "validate") {
		t.Fatalf("Problems footer = %q", last)
	}
	if f.app.Focus() != tui.PanelProblems || f.app.lastList != tui.PanelProblems {
		t.Fatalf("focus = %s, last list = %s", f.app.Focus(), f.app.lastList)
	}
}

func TestShiftTabFromFindingsFocusesRunsAndItsFooter(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyTab)
	sendKey(f.app, tea.KeyTab)
	if f.app.Focus() != tui.PanelRuns {
		t.Fatalf("focus = %s", f.app.Focus())
	}
	out := screen(f.app)
	if last := lastLine(out); !strings.Contains(last, "f takeover") {
		t.Fatalf("Runs footer = %q:\n%s", last, out)
	}
}

func TestEachViewRemembersItsFocusedPanel(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyTab) // Problems
	typeKey(f.app, '3', "3")
	typeKey(f.app, '1', "1")
	if f.app.Current() != ViewFindings || f.app.Focus() != tui.PanelProblems {
		t.Fatalf("view/focus = %s/%s", f.app.Current(), f.app.Focus())
	}
	if !strings.Contains(screen(f.app), "S-99 is not in scope.csv") {
		t.Fatalf("Problems preview not shown after returning:\n%s", screen(f.app))
	}
}

func TestViewKeysSwitchAndRepressFocusesTheMainPanel(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	if f.app.Current() != ViewPages || !strings.Contains(screen(f.app), "╭─ Pages") {
		t.Fatalf("2 did not show Pages:\n%s", screen(f.app))
	}
	typeKey(f.app, '3', "3")
	if f.app.Current() != ViewScope || !strings.Contains(screen(f.app), "╭─ Scope") || strings.Contains(screen(f.app), "╭─ Findings") {
		t.Fatalf("3 did not show Scope:\n%s", screen(f.app))
	}
	typeKey(f.app, '4', "4")
	if f.app.Current() != ViewEvidence || !strings.Contains(screen(f.app), "╭─ Evidence") {
		t.Fatalf("4 did not show Evidence:\n%s", screen(f.app))
	}
	typeKey(f.app, '4', "4")
	if f.app.Focus() != tui.PanelEvidence {
		t.Fatalf("pressing 4 again did not focus its main panel: %s", f.app.Focus())
	}
	typeKey(f.app, '1', "1")
	if f.app.Current() != ViewFindings {
		t.Fatalf("1 did not return to Findings")
	}
}

func TestEnterExpandsAPreviewAndEscLeavesIt(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyEnter)
	out := screen(f.app)
	if !f.app.expanded || strings.Contains(out, "╭─ Findings") {
		t.Fatalf("enter did not expand:\n%s", out)
	}
	if !strings.Contains(out, "SQL injection in login") || !strings.Contains(out, "## Description") {
		t.Fatalf("expanded preview lacks content:\n%s", out)
	}
	sendKey(f.app, tea.KeyEsc)
	if f.app.expanded || !strings.Contains(screen(f.app), "╭─ Findings") {
		t.Fatalf("esc did not leave the preview:\n%s", screen(f.app))
	}
}

func TestEnterOnAnEmptyPanelExpandsNothing(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Findings = nil
	typeKey(f.app, '1', "1")
	sendKey(f.app, tea.KeyEnter)
	if f.app.expanded {
		t.Fatal("an empty panel expanded")
	}
	if !strings.Contains(screen(f.app), "No findings yet.") {
		t.Fatalf("empty message missing:\n%s", screen(f.app))
	}
}

func TestSelectionVariablesAreTheSelectedKindOnly(t *testing.T) {
	f := newFixture(t)
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_FINDING_ID=F-003") || !strings.Contains(env, "REPORT_FINDING_REV=rev3") ||
		!strings.Contains(env, "REPORT_FINDING_FILE=") || !strings.Contains(env, "REPORT_FINDING_LINE=1") {
		t.Fatalf("finding env = %q", env)
	}
	if strings.Contains(env, "REPORT_PROBLEM_FILE") || strings.Contains(env, "REPORT_PAGE_ID") || strings.Contains(env, "REPORT_SCOPE_ID") {
		t.Fatalf("unused selection kind set: %s", env)
	}
	sendKey(f.app, tea.KeyTab)
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_PROBLEM_FILE=") || !strings.Contains(env, "REPORT_PROBLEM_LINE=5") {
		t.Fatalf("problem env = %q", env)
	}
	if strings.Contains(env, "REPORT_FINDING_ID") {
		t.Fatalf("problem selection also set a finding: %s", env)
	}
}

func TestWrappedSectionScrollSetsTheFindingLine(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyEnter)
	for i := 0; i < 4; i++ {
		typeKey(f.app, 'j', "j")
	}
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_FINDING_LINE=10") {
		t.Fatalf("section line not tracked: %q\n%s", env, screen(f.app))
	}
}

func TestToastAndUnknownSchemaBanner(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Version = &report.Version{Version: "v9.0.0", FindingSchema: 4}
	f.app.toast = "report: config broke"
	out := screen(f.app)
	if !strings.Contains(out, "config broke") {
		t.Fatalf("toast missing:\n%s", out)
	}
	if !strings.Contains(out, "record schema 4") {
		t.Fatalf("banner missing:\n%s", out)
	}
	typeKey(f.app, 'x', "x")
	if strings.Contains(screen(f.app), "config broke") {
		t.Fatalf("toast did not dismiss:\n%s", screen(f.app))
	}
}

func TestFindingsGolden(t *testing.T) {
	f := newFixture(t)
	f.app.Root = "/report"
	golden(t, "findings", screen(f.app))
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

func TestARunGetsTheSelectedFindingVariables(t *testing.T) {
	f := newFixture(t)
	e, err := f.app.Launch("show", []string{"sh", "-c", `echo "id=$REPORT_FINDING_ID line=$REPORT_FINDING_LINE rev=$REPORT_FINDING_REV file=$(basename "$REPORT_FINDING_FILE")"; sleep 1`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	out := waitContents(t, f.app, e, "id=", 5*time.Second)
	if !strings.Contains(out, "id=F-003 line=1 rev=rev3 file=sqli-login.md") {
		t.Fatalf("finding variables: %q", out)
	}
	e.Run.Kill()
}

func TestARunGetsOnlyTheSelectedKindVariables(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyTab) // Problems
	e, err := f.app.Launch("show", []string{"sh", "-c", `echo "p=${REPORT_PROBLEM_FILE:+set} f=${REPORT_FINDING_ID-unset} line=$REPORT_PROBLEM_LINE"; sleep 1`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	out := waitContents(t, f.app, e, "p=", 5*time.Second)
	if !strings.Contains(out, "p=set f=unset line=5") {
		t.Fatalf("problem variables: %q", out)
	}
	e.Run.Kill()
}
