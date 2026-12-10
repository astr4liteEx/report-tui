package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPagesViewListsPagesInReportOrderAroundFindings(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	out := screen(f.app)
	p1 := strings.Index(out, "P-001 Executive summary")
	marker := strings.Index(out, "┄┄ findings (3) ┄┄")
	p2 := strings.Index(out, "P-002 Methodology")
	if p1 < 0 || marker < 0 || p2 < 0 || !(p1 < marker && marker < p2) {
		t.Fatalf("pages are not around the findings marker:\n%s", out)
	}
	if !strings.Contains(out, "required") {
		t.Fatalf("required page marker missing:\n%s", out)
	}
	if !strings.Contains(out, "╭─ Problems") || !strings.Contains(out, "╭─ Runs") {
		t.Fatalf("Pages view lost Problems/Runs:\n%s", out)
	}
}

func TestPagePreviewRendersMarkdownAndFollowsSelection(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	out := screen(f.app)
	if !strings.Contains(out, "A short summary.") || !strings.Contains(out, "## Scope") {
		t.Fatalf("first page preview missing:\n%s", out)
	}
	typeKey(f.app, 'j', "j")
	out = screen(f.app)
	if !strings.Contains(out, "How the test was run.") || !strings.Contains(out, "## Overall risk") {
		t.Fatalf("second page preview missing:\n%s", out)
	}
	if strings.Contains(out, "A short summary.") {
		t.Fatalf("preview did not follow the selection:\n%s", out)
	}
}

func TestShowingPagesDoesNotChangeTheFindingsSelection(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'j', "j")
	typeKey(f.app, '1', "1")
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_FINDING_ID=F-003") {
		t.Fatalf("findings selection changed: %s", env)
	}
	if !strings.Contains(env, "REPORT_PAGE_ID=P-002") {
		t.Fatalf("page selection missing after Pages was shown: %s", env)
	}
}

func TestPageVariablesAppearOnlyAfterPagesIsShown(t *testing.T) {
	f := newFixture(t)
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if strings.Contains(env, "REPORT_PAGE_") {
		t.Fatalf("page variables before Pages was shown: %s", env)
	}
	typeKey(f.app, '2', "2")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	for _, want := range []string{
		"REPORT_PAGE_ID=P-001",
		"REPORT_PAGE_FILE=" + f.root + "/pages/P-001-summary.md",
		"REPORT_PAGE_LINE=6",
		"REPORT_PAGE_REV=prev1",
	} {
		if !strings.Contains(env, want) {
			t.Errorf("page env lacks %q:\n%s", want, env)
		}
	}
}

func TestPageLineFollowsTheScrolledHeading(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(100, 8)
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'j', "j") // P-002
	sendKey(f.app, tea.KeyEnter)
	for i := 0; i < 6; i++ {
		typeKey(f.app, 'j', "j")
	}
	if !strings.Contains(screen(f.app), "## Overall risk") {
		t.Fatalf("did not scroll to the heading:\n%s", screen(f.app))
	}
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_PAGE_LINE=7") {
		t.Fatalf("heading line not tracked: %q\n%s", env, screen(f.app))
	}
	sendKey(f.app, tea.KeyEsc)
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_PAGE_LINE=6") {
		t.Fatalf("unscrolled page line = %q", env)
	}
}

func TestEnterOnEmptyPagesExpandsNothing(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Pages = nil
	typeKey(f.app, '2', "2")
	sendKey(f.app, tea.KeyEnter)
	if f.app.expanded {
		t.Fatal("an empty Pages panel expanded")
	}
	if !strings.Contains(screen(f.app), "No pages.") {
		t.Fatalf("empty message missing:\n%s", screen(f.app))
	}
}

func TestPagesGolden(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '2', "2")
	typeKey(f.app, 'j', "j")
	f.app.Root = "/report"
	golden(t, "pages", screen(f.app))
}
