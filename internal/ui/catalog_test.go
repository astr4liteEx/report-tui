package ui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/astr4liteEx/chainkit/tui"
)

// TestCatalogOwnedHere pins the action names users' key configs and the old
// key guide wrote. Moving the catalog out of chainkit must not rename one.
func TestCatalogOwnedHere(t *testing.T) {
	var names []string
	for _, d := range Catalog() {
		names = append(names, string(d.Action))
	}
	for _, want := range []string{
		"view_findings", "view_pages", "view_scope", "view_evidence",
		"validate", "edit", "rerun", "kill_or_delete", "takeover",
		"new-finding", "set-severity", "remove-finding", "new-page",
		"remove-page", "add-scope", "remove-scope", "add-evidence",
		"check", "prune-evidence", "leave_run", "toggle_takeover",
		"theme", "reload-config", "clear-history", "export-transcript",
		"fix-keys", "plugin-settings",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("catalog lost the action %q", want)
		}
	}
	if !reflect.DeepEqual(RptTUICatalog(), Catalog()) {
		t.Error("the deprecated catalog alias differs from Catalog")
	}
	b := tui.NewBindings(Catalog(), []tui.Setting{
		{Action: ActionSetSeverity, Keys: []string{"S"}},
	}, nil)
	if len(b.Troubles) != 0 {
		t.Fatalf("rebinding the old action name: %v", b.Troubles)
	}
	if got := b.Written(ActionSetSeverity); got != "S" {
		t.Errorf("rebound set-severity = %q", got)
	}
}
