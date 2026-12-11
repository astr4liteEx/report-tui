package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/report-tui/internal/run"
	"github.com/astr4liteEx/report-tui/internal/terminal"
)

func press(a *App, code rune, text string, mod tea.KeyMod) {
	a.HandleKey(tea.KeyPressMsg{Code: code, Text: text, Mod: mod})
}

func pressCtrl(a *App, c rune) { press(a, c, "", tea.ModCtrl) }

func waitContents(t *testing.T, a *App, e *Entry, text string, within time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		a.Tick()
		s := e.Run.Contents()
		if strings.Contains(s, text) || time.Now().After(deadline) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitFinished(t *testing.T, a *App, e *Entry, within time.Duration) *Entry {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		a.Tick()
		if !e.IsLive() || time.Now().After(deadline) {
			return a.Runs.Entry(e.ID)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitRefresh lets a read started off the update loop finish and apply.
func waitRefresh(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for a.refreshing {
		a.Tick()
		if time.Now().After(deadline) {
			t.Fatal("refresh did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPaneLifecycleAndResize(t *testing.T) {
	a := New(t.TempDir())
	a.SetSize(100, 24)
	defer a.Close()
	e, err := a.Launch("sizes", []string{"sh", "-c", `echo "pane:$(stty size)"; read x; echo "again:$(stty size)"`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	if !e.IsLive() {
		t.Fatal("not live")
	}
	if e.Run.Size() != a.RunSize() {
		t.Fatalf("run size %v != pane %v", e.Run.Size(), a.RunSize())
	}
	if s := waitContents(t, a, e, "pane:", 5*time.Second); !strings.Contains(s, fmt.Sprintf("pane:%d %d", a.RunSize().Rows, a.RunSize().Cols)) {
		t.Fatalf("pane size: %q", s)
	}
	a.SetSize(120, 30)
	e.Run.Resize(a.RunSize())
	press(a, tea.KeyEnter, "", 0)
	if s := waitContents(t, a, e, "again:", 5*time.Second); !strings.Contains(s, fmt.Sprintf("again:%d %d", a.RunSize().Rows, a.RunSize().Cols)) {
		t.Fatalf("resized pane: %q", s)
	}
	e.Run.Kill()
}

func TestKeysGoToTheRunUntilCtrlGGivesThemBack(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("reader", []string{"sh", "-c", `read x; echo "got:$x"; sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	if !a.Runs.Keys {
		t.Fatal("new run did not get the keys")
	}
	for _, c := range []rune{'q', 'u', 'i', 't'} {
		press(a, c, string(c), 0)
	}
	press(a, tea.KeyEnter, "", 0)
	if s := waitContents(t, a, e, "got:quit", 5*time.Second); !strings.Contains(s, "got:quit") {
		t.Fatalf("keys did not reach the run: %q", s)
	}
	if a.ShouldQuit() {
		t.Fatal("q quit the app while the run had the keys")
	}
	pressCtrl(a, 'g')
	if a.Runs.Keys {
		t.Fatal("ctrl-g did not give the keys back")
	}
	press(a, 'q', "q", 0)
	if a.ConfirmPrompt() == "" {
		t.Fatal("q with a live run did not ask")
	}
	press(a, 'y', "y", 0)
	if !a.ShouldQuit() {
		t.Fatal("y did not quit")
	}
}

func TestEnterGivesTheKeysBackToALiveRun(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("reader", []string{"sh", "-c", `read x; echo "got:$x"; sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	pressCtrl(a, 'g')
	press(a, tea.KeyEnter, "", 0)
	for _, c := range "hi" {
		press(a, c, string(c), 0)
	}
	press(a, tea.KeyEnter, "", 0)
	if s := waitContents(t, a, e, "got:hi", 5*time.Second); !strings.Contains(s, "got:hi") {
		t.Fatalf("enter did not give the keys back: %q", s)
	}
	e.Run.Kill()
}

func TestCtrlTTogglesPaneAndTakeoverSizes(t *testing.T) {
	a := New(t.TempDir())
	a.SetSize(100, 24)
	defer a.Close()
	e, err := a.Launch("sizes", []string{"sh", "-c", `
echo "pane:$(stty size)"; read x
echo "full:$(stty size)"; read y
echo "back:$(stty size)"; sleep 30`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	waitContents(t, a, e, "pane:", 5*time.Second)
	pane := a.RunSize()
	pressCtrl(a, 't')
	if a.Runs.TakeoverID != e.ID {
		t.Fatal("not taken over")
	}
	if e.Run.Size() != (run.Size{Rows: a.Height - 1, Cols: a.Width}) {
		t.Fatalf("takeover size = %v", e.Run.Size())
	}
	press(a, tea.KeyEnter, "", 0)
	if s := waitContents(t, a, e, "full:", 5*time.Second); !strings.Contains(s, fmt.Sprintf("full:%d %d", a.Height-1, a.Width)) {
		t.Fatalf("full size: %q", s)
	}
	pressCtrl(a, 't')
	if a.Runs.TakeoverID != 0 {
		t.Fatal("still taken over")
	}
	if e.Run.Size() != pane {
		t.Fatalf("back size = %v, pane = %v", e.Run.Size(), pane)
	}
	press(a, tea.KeyEnter, "", 0)
	if s := waitContents(t, a, e, "back:", 5*time.Second); !strings.Contains(s, fmt.Sprintf("back:%d %d", pane.Rows, pane.Cols)) {
		t.Fatalf("pane size: %q", s)
	}
	pressCtrl(a, 'g')
	e.Run.Kill()
}

func TestCtrlTWithoutARunHoldingTheKeysDoesNothing(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("sleeper", []string{"sh", "-c", "sleep 30"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	pressCtrl(a, 'g')
	pressCtrl(a, 't')
	if a.Runs.TakeoverID != 0 {
		t.Fatal("ctrl-t took over without a run holding the keys")
	}
	e.Run.Kill()
}

func TestFTakesOverAndTheEndReturnsToThePane(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("short", []string{"sh", "-c", `read x; echo bye`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	pressCtrl(a, 'g')
	press(a, 'f', "f", 0)
	if a.Runs.TakeoverID != e.ID {
		t.Fatal("f did not take over")
	}
	press(a, tea.KeyEnter, "", 0)
	waitFinished(t, a, e, 5*time.Second)
	if a.Runs.TakeoverID != 0 {
		t.Fatal("did not return to the pane")
	}
	if a.Runs.Keys {
		t.Fatal("a finished run kept the keys")
	}
	if !strings.Contains(a.View(), "✔ 0") {
		t.Fatalf("exit mark missing:\n%s", a.View())
	}
}

func TestXKillsLiveAndDeletesFinishedAfterAsking(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("sleeper", []string{"sh", "-c", "sleep 30"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	pressCtrl(a, 'g')
	press(a, 'x', "x", 0)
	deadline := time.Now().Add(3 * time.Second)
	for e.IsLive() && time.Now().Before(deadline) {
		a.Tick()
		time.Sleep(10 * time.Millisecond)
	}
	if e.IsLive() {
		t.Fatal("x did not kill the live run")
	}
	if !strings.Contains(a.View(), "killed") {
		t.Fatalf("killed mark missing:\n%s", a.View())
	}
	press(a, 'x', "x", 0)
	if !strings.Contains(a.ConfirmPrompt(), "delete") {
		t.Fatalf("delete did not ask: %q", a.ConfirmPrompt())
	}
	press(a, 'y', "y", 0)
	if a.Runs.Entry(e.ID) != nil {
		t.Fatal("y did not delete the finished run")
	}
}

func TestQuietLiveRunIsMarked(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("waiting", []string{"sh", "-c", "echo prompt; sleep 30"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	waitContents(t, a, e, "prompt", 5*time.Second)
	time.Sleep(QuietAfter + 200*time.Millisecond)
	if m := MarkOf(e); !strings.Contains(m.Text, "quiet") {
		t.Fatalf("mark = %q", m.Text)
	}
	e.Run.Kill()
}

func TestRunsAreOrderedLiveFirstThenFinishedNewest(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	first, _ := a.Launch("first", []string{"sh", "-c", "true"}, Pane())
	waitFinished(t, a, first, 5*time.Second)
	second, _ := a.Launch("second", []string{"sh", "-c", "true"}, Pane())
	waitFinished(t, a, second, 5*time.Second)
	live, _ := a.Launch("live", []string{"sh", "-c", "sleep 30"}, Pane())
	var titles []string
	for _, item := range a.Runs.List.Items() {
		titles = append(titles, item.Title)
	}
	if len(titles) != 3 || titles[0] != "live" || titles[1] != "second" || titles[2] != "first" {
		t.Fatalf("order = %v", titles)
	}
	live.Run.Kill()
}

func TestTranscriptExpandsAndScrolls(t *testing.T) {
	a := New(t.TempDir())
	a.SetSize(80, 20)
	defer a.Close()
	e, err := a.Launch("listing", []string{"sh", "-c", "seq 1 300"}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	waitFinished(t, a, e, 5*time.Second)
	press(a, tea.KeyEnter, "", 0)
	if !e.Expanded {
		t.Fatal("enter did not expand the finished transcript")
	}
	if view := a.View(); !strings.Contains(view, "1\n") || strings.Contains(view, "line-300") {
		t.Fatalf("not at the top:\n%s", view)
	}
	press(a, 'G', "G", 0)
	if view := a.View(); !strings.Contains(view, "300") {
		t.Fatalf("G did not go to the end:\n%s", view)
	}
	press(a, 'k', "k", 0)
	press(a, tea.KeyEsc, "", 0)
	if e.Expanded {
		t.Fatal("esc did not leave the transcript")
	}
}

func TestRawTakeoverUsesTheRealTerminalAndReturns(t *testing.T) {
	out := &safeBuffer{}
	term := terminal.New(bytes.NewReader(nil), out)
	a := New(t.TempDir())
	a.AttachTerminal(term)
	defer a.Close()
	e, err := a.Launch("editor", []string{"sh", "-c", `printf '\033[?1049h'; echo raw-hello; read x; echo "got:$x"; sleep 30`}, TakeOver(Raw))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "raw-hello") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !term.FullForTest() || !a.Runs.InRawTakeover() {
		t.Fatalf("not in raw takeover (full=%v takeover=%d)", term.FullForTest(), a.Runs.TakeoverID)
	}
	if strings.Contains(out.String(), "\x1b[?1049") {
		t.Fatalf("child alternate screen leaked:\n%q", out.String())
	}
	term.Feed([]byte{0x14})
	select {
	case ev := <-term.Events():
		a.HandleTerminalEvent(ev)
	case <-time.After(2 * time.Second):
		t.Fatal("toggle event missing")
	}
	if term.FullForTest() || a.Runs.TakeoverID != 0 {
		t.Fatal("ctrl-t did not leave raw takeover")
	}
	if !a.Runs.Keys {
		t.Fatal("the run should keep the keys after leaving takeover")
	}
	if !strings.Contains(out.String(), run.ResetChildModes) {
		t.Fatal("terminal modes were not reset")
	}
	pressCtrl(a, 'g')
	e.Run.Kill()
}

func TestRunEnvReportFolderRunTmpAndNoInheritedSelection(t *testing.T) {
	t.Setenv("REPORT_FINDING_ID", "leaked")
	root := t.TempDir()
	a := New(root)
	a.SetSize(240, 24)
	defer a.Close()
	scratch, err := run.NewScratch()
	if err != nil {
		t.Fatal(err)
	}
	tmp := scratch.RunTmp()
	e, err := a.LaunchScratch("env", []string{"sh", "-c", `echo "report=$REPORT_REPORT_DIR tmp=$RUN_TMP sel=${REPORT_FINDING_ID-unset}"; sleep 1`}, Pane(), scratch)
	if err != nil {
		t.Fatal(err)
	}
	if s := waitContents(t, a, e, "report=", 5*time.Second); !strings.Contains(s, "report="+root) || !strings.Contains(s, "tmp="+tmp) || !strings.Contains(s, "sel=unset") {
		t.Fatalf("environment: %q", s)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatalf("RUN_TMP missing while live: %v", err)
	}
	waitFinished(t, a, e, 5*time.Second)
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("RUN_TMP survived: %v", err)
	}
}

func TestQuittingKillsRunsThatIgnoreSighup(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, err := a.Launch("stubborn", []string{"sh", "-c", `trap '' HUP; sleep 600 & echo $! > stubborn.pid; echo stubborn; wait`}, Pane())
	if err != nil {
		t.Fatal(err)
	}
	waitContents(t, a, e, "stubborn", 5*time.Second)
	pidBytes, err := os.ReadFile(filepath.Join(a.Root, "stubborn.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(pidBytes))
	pressCtrl(a, 'g')
	press(a, 'q', "q", 0)
	press(a, 'y', "y", 0)
	if !a.ShouldQuit() {
		t.Fatal("did not quit")
	}
	deadline := time.Now().Add(3 * time.Second)
	for alivePID(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if alivePID(pid) {
		t.Fatalf("grandchild %s survived quit", pid)
	}
}

func alivePID(pid string) bool {
	return runAlive(pid)
}

func TestTranscriptExportIsPlain(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	e, _ := a.Launch("colour", []string{"sh", "-c", `printf '\033[31mred\033[0m plain\n'`}, Pane())
	waitFinished(t, a, e, 5*time.Second)
	if tr := a.Transcript(e); !strings.Contains(tr, "\x1b[31m") {
		t.Fatalf("coloured transcript: %q", tr)
	}
	if exported := a.ExportTranscript(e); strings.Contains(exported, "\x1b[") || !strings.Contains(exported, "red plain") {
		t.Fatalf("export = %q", exported)
	}
}

// safeBuffer is an io.Writer the run reader may write while the test reads.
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

func TestQuitWithoutLiveRunsDoesNotAsk(t *testing.T) {
	a := New(t.TempDir())
	defer a.Close()
	press(a, 'q', "q", 0)
	if !a.ShouldQuit() {
		t.Fatal("q did not quit")
	}
	if a.ConfirmPrompt() != "" {
		t.Fatalf("unexpected question: %q", a.ConfirmPrompt())
	}
}

func TestEmulatedTakeoverFollowsATerminalResize(t *testing.T) {
	a := New(t.TempDir())
	a.SetSize(80, 24)
	defer a.Close()
	e, err := a.Launch("sizes", []string{"sh", "-c", "sleep 30"}, TakeOver(Emulated))
	if err != nil {
		t.Fatal(err)
	}
	if e.Run.Size() != (run.Size{Rows: 23, Cols: 80}) {
		t.Fatalf("takeover size = %v", e.Run.Size())
	}
	a.SetSize(120, 30)
	if e.Run.Size() != (run.Size{Rows: 29, Cols: 120}) {
		t.Fatalf("resized takeover = %v", e.Run.Size())
	}
	e.Run.Kill()
}
