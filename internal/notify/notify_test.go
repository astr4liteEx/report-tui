package notify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/astr4liteEx/report-tui/internal/config"
	"github.com/astr4liteEx/report-tui/internal/history"
)

func ok() history.Ended { return history.Ended{Kind: history.EndedExited} }

func end(ended history.Ended, secs int, watched bool, chain *bool) RunEnd {
	return RunEnd{Name: "import", Ended: ended, Took: time.Duration(secs) * time.Second,
		Watched: watched, ChainNotify: chain}
}

func boolp(b bool) *bool { return &b }

func TestOnlyLongUnwatchedRunsNotify(t *testing.T) {
	s := config.DefaultNotify()
	if !end(ok(), 30, false, nil).Notifies(s) {
		t.Fatal("30s unwatched did not notify")
	}
	if end(ok(), 29, false, nil).Notifies(s) {
		t.Fatal("a short run notified")
	}
	if end(ok(), 300, true, nil).Notifies(s) {
		t.Fatal("a watched run notified")
	}
	if end(history.Ended{Kind: history.EndedKilled}, 300, false, nil).Notifies(s) {
		t.Fatal("a killed run notified")
	}
}

func TestAChainsNotifyOverridesTheRule(t *testing.T) {
	s := config.DefaultNotify()
	if !end(ok(), 1, true, boolp(true)).Notifies(s) {
		t.Fatal("chain notify true did not notify")
	}
	if end(ok(), 300, false, boolp(false)).Notifies(s) {
		t.Fatal("chain notify false notified")
	}
	if end(history.Ended{Kind: history.EndedKilled}, 300, false, boolp(true)).Notifies(s) {
		t.Fatal("a killed run notified")
	}
}

func TestTheMessageSaysHowItWent(t *testing.T) {
	tests := []struct {
		ended history.Ended
		took  int
		want  string
	}{
		{ok(), 123, "✔ import done in 2m03s"},
		{history.Ended{Kind: history.EndedExited, Code: 1, FailedStep: 2}, 5, "✘ import failed at step 2 (exit 1)"},
		{history.Ended{Kind: history.EndedExited, Code: 3}, 5, "✘ import failed (exit 3)"},
		{history.Ended{Kind: history.EndedSignalled, Signal: "Segmentation fault"}, 5, "✘ import failed (Segmentation fault)"},
	}
	for _, tt := range tests {
		if got := end(tt.ended, tt.took, false, nil).Message(); got != tt.want {
			t.Fatalf("Message() = %q, want %q", got, tt.want)
		}
	}
}

func TestDesktopNotificationsChooseOscNineOrSevenAndWrapTmux(t *testing.T) {
	term := func(name string, vte, tmux bool) Terminal { return Terminal{Term: name, VTE: vte, TMUX: tmux} }
	if got := string(Desktop("✔ done", term("xterm-256color", false, false))); got != "\x1b]9;✔ done\x1b\\" {
		t.Fatalf("OSC 9 = %q", got)
	}
	if got := string(Desktop("hi", term("foot", false, false))); got != "\x1b]777;notify;report-tui;hi\x1b\\" {
		t.Fatalf("foot = %q", got)
	}
	if got := string(Desktop("hi", term("rxvt-unicode-256color", false, false))); got != "\x1b]777;notify;report-tui;hi\x1b\\" {
		t.Fatalf("rxvt = %q", got)
	}
	if got := string(Desktop("hi", term("xterm", true, false))); got != "\x1b]777;notify;report-tui;hi\x1b\\" {
		t.Fatalf("VTE = %q", got)
	}
	if got := string(Desktop("hi", term("tmux-256color", false, true))); got != "\x1bPtmux;\x1b\x1b]9;hi\x1b\x1b\\\x1b\\" {
		t.Fatalf("tmux = %q", got)
	}
	if got := string(Desktop("a\x07b\x1bc", term("xterm", false, false))); got != "\x1b]9;abc\x1b\\" {
		t.Fatalf("controls = %q", got)
	}
}

func TestTheCommandIsToldAboutTheRun(t *testing.T) {
	env := func(ended history.Ended, secs int) []string {
		return end(ended, secs, false, nil).CommandEnv("/r/acme")
	}
	got := env(history.Ended{Kind: history.EndedExited, Code: 4, FailedStep: 1}, 61)
	want := []string{"RUN_NAME=import", "RUN_STATUS=failed", "RUN_EXIT=4", "RUN_DURATION=61", "REPORT_REPORT_DIR=/r/acme"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("env = %v", got)
		}
	}
	got = env(history.Ended{Kind: history.EndedSignalled, Signal: "Terminated"}, 2)
	if got[1] != "RUN_STATUS=failed" || got[2] != "RUN_EXIT=143" {
		t.Fatalf("signal env = %v", got)
	}
	if env(ok(), 2)[1] != "RUN_STATUS=ok" {
		t.Fatal("ok run status")
	}
}

func TestDesktopNotificationsWrapForTmuxAndTheDocsSayWhy(t *testing.T) {
	got := string(Desktop("hi", Terminal{Term: "tmux-256color", TMUX: true}))
	if got != "\x1bPtmux;\x1b\x1b]9;hi\x1b\x1b\\\x1b\\" {
		t.Fatalf("tmux = %q", got)
	}
	// report-tui writes the passthrough sequence; it never changes tmux itself.
	if strings.Contains(got, "set -g") || strings.Contains(got, "allow-passthrough") {
		t.Fatalf("a notification tried to change tmux: %q", got)
	}
	data, err := os.ReadFile("../../docs/config.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{"set -g allow-passthrough on", "report-tui does not change tmux settings"} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/config.md lacks %q", want)
		}
	}
}

func TestTheCommandRunsDetachedAndAFailureIsReported(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	cmd := `echo "$RUN_NAME $RUN_STATUS" > ` + out + `; exit 3`
	done := RunCommand(cmd, []string{"RUN_NAME=import", "RUN_STATUS=ok"})
	if msg := <-done; msg != "notify.command: exited 3" {
		t.Fatalf("result = %q", msg)
	}
	data, err := os.ReadFile(out)
	if err != nil || string(data) != "import ok\n" {
		t.Fatalf("output = %q, %v", data, err)
	}
	if msg, ok := <-RunCommand("true", nil); ok {
		t.Fatalf("true failed: %q", msg)
	}
}
