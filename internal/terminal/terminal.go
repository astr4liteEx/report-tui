// Package terminal owns the real terminal's input and output while Bubble Tea
// and a run share it. The program never hands the terminal over: input is
// routed to one of them, and Bubble Tea's output is gated during a raw
// takeover. This is the trial's working design from trials/cvt-takeover, not
// tea.Exec.
package terminal

import (
	"bytes"
	"io"
	"os"
	"sync"

	"github.com/astr4liteEx/report-tui/internal/run"
)

// EventKind is what the terminal noticed while it bypassed Bubble Tea.
type EventKind uint8

const (
	// Toggle means the raw input contained the toggle-takeover byte.
	Toggle EventKind = iota
)

// Event is sent to the app from the input pump.
type Event struct {
	Kind EventKind
}

type inputMode uint8

const (
	modeApp inputMode = iota
	modeHeld
	modeRaw
)

// Terminal owns stdin, stdout and the takeover state.
type Terminal struct {
	In  io.Reader
	Out io.Writer

	outMu sync.Mutex // Bubble Tea's output gate
	full  bool

	imu    sync.Mutex // input routing, held bytes and mode
	mode   inputMode
	held   []byte
	run    *run.Run
	toggle map[byte]bool

	pr, pw os.File
	events chan Event
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// New starts a terminal reading In and writing Out.
func New(in io.Reader, out io.Writer) *Terminal {
	pr, pw, err := os.Pipe()
	if err != nil {
		panic("terminal: " + err.Error())
	}
	return &Terminal{
		In: in, Out: out,
		toggle: map[byte]bool{0x14: true}, // ctrl-t until the app sets its bindings
		pr:     *pr,
		pw:     *pw,
		events: make(chan Event, 16),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
}

// Events carries notices from raw input.
func (t *Terminal) Events() <-chan Event { return t.events }

// SetToggle sets the one-byte keys that toggle takeover, from the bindings.
func (t *Terminal) SetToggle(keys []byte) {
	t.imu.Lock()
	defer t.imu.Unlock()
	t.toggle = map[byte]bool{}
	for _, b := range keys {
		t.toggle[b] = true
	}
}

// Fd is the read end of the input pipe. Bubble Tea's cancelable reader polls
// this, not the real stdin, so the pump and Bubble Tea never race for bytes.
func (t *Terminal) Fd() uintptr { return t.pr.Fd() }

// Name describes the input pipe for Bubble Tea's reader.
func (t *Terminal) Name() string { return "report-tui-input" }

// Done is closed when Stop is called.
func (t *Terminal) Done() <-chan struct{} { return t.done }

// Close releases the input pipe. Model.Run calls Stop first; both are safe to
// call more than once.
func (t *Terminal) Close() error {
	t.once.Do(func() {
		_ = t.pr.Close()
		_ = t.pw.Close()
		close(t.done)
	})
	return nil
}

// Pump reads In and routes it. It returns when In fails or Stop is called.
func (t *Terminal) Pump() {
	buf := make([]byte, 4096)
	for {
		select {
		case <-t.stop:
			return
		default:
		}
		n, err := t.In.Read(buf)
		if n > 0 {
			t.feed(bytes.Clone(buf[:n]))
		}
		if err != nil {
			return
		}
	}
}

// Stop stops Pump noticing anything further. A read already blocked in In is
// left to the process exit.
func (t *Terminal) Stop() {
	select {
	case <-t.stop:
	default:
		close(t.stop)
	}
	_ = t.pw.Close()
}

// Feed routes bytes as if the pump had read them. For tests.
func (t *Terminal) Feed(data []byte) { t.feed(bytes.Clone(data)) }

func (t *Terminal) feed(data []byte) {
	t.imu.Lock()
	defer t.imu.Unlock()
	t.route(data)
}

// route sends data to the app or the run, holding bytes after a raw toggle
// until the switch is complete.
func (t *Terminal) route(data []byte) {
	for len(data) > 0 {
		switch t.mode {
		case modeApp:
			_, _ = t.pw.Write(data)
			return
		case modeHeld:
			t.held = append(t.held, data...)
			return
		case modeRaw:
			if t.run != nil && !t.run.WantsFocusReports() {
				data, _ = run.TakeFocusReports(data)
				if len(data) == 0 {
					return
				}
			}
			at := bytes.IndexFunc(data, func(r rune) bool { return r < 256 && t.toggle[byte(r)] })
			if at < 0 {
				if t.run != nil {
					t.run.Send(data)
				}
				return
			}
			if at > 0 && t.run != nil {
				t.run.Send(data[:at])
			}
			held := append([]byte(nil), data[at+1:]...)
			t.mode = modeHeld
			t.held = append(t.held, held...)
			select {
			case t.events <- Event{Kind: Toggle}:
			default:
			}
			return
		}
	}
}

// Read is Bubble Tea's input: bytes the pump routed to the app, through a
// pipe so Bubble Tea can cancel a read.
func (t *Terminal) Read(p []byte) (int, error) { return t.pr.Read(p) }

// Write is Bubble Tea's output: dropped during raw takeover and with \n sent
// as \r\n, which a custom output needs because the terminal is in raw mode.
func (t *Terminal) Write(p []byte) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.full {
		return len(p), nil
	}
	if _, err := t.Out.Write(bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// EnterRaw hands the screen to r: Bubble Tea's output is dropped, the run's
// screen is painted, and later output is copied to the terminal. Input goes
// straight to the run except the toggle. Any held bytes are sent.
func (t *Terminal) EnterRaw(r *run.Run, size run.Size) error {
	t.outMu.Lock()
	t.full = true
	t.outMu.Unlock()
	if err := r.StartTee(screenWriter{t}); err != nil {
		t.outMu.Lock()
		t.full = false
		t.outMu.Unlock()
		return err
	}
	t.imu.Lock()
	t.run = r
	t.mode = modeRaw
	held := t.held
	t.held = nil
	t.imu.Unlock()
	if len(held) > 0 {
		t.feed(held)
	}
	return nil
}

// LeaveRaw takes the screen back: the child's modes reset, the screen cleared,
// Bubble Tea's output allowed again, and held bytes given back to Bubble Tea.
func (t *Terminal) LeaveRaw() error {
	if r := t.rawRun(); r != nil {
		r.StopTee()
	}
	t.outMu.Lock()
	_, err := io.WriteString(t.Out, run.ResetChildModes+"\x1b[?25l\x1b[?2004h\x1b[H\x1b[2J")
	t.full = false
	t.outMu.Unlock()
	t.imu.Lock()
	t.mode = modeApp
	t.run = nil
	held := t.held
	t.held = nil
	t.imu.Unlock()
	if len(held) > 0 {
		t.feed(held)
	}
	return err
}

// FullForTest reports whether Bubble Tea's output is gated. It is used by
// tests; no caller in this package needs it.
func (t *Terminal) FullForTest() bool {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	return t.full
}

// IsRaw reports whether raw takeover is in force.
func (t *Terminal) IsRaw() bool {
	t.imu.Lock()
	defer t.imu.Unlock()
	return t.mode == modeRaw || t.mode == modeHeld && t.run != nil
}

func (t *Terminal) rawRun() *run.Run {
	t.imu.Lock()
	defer t.imu.Unlock()
	return t.run
}

// Held reports how many bytes are waiting for a switch to finish.
func (t *Terminal) Held() int {
	t.imu.Lock()
	defer t.imu.Unlock()
	return len(t.held)
}

type screenWriter struct{ t *Terminal }

func (w screenWriter) Write(p []byte) (int, error) {
	w.t.outMu.Lock()
	defer w.t.outMu.Unlock()
	return w.t.Out.Write(p)
}
