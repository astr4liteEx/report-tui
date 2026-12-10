package ui

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/astr4liteEx/report-tui/internal/report"
	"github.com/creack/pty"
)

// TestColorAppHelper is not a test when run normally: the colour tests run
// this same binary in a PTY with the environment they set.
func TestColorAppHelper(t *testing.T) {
	if os.Getenv("REPORT_TUI_COLOR_HELPER") != "1" {
		return
	}
	root := os.Getenv("REPORT_TUI_COLOR_REPORT")
	bin := report.FindOnPath(os.Getenv("PATH"), "report")
	if err := Run(root, report.NewClient(bin, root)); err != nil {
		t.Fatal(err)
	}
}

// TestColoursReachTheRealTerminal is the regression test for Bubble Tea
// detecting NoTTY from the terminal's input pipe and stripping every colour.
// The profile must come from stdout, so a colour TERM shows colour and
// NO_COLOR removes it, with the default and terminal themes.
func TestColoursReachTheRealTerminal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
	}{
		{"default-charm", ""},
		{"terminal", "theme: terminal\n"},
	} {
		for _, noColor := range []bool{false, true} {
			suffix := "colour"
			if noColor {
				suffix = "no-colour"
			}
			t.Run(tc.name+"/"+suffix, func(t *testing.T) {
				runColourPTY(t, tc.config, noColor)
			})
		}
	}
}

func runColourPTY(t *testing.T, themeConfig string, noColor bool) {
	t.Helper()
	binDir, root := inventedReport(t)
	cfgHome := t.TempDir()
	cfgDir := filepath.Join(cfgHome, "report-tui")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(themeConfig), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestColorAppHelper", "-test.v=false")
	cmd.Env = colourEnv(t, cfgHome, binDir, root, noColor)
	p, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = p.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}()

	emu := cvt.NewSafeEmulator(100, 30)
	t.Cleanup(func() { _ = emu.Close() })
	// One reader, raw first: when the emulator shows the text, the captured
	// bytes are already there. A second reader races the screen check.
	raw := &lockedBuffer{}
	// Drain the emulator's terminal-query replies. The helper does not answer
	// queries through the emulator, and a full reply pipe would block writes
	// while the test holds the screen lock.
	go func() { _, _ = io.Copy(io.Discard, emu) }()
	go func() { _, _ = io.Copy(io.MultiWriter(raw, emu), p) }()

	if s := untilScreen(t, emu, "Invented finding", 10*time.Second); !strings.Contains(s, "Invented finding") {
		t.Fatalf("screen did not show the invented report:\n%s", s)
	}
	got := raw.Bytes()
	if hasColourSGR(got) == noColor {
		if noColor {
			t.Fatalf("NO_COLOR output still has colour SGR:\n%q", got)
		}
		t.Fatalf("colour TERM output has no colour SGR (input-pipe profile regression):\n%q", got)
	}

	if _, err := p.Write([]byte("q")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("host exited with %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("host did not exit:\n%s", screenText(t, emu))
	}
}

func colourEnv(t *testing.T, cfgHome, binDir, root string, noColor bool) []string {
	t.Helper()
	drop := map[string]bool{
		"NO_COLOR": true, "CLICOLOR": true, "CLICOLOR_FORCE": true,
		"TERM": true, "COLORTERM": true, "TMUX": true, "TMUX_PANE": true,
		"REPORT_REPORT_DIR": true, "XDG_CONFIG_HOME": true, "XDG_STATE_HOME": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !drop[key] {
			env = append(env, kv)
		}
	}
	env = append(env,
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"REPORT_TUI_COLOR_HELPER=1",
		"REPORT_TUI_COLOR_REPORT="+root,
		"XDG_CONFIG_HOME="+cfgHome,
		"XDG_STATE_HOME="+t.TempDir(),
	)
	if noColor {
		env = append(env, "NO_COLOR=1")
	}
	return env
}

// inventedReport writes a fake report and report root with one finding. Nothing
// in it comes from a real report.
func inventedReport(t *testing.T) (binDir, root string) {
	t.Helper()
	binDir = t.TempDir()
	root = t.TempDir()
	version := `{"kind":"version","schema_version":1,"version":"v0.2.2","schema_versions":{"finding":3,"page":3,"scope":3,"config":3,"evidence":3,"problem":1,"version":1},"format":2}`
	config := `{"kind":"config","schema_version":3,"format":2,"severities":["high","low"],"sections":{"description":"Description"},"required_sections":["description"],"pages":["findings"]}`
	finding := `{"kind":"finding","schema_version":3,"id":"F-001","title":"Invented finding","severity":"high","targets":[{"scope":"S-1"}],"sections":{"description":"Invented detail."},"rev":"r1"}`
	scope := `{"kind":"scope","schema_version":3,"id":"S-1","host":"192.0.2.10","rev":"s1"}`
	script := `#!/bin/sh
case "$*" in
*"version --json"*) echo '` + version + `'; exit 0;;
*"config get --lines --json"*) echo '` + config + `'; exit 0;;
*"finding get --lines --json"*) echo '` + finding + `'; exit 0;;
*"page get --lines --json"*) exit 0;;
*"scope get --lines --json"*) echo '` + scope + `'; exit 0;;
*"evidence get --orphans --json"*) exit 0;;
*"validate --json"*) exit 0;;
*"help --json"*) exit 0;;
*"ls --current --json"*) echo '{"kind":"location","path":"` + root + `"}'; exit 0;;
*) exit 0;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, "report"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir, root
}

var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// hasColourSGR reports whether b has an SGR sequence that sets a foreground or
// background colour. Resets and emphasis alone do not count.
func hasColourSGR(b []byte) bool {
	for _, m := range sgr.FindAllSubmatch(b, -1) {
		for _, part := range strings.Split(string(m[1]), ";") {
			n, err := strconv.Atoi(part)
			if err != nil {
				continue
			}
			switch {
			case n >= 30 && n <= 37, n >= 40 && n <= 47,
				n >= 90 && n <= 97, n >= 100 && n <= 107, n == 38, n == 48:
				return true
			}
		}
	}
	return false
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}
