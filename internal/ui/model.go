package ui

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/astr4liteEx/report-tui/internal/terminal"
	"github.com/charmbracelet/colorprofile"
	xterm "github.com/charmbracelet/x/term"
)

const tickEvery = 50 * time.Millisecond

type tickMsg struct{}
type terminalMsg struct{ event terminal.Event }

// Model adapts App to Bubble Tea. The app's own View is a string for headless
// tests; Bubble Tea gets a tea.View around it.
type Model struct {
	App  *App
	Term *terminal.Terminal
}

// Init starts the redraw tick.
func (m *Model) Init() tea.Cmd { return m.tick() }

func (m *Model) tick() tea.Cmd {
	return tea.Tick(tickEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// Update handles terminal size, input, run polls and the raw takeover toggle.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.App.SetSize(v.Width, v.Height)
		return m, nil
	case tea.FocusMsg:
		m.App.SetFocused(true)
	case tea.BlurMsg:
		m.App.SetFocused(false)
	case tea.KeyPressMsg:
		m.App.HandleKey(v)
	case tea.MouseClickMsg:
		m.App.HandleMouse(v)
	case tea.MouseReleaseMsg:
		m.App.HandleMouse(v)
	case tea.MouseWheelMsg:
		m.App.HandleMouse(v)
	case tea.MouseMotionMsg:
		m.App.HandleMouse(v)
	case tea.PasteMsg:
		m.App.HandlePaste(v.Content)
	case terminalMsg:
		m.App.HandleTerminalEvent(v.event)
	case tickMsg:
		m.App.Tick()
		m.App.syncPane()
		return m, m.tick()
	}
	// A new run or a reload can change the layout's blank rows.
	m.App.syncPane()
	if m.App.TakeFullRedraw() {
		return m, tea.ClearScreen
	}
	if m.App.ShouldQuit() {
		return m, tea.Quit
	}
	return m, nil
}

// View draws the app.
func (m *Model) View() tea.View {
	v := tea.NewView(m.App.View())
	v.AltScreen = true
	v.MouseMode = m.App.MouseMode()
	return v
}

// Run starts the Bubble Tea program with this terminal's streams. It makes
// the real stdin raw itself because Bubble Tea sees the host's input pipe,
// not that terminal, and it follows SIGWINCH because Bubble Tea does not.
func (m *Model) Run() error {
	restore := func() {}
	if f, ok := m.Term.In.(interface{ Fd() uintptr }); ok && xterm.IsTerminal(f.Fd()) {
		old, err := xterm.MakeRaw(f.Fd())
		if err == nil {
			restore = func() { _ = xterm.Restore(f.Fd(), old) }
		}
	}
	defer restore()
	w, h := m.initialSize()
	// The terminal's Fd is its input pipe, not a TTY, so Bubble Tea would
	// detect NoTTY from it and strip every colour. Detect from the real
	// stdout instead, while still writing through the terminal's gate.
	profile := colorprofile.Detect(os.Stdout, os.Environ())
	p := tea.NewProgram(m,
		tea.WithInput(m.Term),
		tea.WithOutput(m.Term),
		tea.WithColorProfile(profile),
		tea.WithWindowSize(w, h),
	)
	go m.Term.Pump()
	go func() {
		for {
			select {
			case <-m.Term.Done():
				return
			case ev := <-m.Term.Events():
				p.Send(terminalMsg{event: ev})
			}
		}
	}()
	stopResize := make(chan struct{})
	go m.watchResize(p, stopResize)
	_, err := p.Run()
	close(stopResize)
	m.Term.Stop()
	return err
}

func (m *Model) initialSize() (int, int) {
	if w, h, ok := m.outSize(); ok {
		return w, h
	}
	return max(m.App.Width, 1), max(m.App.Height, 1)
}

func (m *Model) outSize() (int, int, bool) {
	f, ok := m.Term.Out.(interface{ Fd() uintptr })
	if !ok {
		return 0, 0, false
	}
	w, h, err := xterm.GetSize(f.Fd())
	if err != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

func (m *Model) watchResize(p *tea.Program, stop <-chan struct{}) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	defer signal.Stop(ch)
	for {
		select {
		case <-stop:
			return
		case <-m.Term.Done():
			return
		case <-ch:
			if w, h, ok := m.outSize(); ok {
				p.Send(tea.WindowSizeMsg{Width: w, Height: h})
			}
		}
	}
}
