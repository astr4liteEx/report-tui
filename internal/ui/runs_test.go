package ui

import (
	"testing"

	"github.com/astr4liteEx/rpt-tui/internal/run"
)

func TestMarksSayHowARunEnded(t *testing.T) {
	cases := []struct {
		name  string
		entry *Entry
		want  string
		kind  string
	}{
		{"ok", &Entry{Ended: &Ended{Status: run.Status{State: run.Exited}}}, "✔ 0", "ok"},
		{"failed", &Entry{Ended: &Ended{Status: run.Status{State: run.Exited, Code: 1}}}, "✘ 1", "failed"},
		{"step", &Entry{Ended: &Ended{Status: run.Status{State: run.Exited, Code: 2}}, FailedStep: 3}, "✘ step 3: 2", "failed"},
		{"killed", &Entry{Ended: &Ended{Status: run.Status{State: run.Killed}}}, "killed", "killed"},
		{"signal", &Entry{Ended: &Ended{Status: run.Status{State: run.Signalled, Signal: "9"}}}, "✘ 9", "failed"},
	}
	for _, c := range cases {
		got := MarkOf(c.entry)
		if got.Text != c.want || got.Kind != c.kind {
			t.Errorf("%s = %+v, want %q (%s)", c.name, got, c.want, c.kind)
		}
	}
}
