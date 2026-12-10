// Selection variables: exactly the selected kind's values reach a run, plus
// a page, Scope row and evidence file after their views have been used.
package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/astr4liteEx/report/sdk"
)

// SelectionEnv is the environment a run gets for the current selection.
// Only the selected kind's variables are set: a finding sets no problem
// variables and the reverse.
func (a *App) SelectionEnv() []string {
	if a.Report == nil {
		return nil
	}
	abs := func(rel string) string {
		if rel == "" {
			return ""
		}
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(a.Root, rel)
	}
	var env []string
	addFinding := func(f *sdk.Finding) {
		if f == nil {
			return
		}
		env = append(env,
			"REPORT_FINDING_ID="+f.ID,
			"REPORT_FINDING_FILE="+abs(f.Path),
			"REPORT_FINDING_LINE="+itoa(a.findingLine(f)),
			"REPORT_FINDING_REV="+f.Rev,
		)
	}
	addPage := func(p *sdk.Page) {
		if p == nil {
			return
		}
		env = append(env,
			"REPORT_PAGE_ID="+p.ID,
			"REPORT_PAGE_FILE="+abs(p.Path),
			"REPORT_PAGE_LINE="+itoa(a.pageLine(p)),
			"REPORT_PAGE_REV="+p.Rev,
		)
	}
	addProblem := func(p *report.Problem) {
		if p == nil || p.Path == "" {
			return
		}
		env = append(env, "REPORT_PROBLEM_FILE="+abs(p.Path))
		if p.Line > 0 {
			env = append(env, "REPORT_PROBLEM_LINE="+itoa(p.Line))
		}
	}
	findFinding := func(id string) *sdk.Finding {
		for i := range a.Report.Findings {
			if a.Report.Findings[i].ID == id {
				return &a.Report.Findings[i]
			}
		}
		return nil
	}
	findPage := func(id string) *sdk.Page {
		for i := range a.Report.Pages {
			if a.Report.Pages[i].ID == id {
				return &a.Report.Pages[i]
			}
		}
		return nil
	}

	if a.current == ViewEvidence {
		if e := a.selectedEvidence(); e != nil {
			if e.Record.File != "" {
				env = append(env, "REPORT_EVIDENCE_FILE="+e.Record.File)
			}
			switch e.Kind {
			case "finding":
				addFinding(findFinding(e.Owner))
			case "page":
				addPage(findPage(e.Owner))
			}
		}
	} else if a.lastList == tui.PanelProblems {
		addProblem(a.selectedProblem())
	} else {
		addFinding(a.selectedFinding())
	}

	if a.current != ViewEvidence && a.pagesUsed {
		addPage(a.selectedPage())
	}
	if a.scopeUsed {
		id := a.selectedScopeID()
		for i := range a.Report.Scope {
			if a.Report.Scope[i].ID == id {
				env = append(env,
					"REPORT_SCOPE_ID="+id,
					"REPORT_SCOPE_REV="+a.Report.Scope[i].Rev,
				)
				break
			}
		}
	}
	return env
}

// findingLine is the heading line of the section at the top of an expanded,
// scrolled Findings preview; 1 otherwise.
func (a *App) findingLine(f *sdk.Finding) int {
	if a.current == ViewFindings && a.focus == tui.PanelFindings && a.expanded && a.scroll > 0 {
		p := a.preview()
		if key, ok := headingAt(p.sections, a.scroll); ok {
			if line := report.FindingSectionLine(f, key); line > 0 {
				return line
			}
		}
	}
	return 1
}

// pageLine is the `##` heading at the top of an expanded, scrolled Pages
// preview, else where the page's body starts.
func (a *App) pageLine(p *sdk.Page) int {
	body := report.PageBodyLine(p)
	shown := a.current == ViewPages && a.focus == tui.PanelPages && a.expanded && a.scroll > 0
	if !shown {
		return body
	}
	preview := a.preview()
	if nth, ok := headingNth(preview.pageHeads, a.scroll); ok {
		if line := pageHeadingLine(a.Root, p, body, nth); line > 0 {
			return line
		}
	}
	return body
}

// pageHeadingLine finds page p's nth `##` heading at or after bodyStart, as a
// 1-based line. report gives only the body's line, so the heading's is read from
// the file.
func pageHeadingLine(root string, p *sdk.Page, bodyStart, nth int) int {
	if p == nil || p.Path == "" {
		return 0
	}
	data, err := os.ReadFile(filepath.Join(root, p.Path))
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	count := 0
	fenced := byte(0)
	for i := max(0, bodyStart-1); i < len(lines); i++ {
		line := strings.TrimLeft(lines[i], " ")
		if len(line) >= 3 && (line[0] == '`' || line[0] == '~') {
			run := line[0]
			n := 0
			for n < len(line) && line[n] == run {
				n++
			}
			if n >= 3 {
				if fenced == 0 {
					fenced = run
				} else if fenced == run {
					fenced = 0
				}
				continue
			}
		}
		if fenced != 0 {
			continue
		}
		if lines[i] == "##" || strings.HasPrefix(lines[i], "## ") {
			if count == nth {
				return i + 1
			}
			count++
		}
	}
	return 0
}

func headingAt(rows []headingRow, scroll int) (string, bool) {
	var key string
	found := false
	for _, r := range rows {
		if r.row <= scroll {
			key, found = r.key, true
		}
	}
	return key, found
}

func headingNth(rows []headingRow, scroll int) (int, bool) {
	n, found := 0, false
	for _, r := range rows {
		if r.row <= scroll {
			n, found = r.nth, true
		}
	}
	return n, found
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
