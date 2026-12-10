package ui

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
	"github.com/charmbracelet/x/ansi"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata goldens")

type fixture struct {
	app  *App
	root string
}

func fixtureSnapshot() report.Snapshot {
	config := &sdk.Config{
		Kind: "config", SchemaVersion: 3, Format: 2,
		Severities:       []sdk.Severity{"critical", "high", "medium", "low", "info"},
		Sections:         map[string]string{"description": "Description", "remediation": "Remediation", "poc": "Proof of concept"},
		RequiredSections: []string{"description", "remediation", "poc"},
		Pages:            []string{"P-001", "findings", "P-002"},
		RequiredPages:    []string{"P-002"},
	}
	long := make([]string, 0, 40)
	for i := 1; i <= 40; i++ {
		long = append(long, fmt.Sprintf("- Detail %d.", i))
	}
	findings := []sdk.Finding{
		{Kind: "finding", ID: "F-003", Title: "SQL injection in login", Severity: "critical",
			Targets: []sdk.Target{{Scope: "S-12"}, {Scope: "S-14"}},
			Path:    "findings/sqli-login.md", Rev: "rev3",
			Sections: map[string]string{
				"description": "The `user` parameter of `/login` is concatenated into a SQL query.\n" + strings.Join(long, "\n"),
				"poc":         "```sh\ncurl -d \"user=' OR 1=1--\" https://10.0.0.5/login\n```\n\n![login bypass](evidence/login.png)",
				"remediation": "Use parameterised queries.",
			},
			Evidence: []string{"evidence/login.png"},
			Lines: &sdk.Lines{Sections: map[string]sdk.SectionLines{
				"description": {Heading: 10}, "remediation": {Heading: 54}, "poc": {Heading: 18},
			}}},
		{Kind: "finding", ID: "F-002", Title: "Weak TLS configuration", Severity: "high",
			Targets: []sdk.Target{{Scope: "S-99"}},
			Path:    "findings/tls-weak.md", Rev: "rev2",
			Sections: map[string]string{
				"description": "TLS 1.0 is still enabled.",
				"remediation": "Disable TLS 1.0 and 1.1.",
				"poc":         "`nmap --script ssl-enum-ciphers -p 443 10.0.0.5`",
			},
			Lines: &sdk.Lines{Sections: map[string]sdk.SectionLines{
				"description": {Heading: 9}, "remediation": {Heading: 13}, "poc": {Heading: 17},
			}}},
		{Kind: "finding", ID: "F-001", Title: "Reflected XSS in search", Severity: "low",
			Targets: []sdk.Target{{Scope: "S-14", Port: 8443, Protocol: "tcp"}},
			Path:    "findings/xss-search.md", Rev: "rev1",
			Sections: map[string]string{
				"description": "The q parameter is reflected unescaped.",
				"remediation": "Encode **all** output.",
				"poc":         "`/search?q=<script>`",
			},
			Lines: &sdk.Lines{Sections: map[string]sdk.SectionLines{
				"description": {Heading: 9}, "remediation": {Heading: 14}, "poc": {Heading: 19},
			}}},
	}
	pages := []sdk.Page{
		{Kind: "page", ID: "P-002", Title: "Methodology", Path: "pages/P-002-methodology.md", Rev: "prev2",
			Body:  "How the test was run.\n\n## Overall risk\n\nAccount takeover was possible.",
			Lines: &sdk.Lines{Body: 6}},
		{Kind: "page", ID: "P-001", Title: "Executive summary", Path: "pages/P-001-summary.md", Rev: "prev1",
			Body:  "A short summary.\n\n## Scope\n\nTwo hosts were tested.",
			Lines: &sdk.Lines{Body: 6}},
	}
	scope := []sdk.ScopeRow{
		{Kind: "scope", ID: "S-12", Host: "10.0.0.5", Port: 443, Rev: "srev12"},
		{Kind: "scope", ID: "S-14", Host: "10.0.0.6", Port: 8443, Protocol: "tcp", Rev: "srev14"},
		{Kind: "scope", ID: "S-20", Host: "10.0.0.7", Rev: "srev20"},
	}
	evidence := []sdk.Evidence{
		{Kind: "evidence", Finding: "F-003", Ref: "evidence/login.png", Path: "findings/evidence/login.png", File: "file", Source: "body", Image: true, Exists: true},
		{Kind: "evidence", Finding: "F-001", Ref: "evidence/notes.txt", Path: "findings/evidence/notes.txt", File: "file", Source: "frontmatter", Exists: true},
		{Kind: "evidence", Finding: "F-001", Ref: "evidence/login.png", Path: "findings/evidence/login.png", File: "file", Source: "body", Image: true, Exists: true},
		{Kind: "evidence", Finding: "F-002", Ref: "evidence/gone.png", Path: "findings/evidence/gone.png", File: "file", Exists: false},
		{Kind: "evidence", Finding: "F-002", Ref: "../../away.png", Exists: false},
		{Kind: "evidence", Page: "P-002", Ref: "evidence/nmap.txt", Path: "pages/evidence/nmap.txt", File: "file", Source: "frontmatter", Exists: true},
		{Kind: "evidence", Ref: "evidence/old-scan.txt", Path: "findings/evidence/old-scan.txt", File: "file", Exists: true},
	}
	problems := []report.Problem{
		{Path: "findings/tls-weak.md", Line: 5, Rule: "scopeIDsExist", Level: "error", Message: "S-99 is not in scope.csv"},
		{Path: "findings/xss-search.md", Line: 7, Rule: "style", Level: "warning", Message: "wording"},
	}
	return report.Snapshot{Config: config, Findings: findings, Pages: pages, Scope: scope, Evidence: evidence, Problems: problems}
}

// newFixture makes a report with real files for the previews and goldens.
func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	write(root, "pages/P-001-summary.md", "---\nid: P-001\ntitle: Executive summary\n---\nA short summary.\n\n## Scope\n\nTwo hosts were tested.\n")
	write(root, "pages/P-002-methodology.md", "---\nid: P-002\ntitle: Methodology\n---\nHow the test was run.\n\n## Overall risk\n\nAccount takeover was possible.\n")
	write(root, "findings/sqli-login.md", strings.Repeat("\n", 9)+"## Description\n")
	write(root, "findings/tls-weak.md", strings.Repeat("\n", 8)+"## Description\n")
	write(root, "findings/xss-search.md", strings.Repeat("\n", 8)+"## Description\n")
	write(root, "findings/evidence/notes.txt", "line one\nline two\n")
	write(root, "pages/evidence/nmap.txt", "nmap output\n")
	write(root, "findings/evidence/old-scan.txt", "stale\n")
	writePNG(t, filepath.Join(root, "findings/evidence/login.png"))
	snap := fixtureSnapshot()
	for i := range snap.Evidence {
		e := &snap.Evidence[i]
		switch e.Ref {
		case "evidence/login.png":
			e.File = filepath.Join(root, "findings/evidence/login.png")
		case "evidence/notes.txt":
			e.File = filepath.Join(root, "findings/evidence/notes.txt")
		case "evidence/nmap.txt":
			e.File = filepath.Join(root, "pages/evidence/nmap.txt")
		case "evidence/old-scan.txt":
			e.File = filepath.Join(root, "findings/evidence/old-scan.txt")
		case "evidence/gone.png":
			e.File = filepath.Join(root, "findings/evidence/gone.png")
		case "../../away.png":
			e.File = ""
		}
	}
	view := report.Load(root, snap)
	a := NewWithReport(root, view, nil)
	setPlain(a)
	return fixture{app: a, root: root}
}

func write(root, rel, text string) {
	_ = os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
	_ = os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644)
}

func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func setPlain(a *App) {
	th, _ := tui.ThemeByName("terminal", "", tui.ProfileNone)
	a.Theme = th
	a.SetSize(100, 24)
}

func typeKey(a *App, code rune, text string) {
	a.HandleKey(tea.KeyPressMsg{Code: code, Text: text})
}

func sendKey(a *App, code rune) {
	a.HandleKey(tea.KeyPressMsg{Code: code})
}

func screen(a *App) string {
	return ansi.Strip(a.View())
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", path, err)
	}
	if got != string(want) {
		t.Errorf("%s differs:\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func maskRoot(s, root string) string {
	return strings.ReplaceAll(s, root, "<report>")
}
