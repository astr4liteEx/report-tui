package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDescribeIsOneLineOfPluginJSON(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"--describe"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("not one line: %q", out.String())
	}
	var d map[string]any
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatalf("json: %v: %q", err, out.String())
	}
	if d["summary"] != "Terminal UI for a report: run report, plugins and chains" ||
		d["usage"] != "report tui" || d["version"] != "v0.3.0" {
		t.Fatalf("description = %v", d)
	}
	if _, ok := d["input"]; ok {
		t.Fatalf("input member present: %v", d)
	}
	if _, ok := d["output"]; ok {
		t.Fatalf("output member present: %v", d)
	}
	requires, ok := d["requires"].(map[string]any)
	if !ok {
		t.Fatalf("requires = %v", d["requires"])
	}
	kinds, _ := requires["schema_versions"].(map[string]any)
	for _, kind := range []string{"config", "finding", "page", "scope", "evidence"} {
		if kinds[kind] == nil {
			t.Errorf("requires lacks %s: %v", kind, requires)
		}
	}
	if format, _ := requires["format"].(map[string]any); format["min"] != float64(2) || format["max"] != float64(2) {
		t.Fatalf("format requirement = %v", requires["format"])
	}
}

func TestHelpIsRealAndVersionIsTheInterfaceVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, &out, &errOut); code != 0 {
		t.Fatalf("--help exit = %d", code)
	}
	for _, want := range []string{"Usage:", "Quick start:", "report new demo", "--check-chain-pack", "docs/config.md", "trusted code", "No sandbox is claimed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("--help lacks %q:\n%s", want, out.String())
		}
	}
	out.Reset()
	if code := run([]string{"--version"}, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "v0.3.0" {
		t.Fatalf("--version = %d %q", code, out.String())
	}
}

func TestCheckChainPackAcceptsTheFormatAndRejectsANewerOne(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("format: 1\nrequires:\n  report_tui: \">=0.3.0\"\nchains:\n  hi:\n    steps: [true]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"--check-chain-pack", good}, &out, &errOut); code != 0 {
		t.Fatalf("good pack = %d %s", code, errOut.String())
	}
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("format: 99\nchains: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if code := run([]string{"--check-chain-pack", bad}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "newer") {
		t.Fatalf("newer pack = %d %s", code, errOut.String())
	}
}

func TestUnknownArgumentExitsTwo(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nope"}, &out, &errOut); code != 2 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(errOut.String(), "unknown argument --nope") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestDirectStartupNeedsRptOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(errOut.String(), "report not found on PATH") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}
