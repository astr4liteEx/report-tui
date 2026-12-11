package ui

// This file owns report-tui's application data: its panel names, action
// names, palette kinds and default key catalog. chainkit/tui keeps only the
// generic types and CommonCatalog.

import "github.com/astr4liteEx/chainkit/tui"

// Panel names the list a key is scoped to.
const (
	PanelFindings tui.Panel = "findings"
	PanelPages    tui.Panel = "pages"
	PanelProblems tui.Panel = "problems"
	PanelRuns     tui.Panel = "runs"
	PanelScope    tui.Panel = "scope"
	PanelEvidence tui.Panel = "evidence"
)

// report-tui's actions on top of the generic ones.
const (
	ActionViewFindings   tui.Action = "view_findings"
	ActionViewPages      tui.Action = "view_pages"
	ActionViewScope      tui.Action = "view_scope"
	ActionViewEvidence   tui.Action = "view_evidence"
	ActionValidate       tui.Action = "validate"
	ActionEdit           tui.Action = "edit"
	ActionRerun          tui.Action = "rerun"
	ActionKillOrDelete   tui.Action = "kill_or_delete"
	ActionTakeover       tui.Action = "takeover"
	ActionNewFinding     tui.Action = "new-finding"
	ActionSetSeverity    tui.Action = "set-severity"
	ActionRemoveFinding  tui.Action = "remove-finding"
	ActionNewPage        tui.Action = "new-page"
	ActionRemovePage     tui.Action = "remove-page"
	ActionAddScope       tui.Action = "add-scope"
	ActionRemoveScope    tui.Action = "remove-scope"
	ActionAddEvidence    tui.Action = "add-evidence"
	ActionCheck          tui.Action = "check"
	ActionPruneEvidence  tui.Action = "prune-evidence"
	ActionLeaveRun       tui.Action = "leave_run"
	ActionToggleTakeover tui.Action = "toggle_takeover"
	ActionTheme          tui.Action = "theme"
	ActionReloadConfig   tui.Action = "reload-config"
	ActionClearHistory   tui.Action = "clear-history"
	ActionExport         tui.Action = "export-transcript"
	ActionFixKeys        tui.Action = "fix-keys"
	ActionPluginSettings tui.Action = "plugin-settings"
)

// The palette groups, in report-tui's order. The plugin group shows the
// palette's loading row.
var (
	ChainKind  = tui.Kind{Tag: "chain", Group: "chains"}
	PluginKind = tui.Kind{Tag: "plugin", Group: "plugins", Loading: true}
	RptKind    = tui.Kind{Tag: "report", Group: "report"}
)

// DefaultKinds is report-tui's group order.
func DefaultKinds() []tui.Kind { return []tui.Kind{ChainKind, PluginKind, RptKind, tui.TUIActionKind} }

// Catalog is the shared keys plus report-tui's own.
func Catalog() tui.Catalog {
	c := tui.CommonCatalog()
	for i := range c {
		switch c[i].Action {
		case tui.ActionOpen:
			c[i].Summary = "Expand the item, or give a run the keys"
		case tui.ActionBack:
			c[i].Summary = "Leave the expanded item, or Runs"
		}
	}
	return append(c,
		tui.Definition{Action: ActionViewFindings, Summary: "Show the Findings view", Scope: tui.GlobalScope(), Defaults: []string{"1"}, Works: true},
		tui.Definition{Action: ActionViewPages, Summary: "Show the Pages view", Scope: tui.GlobalScope(), Defaults: []string{"2"}, Works: true},
		tui.Definition{Action: ActionViewScope, Summary: "Show the Scope view", Scope: tui.GlobalScope(), Defaults: []string{"3"}, Works: true},
		tui.Definition{Action: ActionViewEvidence, Summary: "Show the Evidence view", Scope: tui.GlobalScope(), Defaults: []string{"4"}, Works: true},
		tui.Definition{Action: ActionValidate, Summary: "Run report validate", Scope: tui.GlobalScope(), Defaults: []string{"v"}, Works: true},
		tui.Definition{Action: ActionEdit, Summary: "Run edit on the selected item", Scope: tui.PanelsScope(PanelFindings, PanelPages, PanelProblems, PanelScope, PanelEvidence), Defaults: []string{"e"}, Works: true},
		tui.Definition{Action: ActionRerun, Summary: "Run the selected run again", Scope: tui.PanelsScope(PanelRuns), Defaults: []string{"r"}, Works: true},
		tui.Definition{Action: ActionKillOrDelete, Summary: "Kill a live run, or delete a finished one", Scope: tui.PanelsScope(PanelRuns), Defaults: []string{"x"}, Works: true},
		tui.Definition{Action: ActionTakeover, Summary: "Take over the selected run", Scope: tui.PanelsScope(PanelRuns), Defaults: []string{"f"}, Works: true},
		tui.Definition{Action: ActionNewFinding, Summary: "Run new-finding: add a finding", Scope: tui.PanelsScope(PanelFindings), Defaults: []string{"n"}, Works: true},
		tui.Definition{Action: ActionSetSeverity, Summary: "Run set-severity on the selected finding", Scope: tui.PanelsScope(PanelFindings), Defaults: []string{"s"}, Works: true},
		tui.Definition{Action: ActionRemoveFinding, Summary: "Run remove-finding on the selected finding", Scope: tui.PanelsScope(PanelFindings), Defaults: []string{"d"}, Works: true},
		tui.Definition{Action: ActionNewPage, Summary: "Run new-page: add a page", Scope: tui.PanelsScope(PanelPages), Defaults: []string{"n"}, Works: true},
		tui.Definition{Action: ActionRemovePage, Summary: "Run remove-page on the selected page", Scope: tui.PanelsScope(PanelPages), Defaults: []string{"d"}, Works: true},
		tui.Definition{Action: ActionAddScope, Summary: "Run add-scope: add a scope row", Scope: tui.PanelsScope(PanelScope), Defaults: []string{"n"}, Works: true},
		tui.Definition{Action: ActionRemoveScope, Summary: "Run remove-scope on the selected row", Scope: tui.PanelsScope(PanelScope), Defaults: []string{"d"}, Works: true},
		tui.Definition{Action: ActionAddEvidence, Summary: "Run add-evidence for the selected file's finding or page", Scope: tui.PanelsScope(PanelEvidence), Defaults: []string{"a"}, Works: true},
		tui.Definition{Action: ActionCheck, Summary: "Run the checker plugins over the report", Scope: tui.PanelsScope(PanelFindings, PanelProblems), Defaults: []string{"c"}, Works: true},
		tui.Definition{Action: ActionPruneEvidence, Summary: "Run prune-evidence: delete orphan files", Scope: tui.PanelsScope(PanelEvidence), Defaults: []string{"P"}, Works: true},
		tui.Definition{Action: ActionLeaveRun, Summary: "Give the keys back to the TUI", Scope: tui.RunScope(), Defaults: []string{"ctrl-g"}, Works: true},
		tui.Definition{Action: ActionToggleTakeover, Summary: "Switch between pane and takeover", Scope: tui.RunScope(), Defaults: []string{"ctrl-t"}, Works: true, OneByte: true},
		tui.Definition{Action: ActionTheme, Summary: "Switch the theme", Scope: tui.GlobalScope(), Works: true},
		tui.Definition{Action: ActionReloadConfig, Summary: "Read the config again", Scope: tui.GlobalScope(), Works: true},
		tui.Definition{Action: ActionClearHistory, Summary: "Empty this run history", Scope: tui.GlobalScope(), Works: true},
		tui.Definition{Action: ActionExport, Summary: "Save the selected run's transcript", Scope: tui.GlobalScope(), Works: true},
		tui.Definition{Action: ActionFixKeys, Summary: "Fix key clashes in the config", Scope: tui.GlobalScope(), Works: true},
		tui.Definition{Action: ActionPluginSettings, Summary: "Edit a plugin's settings", Scope: tui.GlobalScope(), Works: true},
	)
}

// RptTUICatalog is the deprecated old name of Catalog. The action names and
// defaults are unchanged, so a key config written before the catalog moved to
// this project still binds.
//
// Deprecated: use Catalog.
func RptTUICatalog() tui.Catalog { return Catalog() }
