package report

import (
	"strings"
	"testing"
	"time"
)

func TestCommandsPartitionsBuiltinsAndDropsShadowedPlugins(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"help --json"*)
  echo '{"kind":"command","name":"finding","source":"builtin","summary":"Findings","usage":"report finding get <id>"}'
  echo '{"kind":"command","name":"greet","source":"extension","shadowed":false,"summary":"Say hello","usage":"report greet <name>","input":"text","output":"records"}'
  echo '{"kind":"command","name":"old","source":"extension","shadowed":true,"summary":"Old"}'
  exit 0;;
*) exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	commands, err := c.Commands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands.Builtins) != 1 || commands.Builtins[0].Name != "finding" {
		t.Fatalf("builtins = %+v", commands.Builtins)
	}
	if len(commands.Plugins) != 1 || commands.Plugins[0].Name != "greet" || commands.Plugins[0].Input != "text" {
		t.Fatalf("plugins = %+v", commands.Plugins)
	}
}

func TestConfigReadsPluginSectionsAndStartSettings(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"config get --lines --json"*)
  echo '{"kind":"config","rev":"r1","x-greet":{"enabled":true},"lines":{"file":"/tmp/report.yaml","keys":{"x-greet":{"line":7,"column":1}}}}'
  exit 0;;
*"config set --json --if-rev r1 x-greet {}"*) exit 0;;
*) echo "unexpected: $*" >&2; exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	cfg, err := c.Config()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rev != "r1" || !strings.Contains(string(cfg.Extra["x-greet"]), "enabled") {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg.Lines == nil || cfg.Lines.Keys["x-greet"].Line != 7 || !strings.HasSuffix(cfg.Lines.File, "report.yaml") {
		t.Fatalf("lines = %+v", cfg.Lines)
	}
	if err := c.StartPluginSettings("greet", "r1"); err != nil {
		t.Fatal(err)
	}
}

func TestStartPluginSettingsReportsARefusal(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"config set"*)
  echo '{"kind":"problem","level":"error","rule":"rev","message":"report.yaml changed since it was read","command":"config set"}'
  exit 1;;
*) exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	err := c.StartPluginSettings("greet", "old")
	if err == nil || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("err = %v", err)
	}
}

func TestHelpSuppliesSummaryUsageAndRoles(t *testing.T) {
	_, bin := fakeRpt(t, `case "$*" in
*"help --json"*) echo '{"kind":"command","name":"lint","source":"extension","summary":"Lint the report","usage":"report lint","roles":["checker"]}'; exit 0;;
*) exit 2;;
esac`)
	c := NewClient(bin, t.TempDir())
	c.Timeout = time.Second
	commands, err := c.Commands()
	if err != nil {
		t.Fatal(err)
	}
	if len(commands.Plugins) != 1 {
		t.Fatalf("plugins = %+v", commands.Plugins)
	}
	p := commands.Plugins[0]
	if p.Name != "lint" || p.Summary != "Lint the report" || p.Usage != "report lint" ||
		len(p.Roles) != 1 || p.Roles[0] != "checker" {
		t.Fatalf("command = %+v", p)
	}
}
