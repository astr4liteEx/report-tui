// The key guide: clashes and unreadable keys are fixed one at a time, and
// the fix is saved to config.yaml when that can be done safely.
package ui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
)

type guideState struct {
	Skipped  []tui.Trouble
	Sel      int
	Pressing *guideFix
	Refused  string
}

type guideFix struct {
	Chain  string
	Action tui.Action
	Old    tui.Key
	HasOld bool
	Unbind bool
}

// troubleSide says whether a trouble names an action or a chain that can be
// fixed.
func troubleSide(t tui.Trouble) (action tui.Action, chain string, ok bool) {
	switch t.Kind {
	case tui.TroubleClash, tui.TroubleBadKey:
		if t.Action != "" {
			return t.Action, "", true
		}
		if t.Chain != "" {
			return "", t.Chain, true
		}
	case tui.TroubleNotOneByte:
		return tui.ActionToggleTakeover, "", true
	}
	return "", "", false
}

// fixableTroubles are the key problems the guide can fix; an included chain's
// hotkey and an unknown action cannot be fixed here.
func (a *App) fixableTroubles() []tui.Trouble {
	var out []tui.Trouble
	for _, t := range a.Bindings.Troubles {
		if _, _, ok := troubleSide(t); ok {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) openGuide() {
	if len(a.fixableTroubles()) > 0 {
		a.Guide = &guideState{}
		a.Palette = nil
	}
}

func (a *App) guideTrouble() (tui.Trouble, int, bool) {
	if a.Guide == nil {
		return tui.Trouble{}, 0, false
	}
	var left []tui.Trouble
	for _, t := range a.fixableTroubles() {
		skipped := false
		for _, s := range a.Guide.Skipped {
			if sameTrouble(s, t) {
				skipped = true
				break
			}
		}
		if !skipped {
			left = append(left, t)
		}
	}
	if len(left) == 0 {
		return tui.Trouble{}, 0, false
	}
	return left[0], len(left), true
}

func sameTrouble(a, b tui.Trouble) bool {
	return a.Kind == b.Kind && a.Action == b.Action && a.Other == b.Other &&
		a.Chain == b.Chain && a.OtherChain == b.OtherChain && a.Key == b.Key &&
		a.Written == b.Written && a.File == b.File
}

// guideOptions lists ways to fix one trouble: a rebind and an unbind.
func guideOptions(t tui.Trouble) []guideFix {
	action, chain, ok := troubleSide(t)
	if !ok {
		return nil
	}
	old, hasOld := t.Key, t.Key.String() != ""
	fixes := []guideFix{{Chain: chain, Action: action, Old: old, HasOld: hasOld}}
	fixes = append(fixes, guideFix{Chain: chain, Action: action, Old: old, HasOld: hasOld, Unbind: true})
	return fixes
}

func (a *App) guideOptionLabel(t tui.Trouble, fix guideFix, at int) string {
	if fix.Chain != "" {
		if fix.Unbind {
			return "leave chain " + fix.Chain + " without a hotkey"
		}
		return "give chain " + fix.Chain + " another key"
	}
	if fix.Unbind {
		if fix.HasOld {
			return fmt.Sprintf("drop %s from %s (keep its default)", fix.Old.String(), fix.Action)
		}
		return fmt.Sprintf("keep %s on its default", fix.Action)
	}
	if fix.HasOld {
		return fmt.Sprintf("give %s another key instead of %s", fix.Action, fix.Old.String())
	}
	return fmt.Sprintf("give %s a key", fix.Action)
}

func (a *App) guideKey(msg tea.KeyPressMsg) {
	trouble, _, ok := a.guideTrouble()
	if !ok {
		a.Guide = nil
		return
	}
	g := a.Guide
	if g.Pressing != nil {
		if msg.Code == tea.KeyEsc {
			g.Pressing = nil
			g.Refused = ""
			return
		}
		a.tryFix(trouble, *g.Pressing, tui.KeyFrom(msg))
		if _, _, ok := a.guideTrouble(); !ok {
			a.Guide = nil
		}
		return
	}
	opts := guideOptions(trouble)
	switch msg.Code {
	case tea.KeyEsc:
		g.Skipped = append(g.Skipped, trouble)
		g.Sel, g.Refused = 0, ""
	case tea.KeyUp:
		if g.Sel > 0 {
			g.Sel--
		}
	case tea.KeyDown:
		if g.Sel < len(opts)-1 {
			g.Sel++
		}
	case tea.KeyEnter:
		if g.Sel >= 0 && g.Sel < len(opts) {
			fix := opts[g.Sel]
			if !fix.Unbind {
				g.Pressing = &fix
				g.Refused = ""
			} else {
				a.tryFix(trouble, fix, tui.Key{})
			}
		}
	case tea.KeySpace:
		if len(opts) > 0 && msg.Mod&tea.ModCtrl == 0 {
			g.Pressing = &opts[0]
			g.Refused = ""
		}
	default:
		if text, ok := compactKey(msg); ok {
			switch text {
			case "j":
				if g.Sel < len(opts)-1 {
					g.Sel++
				}
			case "k":
				if g.Sel > 0 {
					g.Sel--
				}
			}
		}
	}
	if _, _, ok := a.guideTrouble(); !ok {
		a.Guide = nil
	}
}

// tryFix applies a fix unless it leaves the problem or makes a new one.
func (a *App) tryFix(trouble tui.Trouble, fix guideFix, newKey tui.Key) {
	chains, settings := a.fixed(fix, newKey)
	before := a.Bindings.Troubles
	hotkeys := make([]tui.Hotkey, 0, len(chains))
	for _, c := range chains {
		if c.Key != "" {
			hotkeys = append(hotkeys, tui.Hotkey{Name: c.Name, Key: c.Key})
		}
	}
	after := tui.NewBindings(tui.RptTUICatalog(), toSettings(settings), hotkeys)
	for _, t := range after.Troubles {
		if _, _, ok := troubleSide(t); !ok {
			continue
		}
		if sameTrouble(t, trouble) || !troubleIn(before, t) {
			if a.Guide != nil {
				a.Guide.Refused = t.Reason()
			}
			return
		}
	}
	a.Chains = chains
	a.KeySettings = settings
	a.rebind()
	if a.Guide != nil {
		a.Guide.Skipped = append([]tui.Trouble(nil), a.Guide.Skipped...)
		a.Guide.Sel, a.Guide.Pressing, a.Guide.Refused = 0, nil, ""
	}
	a.saveGuideFix(fix, newKey)
}

func troubleIn(list []tui.Trouble, t tui.Trouble) bool {
	for _, x := range list {
		if sameTrouble(x, t) {
			return true
		}
	}
	return false
}

func toSettings(settings []config.KeySetting) []tui.Setting {
	out := make([]tui.Setting, 0, len(settings))
	for _, s := range settings {
		out = append(out, tui.Setting{Action: tui.Action(s.Action), Keys: s.Keys})
	}
	return out
}

// fixed builds the chains and keys: with the fix applied.
func (a *App) fixed(fix guideFix, newKey tui.Key) ([]config.Chain, []config.KeySetting) {
	chains := append([]config.Chain(nil), a.Chains...)
	settings := append([]config.KeySetting(nil), a.KeySettings...)
	if fix.Chain != "" {
		for i := range chains {
			if chains[i].Name == fix.Chain {
				if fix.Unbind {
					chains[i].Key = ""
				} else {
					chains[i].Key = newKey.String()
				}
				break
			}
		}
		return chains, settings
	}
	at := -1
	for i := range settings {
		if settings[i].Action == string(fix.Action) {
			at = i
			break
		}
	}
	var keys []string
	if at >= 0 {
		keys = append(keys, settings[at].Keys...)
	} else {
		for _, d := range tui.RptTUICatalog() {
			if d.Action == fix.Action {
				keys = append(keys, d.Defaults...)
				break
			}
		}
	}
	if !fix.Unbind {
		if fix.HasOld {
			replaced := false
			for i, k := range keys {
				if parsed, err := tui.ParseKey(k); err == nil && parsed == fix.Old {
					keys[i] = newKey.String()
					replaced = true
					break
				}
			}
			if !replaced {
				keys = append(keys, newKey.String())
			}
		} else {
			keys = []string{newKey.String()}
		}
	} else {
		if fix.HasOld {
			var kept []string
			for _, k := range keys {
				if parsed, err := tui.ParseKey(k); err == nil && parsed == fix.Old {
					continue
				}
				kept = append(kept, k)
			}
			keys = kept
			if len(keys) == 0 && at >= 0 {
				settings = append(settings[:at], settings[at+1:]...)
				return chains, settings
			}
		} else {
			if at >= 0 {
				settings = append(settings[:at], settings[at+1:]...)
			}
			return chains, settings
		}
	}
	switch {
	case at >= 0:
		settings[at].Keys = keys
	default:
		settings = append(settings, config.KeySetting{Action: string(fix.Action), Keys: keys})
	}
	return chains, settings
}

func (a *App) saveGuideFix(fix guideFix, newKey tui.Key) {
	if fix.Chain != "" {
		key := ""
		if !fix.Unbind {
			key = newKey.String()
		}
		byHand := "under chain " + fix.Chain + ", write `key: " + key + "`"
		if key == "" {
			byHand = "remove `key:` from chain " + fix.Chain
		}
		a.editConfig(func(text string) (string, bool) { return config.SetChainKey(text, fix.Chain, key) }, byHand)
		return
	}
	at := -1
	for i := range a.KeySettings {
		if a.KeySettings[i].Action == string(fix.Action) {
			at = i
			break
		}
	}
	var keys []string
	bound := at >= 0
	if at >= 0 {
		keys = append(keys, a.KeySettings[at].Keys...)
	}
	byHand := fmt.Sprintf("under keys:, write `%s: %s`", fix.Action, config.YAMLKeys(keys))
	if !bound {
		byHand = "remove `" + string(fix.Action) + "` from keys:"
	}
	a.editConfig(func(text string) (string, bool) {
		return config.SetActionKeys(text, string(fix.Action), keys, bound)
	}, byHand)
}

// guideView draws the one problem and its choices.
func (a *App) guideView(width int) []string {
	trouble, left, ok := a.guideTrouble()
	if !ok {
		return nil
	}
	lines := []string{
		a.Theme.Error("key trouble") + "  " + a.Theme.Muted(fmt.Sprintf("%d to fix", left)),
		"",
		"  " + trouble.String(),
		"",
	}
	opts := guideOptions(trouble)
	for i, fix := range opts {
		marker := "  "
		if i == a.Guide.Sel {
			marker = "› "
		}
		lines = append(lines, marker+a.guideOptionLabel(trouble, fix, i))
	}
	if a.Guide.Pressing != nil {
		lines = append(lines, "", a.Theme.Accent("press the new key (esc cancels)"))
	}
	if a.Guide.Refused != "" {
		lines = append(lines, "", a.Theme.Error(a.Guide.Refused))
	}
	lines = append(lines, "", a.Theme.Muted("j/k choose · enter fix · esc skip for this session"))
	return lines
}
