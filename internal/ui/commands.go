// Listing report's built-ins and plugins in the background, and the palette rows
// they give.
package ui

import (
	"strings"

	"github.com/astr4liteEx/chainkit/record"
	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/report"
)

type commandResult struct {
	commands report.Commands
	err      error
}

// commandListing is the background `report help --json`.
type commandListing struct {
	Ready  bool
	Failed bool
	Error  string
	report.Commands
	ch chan commandResult
}

func newCommandListing(client *report.Client) *commandListing {
	l := &commandListing{ch: make(chan commandResult, 1)}
	if client == nil {
		l.Ready, l.Failed = true, true
		l.Error = "no report to ask"
		return l
	}
	go func() {
		commands, err := client.Commands()
		l.ch <- commandResult{commands: commands, err: err}
	}()
	return l
}

// BuiltinNames are the built-in names last listed.
func (l *commandListing) BuiltinNames() []string {
	var out []string
	for _, c := range l.Builtins {
		out = append(out, c.Name)
	}
	return out
}

// PluginNames are the plugin names last listed.
func (l *commandListing) PluginNames() []string {
	var out []string
	for _, c := range l.Plugins {
		out = append(out, c.Name)
	}
	return out
}

// startCommandListing asks report again, keeping the names already known until
// the answer is in.
func (a *App) startCommandListing() {
	old := a.commands
	l := newCommandListing(a.Client)
	if old != nil && old.Ready {
		l.Ready = true
		l.Commands = old.Commands
	}
	a.commands = l
}

// pollCommands takes the answer once it arrives, then leaves out chains named
// like an report built-in or a plugin and says why.
func (a *App) pollCommands() bool {
	l := a.commands
	if l == nil || (l.Ready && l.Failed) || l.ch == nil {
		return false
	}
	select {
	case res := <-l.ch:
		l.ch = nil
		if res.err != nil {
			l.Failed, l.Ready = true, true
			l.Error = res.err.Error()
			a.pushToast("could not list report's commands and plugins: " + l.Error)
			return true
		}
		l.Ready, l.Commands = true, res.commands
		l.Failed, l.Error = false, ""
		cfg := a.Config
		before := len(cfg.Errors)
		config.DropChainsNamedLikeCommands(&cfg, l.BuiltinNames())
		a.dropChainsNamedLike(&cfg, l.PluginNames())
		a.Config = cfg
		a.Chains = cfg.Chains
		if len(cfg.Errors) > before {
			a.pushToast(strings.Join(cfg.Errors[before:], "; "))
		}
		a.rebind()
		// Newly dropped chains may free hotkeys; key clashes now open the guide.
		if len(a.fixableTroubles()) > 0 {
			a.openGuide()
		}
		a.warnCheckers()
		return true
	default:
		return false
	}
}

// dropChainsNamedLike leaves out chains named like a plugin, with a message.
func (a *App) dropChainsNamedLike(cfg *config.Config, plugins []string) {
	kept := cfg.Chains[:0]
	var messages []string
	for _, c := range cfg.Chains {
		if contains(plugins, c.Name) {
			messages = append(messages, c.From()+"chain "+c.Name+": named like the plugin "+c.Name+"; left out")
			continue
		}
		kept = append(kept, c)
	}
	cfg.Chains = kept
	if len(messages) > 0 {
		a.pushToast(strings.Join(messages, "; "))
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// pluginEntry is one plugin's palette row.
func pluginEntry(c record.Command) tui.Entry {
	io := ""
	if c.Input != "" || c.Output != "" {
		in, out := c.Input, c.Output
		if in == "" {
			in = "?"
		}
		if out == "" {
			out = "?"
		}
		io = in + " → " + out
	}
	return tui.Entry{Kind: tui.PluginKind, Name: c.Name, Summary: c.Summary, IO: io, Args: c.Usage}
}
