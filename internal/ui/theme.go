// Theme switching and the colours runs are told about.
package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/run"
)

type themePicker struct {
	Names []string
	Sel   int
}

func (a *App) openThemePicker() {
	names, problems := tui.ThemeNames(a.ConfigDir)
	for _, p := range problems {
		a.pushToast(p)
	}
	sel := 0
	if s := a.ThemeSetting; s != nil {
		for i, n := range names {
			if n == s.Name {
				sel = i
				break
			}
		}
	}
	a.ThemePicker = &themePicker{Names: names, Sel: sel}
	a.Palette = nil
}

func (a *App) themePickerKey(msg tea.KeyPressMsg) {
	p := a.ThemePicker
	last := len(p.Names) - 1
	ctrl := msg.Mod&tea.ModCtrl != 0
	switch msg.Code {
	case tea.KeyDown:
		if p.Sel < last {
			p.Sel++
		}
	case tea.KeyUp:
		if p.Sel > 0 {
			p.Sel--
		}
	case tea.KeySpace:
		if !ctrl {
			// space is not a theme command
		}
	case tea.KeyEsc:
		a.ThemePicker = nil
		a.applyTheme()
		return
	case tea.KeyEnter:
		name := p.Names[p.Sel]
		a.ThemePicker = nil
		a.keepTheme(name)
		return
	default:
		if ctrl {
			return
		}
		if text, ok := compactKey(msg); ok {
			switch text {
			case "j":
				if p.Sel < last {
					p.Sel++
				}
			case "k":
				if p.Sel > 0 {
					p.Sel--
				}
			}
		}
	}
	a.previewTheme(p.Names[p.Sel])
}

func (a *App) previewTheme(name string) {
	setting := a.themeWith(name)
	a.showTheme(setting)
}

func (a *App) themeWith(name string) *config.ThemeSetting {
	if a.ThemeSetting != nil && a.ThemeSetting.IsMap {
		spec := a.ThemeSetting.Value(name)
		return &config.ThemeSetting{Name: name, Spec: spec, IsMap: true}
	}
	return &config.ThemeSetting{Name: name}
}

func (a *App) showTheme(setting *config.ThemeSetting) {
	var theme tui.Theme
	var problems []string
	if setting == nil {
		theme, problems = tui.ThemeByName("", a.ConfigDir, a.Profile)
	} else if setting.IsMap {
		theme, problems = tui.ThemeFromSpec(setting.Spec, a.ConfigDir, a.Profile)
	} else {
		theme, problems = tui.ThemeByName(setting.Name, a.ConfigDir, a.Profile)
	}
	a.Theme = theme
	if len(problems) > 0 {
		a.pushToast(strings.Join(problems, "; "))
	}
}

// keepTheme uses name from now on and writes only theme: to config.yaml.
func (a *App) keepTheme(name string) {
	setting := a.themeWith(name)
	a.showTheme(setting)
	a.ThemeSetting = setting
	a.Config.Theme = setting
	byHand := "write `theme: " + name + "`"
	if setting.IsMap {
		byHand = "under theme:, write `base: " + name + "`"
	}
	a.editConfig(func(text string) (string, bool) { return config.SetTheme(text, name) }, byHand)
}

// runColors is the foreground and background a run is told about. A default
// theme colour cannot be known, so it answers as charm's.
func (a *App) runColors() run.Colors {
	fore := rgbOf(a.Theme.Colour(tui.TokenText))
	back := a.runBackground()
	return run.Colors{FG: fore, BG: back}
}

func rgbOf(c tui.Colour) run.RGB {
	if c.IsDefault() {
		return run.RGB{R: 0xdd, G: 0xdd, B: 0xdd}
	}
	s := c.String()
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		if n, err := strconv.ParseUint(s[1:], 16, 24); err == nil {
			return run.RGB{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n)}
		}
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		r, g, b := xtermRGB(n)
		return run.RGB{R: uint8(r), G: uint8(g), B: uint8(b)}
	}
	return run.RGB{R: 0xdd, G: 0xdd, B: 0xdd}
}

// rgbOfBackground answers as charm's when the theme's bg is default, so use
// the charm background instead of the foreground.
func (a *App) runBackground() run.RGB {
	c := a.Theme.Colour(tui.TokenBg)
	if c.IsDefault() {
		return run.RGB{R: 0x1a, G: 0x1a, B: 0x24}
	}
	return rgbOf(c)
}

func xtermRGB(i int) (int, int, int) {
	base := [16][3]int{
		{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
		{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}
	if i < 16 {
		return base[i][0], base[i][1], base[i][2]
	}
	if i < 232 {
		n := i - 16
		level := []int{0, 95, 135, 175, 215, 255}
		return level[n/36], level[n/6%6], level[n%6]
	}
	g := 8 + 10*(i-232)
	return g, g, g
}

// themeView draws the picker's names.
func (a *App) themeView() []string {
	if a.ThemePicker == nil {
		return nil
	}
	lines := []string{a.Theme.Accent("theme") + "  " + a.Theme.Muted("enter keeps · esc restores"), ""}
	for i, name := range a.ThemePicker.Names {
		marker := "  "
		if i == a.ThemePicker.Sel {
			marker = "› "
		}
		line := marker + name
		if i == a.ThemePicker.Sel {
			line = a.Theme.Selected().Render(line)
		} else {
			line = a.Theme.Muted(line)
		}
		lines = append(lines, line)
	}
	return lines
}
