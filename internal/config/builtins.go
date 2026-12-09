package config

// BuiltinActions maps each built-in write chain to the view key action that
// runs it, in the order the docs list them.
var BuiltinActions = []struct {
	Name   string
	Action string
}{
	{"new-finding", "new-finding"},
	{"set-severity", "set-severity"},
	{"remove-finding", "remove-finding"},
	{"new-page", "new-page"},
	{"remove-page", "remove-page"},
	{"add-scope", "add-scope"},
	{"remove-scope", "remove-scope"},
	{"add-evidence", "add-evidence"},
	{"prune-evidence", "prune-evidence"},
}

// BuiltinAction returns the view action for a built-in chain name.
func BuiltinAction(name string) (string, bool) {
	for _, b := range BuiltinActions {
		if b.Name == name {
			return b.Action, true
		}
	}
	return "", false
}

// BuiltinChains returns the ten built-in chains, including edit, with the
// report's severity levels most severe first.
func BuiltinChains(severities []string) []Chain {
	if len(severities) == 0 {
		severities = []string{"critical", "high", "medium", "low", "info"}
	}
	first := severities[0]
	def := func(name, description string) Chain {
		return Chain{Name: name, Description: description, BuiltIn: true, Takeover: Emulated}
	}
	choice := func(name string, options []string) Param {
		return Param{Name: name, Kind: KindChoice, Options: append([]string(nil), options...)}
	}
	text := func(name string, required bool) Param {
		return Param{Name: name, Kind: KindText, Optional: !required}
	}
	builtins := []Chain{
		func() Chain {
			c := def("edit", "Open the selected finding or problem in your editor")
			c.Needs = NeedsAny
			return c
		}(),
		func() Chain {
			c := def("new-finding", "Add a finding (rpt finding add)")
			c.Params = []Param{text("TITLE", true),
				func() Param { p := choice("SEVERITY", severities); p.Default, p.HasDefault = first, true; return p }(),
				{Name: "TARGETS", Kind: KindScope}}
			c.Steps = []Step{{Run: `set -f; set --; IFS=", "; for t in $TARGETS; do [ -n "$t" ] && set -- "$@" --target "$t"; done; unset IFS; rpt finding add --title "$TITLE" --severity "$SEVERITY" "$@"`}}
			return c
		}(),
		func() Chain {
			c := def("set-severity", "Set the selected finding's severity (rpt finding set)")
			c.Needs, c.Ephemeral = NeedsFinding, true
			c.Params = []Param{choice("SEVERITY", severities)}
			c.Steps = []Step{{Run: `rpt finding set --if-rev "$RPT_FINDING_REV" "$RPT_FINDING_ID" severity "$SEVERITY"`}}
			return c
		}(),
		func() Chain {
			c := def("remove-finding", "Remove the selected finding (rpt finding remove)")
			c.Needs = NeedsFinding
			c.Steps = []Step{{Run: `rpt finding remove --yes --if-rev "$RPT_FINDING_REV" "$RPT_FINDING_ID"`}}
			return c
		}(),
		func() Chain {
			c := def("new-page", "Add a page (rpt page add)")
			c.Params = []Param{text("TITLE", true)}
			c.Steps = []Step{{Run: `rpt page add --title "$TITLE"`}}
			return c
		}(),
		func() Chain {
			c := def("remove-page", "Remove the selected page, and take it out of the page lists (rpt page remove)")
			c.Needs = NeedsPage
			c.Steps = []Step{{Run: `rpt page remove --yes --cleanup --if-rev "$RPT_PAGE_REV" "$RPT_PAGE_ID"`}}
			return c
		}(),
		func() Chain {
			c := def("add-scope", "Add a scope row (rpt scope add)")
			c.Params = []Param{
				text("HOST", true),
				{Name: "PORT", Kind: KindText, Optional: true},
				func() Param { p := choice("PROTOCOL", []string{"tcp", "udp"}); p.Optional = true; return p }(),
			}
			c.Steps = []Step{{Run: `rpt scope add --host "$HOST" ${PORT:+--port "$PORT"} ${PROTOCOL:+--protocol "$PROTOCOL"}`}}
			return c
		}(),
		func() Chain {
			c := def("remove-scope", "Remove the selected scope row (rpt scope remove)")
			c.Steps = []Step{{Run: `rpt scope remove --yes --force --if-rev "$RPT_SCOPE_REV" "$RPT_SCOPE_ID"`}}
			return c
		}(),
		func() Chain {
			c := def("add-evidence", "Copy a file in as the selected finding's or page's evidence (rpt evidence add)")
			c.Needs = NeedsFindingOrPage
			c.Params = []Param{{Name: "FILE", Kind: KindFile}}
			c.Steps = []Step{{Run: `rpt evidence add --if-rev "${RPT_FINDING_REV:-$RPT_PAGE_REV}" "${RPT_FINDING_ID:-$RPT_PAGE_ID}" "$FILE"`}}
			return c
		}(),
		func() Chain {
			c := def("prune-evidence", "Delete the evidence files nothing references (rpt evidence prune)")
			c.Steps = []Step{{Run: `rpt evidence prune --yes`}}
			return c
		}(),
	}
	return builtins
}

// FindChain returns the chain with name.
func FindChain(chains []Chain, name string) (Chain, bool) {
	for _, c := range chains {
		if c.Name == name {
			return c, true
		}
	}
	return Chain{}, false
}
