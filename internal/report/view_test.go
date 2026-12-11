package report

import (
	"strings"
	"testing"

	"github.com/astr4liteEx/report/sdk"
)

func fixtureSnapshot() Snapshot {
	config := &sdk.Config{
		Kind: "config", SchemaVersion: 3, Format: 2,
		Severities:       []sdk.Severity{"critical", "high", "medium", "low", "info"},
		Sections:         map[string]string{"description": "Description", "remediation": "Remediation"},
		RequiredSections: []string{"description", "Risk"},
		Pages:            []string{"P-001", "findings", "P-002"},
		RequiredPages:    []string{"P-002"},
	}
	findings := []sdk.Finding{
		{Kind: "finding", ID: "F-001", Title: "Low", Severity: "low", Targets: []sdk.Target{{Scope: "S-2"}},
			Path: "findings/f1.md", Sections: map[string]string{"description": "one", "zebra": "z", "alpha": "a"}},
		{Kind: "finding", ID: "F-002", Title: "High", Severity: "high",
			Targets: []sdk.Target{{Scope: "S-3"}, {Scope: "S-1", Host: "10.0.0.1", Port: 22, Protocol: "tcp"}},
			Path:    "findings/f2.md", Sections: map[string]string{"description": "two"}},
		{Kind: "finding", ID: "F-003", Title: "Critical", Severity: "critical", Targets: []sdk.Target{{Scope: "S-1"}},
			Path: "findings/f3.md", Sections: map[string]string{"description": "three", "poc": "p"}},
	}
	pages := []sdk.Page{
		{Kind: "page", ID: "P-002", Title: "Methodology", Path: "pages/P-002.md"},
		{Kind: "page", ID: "P-001", Title: "Summary", Path: "pages/P-001.md"},
	}
	scope := []sdk.ScopeRow{
		{Kind: "scope", ID: "S-1", Host: "10.0.0.1"},
		{Kind: "scope", ID: "S-2", Host: "10.0.0.2", Port: 443, Protocol: "tcp"},
	}
	evidence := []sdk.Evidence{
		{Kind: "evidence", Finding: "F-003", Ref: "evidence/shot.png", Path: "findings/evidence/shot.png", Exists: true},
		{Kind: "evidence", Page: "P-002", Ref: "evidence/nmap.txt", Path: "pages/evidence/nmap.txt", Exists: true},
		{Kind: "evidence", Ref: "evidence/stray.txt", Path: "findings/evidence/stray.txt", Exists: true},
	}
	return Snapshot{Config: config, Findings: findings, Pages: pages, Scope: scope, Evidence: evidence}
}

func TestViewSortsFindingsAndCountsSeverities(t *testing.T) {
	v := Load("/report", fixtureSnapshot())
	var ids []string
	for _, f := range v.Findings {
		ids = append(ids, f.ID)
	}
	if len(ids) != 3 || ids[0] != "F-003" || ids[1] != "F-002" || ids[2] != "F-001" {
		t.Fatalf("finding order = %v", ids)
	}
	counts := v.SeverityCounts()
	if len(counts) != 3 || counts[0].Severity != "critical" || counts[0].Count != 1 ||
		counts[1].Severity != "high" || counts[2].Severity != "low" {
		t.Fatalf("counts = %+v", counts)
	}
	if len(v.Sections) != 4 || v.Sections[3].Key != "Risk" || !v.Sections[3].Required {
		t.Fatalf("sections = %+v", v.Sections)
	}
}

func TestViewPagesFollowTheReportOrderAroundFindings(t *testing.T) {
	v := Load("/report", fixtureSnapshot())
	var ids []string
	for _, p := range v.Pages {
		ids = append(ids, p.ID)
	}
	if len(ids) != 2 || ids[0] != "P-001" || ids[1] != "P-002" {
		t.Fatalf("page order = %v", ids)
	}
	if v.FindingsAt != 1 {
		t.Fatalf("findings slot = %d, want 1", v.FindingsAt)
	}
	if !v.IsRequiredPage("P-002") || v.IsRequiredPage("P-001") {
		t.Fatalf("required pages = %v", v.RequiredPages)
	}
}

func TestViewFindsMissingScopeIDsAfterTheRows(t *testing.T) {
	v := Load("/report", fixtureSnapshot())
	ids := v.ScopeIDs()
	if len(ids) != 3 || ids[0] != "S-1" || ids[1] != "S-2" || ids[2] != "S-3" {
		t.Fatalf("scope IDs = %v", ids)
	}
	missing := v.MissingScope()
	if len(missing) != 1 || missing[0].ID != "S-3" || len(missing[0].Findings) != 1 || missing[0].Findings[0] != 1 {
		t.Fatalf("missing = %+v", missing)
	}
	if on := v.FindingsOn("S-1"); len(on) != 2 || on[0] != 0 || on[1] != 1 {
		t.Fatalf("findings on S-1 = %v", on)
	}
}

func TestViewOrdersSectionsThenCustomByHeading(t *testing.T) {
	v := Load("/report", fixtureSnapshot())
	got := v.OrderedSections(&v.Findings[2]) // F-001 after sorting
	var keys []string
	for _, s := range got {
		keys = append(keys, s.Key)
	}
	// Description is listed; Remediation is missing; custom sections follow
	// alphabetically: alpha, zebra.
	if len(keys) != 3 || keys[0] != "description" || keys[1] != "alpha" || keys[2] != "zebra" {
		t.Fatalf("sections = %v", keys)
	}
}

func TestViewGroupsEvidenceByOwnerThenOrphans(t *testing.T) {
	v := Load("/report", fixtureSnapshot())
	var owners []string
	for _, g := range v.Evidence {
		owners = append(owners, g.Owner)
	}
	if len(owners) != 3 || owners[0] != "F-003" || owners[1] != "P-002" || owners[2] != "" {
		t.Fatalf("evidence owners = %v", owners)
	}
	files, missing, orphans := v.EvidenceCounts()
	if files != 2 || missing != 0 || orphans != 1 {
		t.Fatalf("evidence counts = %d/%d/%d", files, missing, orphans)
	}
	if shown := v.EvidenceFiles()[0].Shown; shown != "evidence/shot.png" {
		t.Fatalf("shown = %q", shown)
	}
}

func TestViewBannerNamesAnUnknownSchema(t *testing.T) {
	s := fixtureSnapshot()
	s.Version = &Version{Version: "v9", FindingSchema: 4}
	v := Load("/report", s)
	if !strings.Contains(v.Banner(), "record schema 4") {
		t.Fatalf("banner = %q", v.Banner())
	}
	s.Version = &Version{Version: "v1", FindingSchema: 3}
	if b := Load("/report", s).Banner(); b != "" {
		t.Fatalf("known schema banner = %q", b)
	}
}

func TestViewFallsBackWhenConfigIsMissing(t *testing.T) {
	s := fixtureSnapshot()
	s.Config = nil
	v := Load("/report", s)
	if len(v.Severities) != 5 || v.Severities[0] != "critical" {
		t.Fatalf("severities = %v", v.Severities)
	}
	if len(v.Sections) != 3 || v.Sections[0].Heading != "Description" {
		t.Fatalf("sections = %+v", v.Sections)
	}
	if len(v.Errors) == 0 || !strings.Contains(v.Errors[0], "default levels and headings") {
		t.Fatalf("errors = %v", v.Errors)
	}
}

func TestMergedLoadKeepsLastGoodDataAndMarksItStale(t *testing.T) {
	prev := Load("/report", fixtureSnapshot())
	snap := fixtureSnapshot()
	snap.Findings = nil
	snap.Scope = []sdk.ScopeRow{{Kind: "scope", ID: "S-9", Host: "10.0.0.9"}}
	snap.Failed = map[Part]string{PartFindings: "finding get exited 2: broken"}
	v := LoadMerged(prev, "/report", snap)
	if len(v.Findings) != 3 || v.Findings[0].ID != "F-003" {
		t.Fatalf("findings were replaced: %+v", v.Findings)
	}
	if len(v.Scope) != 1 || v.Scope[0].ID != "S-9" {
		t.Fatalf("a good read did not update: %+v", v.Scope)
	}
	s, ok := v.Stale[PartFindings]
	if !ok || !s.Kept || !strings.Contains(s.Message, "broken") {
		t.Fatalf("stale = %+v", v.Stale)
	}
	if !strings.Contains(v.Banner(), "findings stale") {
		t.Fatalf("banner = %q", v.Banner())
	}
	// A complete snapshot clears the stale mark.
	full := fixtureSnapshot()
	full.Findings = []sdk.Finding{{Kind: "finding", ID: "F-9", Title: "New", Severity: "low"}}
	v = LoadMerged(v, "/report", full)
	if len(v.Stale) != 0 || len(v.Findings) != 1 || v.Findings[0].ID != "F-9" {
		t.Fatalf("stale = %+v findings = %+v", v.Stale, v.Findings)
	}
}

func TestAFirstFailedReadIsUnavailableNotClean(t *testing.T) {
	snap := fixtureSnapshot()
	snap.Findings = nil
	snap.Failed = map[Part]string{PartFindings: "finding get exited 2"}
	v := Load("/report", snap)
	s, ok := v.Stale[PartFindings]
	if !ok || s.Kept {
		t.Fatalf("stale = %+v", v.Stale)
	}
	if !strings.Contains(v.Banner(), "findings unavailable") {
		t.Fatalf("banner = %q", v.Banner())
	}
}
