package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigExamplesLoadCleanly(t *testing.T) {
	text := `theme: light
file_picker: "fzf"
keys:
  palette: [":", ctrl-k]
  validate: null
history: { dir: ~/.local/state/report-tui, max_runs: 200, max_days: 30, max_transcript_mib: 10 }
notify: { desktop: true, bell: false, after_secs: 30, command: null }
images: auto
chains:
  import-nessus:
    description: Parse a Nessus scan, match scope, add findings
    key: ctrl-n
    params:
      SCAN:   { kind: file, glob: "*.nessus", remember: true }
      STRICT: { kind: choice, options: [yes, no], default: no }
    steps:
      - report parse-nessus "$SCAN" > "$RUN_TMP/records.jsonl"
      - report scope match < "$RUN_TMP/records.jsonl" > "$RUN_TMP/scoped.jsonl"
      - report finding add < "$RUN_TMP/scoped.jsonl"
  pdf-draft:
    description: Validate, assemble and render a draft PDF
    params: { CLIENT: { kind: text, default: Acme } }
    steps:
      - { run: report validate, allow_failure: true }
      - report assemble | report render-pdf --client "$CLIENT"
`
	cfg := Load(text)
	if len(cfg.Errors) != 0 {
		t.Fatalf("errors: %v", cfg.Errors)
	}
	if cfg.Theme == nil || cfg.Theme.Name != "light" {
		t.Fatalf("theme = %+v", cfg.Theme)
	}
	if len(cfg.Chains) != 2 || cfg.Chains[0].Name != "import-nessus" {
		t.Fatalf("chains = %+v", cfg.Chains)
	}
	c := cfg.Chains[0]
	if c.Key != "ctrl-n" || len(c.Params) != 2 || !c.Params[0].Remember || c.Params[1].Default != "no" {
		t.Fatalf("chain = %+v", c)
	}
	if len(c.Steps) != 3 || !c.Steps[0].AllowFailure && c.Steps[0].Run == "" {
		t.Fatalf("steps = %+v", c.Steps)
	}
	if !cfg.Chains[1].Steps[0].AllowFailure || cfg.Chains[1].Steps[1].AllowFailure {
		t.Fatalf("allow_failure = %+v", cfg.Chains[1].Steps)
	}
	if cfg.FilePicker != "fzf" || cfg.History.MaxRuns != 200 || !cfg.Notify.Desktop || cfg.Notify.AfterSecs != 30 {
		t.Fatalf("settings = %+v", cfg)
	}
	if len(cfg.Keys) != 2 || len(cfg.Keys[0].Keys) != 2 || cfg.Keys[1].Keys != nil {
		t.Fatalf("keys = %+v", cfg.Keys)
	}
}

func TestYAML12BooleansAndForgivingErrors(t *testing.T) {
	cfg := Load(`images: yes
ephemeral_word:
  key: value
chains:
  good:
    steps: [echo yes]
`)
	if len(cfg.Errors) < 2 {
		t.Fatalf("errors = %v", cfg.Errors)
	}
	if cfg.Images != "auto" {
		t.Fatalf("images = %q", cfg.Images)
	}
	if len(cfg.Chains) != 1 || cfg.Chains[0].Steps[0].Run != "echo yes" {
		t.Fatalf("chains = %+v", cfg.Chains)
	}
	// Only true/false are booleans; yes is a word for a step, but a bad bool.
	cfg = Load("chains:\n  x:\n    ephemeral: yes\n    steps: [true]\n")
	if len(cfg.Errors) != 1 || !strings.Contains(cfg.Errors[0], "ephemeral: not true or false") {
		t.Fatalf("errors = %v", cfg.Errors)
	}
}

func TestOneErrorPerUnparseableFileAndNonMap(t *testing.T) {
	cfg := Load("chains: [oops\n")
	if len(cfg.Errors) != 1 || !strings.HasPrefix(cfg.Errors[0], "config.yaml:") {
		t.Fatalf("errors = %v", cfg.Errors)
	}
	cfg = Load("- a list\n")
	if len(cfg.Errors) != 1 || !strings.Contains(cfg.Errors[0], "not a map") {
		t.Fatalf("errors = %v", cfg.Errors)
	}
}

func TestChainRules(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"chains:\n  Bad:\n    steps: [x]\n", "name is lowercase"},
		{"chains:\n  ok:\n    steps: [x]\n    wat: 1\n", "unknown key `wat`"},
		{"chains:\n  ok:\n    description: x\n", "steps: missing"},
		{"chains:\n  ok:\n    steps: []\n", "steps: is empty"},
		{"chains:\n  ok:\n    steps: [x]\n    needs: host\n", "not one of finding, problem, page, any"},
		{"chains:\n  ok:\n    steps: [x]\n    display: full\n", "not one of pane, takeover"},
		{"chains:\n  ok:\n    steps: [x]\n    takeover: sixel\n", "not one of emulated, raw"},
		{"chains:\n  ok:\n    steps: [x]\n    params:\n      1X: {kind: text}\n", "not an environment variable name"},
		{"chains:\n  ok:\n    steps: [x]\n    params:\n      X: {kind: choice}\n", "a choice needs `options`"},
		{"chains:\n  ok:\n    steps: [x]\n    params:\n      X: {kind: choice, options: [a], default: b}\n", "not one of the options"},
		{"chains:\n  ok:\n    steps: [x]\n    params:\n      X: {kind: flag, default: maybe}\n", "yes or no"},
		{"chains:\n  ok:\n    steps: [x]\n    params:\n      X: {kind: nope}\n", "unknown kind"},
		{"chains:\n  ok:\n    steps: [x, {run: y, no: 1}]\n", "unknown key `no`"},
	}
	for _, c := range cases {
		cfg := Load(c.text)
		if len(cfg.Errors) != 1 || !strings.Contains(cfg.Errors[0], c.want) {
			t.Errorf("for %q errors = %v, want %q", c.text, cfg.Errors, c.want)
		}
	}
	// A broken chain costs only that chain.
	cfg := Load("chains:\n  bad:\n    steps: []\n  good:\n    steps: [echo]\n")
	if len(cfg.Errors) != 1 || len(cfg.Chains) != 1 || cfg.Chains[0].Name != "good" {
		t.Fatalf("errors=%v chains=%+v", cfg.Errors, cfg.Chains)
	}
}

func TestChainsDIncludesAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, "chains.d", name)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("10-a.yaml", "chains:\n  same:\n    description: first\n    steps: [a]\n  only-a:\n    steps: [a]\n")
	write("20-b.yml", "chains:\n  same:\n    steps: [b]\n  edit:\n    steps: [x]\n")
	write("30-c.yaml", "chains: {}\nextra: true\n")
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("chains:\n  same:\n    steps: []\n  own:\n    steps: [own]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := LoadFile(path)
	if len(cfg.Chains) != 2 || cfg.Chains[0].Name != "own" || cfg.Chains[1].Name != "only-a" {
		t.Fatalf("chains = %+v", cfg.Chains)
	}
	joined := strings.Join(cfg.Errors, "\n")
	for _, want := range []string{
		"chain same: steps: is empty",
		"10-a.yaml: chain same: config.yaml has a chain of that name",
		"20-b.yml: chain same: config.yaml has a chain",
		"20-b.yml: chain edit: only config.yaml can replace `edit`",
		"30-c.yaml: only `chains:`, `format:` and `requires:` belong here, not `extra`",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("errors lack %q:\n%s", want, joined)
		}
	}
}

func TestEditsKeepCommentsAndVerifyReadBack(t *testing.T) {
	text := `# my config
theme: charm # the default
keys:
  help: f1 # keep
chains:
  jump:
    description: go # comment
    steps: [echo]
`
	got, ok := SetTheme(text, "light")
	if !ok || !strings.Contains(got, "theme: light # the default") || !strings.Contains(got, "# my config") {
		t.Fatalf("theme edit = %q, %v", got, ok)
	}
	got, ok = SetActionKeys(got, "help", []string{"f2", "?"}, true)
	if !ok || !strings.Contains(got, "  help: [f2, '?'] # keep") {
		t.Fatalf("keys edit = %q, %v", got, ok)
	}
	got, ok = SetChainKey(got, "jump", "ctrl-j")
	if !ok || !strings.Contains(got, "    key: ctrl-j\n") || !strings.Contains(got, "description: go # comment") {
		t.Fatalf("chain edit = %q, %v", got, ok)
	}
	got, ok = SetChainKey(got, "jump", "")
	if !ok || strings.Contains(got, "key: ctrl-j") {
		t.Fatalf("chain unbind = %q, %v", got, ok)
	}
	got, ok = SetActionKeys(got, "help", nil, false)
	if !ok || strings.Contains(got, "help:") {
		t.Fatalf("keys remove = %q, %v", got, ok)
	}
	// Adding keys: when missing.
	got, ok = SetActionKeys("# just a comment\ntheme: charm\n", "help", []string{"f1"}, true)
	if !ok || !strings.Contains(got, "keys:\n  help: f1\n") {
		t.Fatalf("keys add = %q, %v", got, ok)
	}
	// Flow-style chains cannot be edited line by line.
	if _, ok := SetChainKey("chains: {jump: {steps: [echo]}}\n", "jump", "x"); ok {
		t.Fatal("flow-style chains were edited")
	}
}

func TestSetThemeKeepsMapOverridesAndFlowBase(t *testing.T) {
	text := "theme:\n  base: charm\n  colors:\n    accent: '#ff79c6'\n"
	got, ok := SetTheme(text, "light")
	if !ok || !strings.Contains(got, "  base: light") || !strings.Contains(got, "accent: '#ff79c6'") {
		t.Fatalf("block theme = %q, %v", got, ok)
	}
	flow := "theme: {base: charm, colors: {accent: red}}\n"
	got, ok = SetTheme(flow, "light")
	if !ok || !strings.Contains(got, "base: light") {
		t.Fatalf("flow theme = %q, %v", got, ok)
	}
}

func TestBuiltinChainsTrackTheReportsLevels(t *testing.T) {
	chains := BuiltinChains([]string{"urgent", "meh"})
	if len(chains) != 10 {
		t.Fatalf("got %d chains", len(chains))
	}
	for i, b := range BuiltinActions {
		if chains[i+1].Name != b.Name {
			t.Fatalf("chain %d = %s, want %s", i+1, chains[i+1].Name, b.Name)
		}
	}
	sev := chains[1].Params[1]
	if sev.Default != "urgent" || len(sev.Options) != 2 {
		t.Fatalf("severity = %+v", sev)
	}
	if chains[8].Needs != NeedsFindingOrPage {
		t.Fatalf("add-evidence needs = %q", chains[8].Needs)
	}
}

func TestPathAndDefaults(t *testing.T) {
	if Path("/x", "/h") != "/x/report-tui/config.yaml" || Path("", "/h") != "/h/.config/report-tui/config.yaml" {
		t.Fatal("path")
	}
	cfg := LoadFile(filepath.Join(t.TempDir(), "missing.yaml"))
	if len(cfg.Errors) != 0 || cfg.Images != "auto" || cfg.History.MaxRuns != 200 {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestWholeConfigExampleInDocsLoadsCleanly(t *testing.T) {
	data, err := os.ReadFile("../../docs/config.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "```yaml\n")
	if start < 0 {
		t.Fatal("no yaml example")
	}
	start += len("```yaml\n")
	end := strings.Index(text[start:], "\n```")
	if end < 0 {
		t.Fatal("unterminated yaml example")
	}
	cfg := Load(text[start : start+end])
	if len(cfg.Errors) != 0 {
		t.Fatalf("docs example errors: %v", cfg.Errors)
	}
	if len(cfg.Chains) != 1 || cfg.Chains[0].Name != "import-nessus" {
		t.Fatalf("chains = %+v", cfg.Chains)
	}
}

func TestNotifyAfterSecsMayBeZero(t *testing.T) {
	cfg := Load("notify: { after_secs: 0, bell: true }\n")
	if len(cfg.Errors) != 0 || cfg.Notify.AfterSecs != 0 || !cfg.Notify.Bell {
		t.Fatalf("notify = %+v, errors = %v", cfg.Notify, cfg.Errors)
	}
}

func TestAnEmptyCheckersListIsAConfigError(t *testing.T) {
	cfg := Load("checkers: []\n")
	if cfg.CheckersSet || len(cfg.Errors) != 1 {
		t.Fatalf("checkers set=%v errors=%v", cfg.CheckersSet, cfg.Errors)
	}
}

func TestParamAndSettingRules(t *testing.T) {
	cfg := Load(`file_picker: [fzf]
history: { max_runs: -1, max_days: nope, max_transcript_mib: 0, wat: 1 }
notify: { desktop: yes, bell: 1, after_secs: -2, command: [x], loud: true }
images: animated
chains:
  ok:
    steps: ['true']
    params:
      X: { kind: text, wat: true }
`)
	joined := strings.Join(cfg.Errors, "\n")
	for _, want := range []string{
		"file_picker: not a command line",
		"history: max_runs: not a positive whole number",
		"history: max_days: not a positive whole number",
		"history: max_transcript_mib: not a positive whole number",
		"history: wat: unknown key",
		"notify: desktop: not true or false",
		"notify: bell: not true or false",
		"notify: after_secs: not a whole number of seconds",
		"notify: command: not a command",
		"notify: loud: unknown key",
		"images: not one of auto, off, kitty, sixel, iterm2",
		"parameter X: unknown key `wat`",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("errors lack %q:\n%s", want, joined)
		}
	}
	if cfg.Images != "auto" || cfg.History.MaxRuns != 200 || cfg.Notify.AfterSecs != 30 {
		t.Fatalf("bad values did not keep defaults: %+v", cfg)
	}
	if len(cfg.Chains) != 0 {
		t.Fatalf("a chain with a bad parameter loaded: %+v", cfg.Chains)
	}
}

func TestAChainNamedLikeAnRptCommandIsDropped(t *testing.T) {
	cfg := Load("chains:\n  finding:\n    steps: ['true']\n")
	DropChainsNamedLikeCommands(&cfg, []string{"finding"})
	if len(cfg.Chains) != 0 || len(cfg.Errors) != 1 || !strings.Contains(cfg.Errors[0], "report built-in") {
		t.Fatalf("chains = %+v, errors = %v", cfg.Chains, cfg.Errors)
	}
}

func TestSetThemeAddsAThemeWhenTheFileHasNone(t *testing.T) {
	got, ok := SetTheme("# keep\nkeys: {help: f1}\n", "light")
	if !ok || !strings.Contains(got, "# keep") || !strings.HasSuffix(got, "theme: light\n") {
		t.Fatalf("SetTheme = %q, %v", got, ok)
	}
}

func TestARptNamedChainLoadsUntilCommandsAreKnown(t *testing.T) {
	cfg := Load("chains:\n  finding:\n    steps: ['echo mine']\n")
	if len(cfg.Errors) != 0 || len(cfg.Chains) != 1 || cfg.Chains[0].Name != "finding" {
		t.Fatalf("chains = %+v, errors = %v", cfg.Chains, cfg.Errors)
	}
}

func TestHistoryOffSwitch(t *testing.T) {
	for _, text := range []string{"history: off\n", "history: false\n", "history:\n  off: true\n"} {
		cfg := Load(text)
		if len(cfg.Errors) != 0 || !cfg.History.Off {
			t.Fatalf("%q: off=%v errors=%v", text, cfg.History.Off, cfg.Errors)
		}
	}
	cfg := Load("history:\n  off: maybe\n")
	if len(cfg.Errors) == 0 || !strings.Contains(cfg.Errors[0], "not true or false") {
		t.Fatalf("errors = %v", cfg.Errors)
	}
	cfg = Load("history: sometimes\n")
	if len(cfg.Errors) == 0 || !strings.Contains(cfg.Errors[0], "not a map of settings or `off`") {
		t.Fatalf("errors = %v", cfg.Errors)
	}
}

func TestChainPackFormatAndRequires(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, "chains.d", name)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("10-good.yaml", "format: 1\nrequires: { report_tui: \">=0.3.0 <1.0.0\" }\nchains:\n  good:\n    steps: [true]\n")
	write("20-old.yaml", "chains:\n  legacy:\n    steps: [true]\n")
	write("30-new.yaml", "format: 99\nchains:\n  future:\n    steps: [true]\n")
	write("40-needed.yaml", "format: 1\nrequires: { report_tui: \">=9.0.0\" }\nchains:\n  nope:\n    steps: [true]\n")
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("chains: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := LoadFile(filepath.Join(dir, "config.yaml"))
	var names []string
	for _, c := range cfg.Chains {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "good,legacy" {
		t.Fatalf("chains = %v (errors %v)", names, cfg.Errors)
	}
	joined := strings.Join(cfg.Errors, "\n")
	for _, want := range []string{"30-new.yaml: chain pack format 99", "40-needed.yaml: needs report-tui >=9.0.0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("errors lack %q:\n%s", want, joined)
		}
	}
	if problems := CheckChainPack(filepath.Join(dir, "chains.d", "10-good.yaml")); len(problems) != 0 {
		t.Fatalf("check good = %v", problems)
	}
	if problems := CheckChainPack(filepath.Join(dir, "chains.d", "30-new.yaml")); len(problems) == 0 {
		t.Fatal("check newer passed")
	}
}
