// A chain's parameter form: defaults, required fields, pickers and paste.
package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/run"
)

type formThen uint8

const (
	formRunChain formThen = iota
	formPluginSettings
)

type formState struct {
	Chain config.Chain
	Form  *tui.Form
	Then  formThen
	Rev   string
}

// newForm starts a chain's form at the defaults.
func newForm(chain config.Chain) *formState {
	fields := make([]tui.Field, 0, len(chain.Params))
	for _, p := range chain.Params {
		f := tui.Field{Name: p.Name, Label: p.Name, Required: p.Required()}
		switch p.Kind {
		case config.KindText:
			f.Kind = tui.FieldText
		case config.KindFile:
			f.Kind = tui.FieldFile
		case config.KindScope:
			f.Kind = tui.FieldScope
		case config.KindChoice:
			f.Kind = tui.FieldChoice
			f.Options = p.Options
		case config.KindFlag:
			f.Kind = tui.FieldFlag
		}
		if p.HasDefault {
			f.Default = p.Default
		}
		fields = append(fields, f)
	}
	return &formState{Chain: chain, Form: tui.NewForm(fields)}
}

// fill gives fields values by parameter name, as set-severity starts at the
// finding's own level.
func (f *formState) fill(values []tui.KeyValue) {
	for _, kv := range values {
		for i, p := range f.Chain.Params {
			if p.Name == kv.Name {
				f.Form.SetValue(i, kv.Value)
			}
		}
	}
}

// formKey handles a key in the open form.
func (a *App) formKey(msg tea.KeyPressMsg) {
	f := a.Palette.Form
	if f == nil {
		return
	}
	switch f.Form.Update(msg) {
	case tui.OutcomeStay:
	case tui.OutcomeBack:
		if a.Palette.FormAlone {
			a.Palette = nil
		} else {
			a.Palette.Form = nil
		}
	case tui.OutcomePick:
		kind := f.Chain.Params[f.Form.Field()].Kind
		target := pickField
		if kind == config.KindScope {
			target = pickScope
		}
		a.pickFile(target)
	case tui.OutcomeRun:
		a.Palette.Form = nil
		a.Palette = nil
		if f.Then == formPluginSettings {
			a.editPluginSettings(f.Form.Value(0), f.Rev)
			return
		}
		a.runChain(f)
	}
}

// formLabel is the run's name, then each non-empty value.
func formLabel(f *formState) string {
	return f.Form.Label(f.Chain.Name)
}

func (a *App) chooseChain(chain config.Chain, values []tui.KeyValue) {
	form := newForm(chain)
	form.fill(a.rememberedValues(chain))
	form.fill(values)
	if len(chain.Params) == 0 {
		if a.Palette != nil {
			a.Palette = nil
		}
		a.runChain(form)
		return
	}
	if a.Palette == nil {
		a.Palette = &paletteState{P: tui.Palette{Prefix: "report"}, FormAlone: true}
	}
	a.Palette.Form = form
}

// runChain starts a chain's steps with its form's values.
func (a *App) runChain(f *formState) {
	env := make([]string, 0, len(f.Chain.Params))
	values := f.Form.Env()
	for _, kv := range values {
		env = append(env, kv.Name+"="+kv.Value)
	}
	a.rememberValues(f)
	a.startSteps("chain "+f.Chain.Name, formLabel(f), f.Chain.Steps, env, f.Chain, values)
}

// startSteps runs steps as one chain in a scratch folder.
func (a *App) startSteps(invocation, label string, steps []config.Step, env []string, chain config.Chain, values []tui.KeyValue) *Entry {
	scratch, err := run.NewScratch()
	if err != nil {
		a.toast = "could not start " + label + ": no scratch folder: " + err.Error()
		return nil
	}
	launch := run.StepsLaunch(steps, env, a.Root, scratch)
	display := Pane()
	if chain.Display == config.Takeover {
		display = TakeOver(Emulated)
		if chain.Takeover == config.Raw {
			display = TakeOver(Raw)
		}
	}
	e, err := a.spawnLaunch(label, launch, display, scratch)
	if err != nil {
		_ = scratch.Remove()
		a.toast = err.Error()
		return nil
	}
	for _, path := range launch.ResultFiles {
		if path != "" {
			e.ResultFile = path
			break
		}
	}
	e.Ephemeral = chain.Ephemeral
	e.Invocation = invocation
	e.Chain = chain.Name
	e.ChainNotify = chain.Notify
	e.ParamValues = append([]tui.KeyValue(nil), values...)
	for _, kv := range values {
		e.Params = append(e.Params, kv.Name+"="+kv.Value)
	}
	if chain.BuiltIn {
		switch chain.Name {
		case "new-finding", "new-page":
			e.SelectNew = a.noteNewItems(chain.Name)
		}
		e.RevGuard = a.revGuard(chain)
	}
	a.used(invocation)
	return e
}

// noteNewItems notes the finding or page IDs before a new-* run starts.
func (a *App) noteNewItems(chain string) *selectNew {
	n := &selectNew{Pages: chain == "new-page"}
	if n.Pages {
		for _, p := range a.Report.Pages {
			n.Before = append(n.Before, p.ID)
		}
	} else {
		for _, f := range a.Report.Findings {
			n.Before = append(n.Before, f.ID)
		}
	}
	return n
}

// revGuard is what a guarded built-in chain changes, as it starts.
func (a *App) revGuard(chain config.Chain) *revGuard {
	if !chain.BuiltIn {
		return nil
	}
	var vars []string
	switch chain.Name {
	case "set-severity", "remove-finding":
		vars = []string{"REPORT_FINDING_ID"}
	case "remove-page":
		vars = []string{"REPORT_PAGE_ID"}
	case "add-evidence":
		vars = []string{"REPORT_FINDING_ID", "REPORT_PAGE_ID"}
	case "remove-scope":
		vars = []string{"REPORT_SCOPE_ID"}
	default:
		return nil
	}
	for _, kv := range a.SelectionEnv() {
		name, value, ok := splitEnv(kv)
		if !ok {
			continue
		}
		for _, want := range vars {
			if name == want {
				return &revGuard{Chain: chain.Name, ID: value}
			}
		}
	}
	return nil
}

func splitEnv(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

// used notes a command as used this session and in the report's history.
func (a *App) used(id string) {
	if a.History != nil {
		a.History.NoteUsed(id)
	}
	a.Recent = append([]string{id}, a.Recent...)
	seen := map[string]bool{}
	kept := a.Recent[:0]
	for _, r := range a.Recent {
		if seen[r] {
			continue
		}
		seen[r] = true
		kept = append(kept, r)
		if len(kept) == 50 {
			break
		}
	}
	a.Recent = kept
}

// runLine runs a plugin or report command's line as a one-step chain, keeping
// the argument text so rerun can open the same line.
func (a *App) runLine(id, line, argName, args string) {
	e := a.startSteps(id, line, []config.Step{{Run: line}}, nil, config.Chain{Name: id}, nil)
	if e != nil {
		e.Chain = ""
		e.ArgName = argName
		e.Args = args
	}
}
