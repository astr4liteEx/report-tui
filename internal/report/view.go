// The report model the views draw: findings and problems in report's order,
// pages in report order, scope rows and their missing IDs, and evidence
// grouped under its owners.
package report

import (
	"sort"
	"strings"

	"github.com/astr4liteEx/report/sdk"
)

// DefaultSeverities is report's severity order when the config gives none.
var DefaultSeverities = []string{"critical", "high", "medium", "low", "info"}

// Section is one finding section: its key and the heading this report gives
// it, in the order report lists it.
type Section struct {
	Key      string
	Heading  string
	Fixed    bool
	Required bool
}

// SectionBody is a finding section ready to draw: heading and body.
type SectionBody struct {
	Key     string
	Heading string
	Body    string
}

// SeverityCount is one severity and how many findings have it.
type SeverityCount struct {
	Severity string
	Count    int
}

// MissingScope is a scope ID findings cite that scope.csv does not have.
type MissingScope struct {
	ID       string
	Findings []int // indexes into ReportView.Findings
}

// EvidenceEntry is one evidence file under one owner, or an orphan.
type EvidenceEntry struct {
	Record sdk.Evidence
	Owner  string // finding or page ID, "" for an orphan
	Kind   string // "finding", "page" or ""
	Title  string
	Shown  string // the path as its owner writes it
}

// EvidenceGroup is an owner and its files, or the orphans.
type EvidenceGroup struct {
	Owner string
	Kind  string
	Title string
	Files []EvidenceEntry
}

// StalePart is a read that failed since the last complete snapshot. Kept says
// the view still holds the previous good data for that part.
type StalePart struct {
	Message string
	Kept    bool
}

// ReportView is the whole report as the TUI knows it.
type ReportView struct {
	Root          string
	Findings      []sdk.Finding
	Pages         []sdk.Page
	FindingsAt    int
	RequiredPages []string
	Problems      []Problem
	Scope         []sdk.ScopeRow
	Evidence      []EvidenceGroup
	Version       *Version
	Severities    []string
	Sections      []Section
	Config        *sdk.Config
	Errors        []string
	// Stale names each part whose last read failed. Read says which parts
	// have been read successfully at least once.
	Stale map[Part]StalePart
	Read  map[Part]bool
	// evidence is the last successful evidence read, before grouping.
	evidence []sdk.Evidence
}

func defaultSections() []Section {
	return []Section{
		{Key: "description", Heading: "Description", Fixed: true, Required: true},
		{Key: "remediation", Heading: "Remediation", Fixed: true, Required: true},
		{Key: "poc", Heading: "Proof of concept", Fixed: true, Required: true},
	}
}

// configSections gives the fixed sections with this report's headings, then
// the custom sections it requires.
func configSections(c *sdk.Config) []Section {
	sections := c.Sections
	required := func(key string) bool {
		for _, r := range c.RequiredSections {
			if r == key {
				return true
			}
		}
		return false
	}
	head := func(key, fallback string) string {
		if h, ok := sections[key]; ok && h != "" {
			return h
		}
		return fallback
	}
	out := []Section{
		{Key: "description", Heading: head("description", "Description"), Fixed: true, Required: required("description")},
		{Key: "remediation", Heading: head("remediation", "Remediation"), Fixed: true, Required: required("remediation")},
		{Key: "poc", Heading: head("poc", "Proof of concept"), Fixed: true, Required: required("poc")},
	}
	for _, r := range c.RequiredSections {
		if r == "description" || r == "remediation" || r == "poc" {
			continue
		}
		out = append(out, Section{Key: r, Heading: r, Required: true})
	}
	return out
}

// Load builds the view from one report snapshot.
func Load(root string, snap Snapshot) *ReportView {
	v := &ReportView{
		Root: root, Findings: snap.Findings, Pages: snap.Pages,
		Problems: snap.Problems, Scope: snap.Scope, Evidence: nil,
		Version: snap.Version, Config: snap.Config, evidence: append([]sdk.Evidence(nil), snap.Evidence...),
		Errors: append([]string(nil), snap.Errors...),
		Read:   map[Part]bool{}, Stale: map[Part]StalePart{},
	}
	for _, part := range Parts {
		if _, failed := snap.Failed[part]; !failed {
			v.Read[part] = true
		}
	}
	for part, msg := range snap.Failed {
		v.Stale[part] = StalePart{Message: msg}
	}
	if snap.Config != nil {
		if len(snap.Config.Severities) > 0 {
			for _, s := range snap.Config.Severities {
				v.Severities = append(v.Severities, string(s))
			}
		} else {
			v.Severities = append([]string(nil), DefaultSeverities...)
		}
		v.Sections = configSections(snap.Config)
		v.RequiredPages = append([]string(nil), snap.Config.RequiredPages...)
		v.Pages, v.FindingsAt = reportOrder(snap.Pages, snap.Config.Pages)
	} else {
		v.Severities = append([]string(nil), DefaultSeverities...)
		v.Sections = defaultSections()
		v.Pages, v.FindingsAt = reportOrder(snap.Pages, nil)
		v.Errors = append(v.Errors, "couldn't read the report config; using the default levels and headings")
	}
	v.sortFindings()
	v.groupEvidence(snap.Evidence)
	return v
}

// LoadMerged builds a view from snap, keeping previously read data for any
// part whose read failed and marking it stale. A part that never read
// successfully stays empty and is marked unavailable. A complete snapshot
// clears every stale mark.
func LoadMerged(prev *ReportView, root string, snap Snapshot) *ReportView {
	if prev == nil || len(snap.Failed) == 0 {
		return Load(root, snap)
	}
	merged := snap
	if len(snap.Failed) > 0 {
		merged.Failed = make(map[Part]string, len(snap.Failed))
		for part, msg := range snap.Failed {
			merged.Failed[part] = msg
		}
	}
	for part := range snap.Failed {
		switch part {
		case PartConfig:
			merged.Config = prev.Config
		case PartFindings:
			merged.Findings = prev.Findings
		case PartPages:
			merged.Pages = prev.Pages
		case PartScope:
			merged.Scope = prev.Scope
		case PartEvidence:
			merged.Evidence = prev.evidence
		case PartProblems:
			merged.Problems = prev.Problems
		case PartVersion:
			merged.Version = prev.Version
		}
	}
	v := Load(root, merged)
	for part, msg := range snap.Failed {
		v.Stale[part] = StalePart{Message: msg, Kept: prev.Read[part]}
	}
	return v
}

// reportOrder puts pages in the report config's order, then those it does
// not list by ID, and says how many come before the findings slot.
func reportOrder(pages []sdk.Page, order []string) ([]sdk.Page, int) {
	out := append([]sdk.Page(nil), pages...)
	listed := func(id string) (int, bool) {
		for i, o := range order {
			if o == id {
				return i, true
			}
		}
		return 0, false
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai, aok := listed(out[i].ID)
		bi, bok := listed(out[j].ID)
		switch {
		case aok && bok:
			return ai < bi
		case aok:
			return true
		case bok:
			return false
		default:
			return out[i].ID < out[j].ID
		}
	})
	slot := -1
	for i, o := range order {
		if o == "findings" {
			slot = i
			break
		}
	}
	at := 0
	for _, p := range out {
		i, ok := listed(p.ID)
		if !ok {
			continue
		}
		if slot < 0 || i < slot {
			at++
		}
	}
	return out, at
}

// sortFindings orders findings most severe first by the report's own levels,
// keeping report's order for ties.
func (v *ReportView) sortFindings() {
	sort.SliceStable(v.Findings, func(i, j int) bool {
		return v.SeverityPosition(string(v.Findings[i].Severity)) < v.SeverityPosition(string(v.Findings[j].Severity))
	})
}

// SeverityPosition is a level's place in the report's severities; unknown
// levels come last.
func (v *ReportView) SeverityPosition(level string) int {
	for i, s := range v.Severities {
		if s == level {
			return i
		}
	}
	return len(v.Severities)
}

// SeverityCounts gives levels that have findings, in the report's order,
// then unknown levels.
func (v *ReportView) SeverityCounts() []SeverityCount {
	var out []SeverityCount
	seen := map[string]bool{}
	for _, s := range v.Severities {
		n := 0
		for _, f := range v.Findings {
			if string(f.Severity) == s {
				n++
			}
		}
		seen[s] = true
		if n > 0 {
			out = append(out, SeverityCount{Severity: s, Count: n})
		}
	}
	for _, f := range v.Findings {
		if !seen[string(f.Severity)] {
			seen[string(f.Severity)] = true
			n := 0
			for _, g := range v.Findings {
				if string(g.Severity) == string(f.Severity) {
					n++
				}
			}
			out = append(out, SeverityCount{Severity: string(f.Severity), Count: n})
		}
	}
	return out
}

// IsRequiredPage reports whether the config requires page id.
func (v *ReportView) IsRequiredPage(id string) bool {
	for _, r := range v.RequiredPages {
		if r == id {
			return true
		}
	}
	return false
}

// ScopeIDs is the Scope panel's order: scope.csv's rows, then missing IDs.
func (v *ReportView) ScopeIDs() []string {
	out := make([]string, 0, len(v.Scope))
	for _, r := range v.Scope {
		out = append(out, r.ID)
	}
	for _, m := range v.MissingScope() {
		out = append(out, m.ID)
	}
	return out
}

// MissingScope gives IDs findings cite that scope.csv lacks, each with the
// findings citing it, in first-cited order.
func (v *ReportView) MissingScope() []MissingScope {
	var out []MissingScope
	for i := range v.Findings {
		f := &v.Findings[i]
		for _, id := range scopeIDs(f) {
			if v.scopeHas(id) {
				continue
			}
			at := -1
			for j := range out {
				if out[j].ID == id {
					at = j
					break
				}
			}
			if at < 0 {
				out = append(out, MissingScope{ID: id, Findings: []int{i}})
			} else if !containsInt(out[at].Findings, i) {
				out[at].Findings = append(out[at].Findings, i)
			}
		}
	}
	return out
}

func (v *ReportView) scopeHas(id string) bool {
	for _, r := range v.Scope {
		if r.ID == id {
			return true
		}
	}
	return false
}

// scopeIDs are the scope IDs a finding's targets name, each once, in order.
func scopeIDs(f *sdk.Finding) []string {
	var ids []string
	for _, t := range f.Targets {
		if t.Scope == "" {
			continue
		}
		if !containsString(ids, t.Scope) {
			ids = append(ids, t.Scope)
		}
	}
	return ids
}

// FindingsOn gives the findings citing scope row id, in list order.
func (v *ReportView) FindingsOn(id string) []int {
	var out []int
	for i := range v.Findings {
		if containsString(scopeIDs(&v.Findings[i]), id) {
			out = append(out, i)
		}
	}
	return out
}

// OrderedSections gives the finding's sections in reading order: the
// sections report lists, then any other section by name.
func (v *ReportView) OrderedSections(f *sdk.Finding) []SectionBody {
	var out []SectionBody
	seen := map[string]bool{}
	for _, s := range v.Sections {
		if body, ok := f.Sections[s.Key]; ok {
			out = append(out, SectionBody{Key: s.Key, Heading: s.Heading, Body: body})
			seen[s.Key] = true
		}
	}
	var extra []string
	for key := range f.Sections {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		out = append(out, SectionBody{Key: key, Heading: key, Body: f.Sections[key]})
	}
	return out
}

// FindingSectionLine is the heading line of section key, from --lines, or 0.
func FindingSectionLine(f *sdk.Finding, key string) int {
	if f == nil || f.Lines == nil {
		return 0
	}
	s, ok := f.Lines.Sections[key]
	if !ok || s.Heading <= 0 {
		return 0
	}
	return s.Heading
}

// PageBodyLine is where a page's body starts, from --lines, or 1.
func PageBodyLine(p *sdk.Page) int {
	if p != nil && p.Lines != nil && p.Lines.Body > 0 {
		return p.Lines.Body
	}
	return 1
}

// ScopeRowLine is a scope row's line in scope.csv, or 0.
func ScopeRowLine(r *sdk.ScopeRow) int {
	if r == nil || r.Lines == nil || r.Lines.Row <= 0 {
		return 0
	}
	return r.Lines.Row
}

// TargetPlace is where inside a target: host:port/proto, or empty for the
// whole row.
func TargetPlace(t sdk.Target) string {
	out := t.Host
	if t.Port != 0 {
		out += ":" + itoa(t.Port)
	}
	if t.Protocol != "" {
		out += "/" + t.Protocol
	}
	return out
}

// TargetLabel is a target as the finding preview lists it.
func TargetLabel(t sdk.Target) string {
	if t.Scope == "" {
		return "unscoped " + TargetPlace(t)
	}
	switch place := TargetPlace(t); {
	case place == "":
		return t.Scope
	case t.Host == "":
		return t.Scope + place
	default:
		return t.Scope + " " + place
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// EvidenceFiles flattens the evidence groups to the files only, skipping
// owner headings.
func (v *ReportView) EvidenceFiles() []EvidenceEntry {
	var out []EvidenceEntry
	for _, g := range v.Evidence {
		out = append(out, g.Files...)
	}
	return out
}

// EvidenceCounts counts unique referenced files, missing files and orphans.
// Orphans are counted apart from the files findings and pages reference.
func (v *ReportView) EvidenceCounts() (files, missing, orphans int) {
	seen := map[string]bool{}
	for _, g := range v.Evidence {
		for _, e := range g.Files {
			if g.Owner == "" {
				orphans++
				continue
			}
			key := e.Shown
			if key == "" {
				key = e.Record.Path
			}
			if !seen[key] {
				seen[key] = true
				files++
				if !e.Record.Exists {
					missing++
				}
			}
		}
	}
	return files, missing, orphans
}

// EvidenceRecordShown is the path as the reference writes it, else the
// report-relative path.
func EvidenceRecordShown(e sdk.Evidence) string {
	if e.Ref != "" {
		return e.Ref
	}
	return e.Path
}

// groupEvidence puts evidence under its owner in report order: pages before
// the findings slot, the findings, pages after it, then the orphans.
func (v *ReportView) groupEvidence(records []sdk.Evidence) {
	byOwner := map[string][]sdk.Evidence{}
	var orphans []sdk.Evidence
	for _, e := range records {
		switch {
		case e.Finding != "":
			byOwner[e.Finding] = append(byOwner[e.Finding], e)
		case e.Page != "":
			byOwner[e.Page] = append(byOwner[e.Page], e)
		default:
			orphans = append(orphans, e)
		}
	}
	at := min(v.FindingsAt, len(v.Pages))
	pageGroup := func(p sdk.Page) {
		recs := byOwner[p.ID]
		if len(recs) == 0 {
			return
		}
		g := EvidenceGroup{Owner: p.ID, Kind: "page", Title: p.Title}
		for _, e := range recs {
			g.Files = append(g.Files, evidenceEntry(e, p.ID, "page", p.Title))
		}
		v.Evidence = append(v.Evidence, g)
	}
	findingGroup := func(f sdk.Finding) {
		recs := byOwner[f.ID]
		if len(recs) == 0 {
			return
		}
		g := EvidenceGroup{Owner: f.ID, Kind: "finding", Title: f.Title}
		for _, e := range recs {
			g.Files = append(g.Files, evidenceEntry(e, f.ID, "finding", f.Title))
		}
		v.Evidence = append(v.Evidence, g)
	}
	for _, p := range v.Pages[:at] {
		pageGroup(p)
	}
	for _, f := range v.Findings {
		findingGroup(f)
	}
	for _, p := range v.Pages[at:] {
		pageGroup(p)
	}
	if len(orphans) > 0 {
		g := EvidenceGroup{Owner: "", Kind: ""}
		for _, e := range orphans {
			g.Files = append(g.Files, evidenceEntry(e, "", "", ""))
		}
		v.Evidence = append(v.Evidence, g)
	}
}

func evidenceEntry(e sdk.Evidence, owner, kind, title string) EvidenceEntry {
	return EvidenceEntry{Record: e, Owner: owner, Kind: kind, Title: title, Shown: EvidenceRecordShown(e)}
}

// Banner warns when report writes a schema this TUI does not know, and names
// every stale or unavailable read so old data never looks fresh.
func (v *ReportView) Banner() string {
	var parts []string
	if v.Version != nil && v.Version.FindingSchema != SchemaVersion {
		parts = append(parts, "report "+v.Version.Version+" writes record schema "+
			itoa(v.Version.FindingSchema)+"; report-tui knows "+itoa(SchemaVersion)+
			": some data may not show")
	}
	for _, part := range Parts {
		s, ok := v.Stale[part]
		if !ok {
			continue
		}
		state := "unavailable"
		if s.Kept {
			state = "stale"
		}
		parts = append(parts, string(part)+" "+state+": "+s.Message)
	}
	return strings.Join(parts, " · ")
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// Empty is a report with nothing in it, for tests and before a report is
// loaded.
func Empty(root string) *ReportView {
	return &ReportView{
		Root:       root,
		Severities: append([]string(nil), DefaultSeverities...),
		Sections:   defaultSections(),
	}
}
