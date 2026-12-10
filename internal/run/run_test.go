package run

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func start(t *testing.T, dir string, argv ...string) *Run {
	t.Helper()
	r, err := Spawn(*NewLaunch(argv, dir), Size{Rows: 20, Cols: 80})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if r.Status().IsLive() {
			r.Kill()
			r.KillNow()
		}
		r.Close()
	})
	return r
}

func waitEnd(t *testing.T, r *Run, within time.Duration) Status {
	t.Helper()
	deadline := time.Now().Add(within)
	for r.Poll().IsLive() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return r.Poll()
}

func waitFor(t *testing.T, r *Run, text string, within time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		s := r.Contents()
		if strings.Contains(s, text) || time.Now().After(deadline) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sh(dir, script string) *Run {
	return nil
}

func TestOutputLandsOnScreenAndExitCodeIsKept(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", "echo hello from the pty; exit 3")
	if got := waitEnd(t, r, 5*time.Second); got.State != Exited || got.Code != 3 {
		t.Fatalf("status = %v", got)
	}
	if s := r.Contents(); !strings.Contains(s, "hello from the pty") {
		t.Fatalf("screen = %q", s)
	}
}

func TestTerminalQueriesAreAnswered(t *testing.T) {
	hasPython(t)
	dir := t.TempDir()
	probe := `import os, select, sys, time, tty
tty.setraw(0)
os.write(1, b'\x1b[5n\x1b[6n\x1b[c\x1b[>c\x1b]10;?\x1b\\\x1b]11;?\x1b\\')
out = b''
end = time.time() + 2
while time.time() < end:
    r, _, _ = select.select([0], [], [], 0.1)
    if r:
        out += os.read(0, 4096)
        if out.count(b'\x1b') >= 8:
            break
os.write(1, b'\r\nGOT ' + repr(out).encode() + b'\r\n')`
	r := start(t, dir, "python3", "-c", probe)
	waitEnd(t, r, 5*time.Second)
	s := r.Contents()
	if strings.Contains(s, "GOT b''") {
		t.Fatalf("no reply:\n%s", s)
	}
	for _, want := range []string{`\x1b[0n`, `\x1b[1;1R`, `\x1b[?62;22c`, `\x1b[>0;10;1c`, `rgb:dddd/dddd/dddd`, `rgb:1a1a/1a1a/2424`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in\n%s", want, s)
		}
	}
}

func hasPython(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not found")
	}
}

func TestChildGetsColourTerminalFolderAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	l := NewLaunch([]string{"sh", "-c", `echo "term=$TERM colorterm=$COLORTERM report=$REPORT_REPORT_DIR"; echo "cwd=$(pwd -P)"`}, dir)
	l.Env = append(l.Env, "REPORT_REPORT_DIR=/some/report")
	r, err := Spawn(*l, Size{Rows: 10, Cols: 120})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	waitEnd(t, r, 5*time.Second)
	s := r.Contents()
	if !strings.Contains(s, "term=xterm-256color colorterm=truecolor report=/some/report") {
		t.Fatalf("env: %q", s)
	}
	real, _ := filepath.EvalSymlinks(dir)
	if !strings.Contains(s, "cwd="+real) {
		t.Fatalf("cwd: %q", s)
	}
}

func TestInteractiveChildIsDrivenByKeys(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `read x; echo "got:$x"`)
	time.Sleep(50 * time.Millisecond)
	for _, k := range []tea.KeyPressMsg{
		{Code: 'h', Text: "h"}, {Code: 'i', Text: "i"}, {Code: tea.KeyEnter},
	} {
		r.SendKey(k)
	}
	if s := waitFor(t, r, "got:hi", 5*time.Second); !strings.Contains(s, "got:hi") {
		t.Fatalf("keys: %q", s)
	}
	waitEnd(t, r, 5*time.Second)
}

func TestKillReachesGrandchildrenAndMarksKilled(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "grandchild.pid")
	r := start(t, dir, "sh", "-c", "sleep 600 & echo $! > grandchild.pid; echo started; wait")
	waitFor(t, r, "started", 5*time.Second)
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(data))
	if !alive(pid) {
		t.Fatalf("grandchild %s not alive", pid)
	}
	r.Kill()
	if got := waitEnd(t, r, 5*time.Second); got.State != Killed {
		t.Fatalf("status = %v", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(pid) {
		t.Fatalf("grandchild %s survived", pid)
	}
}

func alive(pid string) bool {
	return exec.Command("kill", "-0", pid).Run() == nil
}

func TestResizeReachesChild(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `read x; echo "size=$(stty size)"; read y`)
	time.Sleep(50 * time.Millisecond)
	r.Resize(Size{Rows: 30, Cols: 120})
	r.Send([]byte("go\r"))
	if s := waitFor(t, r, "size=30 120", 5*time.Second); !strings.Contains(s, "size=30 120") {
		t.Fatalf("resize: %q", s)
	}
}

func TestFocusReportsModeIsKnown(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `printf '\033[?2004;1004h'; echo on; sleep 0.2; printf '\033[?1004l'; echo off; sleep 5`)
	waitFor(t, r, "on", 5*time.Second)
	if !r.WantsFocusReports() {
		t.Error("focus reports not noticed")
	}
	waitFor(t, r, "off", 5*time.Second)
	if r.WantsFocusReports() {
		t.Error("focus reports still on")
	}
}

func TestHugeTabCountsStayFast(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `for i in $(seq 1 20); do printf '\033[999999999I\033[999999999Z'; done; echo done`)
	begin := time.Now()
	waitEnd(t, r, 10*time.Second)
	if took := time.Since(begin); took > 2*time.Second {
		t.Fatalf("huge tab counts took %v (cvt PR #5 regression)", took)
	}
	if s := r.Contents(); !strings.Contains(s, "done") {
		t.Fatalf("screen = %q", s)
	}
}

func TestFloodDoesNotStarveScreenReads(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `printf '\033[31m'; seq 1 30000; printf '\030'`)
	var slow int
	var worst time.Duration
	for r.Poll().IsLive() {
		begin := time.Now()
		_ = r.Contents()
		d := time.Since(begin)
		if d > worst {
			worst = d
		}
		if d >= 150*time.Millisecond {
			slow++
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := waitEnd(t, r, 10*time.Second); got.Code != 0 {
		t.Fatalf("status = %v", got)
	}
	if s := waitFor(t, r, "30000", 2*time.Second); !strings.Contains(s, "30000") {
		t.Fatalf("last line missing:\n%s", s)
	}
	if slow > 2 {
		t.Fatalf("%d slow screen reads, worst %v", slow, worst)
	}
}

func TestFloodWithColoursAndWideCharacters(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `seq 1 3000; printf '\033[31mred\033[0m ワイド\n'`)
	waitEnd(t, r, 10*time.Second)
	if s := r.Contents(); !strings.Contains(s, "ワイド") {
		t.Fatalf("wide text missing: %q", s)
	}
}

func TestQuietCountsFromLastOutput(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", "echo first; sleep 0.7; echo second; sleep 5")
	waitFor(t, r, "first", 5*time.Second)
	time.Sleep(400 * time.Millisecond)
	if q := r.QuietFor(); q < 300*time.Millisecond {
		t.Fatalf("quiet for %v", q)
	}
	waitFor(t, r, "second", 5*time.Second)
	if q := r.QuietFor(); q > 300*time.Millisecond {
		t.Fatalf("quiet for %v after output", q)
	}
}

// captured is an io.Writer a test can read back.
type captured struct {
	mu sync.Mutex
	b  []byte
}

func (c *captured) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.b = append(c.b, p...)
	return len(p), nil
}

func (c *captured) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.b)
}

func TestRawTeeRepaintsAndFiltersAlternateScreen(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir, "sh", "-c", `echo before; read go; printf '\033[?1049hafter\033[?1049l\n'; read stop; echo stopped`)
	waitFor(t, r, "before", 5*time.Second)
	out := &captured{}
	if err := r.StartTee(out); err != nil {
		t.Fatal(err)
	}
	r.Send([]byte("go\r"))
	waitFor(t, r, "after", 5*time.Second)
	time.Sleep(100 * time.Millisecond)
	r.StopTee()
	r.Send([]byte("x\r"))
	waitEnd(t, r, 5*time.Second)
	text := out.text()
	if !strings.HasPrefix(text, "\x1b[0m\x1b[H\x1b[2J") {
		t.Fatalf("does not clear first: %q", text)
	}
	if !strings.Contains(text, "before") || !strings.Contains(text, "after") {
		t.Fatalf("repaint and output missing: %q", text)
	}
	if strings.Contains(text, "\x1b[?1049") {
		t.Fatalf("alternate-screen switch leaked: %q", text)
	}
	if strings.Contains(text, "stopped") {
		t.Fatalf("output after StopTee reached the tee: %q", text)
	}
}

func TestQueriesAreUnansweredWhileTeeing(t *testing.T) {
	hasPython(t)
	dir := t.TempDir()
	probe := `import os, select, sys, tty
tty.setraw(0)
sys.stdin.buffer.raw.read(1)
os.write(1, b'\x1b[5n')
os.write(1, b'answered\r\n' if select.select([0], [], [], 0.5)[0] else b'unanswered\r\n')`
	r := start(t, dir, "python3", "-c", probe)
	time.Sleep(300 * time.Millisecond)
	if err := r.StartTee(&captured{}); err != nil {
		t.Fatal(err)
	}
	r.Send([]byte("g"))
	waitEnd(t, r, 5*time.Second)
	if s := r.Contents(); !strings.Contains(s, "unanswered") {
		t.Fatalf("screen = %q", s)
	}
}

func TestNvimStartsWithoutE1568ResizesAndQuits(t *testing.T) {
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("nvim not found")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "finding.md")
	if err := os.WriteFile(file, []byte("# SQL injection\n\nA finding.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Spawn(*NewLaunch([]string{"nvim", "--clean", "-n", "-i", "NONE", file}, dir), Size{Rows: 20, Cols: 90})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r.Status().IsLive() {
			r.Kill()
			r.KillNow()
		}
		r.Close()
	}()
	screen := waitFor(t, r, "SQL injection", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	if strings.Contains(r.Contents(), "E1568") {
		t.Fatalf("E1568:\n%s", screen)
	}
	r.Resize(Size{Rows: 30, Cols: 120})
	r.Send([]byte{0x1b})
	time.Sleep(100 * time.Millisecond)
	r.Send([]byte(":echo 'resized-ok'\r"))
	if s := waitFor(t, r, "resized-ok", 5*time.Second); !strings.Contains(s, "resized-ok") {
		t.Fatalf("resize did not reach nvim:\n%s", s)
	}
	r.Send([]byte{0x1b})
	time.Sleep(100 * time.Millisecond)
	r.Send([]byte(":qa!\r"))
	if got := waitEnd(t, r, 5*time.Second); got.State != Exited {
		t.Fatalf("status = %v", got)
	}
}
