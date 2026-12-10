package ui

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/astr4liteEx/report-tui/internal/terminal"
	"github.com/creack/pty"
)

// TestHostAppHelper is not a test when run normally: TestHostInARealPTY runs
// this same binary in a PTY with the environment below.
func TestHostAppHelper(t *testing.T) {
	if os.Getenv("REPORT_TUI_HELPER") != "1" {
		return
	}
	term := terminal.New(os.Stdin, os.Stdout)
	app := New(os.Getenv("REPORT_TUI_HELPER_DIR"))
	app.AttachTerminal(term)
	m := &Model{App: app, Term: term}
	if _, err := app.Launch("child", []string{"sh", "-c", `echo "start:$(stty size)"; while read x; do echo "size:$(stty size) got:$x"; done`}, Pane()); err != nil {
		t.Fatal(err)
	}
	if err := m.Run(); err != nil {
		t.Fatal(err)
	}
	app.Close()
}

func screenText(t *testing.T, emu *cvt.SafeEmulator) string {
	t.Helper()
	var b strings.Builder
	for y := 0; y < emu.Height(); y++ {
		for x := 0; x < emu.Width(); x++ {
			c := emu.CellAt(x, y)
			if c == nil || c.Content == "" {
				b.WriteByte(' ')
			} else {
				b.WriteString(c.Content)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func untilScreen(t *testing.T, emu *cvt.SafeEmulator, text string, within time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		s := screenText(t, emu)
		if strings.Contains(s, text) || time.Now().After(deadline) {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// cellOf is the row and column of text's first cell on a screen of text.
func cellOf(screen, text string) (row, col int) {
	for y, line := range strings.Split(screen, "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return y, len([]rune(line[:i]))
		}
	}
	return -1, -1
}

func TestHostInARealPTY(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not found")
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestHostAppHelper", "-test.v=false")
	cmd.Env = append(os.Environ(), "REPORT_TUI_HELPER=1", "REPORT_TUI_HELPER_DIR="+dir)
	p, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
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
	emu := cvt.NewSafeEmulator(80, 24)
	go func() { _, _ = io.Copy(p, emu) }()
	go func() { _, _ = io.Copy(emu, p) }()
	t.Cleanup(func() { _ = emu.Close() })

	// 24 rows: the header, its blank row and the footer leave 21 for the
	// boxes; the right panel's borders and the blank row under its top border
	// leave 18. The run's first cell is under all of them, at row 4, and right
	// of the left column, the border and its one-cell padding, at column 35.
	s := untilScreen(t, emu, "start:", 8*time.Second)
	if !strings.Contains(s, "start:18 43") {
		t.Fatalf("pane did not start at its size:\n%s", s)
	}
	if row, col := cellOf(s, "start:18 43"); row != 4 || col != 35 {
		t.Fatalf("the pane's first cell is at row %d, column %d, want 4, 35:\n%s", row, col, s)
	}

	if s := untilScreen(t, emu, "quiet", 5*time.Second); !strings.Contains(s, "quiet") {
		t.Fatalf("idle screen did not show the run going quiet:\n%s", s)
	}

	if _, err := p.Write([]byte("z\r")); err != nil {
		t.Fatal(err)
	}
	if s := untilScreen(t, emu, "got:z", 5*time.Second); !strings.Contains(s, "got:z") {
		t.Fatalf("plain keys did not reach the run:\n%s", s)
	}

	// The toggle and the keys after it in the same write.
	if _, err := p.Write([]byte("\x14a\r")); err != nil {
		t.Fatal(err)
	}
	if s := untilScreen(t, emu, "size:23 80 got:a", 8*time.Second); !strings.Contains(s, "size:23 80 got:a") {
		t.Fatalf("emulated takeover did not resize:\n%s", s)
	}
	if _, err := p.Write([]byte("\x14b\r")); err != nil {
		t.Fatal(err)
	}
	if s := untilScreen(t, emu, "size:18 43 got:b", 8*time.Second); !strings.Contains(s, "size:18 43 got:b") {
		t.Fatalf("pane did not come back at its size:\n%s", s)
	}

	if _, err := p.Write([]byte("\x07q")); err != nil {
		t.Fatal(err)
	}
	if s := untilScreen(t, emu, "kill 1 live run and quit? y/n", 5*time.Second); !strings.Contains(s, "kill 1 live run and quit? y/n") {
		t.Fatalf("quit did not ask:\n%s", s)
	}
	if _, err := p.Write([]byte("y")); err != nil {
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
	deadline := time.Now().Add(2 * time.Second)
	for emu.IsAltScreen() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if emu.IsAltScreen() {
		t.Fatal("host left the alternate screen on")
	}
}
