package terminal

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/astr4liteEx/report-tui/internal/run"
)

func TestBubbleTeaGetsKeysAndOutputHasCRLF(t *testing.T) {
	out := &safeBuffer{}
	term := New(bytes.NewReader(nil), out)
	t.Cleanup(func() { _ = term.Close() })
	term.Feed([]byte("abc"))
	buf := make([]byte, 10)
	n, _ := term.Read(buf)
	if string(buf[:n]) != "abc" {
		t.Fatalf("read %q", buf[:n])
	}
	if _, err := term.Write([]byte("one\ntwo")); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "one\r\ntwo" {
		t.Fatalf("output = %q", got)
	}
}

func TestRawTakeoverHoldsBytesAfterTheToggleAndLeavesWithoutAReply(t *testing.T) {
	out := &safeBuffer{}
	term := New(bytes.NewReader(nil), out)
	t.Cleanup(func() { _ = term.Close() })
	dir := t.TempDir()
	r, err := run.Spawn(*run.NewLaunch([]string{"sh", "-c", `read x; echo "got:$x"; sleep 30`}, dir), run.Size{Rows: 10, Cols: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r.Status().IsLive() {
			r.Kill()
			r.KillNow()
			time.Sleep(50 * time.Millisecond)
			r.Poll()
		}
		r.Close()
	}()

	if err := term.EnterRaw(r, run.Size{Rows: 10, Cols: 40}); err != nil {
		t.Fatal(err)
	}
	if !term.IsRaw() || !term.FullForTest() {
		t.Fatal("not raw")
	}
	term.Feed([]byte("hi\r"))
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(r.Contents(), "got:hi") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s := r.Contents(); !strings.Contains(s, "got:hi") {
		t.Fatalf("raw input did not reach the run: %q", s)
	}

	// The toggle and the bytes after it in the same read: zz must be held for
	// the app, not sent to the run.
	term.Feed([]byte("\x14zz"))
	select {
	case ev := <-term.Events():
		if ev.Kind != Toggle {
			t.Fatalf("event = %v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no toggle event")
	}
	if term.Held() != 2 {
		t.Fatalf("held = %d", term.Held())
	}
	if strings.Contains(r.Contents(), "zz") {
		t.Fatalf("held bytes reached the run: %q", r.Contents())
	}

	if err := term.LeaveRaw(); err != nil {
		t.Fatal(err)
	}
	if term.IsRaw() {
		t.Fatal("still raw")
	}
	buf := make([]byte, 10)
	n := 0
	deadline = time.Now().Add(2 * time.Second)
	for n == 0 && time.Now().Before(deadline) {
		n, _ = term.Read(buf)
	}
	if string(buf[:n]) != "zz" {
		t.Fatalf("held bytes did not return to the app: %q", buf[:n])
	}
	if got := out.String(); !strings.Contains(got, run.ResetChildModes) {
		t.Fatalf("child modes not reset: %q", got)
	}
}

func TestOutputGateDropsBubbleTeaAndPassesTheChild(t *testing.T) {
	out := &safeBuffer{}
	term := New(bytes.NewReader(nil), out)
	t.Cleanup(func() { _ = term.Close() })
	dir := t.TempDir()
	r, err := run.Spawn(*run.NewLaunch([]string{"sh", "-c", "echo from-child; sleep 30"}, dir), run.Size{Rows: 5, Cols: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { r.Kill(); r.KillNow(); r.Close() }()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(r.Contents(), "from-child") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := term.EnterRaw(r, run.Size{Rows: 5, Cols: 40}); err != nil {
		t.Fatal(err)
	}
	before := out.Len()
	if _, err := term.Write([]byte("bubble-tea-output")); err != nil {
		t.Fatal(err)
	}
	if out.Len() != before {
		t.Fatal("Bubble Tea output was not dropped during takeover")
	}
	if !strings.Contains(out.String(), "from-child") {
		t.Fatalf("child screen was not repainted: %q", out.String())
	}
	if err := term.LeaveRaw(); err != nil {
		t.Fatal(err)
	}
	if _, err := term.Write([]byte("home\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "home\r\n") {
		t.Fatalf("output after leaving raw: %q", out.String())
	}
}

func TestToggleBytesOnlyLeaveRawTakeover(t *testing.T) {
	out := &safeBuffer{}
	term := New(bytes.NewReader(nil), out)
	t.Cleanup(func() { _ = term.Close() })
	dir := t.TempDir()
	r, err := run.Spawn(*run.NewLaunch([]string{"sh", "-c", "sleep 30"}, dir), run.Size{Rows: 5, Cols: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { r.Kill(); r.KillNow(); r.Close() }()
	if err := term.EnterRaw(r, run.Size{Rows: 5, Cols: 40}); err != nil {
		t.Fatal(err)
	}
	term.Feed([]byte("\x14"))
	select {
	case <-term.Events():
	case <-time.After(time.Second):
		t.Fatal("no toggle event")
	}
}

func TestRawTakeoverStripsFocusReportsWhenTheRunDidNotAsk(t *testing.T) {
	out := &safeBuffer{}
	term := New(bytes.NewReader(nil), out)
	t.Cleanup(func() { _ = term.Close() })
	dir := t.TempDir()
	r, err := run.Spawn(*run.NewLaunch([]string{"sh", "-c", `read x; printf '%s' "$x" | od -An -tx1 | tr -d ' \n'; echo done`}, dir), run.Size{Rows: 10, Cols: 80})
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
	if err := term.EnterRaw(r, run.Size{Rows: 10, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	term.Feed([]byte("\x1b[Iabc\x1b[O\n"))
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(r.Contents(), "done") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	s := r.Contents()
	if !strings.Contains(s, "616263") {
		t.Fatalf("focus reports not stripped or text lost: %q", s)
	}
	if strings.Contains(s, "1b5b") {
		t.Fatalf("focus reports reached the run: %q", s)
	}
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *safeBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}
