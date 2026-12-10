package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func selectEvidence(t *testing.T, a *App, shown string) {
	t.Helper()
	for i := 0; i < 30; i++ {
		if e := a.selectedEvidence(); e != nil && e.Shown == shown {
			return
		}
		typeKey(a, 'j', "j")
	}
	e := a.selectedEvidence()
	if e == nil {
		t.Fatalf("never selected %q", shown)
	}
	t.Fatalf("selected %q, never %q", e.Shown, shown)
}

func TestEvidenceListsFilesUnderOwnersThenOrphans(t *testing.T) {
	f := newFixture(t)
	// Tall enough for every group below the Evidence panel's own padding.
	f.app.SetSize(100, 28)
	typeKey(f.app, '4', "4")
	out := screen(f.app)
	order := []string{
		"F-003", "✔ evidence/login.png",
		"F-002", "✘ evidence/gone.png", "✘ ../../away.png",
		"F-001", "✔ evidence/notes.txt",
		"P-002 Methodology", "✔ evidence/nmap.txt",
		"orphans", "⚠ evidence/old-scan.txt",
	}
	last := -1
	for _, text := range order {
		at := strings.Index(out, text)
		if at < 0 {
			t.Fatalf("missing %q:\n%s", text, out)
		}
		if at < last {
			t.Fatalf("%q is out of order:\n%s", text, out)
		}
		last = at
	}
	if !strings.Contains(out, "5 files · 2 missing · 1 orphan") {
		t.Fatalf("evidence counts missing:\n%s", out)
	}
	if strings.Contains(out, "⚠ evidence/nmap.txt") {
		t.Fatalf("a page's evidence is marked orphan:\n%s", out)
	}
}

func TestEvidenceTextPreviewShowsHeadAndReferences(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/notes.txt")
	out := screen(f.app)
	for _, want := range []string{"line one", "line two", "Referenced by", "F-001", "frontmatter"} {
		if !strings.Contains(out, want) {
			t.Errorf("text preview lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "e edit") {
		t.Fatalf("a text evidence file offers editing:\n%s", out)
	}
}

func TestEvidenceImageShowsATypeAndDimensionsOnly(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/login.png")
	out := screen(f.app)
	if !strings.Contains(out, "PNG image") || !strings.Contains(out, "3×2") {
		t.Fatalf("image caption missing:\n%s", out)
	}
	if strings.Contains(out, "e edit") {
		t.Fatalf("an image offered editing:\n%s", out)
	}
}

func TestEvidenceMissingOutsideAndUnreadable(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/gone.png")
	if out := screen(f.app); !strings.Contains(out, "missing: no such file") || !strings.Contains(out, "F-002") {
		t.Fatalf("missing file preview:\n%s", out)
	}
	selectEvidence(t, f.app, "../../away.png")
	if out := screen(f.app); !strings.Contains(out, "outside the report") {
		t.Fatalf("outside reference preview:\n%s", out)
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read a file with mode 000")
	}
	notes := filepath.Join(f.root, "findings/evidence/notes.txt")
	if err := os.Chmod(notes, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(notes, 0o644)
	selectEvidence(t, f.app, "evidence/notes.txt")
	out := screen(f.app)
	if !strings.Contains(out, "unreadable") || strings.Contains(out, "missing: no such file") {
		t.Fatalf("unreadable file preview:\n%s", out)
	}
}

func TestEvidenceRunVariablesUseTheSelectedFileOwner(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/notes.txt")
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_EVIDENCE_FILE="+f.root+"/findings/evidence/notes.txt") ||
		!strings.Contains(env, "REPORT_FINDING_ID=F-001") {
		t.Fatalf("finding evidence env = %s", env)
	}
	if strings.Contains(env, "REPORT_PAGE_ID") {
		t.Fatalf("finding evidence also set a page: %s", env)
	}

	selectEvidence(t, f.app, "evidence/nmap.txt")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_EVIDENCE_FILE="+f.root+"/pages/evidence/nmap.txt") ||
		!strings.Contains(env, "REPORT_PAGE_ID=P-002") {
		t.Fatalf("page evidence env = %s", env)
	}
	if strings.Contains(env, "REPORT_FINDING_ID") {
		t.Fatalf("page evidence also set a finding: %s", env)
	}

	selectEvidence(t, f.app, "evidence/old-scan.txt")
	env = strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_EVIDENCE_FILE="+f.root+"/findings/evidence/old-scan.txt") {
		t.Fatalf("orphan has no file: %s", env)
	}
	if strings.Contains(env, "REPORT_FINDING_ID") || strings.Contains(env, "REPORT_PAGE_ID") {
		t.Fatalf("orphan set a finding or page: %s", env)
	}
}

func TestEvidenceLeavesTheFindingsSelectionAlone(t *testing.T) {
	f := newFixture(t)
	sendKey(f.app, tea.KeyTab) // Problems
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/notes.txt")
	typeKey(f.app, '1', "1")
	env := strings.Join(f.app.SelectionEnv(), "\n")
	if !strings.Contains(env, "REPORT_PROBLEM_FILE=") || strings.Contains(env, "REPORT_FINDING_ID") {
		t.Fatalf("findings/problem selection changed: %s", env)
	}
}

func TestEnterExpandsTheEvidenceFileAndEscLeaves(t *testing.T) {
	f := newFixture(t)
	typeKey(f.app, '4', "4")
	sendKey(f.app, tea.KeyEnter)
	if !f.app.expanded || strings.Contains(screen(f.app), "╭─ Evidence") {
		t.Fatalf("evidence did not expand:\n%s", screen(f.app))
	}
	sendKey(f.app, tea.KeyEsc)
	if !strings.Contains(screen(f.app), "╭─ Evidence") {
		t.Fatalf("esc did not return:\n%s", screen(f.app))
	}
}

func TestEnterOnEmptyEvidenceExpandsNothing(t *testing.T) {
	f := newFixture(t)
	f.app.Report.Evidence = nil
	typeKey(f.app, '4', "4")
	sendKey(f.app, tea.KeyEnter)
	if f.app.expanded {
		t.Fatal("empty Evidence expanded")
	}
	if !strings.Contains(screen(f.app), "No evidence files.") {
		t.Fatalf("empty message missing:\n%s", screen(f.app))
	}
}

var evidenceTime = regexp.MustCompile(`modified \d{4}-\d{2}-\d{2} \d{2}:\d{2}`)

func maskEvidenceTime(s string) string {
	return evidenceTime.ReplaceAllString(s, "modified <time>")
}

func TestEvidenceGolden(t *testing.T) {
	f := newFixture(t)
	f.app.SetSize(100, 28)
	typeKey(f.app, '4', "4")
	selectEvidence(t, f.app, "evidence/notes.txt")
	f.app.Root = "/report"
	got := maskEvidenceTime(screen(f.app))
	golden(t, "evidence", got)
}
