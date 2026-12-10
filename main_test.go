package main

import (
	"bytes"
	"encoding/json"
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
		d["usage"] != "report tui" || d["version"] != "v0.2.0" {
		t.Fatalf("description = %v", d)
	}
	if _, ok := d["input"]; ok {
		t.Fatalf("input member present: %v", d)
	}
	if _, ok := d["output"]; ok {
		t.Fatalf("output member present: %v", d)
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
