// Package config reads report-tui's config.yaml and its chains.d files. Every
// problem is collected in Errors; a broken chain is left out and the TUI still
// starts. YAML 1.2 booleans apply: only true and false are booleans.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/report-tui/internal/buildinfo"
	"gopkg.in/yaml.v3"
)

const (
	chainKeys = "description, key, params, needs, ephemeral, display, takeover, notify, steps"
	paramKeys = "kind, glob, options, default, optional, remember"
)

// Display says where a run opens.
type Display uint8

const (
	Pane Display = iota
	Takeover
)

// TakeoverStyle is how a taken-over run is shown.
type TakeoverStyle uint8

const (
	Emulated TakeoverStyle = iota
	Raw
)

// Needs is what a chain needs selected before it can run.
type Needs string

const (
	NeedsFinding       Needs = "finding"
	NeedsProblem       Needs = "problem"
	NeedsPage          Needs = "page"
	NeedsAny           Needs = "any"
	NeedsFindingOrPage Needs = "finding-or-page"
)

// Kind is a parameter's kind.
type Kind string

const (
	KindText   Kind = "text"
	KindFile   Kind = "file"
	KindChoice Kind = "choice"
	KindScope  Kind = "scope"
	KindFlag   Kind = "flag"
)

// Param is one value a chain asks for before it runs.
type Param struct {
	Name       string
	Kind       Kind
	Glob       string
	Options    []string
	Default    string
	HasDefault bool
	Optional   bool
	Remember   bool
}

// Required reports whether the parameter must not be empty.
func (p Param) Required() bool { return !p.HasDefault && !p.Optional }

// Step is one shell line of a chain.
type Step struct {
	Run          string
	AllowFailure bool
	// TypedResult keeps the step's JSON records in the run's scratch folder
	// so the TUI can type a refusal (rule rev) instead of matching text. It is
	// set by built-in guarded chains, never read from YAML.
	TypedResult bool
}

// Chain is one command from config.yaml or chains.d.
type Chain struct {
	Name        string
	Description string
	// Key is the hotkey as written; empty means none.
	Key       string
	Params    []Param
	Needs     Needs
	Ephemeral bool
	Display   Display
	Takeover  TakeoverStyle
	Notify    *bool
	Steps     []Step
	Source    string // chains.d/<file>, or "" for config.yaml
	BuiltIn   bool
}

// From is the error prefix for the file the chain came from.
func (c Chain) From() string {
	if c.Source == "" {
		return ""
	}
	return c.Source + ": "
}

// KeySetting is one entry under keys:.
type KeySetting struct {
	Action string
	Keys   []string
}

// History is the history: settings as read. A change waits for the next start.
type History struct {
	Off              bool
	Dir              string
	MaxRuns          int
	MaxDays          int
	MaxTranscriptMiB int
}

// DefaultHistory returns the documented defaults.
func DefaultHistory() History { return History{MaxRuns: 200, MaxDays: 30, MaxTranscriptMiB: 10} }

// Notify is the notify: settings.
type Notify struct {
	Desktop    bool
	Bell       bool
	AfterSecs  int
	Command    string
	HasCommand bool
}

// DefaultNotify returns the documented defaults.
func DefaultNotify() Notify { return Notify{Desktop: true, AfterSecs: 30} }

// ThemeSetting is theme: as written: a name, or a map whose base is Name and
// whose overrides are kept.
type ThemeSetting struct {
	Name  string
	Spec  *tui.ThemeSpec
	IsMap bool
}

// Value returns the theme setting with its base replaced, keeping a map's
// overrides.
func (t *ThemeSetting) Value(name string) *tui.ThemeSpec {
	if t == nil || !t.IsMap || t.Spec == nil {
		return &tui.ThemeSpec{Base: name}
	}
	copy := *t.Spec
	copy.Base = name
	return &copy
}

// Config is config.yaml and its included chains.
type Config struct {
	Chains     []Chain
	FilePicker string
	Keys       []KeySetting
	History    History
	Theme      *ThemeSetting
	Notify     Notify
	Images     string
	// Checkers nil means every checker; CheckersSet says checkers: was present.
	Checkers      []string
	CheckersSet   bool
	OwnChainNames []string
	Errors        []string
}

// Default returns an empty config with every default.
func Default() Config {
	return Config{History: DefaultHistory(), Notify: DefaultNotify(), Images: "auto"}
}

// Replaceable are the built-in chains a config.yaml chain may replace. Only
// config.yaml may.
var Replaceable = []string{
	"edit", "new-finding", "set-severity", "remove-finding", "new-page",
	"remove-page", "add-scope", "remove-scope", "add-evidence", "prune-evidence",
}

// Path returns $XDG_CONFIG_HOME/report-tui/config.yaml, else
// ~/.config/report-tui/config.yaml. It is "" without a home.
func Path(xdgConfigHome, home string) string {
	base := xdgConfigHome
	if base == "" {
		if home == "" {
			return ""
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "report-tui", "config.yaml")
}

// LoadFile reads path and its chains.d files. A missing file is the defaults.
func LoadFile(path string) Config {
	cfg := Default()
	if path == "" {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			cfg.Errors = append(cfg.Errors, "config.yaml: "+err.Error())
		}
		return cfg
	}
	cfg = Load(string(data))
	includeChains(filepath.Dir(path), &cfg)
	return cfg
}

// LoadConfigYAML reads config.yaml alone, without chains.d.
func LoadConfigYAML(path string) Config {
	cfg := Default()
	if path == "" {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			cfg.Errors = append(cfg.Errors, "config.yaml: "+err.Error())
		}
		return cfg
	}
	return Load(string(data))
}

// IncludedFiles lists chains.d/*.yaml and *.yml beside config.yaml, sorted.
func IncludedFiles(dir string) []string {
	entries, err := os.ReadDir(filepath.Join(dir, "chains.d"))
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := filepath.Ext(e.Name())
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, filepath.Join(dir, "chains.d", e.Name()))
		}
	}
	sort.Strings(files)
	return files
}

// ChainPackFormat is the chains.d pack format report-tui owns. A pack with
// no format: member is a legacy format 1 pack; a newer format is left out.
const ChainPackFormat = 1

func includeChains(dir string, cfg *Config) {
	for _, path := range IncludedFiles(dir) {
		includePackFile(path, "chains.d/"+filepath.Base(path), cfg)
	}
}

// includePackFile reads one chains.d pack. It checks the pack's own format and
// requires before adding any chain, so a newer or incompatible pack never
// half-loads.
func includePackFile(path, label string, cfg *Config) {
	data, err := os.ReadFile(path)
	if err != nil {
		cfg.Errors = append(cfg.Errors, label+": "+err.Error())
		return
	}
	root, err := parse(data)
	if err != nil {
		cfg.Errors = append(cfg.Errors, label+": "+err.Error())
		return
	}
	if root == nil {
		return
	}
	if root.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, label+": not a map with `chains:`")
		return
	}
	packFormat := ChainPackFormat
	hasFormat := false
	requires := ""
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		switch key.Value {
		case "chains":
		case "format":
			n, ok := positive(value)
			if !ok {
				cfg.Errors = append(cfg.Errors, label+": format: not a positive whole number; left out")
				return
			}
			packFormat, hasFormat = n, true
		case "requires":
			requires, err = packRequirement(value)
			if err != nil {
				cfg.Errors = append(cfg.Errors, label+": requires: "+err.Error()+"; left out")
				return
			}
		default:
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: only `chains:`, `format:` and `requires:` belong here, not `%s`", label, key.Value))
			return
		}
	}
	if hasFormat && packFormat > ChainPackFormat {
		cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: chain pack format %d is newer than this report-tui reads (%d); left out", label, packFormat, ChainPackFormat))
		return
	}
	if requires != "" {
		ok, err := buildinfo.Satisfies(requires, buildinfo.Version())
		if err != nil {
			cfg.Errors = append(cfg.Errors, label+": requires.report_tui: "+err.Error()+"; left out")
			return
		}
		if !ok {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: needs report-tui %s, this is %s; left out", label, requires, buildinfo.Version()))
			return
		}
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Value != "chains" {
			continue
		}
		if isNull(value) {
			continue
		}
		if value.Kind != yaml.MappingNode {
			cfg.Errors = append(cfg.Errors, label+": chains: not a map of chains")
			continue
		}
		for j := 0; j+1 < len(value.Content); j += 2 {
			name, body := value.Content[j].Value, value.Content[j+1]
			if contains(Replaceable, name) {
				cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: chain %s: only config.yaml can replace `%s`; left out", label, name, name))
				continue
			}
			first := ""
			if contains(cfg.OwnChainNames, name) {
				first = "config.yaml"
			} else {
				for k := range cfg.Chains {
					if cfg.Chains[k].Name == name && cfg.Chains[k].Source != "" {
						first = cfg.Chains[k].Source
						break
					}
				}
			}
			if first != "" {
				cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: chain %s: %s has a chain of that name, which takes precedence", label, name, first))
				continue
			}
			chain, why := parseChain(name, body)
			if why != "" {
				cfg.Errors = append(cfg.Errors, fmt.Sprintf("%s: chain %s: %s", label, name, why))
				continue
			}
			chain.Source = label
			cfg.Chains = append(cfg.Chains, chain)
		}
	}
}

// packRequirement reads requires: { report_tui: ">=0.3.0" }.
func packRequirement(value *yaml.Node) (string, error) {
	if isNull(value) {
		return "", nil
	}
	if value.Kind != yaml.MappingNode {
		return "", fmt.Errorf("not a map")
	}
	var out string
	for i := 0; i+1 < len(value.Content); i += 2 {
		key, v := value.Content[i].Value, value.Content[i+1]
		if key != "report_tui" {
			return "", fmt.Errorf("unknown key `%s`", key)
		}
		s, ok := scalar(v)
		if !ok || strings.TrimSpace(s) == "" {
			return "", fmt.Errorf("report_tui: not a version requirement")
		}
		out = s
	}
	return out, nil
}

// CheckChainPack reads one chains.d pack the way startup does and returns its
// problems. Installers use it to refuse a pack before or after writing it.
func CheckChainPack(path string) []string {
	cfg := Default()
	includePackFile(path, filepath.Base(path), &cfg)
	return cfg.Errors
}

// DropChainsNamedLikeCommands leaves out chains named like an report built-in,
// each with an error.
func DropChainsNamedLikeCommands(cfg *Config, commands []string) {
	kept := cfg.Chains[:0]
	for _, c := range cfg.Chains {
		if contains(commands, c.Name) {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("%schain %s: `%s` is an report built-in", c.From(), c.Name, c.Name))
			continue
		}
		kept = append(kept, c)
	}
	cfg.Chains = kept
}

// Load parses config text, collecting every problem.
func Load(text string) Config {
	cfg := Default()
	root, err := parse([]byte(text))
	if err != nil {
		cfg.Errors = append(cfg.Errors, "config.yaml: "+firstLine(err.Error()))
		return cfg
	}
	if root == nil {
		return cfg
	}
	if root.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: not a map of settings")
		return cfg
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i].Value, root.Content[i+1]
		switch key {
		case "chains":
			loadChains(value, &cfg)
		case "file_picker":
			if isNull(value) {
				continue
			}
			s, ok := scalar(value)
			if !ok {
				cfg.Errors = append(cfg.Errors, "config.yaml: file_picker: not a command line")
				continue
			}
			cfg.FilePicker = s
		case "keys":
			loadKeys(value, &cfg)
		case "history":
			loadHistory(value, &cfg)
		case "theme":
			loadTheme(value, &cfg)
		case "notify":
			loadNotify(value, &cfg)
		case "images":
			loadImages(value, &cfg)
		case "checkers":
			loadCheckers(value, &cfg)
		default:
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("config.yaml: unknown key `%s`", key))
		}
	}
	return cfg
}

// parse returns the root mapping, or nil for an empty document.
func parse(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, nil
	}
	root := doc.Content[0]
	if isNull(root) {
		return nil, nil
	}
	return root, nil
}

func firstLine(s string) string {
	if at := strings.IndexByte(s, '\n'); at >= 0 {
		return s[:at]
	}
	return s
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// scalar reads a YAML scalar as text, as the Rust config does.
func scalar(n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return "", false
	}
	switch n.Tag {
	case "!!str", "!!bool", "!!int", "!!float":
		return n.Value, true
	}
	return "", false
}

func optionalString(m *yaml.Node, key string) (string, bool, string) {
	v := member(m, key)
	if v == nil || isNull(v) {
		return "", false, ""
	}
	s, ok := scalar(v)
	if !ok {
		return "", false, key + ": not text"
	}
	return s, true, ""
}

func optionalBool(m *yaml.Node, key string) (bool, bool, string) {
	v := member(m, key)
	if v == nil || isNull(v) {
		return false, false, ""
	}
	if v.Kind != yaml.ScalarNode || v.Tag != "!!bool" {
		return false, false, key + ": not true or false"
	}
	return v.Value == "true", true, ""
}

func member(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func knownKeys(m *yaml.Node, known string) string {
	allowed := map[string]bool{}
	for _, k := range strings.Split(known, ", ") {
		allowed[k] = true
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i].Value
		if !allowed[key] {
			return fmt.Sprintf("unknown key `%s`", key)
		}
	}
	return ""
}

func loadChains(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: chains: not a map of chains")
		return
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		name, body := value.Content[i].Value, value.Content[i+1]
		cfg.OwnChainNames = append(cfg.OwnChainNames, name)
		chain, why := parseChain(name, body)
		if why != "" {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("chain %s: %s", name, why))
			continue
		}
		cfg.Chains = append(cfg.Chains, chain)
	}
}

func parseChain(name string, body *yaml.Node) (Chain, string) {
	if name == "" {
		return Chain{}, "a name is lowercase letters, digits and hyphens"
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return Chain{}, "a name is lowercase letters, digits and hyphens"
		}
	}
	if body.Kind != yaml.MappingNode {
		return Chain{}, "not a map of chain keys"
	}
	if why := knownKeys(body, chainKeys); why != "" {
		return Chain{}, why
	}
	stepsNode := member(body, "steps")
	if stepsNode == nil {
		return Chain{}, "steps: missing"
	}
	if stepsNode.Kind != yaml.SequenceNode {
		return Chain{}, "steps: not a list"
	}
	if len(stepsNode.Content) == 0 {
		return Chain{}, "steps: is empty"
	}
	var steps []Step
	for _, item := range stepsNode.Content {
		step, why := parseStep(item)
		if why != "" {
			return Chain{}, why
		}
		steps = append(steps, step)
	}
	params := []Param{}
	if p := member(body, "params"); p != nil && !isNull(p) {
		if p.Kind != yaml.MappingNode {
			return Chain{}, "params: not a map of parameters"
		}
		for i := 0; i+1 < len(p.Content); i += 2 {
			param, why := parseParam(p.Content[i].Value, p.Content[i+1])
			if why != "" {
				return Chain{}, why
			}
			params = append(params, param)
		}
	}
	description, _, why := optionalString(body, "description")
	if why != "" {
		return Chain{}, why
	}
	// Kept as written even when it isn't one value: a bad hotkey costs only the hotkey.
	var key string
	if k := member(body, "key"); k != nil && !isNull(k) {
		if s, ok := scalar(k); ok {
			key = s
		} else {
			key = k.Value
		}
	}
	needs := Needs("")
	if n := member(body, "needs"); n != nil && !isNull(n) {
		s, ok := scalar(n)
		if !ok {
			return Chain{}, "needs: not text"
		}
		switch s {
		case "finding", "problem", "page", "any":
			needs = Needs(s)
		default:
			return Chain{}, fmt.Sprintf("needs: `%s` is not one of finding, problem, page, any", s)
		}
	}
	ephemeral, _, why := optionalBool(body, "ephemeral")
	if why != "" {
		return Chain{}, why
	}
	display := Pane
	if d, ok, why := optionalString(body, "display"); why != "" {
		return Chain{}, why
	} else if ok {
		switch d {
		case "pane":
		case "takeover":
			display = Takeover
		default:
			return Chain{}, fmt.Sprintf("display: `%s` is not one of pane, takeover", d)
		}
	}
	takeover := Emulated
	if t, ok, why := optionalString(body, "takeover"); why != "" {
		return Chain{}, why
	} else if ok {
		switch t {
		case "emulated":
		case "raw":
			takeover = Raw
		default:
			return Chain{}, fmt.Sprintf("takeover: `%s` is not one of emulated, raw", t)
		}
	}
	var notify *bool
	if n, ok, why := optionalBool(body, "notify"); why != "" {
		return Chain{}, why
	} else if ok {
		notify = &n
	}
	return Chain{
		Name: name, Description: description, Key: key, Params: params,
		Needs: needs, Ephemeral: ephemeral, Display: display, Takeover: takeover,
		Notify: notify, Steps: steps,
	}, ""
}

func parseStep(n *yaml.Node) (Step, string) {
	if n.Kind == yaml.MappingNode {
		if why := knownKeys(n, "run, allow_failure"); why != "" {
			return Step{}, why
		}
		run, ok, why := optionalString(n, "run")
		if why != "" {
			return Step{}, why
		}
		if !ok {
			return Step{}, "a step needs `run`"
		}
		allow, _, why := optionalBool(n, "allow_failure")
		if why != "" {
			return Step{}, why
		}
		return Step{Run: run, AllowFailure: allow}, ""
	}
	run, ok := scalar(n)
	if !ok {
		return Step{}, "a step is a line or `{ run }`"
	}
	return Step{Run: run}, ""
}

func parseParam(name string, n *yaml.Node) (Param, string) {
	if name == "" || !(isAlpha(name[0]) || name[0] == '_') {
		return Param{}, fmt.Sprintf("parameter `%s`: not an environment variable name", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(isAlpha(c) || c >= '0' && c <= '9' || c == '_') {
			return Param{}, fmt.Sprintf("parameter `%s`: not an environment variable name", name)
		}
	}
	if n.Kind != yaml.MappingNode {
		return Param{}, fmt.Sprintf("parameter %s: not a map", name)
	}
	if why := knownKeys(n, paramKeys); why != "" {
		return Param{}, fmt.Sprintf("parameter %s: %s", name, why)
	}
	kindText, _, why := optionalString(n, "kind")
	if why != "" {
		return Param{}, fmt.Sprintf("parameter %s: %s", name, why)
	}
	if kindText == "" {
		return Param{}, fmt.Sprintf("parameter %s: `kind` missing (text, file, scope, choice or flag)", name)
	}
	// A flag's default may be written true/false.
	var def string
	var hasDefault bool
	if d := member(n, "default"); d != nil && !isNull(d) {
		if kindText == "flag" && d.Tag == "!!bool" {
			def, hasDefault = map[bool]string{true: "yes", false: "no"}[d.Value == "true"], true
		} else {
			if s, ok := scalar(d); ok {
				def, hasDefault = s, true
			} else {
				return Param{}, fmt.Sprintf("parameter %s: default: not text", name)
			}
		}
	}
	param := Param{Name: name, Default: def, HasDefault: hasDefault}
	switch Kind(kindText) {
	case KindText:
		param.Kind = KindText
	case KindFile:
		param.Kind = KindFile
		glob, _, why := optionalString(n, "glob")
		if why != "" {
			return Param{}, fmt.Sprintf("parameter %s: %s", name, why)
		}
		param.Glob = glob
	case KindScope:
		param.Kind = KindScope
	case KindFlag:
		param.Kind = KindFlag
		if hasDefault && def != "yes" && def != "no" {
			return Param{}, fmt.Sprintf("parameter %s: a flag's default is yes or no, not `%s`", name, def)
		}
	case KindChoice:
		param.Kind = KindChoice
		options := member(n, "options")
		if options == nil || options.Kind != yaml.SequenceNode || len(options.Content) == 0 {
			return Param{}, fmt.Sprintf("parameter %s: a choice needs `options`", name)
		}
		for _, o := range options.Content {
			s, ok := scalar(o)
			if !ok {
				return Param{}, fmt.Sprintf("parameter %s: options: not a list of values", name)
			}
			param.Options = append(param.Options, s)
		}
		if hasDefault && !contains(param.Options, def) {
			return Param{}, fmt.Sprintf("parameter %s: default `%s` is not one of the options", name, def)
		}
	default:
		return Param{}, fmt.Sprintf("parameter %s: unknown kind `%s` (text, file, scope, choice or flag)", name, kindText)
	}
	if p, ok, why := optionalBool(n, "optional"); why != "" {
		return Param{}, fmt.Sprintf("parameter %s: %s", name, why)
	} else if ok {
		param.Optional = p
	}
	if p, ok, why := optionalBool(n, "remember"); why != "" {
		return Param{}, fmt.Sprintf("parameter %s: %s", name, why)
	} else if ok {
		param.Remember = p
	}
	return param, ""
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func loadKeys(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: keys: not a map of actions")
		return
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		action, v := value.Content[i].Value, value.Content[i+1]
		if isNull(v) {
			cfg.Keys = append(cfg.Keys, KeySetting{Action: action})
			continue
		}
		if v.Kind == yaml.SequenceNode {
			var keys []string
			bad := false
			for _, item := range v.Content {
				s, ok := scalar(item)
				if !ok {
					bad = true
					break
				}
				keys = append(keys, s)
			}
			if bad {
				cfg.Errors = append(cfg.Errors, fmt.Sprintf("config.yaml: keys: %s: not a key or a list of keys", action))
				continue
			}
			cfg.Keys = append(cfg.Keys, KeySetting{Action: action, Keys: keys})
			continue
		}
		s, ok := scalar(v)
		if !ok {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("config.yaml: keys: %s: not a key or a list of keys", action))
			continue
		}
		cfg.Keys = append(cfg.Keys, KeySetting{Action: action, Keys: []string{s}})
	}
}

func loadHistory(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind == yaml.ScalarNode {
		off := strings.EqualFold(value.Value, "off") ||
			(value.Tag == "!!bool" && value.Value == "false")
		if off {
			cfg.History.Off = true
			return
		}
		cfg.Errors = append(cfg.Errors, "config.yaml: history: not a map of settings or `off`")
		return
	}
	if value.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: history: not a map of settings")
		return
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		key, v := value.Content[i].Value, value.Content[i+1]
		why := ""
		switch key {
		case "off":
			if v.Kind == yaml.ScalarNode && v.Tag == "!!bool" {
				cfg.History.Off = v.Value == "true"
			} else {
				why = "not true or false"
			}
		case "dir":
			if s, ok := scalar(v); ok {
				cfg.History.Dir = s
			} else {
				why = "not a folder"
			}
		case "max_runs", "max_days", "max_transcript_mib":
			n, ok := positive(v)
			if !ok {
				why = "not a positive whole number"
				break
			}
			switch key {
			case "max_runs":
				cfg.History.MaxRuns = n
			case "max_days":
				cfg.History.MaxDays = n
			default:
				cfg.History.MaxTranscriptMiB = n
			}
		default:
			why = "unknown key"
		}
		if why != "" {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("config.yaml: history: %s: %s", key, why))
		}
	}
}

func positive(n *yaml.Node) (int, bool) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
		return 0, false
	}
	var v int
	if _, err := fmt.Sscanf(n.Value, "%d", &v); err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// nonNegative is a whole number that may be zero, as notify.after_secs can.
func nonNegative(n *yaml.Node) (int, bool) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
		return 0, false
	}
	var v int
	if _, err := fmt.Sscanf(n.Value, "%d", &v); err != nil || v < 0 || v != 0 && n.Value[0] == '-' {
		return 0, false
	}
	return v, true
}

func loadTheme(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind == yaml.ScalarNode {
		s, ok := scalar(value)
		if !ok {
			cfg.Errors = append(cfg.Errors, "config.yaml: theme: not a theme name or map")
			return
		}
		cfg.Theme = &ThemeSetting{Name: s}
		return
	}
	if value.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: theme: not a theme name or map")
		return
	}
	data, err := yaml.Marshal(value)
	if err != nil {
		cfg.Errors = append(cfg.Errors, "config.yaml: theme: "+err.Error())
		return
	}
	spec, problems, err := tui.ParseThemeSpec(data)
	if err != nil {
		cfg.Errors = append(cfg.Errors, "config.yaml: theme: "+err.Error())
		return
	}
	for _, p := range problems {
		cfg.Errors = append(cfg.Errors, "config.yaml: theme: "+p)
	}
	base := spec.Base
	if base == "" {
		base = "charm"
	}
	cfg.Theme = &ThemeSetting{Name: base, Spec: &spec, IsMap: true}
}

func loadNotify(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind != yaml.MappingNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: notify: not a map of settings")
		return
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		key, v := value.Content[i].Value, value.Content[i+1]
		why := ""
		switch key {
		case "desktop", "bell":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!bool" {
				why = "not true or false"
				break
			}
			if key == "desktop" {
				cfg.Notify.Desktop = v.Value == "true"
			} else {
				cfg.Notify.Bell = v.Value == "true"
			}
		case "after_secs":
			n, ok := nonNegative(v)
			if !ok {
				why = "not a whole number of seconds"
				break
			}
			cfg.Notify.AfterSecs = n
		case "command":
			if isNull(v) {
				cfg.Notify.Command, cfg.Notify.HasCommand = "", false
				break
			}
			if s, ok := scalar(v); ok {
				cfg.Notify.Command, cfg.Notify.HasCommand = s, true
			} else {
				why = "not a command"
			}
		default:
			why = "unknown key"
		}
		if why != "" {
			cfg.Errors = append(cfg.Errors, fmt.Sprintf("config.yaml: notify: %s: %s", key, why))
		}
	}
}

func loadImages(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	s, ok := scalar(value)
	if !ok {
		cfg.Errors = append(cfg.Errors, "config.yaml: images: not one of auto, off, kitty, sixel, iterm2")
		return
	}
	switch s {
	case "auto", "off", "kitty", "sixel", "iterm2":
		cfg.Images = s
	default:
		cfg.Errors = append(cfg.Errors, "config.yaml: images: not one of auto, off, kitty, sixel, iterm2")
	}
}

func loadCheckers(value *yaml.Node, cfg *Config) {
	if isNull(value) {
		return
	}
	if value.Kind != yaml.SequenceNode {
		cfg.Errors = append(cfg.Errors, "config.yaml: checkers: not a list of plugin names")
		return
	}
	if len(value.Content) == 0 {
		cfg.Errors = append(cfg.Errors, "config.yaml: checkers: an empty list runs none; leave it out for every checker")
		return
	}
	var names []string
	for _, item := range value.Content {
		s, ok := scalar(item)
		if !ok {
			cfg.Errors = append(cfg.Errors, "config.yaml: checkers: not a list of plugin names")
			return
		}
		names = append(names, s)
	}
	cfg.Checkers, cfg.CheckersSet = names, true
}
