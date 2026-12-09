package run

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// KillGrace is how long Kill waits after SIGHUP before SIGKILL.
const KillGrace = 400 * time.Millisecond

// scrollbackLines is how many lines the emulator keeps for scrolling; lines
// beyond it go to the transcript through the eviction hook.
const scrollbackLines = 10000

type tee struct {
	out    io.Writer
	filter AltScreenFilter
}

// Run is one child in a PTY, its emulated screen, and its transcript.
type Run struct {
	mu            sync.Mutex
	modeMu        sync.Mutex
	emu           *cvt.Emulator
	modes         Modes
	cursorVisible bool

	p    *os.File
	cmd  *exec.Cmd
	size Size

	status     Status
	killed     bool
	killGroups []int
	killTimer  *time.Timer

	input      *inputQueue
	dirty      chan struct{}
	waitDone   chan struct{}
	drained    atomic.Bool
	readerDone chan struct{}
	drainDone  chan struct{}
	writerDone chan struct{}

	tee        *tee
	teeing     atomic.Bool
	lastOutput time.Time
	capture    *capture

	closeOnce sync.Once
}

// Dirty is signalled whenever output reaches the emulator.
func (r *Run) Dirty() <-chan struct{} { return r.dirty }

// Spawn starts launch in a new PTY of size and returns the run.
func Spawn(launch Launch, size Size) (*Run, error) {
	if len(launch.Argv) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	size = size.normal()
	cmd := exec.Command(launch.Argv[0], launch.Argv[1:]...)
	cmd.Dir = launch.Dir
	env, err := launch.EnvFor(os.Environ())
	if err != nil {
		return nil, err
	}
	cmd.Env = env
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(size.Cols), Rows: uint16(size.Rows)})
	if err != nil {
		return nil, err
	}

	emu := cvt.NewEmulator(size.Cols, size.Rows)
	emu.SetScrollbackSize(scrollbackLines)
	emu.SetDefaultForegroundColor(launch.Colors.FG.Colour())
	emu.SetDefaultBackgroundColor(launch.Colors.BG.Colour())

	cap := launch.TranscriptCap
	if cap <= 0 {
		cap = TranscriptCap
	}
	r := &Run{
		emu: emu, modes: NewModes(), cursorVisible: true,
		p: master, cmd: cmd, size: size,
		status:     Status{State: Live},
		input:      newInputQueue(),
		dirty:      make(chan struct{}, 1),
		waitDone:   make(chan struct{}),
		readerDone: make(chan struct{}),
		drainDone:  make(chan struct{}),
		writerDone: make(chan struct{}),
		lastOutput: time.Now(),
		capture:    newCapture(cap),
	}
	emu.SetCallbacks(cvt.Callbacks{
		EnableMode:       func(m ansi.Mode) { r.setMode(m, true) },
		DisableMode:      func(m ansi.Mode) { r.setMode(m, false) },
		CursorVisibility: func(visible bool) { r.modeMu.Lock(); r.cursorVisible = visible; r.modeMu.Unlock() },
	})
	if sb := emu.Scrollback(); sb != nil {
		sb.SetOnEvict(r.capture.evict)
	}

	go func() { r.drainReplies() }()
	go func() { r.writeInput() }()
	go func() { r.readOutput() }()
	go func() {
		_ = cmd.Wait()
		close(r.waitDone)
		r.signalDirty()
	}()
	return r, nil
}

func (r *Run) setMode(m ansi.Mode, on bool) {
	r.modeMu.Lock()
	defer r.modeMu.Unlock()
	switch v := m.(type) {
	case ansi.DECMode:
		r.modes.DEC[int(v)] = on
	case ansi.ANSIMode:
		r.modes.ANSI[int(v)] = on
	}
}

func (r *Run) signalDirty() {
	select {
	case r.dirty <- struct{}{}:
	default:
	}
}

func (r *Run) readOutput() {
	defer close(r.readerDone)
	buf := make([]byte, 64*1024)
	for {
		n, err := r.p.Read(buf)
		if n > 0 {
			r.mu.Lock()
			_, _ = r.emu.Write(buf[:n])
			r.lastOutput = time.Now()
			if t := r.tee; t != nil {
				_, _ = t.out.Write(t.filter.Filter(buf[:n]))
			}
			r.mu.Unlock()
			r.signalDirty()
		}
		if err != nil {
			break
		}
	}
	r.drained.Store(true)
	r.signalDirty()
}

func (r *Run) drainReplies() {
	defer close(r.drainDone)
	buf := make([]byte, 4096)
	for {
		n, err := r.emu.Read(buf)
		if n > 0 && !r.teeing.Load() {
			r.input.push(bytes.Clone(buf[:n]))
		}
		if err != nil {
			return
		}
	}
}

func (r *Run) writeInput() {
	defer close(r.writerDone)
	for {
		b, ok := r.input.pop()
		if !ok {
			return
		}
		if len(b) == 0 {
			continue
		}
		if _, err := r.p.Write(b); err != nil {
			return
		}
	}
}

// Send queues bytes for the child.
func (r *Run) Send(b []byte) {
	if len(b) > 0 {
		r.input.push(bytes.Clone(b))
	}
}

// SendKey encodes and sends a key for the child's current cursor mode.
func (r *Run) SendKey(msg tea.KeyPressMsg) {
	r.Send(EncodeKey(msg, r.Modes().AppCursor()))
}

// SendMouse encodes and sends a mouse event relative to the pane's origin.
func (r *Run) SendMouse(msg tea.MouseMsg, origin Point) {
	r.Send(EncodeMouse(msg, origin, r.Size(), r.Modes()))
}

// SendPaste sends text, bracketed only when the child enabled it.
func (r *Run) SendPaste(text string) {
	r.Send(EncodePaste(text, r.Modes().BracketedPaste()))
}

// Status returns the status as of the last Poll.
func (r *Run) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

// Poll checks whether the child has ended and all its output is read.
func (r *Run) Poll() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.status.State != Live || !r.drained.Load() {
		return r.status
	}
	select {
	case <-r.waitDone:
	default:
		return r.status
	}
	st := Status{State: Exited}
	if r.killed {
		st = Status{State: Killed}
	} else if state := r.cmd.ProcessState; state != nil {
		if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			st = Status{State: Signalled, Signal: strconv.Itoa(int(ws.Signal()))}
		} else {
			st.Code = state.ExitCode()
		}
	}
	r.status = st
	return r.status
}

// Render returns the visible screen with styles, as ANSI.
func (r *Run) Render() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.emu.Render()
}

// Contents returns the visible screen as plain text.
func (r *Run) Contents() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.emu.String()
}

// Cursor returns the cursor position.
func (r *Run) Cursor() Point {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.emu.CursorPosition()
	return Point{X: p.X, Y: p.Y}
}

// Modes returns a copy of the child's modes.
func (r *Run) Modes() Modes {
	r.modeMu.Lock()
	defer r.modeMu.Unlock()
	return cloneModes(r.modes)
}

func cloneModes(m Modes) Modes {
	out := NewModes()
	for k, v := range m.DEC {
		out.DEC[k] = v
	}
	for k, v := range m.ANSI {
		out.ANSI[k] = v
	}
	return out
}

// WantsMouse reports whether the child has a mouse protocol on.
func (r *Run) WantsMouse() bool { return r.Modes().Mouse() != MouseNone }

// WantsFocusReports reports whether the child asked for focus reports.
func (r *Run) WantsFocusReports() bool { return r.Modes().WantsFocusReports() }

// QuietFor is how long since the child last wrote.
func (r *Run) QuietFor() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Since(r.lastOutput)
}

// Size returns the current PTY size.
func (r *Run) Size() Size {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.size
}

// Resize resizes the PTY and the emulator; the child gets SIGWINCH.
func (r *Run) Resize(size Size) {
	if !size.Valid() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if size == r.size {
		return
	}
	r.size = size
	_ = pty.Setsize(r.p, &pty.Winsize{Cols: uint16(size.Cols), Rows: uint16(size.Rows)})
	r.emu.Resize(size.Cols, size.Rows)
}

// StartTee repaints the screen onto out, then copies every later byte from the
// child through the alternate-screen filter. Terminal replies are suppressed:
// the real terminal answers them.
func (r *Run) StartTee(out io.Writer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	b.WriteString("\x1b[0m\x1b[H\x1b[2J")
	b.WriteString(strings.ReplaceAll(r.emu.Render(), "\n", "\r\n"))
	p := r.emu.CursorPosition()
	fmt.Fprintf(&b, "\x1b[0m\x1b[%d;%dH", p.Y+1, p.X+1)
	r.modeMu.Lock()
	if r.cursorVisible {
		b.WriteString("\x1b[?25h")
	} else {
		b.WriteString("\x1b[?25l")
	}
	b.WriteString(ModeSequence(r.modes))
	r.modeMu.Unlock()
	if _, err := io.WriteString(out, b.String()); err != nil {
		return err
	}
	r.tee = &tee{out: out}
	r.teeing.Store(true)
	return nil
}

// StopTee ends raw takeover; terminal replies answer queries again.
func (r *Run) StopTee() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tee = nil
	r.teeing.Store(false)
}

// Teeing reports whether raw takeover is copying the child's output.
func (r *Run) Teeing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tee != nil
}

// Transcript returns the coloured output so far: rows evicted from the
// emulator's scrollback, then its scrollback, then the screen, capped to the
// end of it.
func (r *Run) Transcript() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	b.WriteString(r.capture.text())
	if sb := r.emu.Scrollback(); sb != nil {
		for i := 0; i < sb.Len(); i++ {
			if line := sb.Line(i); line != nil {
				b.WriteString(renderLine(line))
				b.WriteByte('\n')
			}
		}
	}
	for y := 0; y < r.emu.Height(); y++ {
		line := make(uv.Line, 0, r.emu.Width())
		for x := 0; x < r.emu.Width(); x++ {
			if c := r.emu.CellAt(x, y); c != nil {
				line = append(line, *c)
			}
		}
		if strings.TrimSpace(Plain(renderLine(line))) == "" {
			continue
		}
		b.WriteString(renderLine(line))
		b.WriteByte('\n')
	}
	out := b.String()
	// Drop trailing empty rows on the screen; the loop above already skipped
	// them but a blank in the middle still got a newline.
	out = strings.TrimRight(out, "\n") + "\n"
	return Tail(out, r.capture.cap)
}

// PlainTranscript returns the transcript without styles.
func (r *Run) PlainTranscript() string { return Plain(r.Transcript()) }

// Kill sends SIGHUP to the child's process groups, then SIGKILL after
// KillGrace. It marks the run killed even if the child exits before then.
func (r *Run) Kill() {
	r.mu.Lock()
	if r.status.State != Live || r.killed {
		r.mu.Unlock()
		return
	}
	r.killed = true
	groups := r.processGroupsLocked()
	r.killGroups = groups
	r.mu.Unlock()
	signalGroups(groups, unix.SIGHUP)
	r.killTimer = time.AfterFunc(KillGrace, func() { signalGroups(groups, unix.SIGKILL) })
}

// KillNow sends SIGKILL to the groups Kill signalled.
func (r *Run) KillNow() {
	r.mu.Lock()
	groups := append([]int(nil), r.killGroups...)
	r.mu.Unlock()
	signalGroups(groups, unix.SIGKILL)
}

func (r *Run) processGroupsLocked() []int {
	var groups []int
	if r.cmd.Process != nil {
		groups = append(groups, r.cmd.Process.Pid)
	}
	if g, err := unix.IoctlGetInt(int(r.p.Fd()), unix.TIOCGPGRP); err == nil && g > 0 {
		groups = append(groups, g)
	}
	seen := map[int]bool{}
	out := groups[:0]
	for _, g := range groups {
		if g > 0 && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}

func signalGroups(groups []int, sig unix.Signal) {
	for _, g := range groups {
		if g > 0 {
			_ = unix.Kill(-g, sig)
		}
	}
}

// Close releases the PTY and emulator. It does not wait for the child; kill
// it first when quitting.
func (r *Run) Close() {
	r.closeOnce.Do(func() {
		if r.killTimer != nil {
			r.killTimer.Stop()
		}
		_ = r.p.Close()
		r.input.close()
		_ = r.emu.Close()
	})
}

// capture keeps rows evicted from the emulator's scrollback and the SGR state
// at the cut.
type capture struct {
	evicted []string
	bytes   int
	cap     int
}

func newCapture(cap int) *capture {
	if cap <= 0 {
		cap = TranscriptCap
	}
	return &capture{cap: cap}
}

func (c *capture) evict(line uv.Line) {
	text := renderLine(line) + "\n"
	c.evicted = append(c.evicted, text)
	c.bytes += len(text)
	limit := c.cap * 2
	if limit < 4096 {
		limit = 4096
	}
	for c.bytes > limit && len(c.evicted) > 1 {
		c.bytes -= len(c.evicted[0])
		c.evicted = c.evicted[1:]
	}
	// Drop the slice's old backing array once it is mostly unused.
	if len(c.evicted) > 0 && cap(c.evicted) > 2*len(c.evicted) {
		c.evicted = append([]string(nil), c.evicted...)
	}
}

func (c *capture) text() string {
	var b strings.Builder
	b.Grow(c.bytes)
	for _, line := range c.evicted {
		b.WriteString(line)
	}
	return Tail(b.String(), c.cap)
}

func renderLine(line uv.Line) string {
	for len(line) > 0 {
		last := line[len(line)-1]
		if last.IsZero() || last.Equal(&uv.EmptyCell) {
			line = line[:len(line)-1]
			continue
		}
		break
	}
	return line.Render()
}

// inputQueue is an unbounded byte queue: a child that stops reading must not
// block the UI or the emulator's reply reader.
type inputQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	q      [][]byte
	closed bool
}

func newInputQueue() *inputQueue {
	q := &inputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *inputQueue) push(b []byte) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.q = append(q.q, b)
	q.cond.Signal()
}

func (q *inputQueue) pop() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.q) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.q) == 0 {
		return nil, false
	}
	b := q.q[0]
	q.q[0] = nil
	q.q = q.q[1:]
	return b, true
}

func (q *inputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}
