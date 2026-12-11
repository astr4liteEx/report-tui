// Loading, resolving, saving and reloading config.yaml, its chains.d files and
// theme files. A mistake never stops startup: it is a toast, the affected
// setting keeps its default, and a broken chain is left out.
package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/atomicfile"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/lockfile"
)

// configStamps records the mtimes of config.yaml, chains.d and theme files as
// last read. Files are never watched; a run's end is when they are checked.
type configStamps map[string]time.Time

// DefaultConfigPath is $XDG_CONFIG_HOME/report-tui/config.yaml, else
// ~/.config/report-tui/config.yaml.
func DefaultConfigPath() string {
	return config.Path(os.Getenv("XDG_CONFIG_HOME"), os.Getenv("HOME"))
}

// installConfig applies cfg and path to the app: chains, keys, file picker,
// theme and settings, then the theme and bindings. Errors join the toast.
func (a *App) installConfig(cfg config.Config, path string) {
	a.ConfigPath = path
	a.Config = cfg
	a.CheckerWarned = ""
	a.Chains = append([]config.Chain(nil), cfg.Chains...)
	a.KeySettings = append([]config.KeySetting(nil), cfg.Keys...)
	a.FilePicker = cfg.FilePicker
	a.ThemeSetting = cfg.Theme
	a.ConfigDir = ""
	if path != "" {
		a.ConfigDir = filepath.Dir(path)
	}
	a.applyTheme()
	a.rebind()
	var errors []string
	errors = append(errors, cfg.Errors...)
	for _, t := range a.Bindings.Troubles {
		if t.Kind == tui.TroubleIncluded {
			continue
		}
		if _, _, ok := troubleSide(t); !ok {
			errors = append(errors, t.String())
		}
	}
	if len(errors) > 0 {
		a.pushToast(strings.Join(errors, "; "))
	}
	a.noteConfigFiles()
	if a.Client != nil {
		a.startCommandListing()
	}
	if a.commands != nil && a.commands.Ready {
		a.warnCheckers()
	}
	if len(a.fixableTroubles()) > 0 {
		a.openGuide()
	}
}

// applyTheme resolves the configured theme.
func (a *App) applyTheme() {
	var theme tui.Theme
	var problems []string
	switch {
	case a.ThemeSetting == nil:
		theme, problems = tui.ThemeByName("", a.ConfigDir, a.Profile)
	case a.ThemeSetting.IsMap:
		theme, problems = tui.ThemeFromSpec(a.ThemeSetting.Spec, a.ConfigDir, a.Profile)
	default:
		theme, problems = tui.ThemeByName(a.ThemeSetting.Name, a.ConfigDir, a.Profile)
	}
	a.Theme = theme
	if a.ConfigDir != "" {
		_, reserved := tui.ThemeNames(a.ConfigDir)
		problems = append(problems, reserved...)
	}
	if len(problems) > 0 {
		a.pushToast(strings.Join(problems, "; "))
	}
}

// rebind rebuilds the live keys from keys: and the chain hotkeys.
func (a *App) rebind() {
	var hotkeys []tui.Hotkey
	for _, c := range a.Chains {
		if c.Key != "" {
			hotkeys = append(hotkeys, tui.Hotkey{Name: c.Name, Key: c.Key})
		}
	}
	a.Bindings = tui.NewBindings(tui.RptTUICatalog(), a.settings(), hotkeys)
	// A chain from chains.d that lost its hotkey is reported, never offered
	// to the key guide: that only edits config.yaml.
	included := map[string]string{}
	for _, c := range a.Chains {
		if c.Source != "" {
			included[c.Name] = c.Source
		}
	}
	for i := range a.Bindings.Troubles {
		t := &a.Bindings.Troubles[i]
		if file, ok := included[t.Chain]; ok {
			reason := t.Reason()
			t.Kind = tui.TroubleIncluded
			t.File = file
			t.Why = reason
		}
	}
	// An included chain's broken hotkey is a message, not a key-guide fix.
	seen := map[string]bool{}
	for _, t := range a.Bindings.Troubles {
		if t.Kind != tui.TroubleIncluded {
			continue
		}
		msg := t.File + ": chain " + t.Chain + ": " + t.Why + " (loaded without its hotkey)"
		if seen[msg] {
			continue
		}
		seen[msg] = true
		a.pushToast(msg)
	}
	a.applyToggle()
}

func (a *App) settings() []tui.Setting {
	out := make([]tui.Setting, 0, len(a.KeySettings))
	for _, s := range a.KeySettings {
		out = append(out, tui.Setting{Action: tui.Action(s.Action), Keys: s.Keys})
	}
	return out
}

func (a *App) applyToggle() {
	if a.Terminal == nil {
		return
	}
	var toggle []byte
	for _, k := range a.Bindings.Keys(tui.ActionToggleTakeover) {
		if b, ok := k.Byte(); ok {
			toggle = append(toggle, b)
		}
	}
	if len(toggle) > 0 {
		a.Terminal.SetToggle(toggle)
	}
}

func (a *App) pushToast(msg string) {
	if msg == "" {
		return
	}
	if a.toast == "" {
		a.toast = msg
	} else {
		a.toast += "; " + msg
	}
}

// noteConfigFiles records the files as read now.
func (a *App) noteConfigFiles() {
	a.ConfigStamps = configStamps{}
	if a.ConfigPath == "" {
		return
	}
	for _, path := range a.configFiles() {
		if fi, err := os.Stat(path); err == nil {
			a.ConfigStamps[path] = fi.ModTime()
		}
	}
}

func (a *App) configFiles() []string {
	if a.ConfigPath == "" {
		return nil
	}
	files := []string{a.ConfigPath}
	files = append(files, config.IncludedFiles(a.ConfigDir)...)
	if entries, err := os.ReadDir(filepath.Join(a.ConfigDir, "themes")); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
				files = append(files, filepath.Join(a.ConfigDir, "themes", e.Name()))
			}
		}
	}
	return files
}

// configChanged reports whether a config, chains.d or theme file changed.
func (a *App) configChanged() bool {
	if a.ConfigPath == "" {
		return false
	}
	files := a.configFiles()
	if len(files) != len(a.ConfigStamps) {
		return true
	}
	for _, path := range files {
		was, ok := a.ConfigStamps[path]
		fi, err := os.Stat(path)
		if !ok || err != nil {
			return true
		}
		if !fi.ModTime().Equal(was) {
			return true
		}
	}
	return false
}

// noteOwnWrite records the TUI's own edit, which needs no reload.
func (a *App) noteOwnWrite(path string) {
	if fi, err := os.Stat(path); err == nil {
		a.ConfigStamps[path] = fi.ModTime()
	}
}

// reloadConfig reads config.yaml, chains.d and themes again, and lists report's
// plugins again. Live runs are untouched; history: changes wait for the next
// start.
func (a *App) reloadConfig() {
	if a.ConfigPath == "" {
		a.toast = "no config file to reload"
		return
	}
	oldHistory := a.Config.History
	cfg := config.LoadFile(a.ConfigPath)
	if a.commands != nil && a.commands.Ready {
		config.DropChainsNamedLikeCommands(&cfg, a.commands.BuiltinNames())
		a.dropChainsNamedLike(&cfg, a.commands.PluginNames())
	}
	a.Config = cfg
	a.CheckerWarned = ""
	a.Chains = append([]config.Chain(nil), cfg.Chains...)
	a.KeySettings = append([]config.KeySetting(nil), cfg.Keys...)
	a.FilePicker = cfg.FilePicker
	a.ThemeSetting = cfg.Theme
	a.applyTheme()
	a.rebind()
	var errors []string
	errors = append(errors, cfg.Errors...)
	if cfg.History != oldHistory {
		errors = append(errors, "history: changes apply at the next start")
	}
	for _, t := range a.Bindings.Troubles {
		if t.Kind == tui.TroubleIncluded {
			continue
		}
		if _, _, ok := troubleSide(t); !ok {
			errors = append(errors, t.String())
		}
	}
	a.noteConfigFiles()
	a.startCommandListing()
	if len(errors) > 0 {
		a.pushToast(strings.Join(errors, "; "))
	}
	a.openGuide()
}

// editConfig applies edit to config.yaml, backing it up before the first
// write. When the file cannot be edited safely the change lasts the session
// and a toast says how to make it by hand.
func (a *App) editConfig(edit func(string) (string, bool), byHand string) {
	if a.ConfigPath == "" {
		a.pushToast("kept for this session (no config file); to keep it, " + byHand)
		return
	}
	locked := false
	err := lockfile.With(a.ConfigPath+".lock", func() error {
		locked = true
		data, err := os.ReadFile(a.ConfigPath)
		if err != nil {
			a.pushToast("kept for this session (config.yaml can't be read); to keep it, " + byHand)
			return nil
		}
		changed, ok := edit(string(data))
		if !ok {
			a.pushToast("kept for this session (config.yaml can't be edited safely); to keep it, " + byHand)
			return nil
		}
		if !a.BackedUp {
			mode := os.FileMode(0o600)
			if fi, err := os.Stat(a.ConfigPath); err == nil {
				mode = fi.Mode().Perm()
			}
			if err := atomicfile.WriteFile(a.ConfigPath+".bak", data, mode); err != nil {
				a.pushToast("could not back up config.yaml (" + err.Error() + "); to keep this, " + byHand)
				return nil
			}
			a.BackedUp = true
		}
		if err := atomicfile.WriteFile(a.ConfigPath, []byte(changed), 0o600); err != nil {
			a.pushToast("could not save config.yaml (" + err.Error() + "); to keep this, " + byHand)
			return nil
		}
		a.noteOwnWrite(a.ConfigPath)
		return nil
	})
	if err != nil && !locked {
		a.pushToast("kept for this session (config.yaml can't be locked: " + err.Error() + "); to keep this, " + byHand)
	}
}
