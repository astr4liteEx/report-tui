// Encoding keys, mouse events and pastes as xterm would send them, plus the
// byte filters a raw takeover needs. Expected bytes follow xterm's ctlseqs.
package run

import (
	"bytes"
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// Modes is a snapshot of the DEC and ANSI modes a child has turned on.
type Modes struct {
	DEC  map[int]bool
	ANSI map[int]bool
}

// NewModes returns an empty mode set.
func NewModes() Modes { return Modes{DEC: map[int]bool{}, ANSI: map[int]bool{}} }

// DEC reports whether DEC mode n is on.
func (m Modes) DECOn(n int) bool { return m.DEC[n] }

// AppCursor reports whether DECCKM is on.
func (m Modes) AppCursor() bool { return m.DECOn(1) }

// BracketedPaste reports whether bracketed paste is on.
func (m Modes) BracketedPaste() bool { return m.DECOn(2004) }

// WantsFocusReports reports whether focus reporting is on.
func (m Modes) WantsFocusReports() bool { return m.DECOn(1004) }

// MouseMode is the mouse protocol the child asked for.
type MouseMode uint8

const (
	MouseNone MouseMode = iota
	MousePress
	MousePressRelease
	MouseButtonMotion
	MouseAnyMotion
)

// Mouse reports the mouse protocol in force.
func (m Modes) Mouse() MouseMode {
	switch {
	case m.DECOn(1003):
		return MouseAnyMotion
	case m.DECOn(1002):
		return MouseButtonMotion
	case m.DECOn(1001), m.DECOn(1000):
		return MousePressRelease
	case m.DECOn(9):
		return MousePress
	default:
		return MouseNone
	}
}

// SGRMouse reports whether the child wants SGR mouse coordinates.
func (m Modes) SGRMouse() bool { return m.DECOn(1006) }

// Point is a screen position in cells, zero-based.
type Point struct {
	X, Y int
}

// modifierParam is xterm's modifier parameter: 1 + shift + 2*alt + 4*ctrl.
func modifierParam(k tea.Key) int {
	m := 1
	if k.Mod&tea.ModShift != 0 {
		m++
	}
	if k.Mod&tea.ModAlt != 0 {
		m += 2
	}
	if k.Mod&tea.ModCtrl != 0 {
		m += 4
	}
	return m
}

// ControlByte maps a character to the byte xterm sends for ctrl+character.
func ControlByte(c rune) (byte, bool) {
	switch {
	case c >= 'a' && c <= 'z':
		return byte(c-'a') + 1, true
	case c >= 'A' && c <= 'Z':
		return byte(c-'A') + 1, true
	case c == ' ' || c == '@' || c == '2':
		return 0, true
	case c == '[' || c == '3':
		return 27, true
	case c == '\\' || c == '4':
		return 28, true
	case c == ']' || c == '5':
		return 29, true
	case c == '^' || c == '6':
		return 30, true
	case c == '_' || c == '7' || c == '/':
		return 31, true
	case c == '8' || c == '?':
		return 127, true
	default:
		return 0, false
	}
}

// keyRune is the character a key event means, or 0 for a special key.
func keyRune(k tea.Key) rune {
	if k.Text != "" {
		r := []rune(k.Text)
		if len(r) == 1 {
			return r[0]
		}
		return 0
	}
	if k.Code >= 0x20 && k.Code < tea.KeyExtended && k.Code != 0x7f {
		return k.Code
	}
	return 0
}

// EncodeKey returns the bytes for a key press. appCursor is the child's
// application cursor mode (DECCKM).
func EncodeKey(msg tea.KeyPressMsg, appCursor bool) []byte {
	k := tea.Key(msg)
	m := modifierParam(k)
	cursor := func(fin byte) []byte {
		switch {
		case m > 1:
			return []byte(fmt.Sprintf("\x1b[1;%d%c", m, fin))
		case appCursor:
			return []byte{0x1b, 'O', fin}
		default:
			return []byte{0x1b, '[', fin}
		}
	}
	tilde := func(n int) []byte {
		if m > 1 {
			return []byte(fmt.Sprintf("\x1b[%d;%d~", n, m))
		}
		return []byte(fmt.Sprintf("\x1b[%d~", n))
	}

	var out []byte
	alt := k.Mod&tea.ModAlt != 0
	ctrl := k.Mod&tea.ModCtrl != 0
	isChar := k.Code >= 0x20 && k.Code < tea.KeyExtended && k.Code != 0x7f
	switch k.Code {
	case tea.KeyEnter:
		if ctrl || k.Mod&tea.ModShift != 0 {
			out = []byte{'\r'}
		} else {
			out = []byte{'\r'}
		}
	case tea.KeyTab:
		if k.Mod&tea.ModShift != 0 {
			out = []byte("\x1b[Z")
		} else {
			out = []byte{'\t'}
		}
	case tea.KeyBackspace:
		out = []byte{0x7f}
	case tea.KeyEsc:
		out = []byte{0x1b}
	case tea.KeyUp:
		out = cursor('A')
	case tea.KeyDown:
		out = cursor('B')
	case tea.KeyRight:
		out = cursor('C')
	case tea.KeyLeft:
		out = cursor('D')
	case tea.KeyHome:
		out = cursor('H')
	case tea.KeyEnd:
		out = cursor('F')
	case tea.KeyInsert:
		out = tilde(2)
	case tea.KeyDelete:
		out = tilde(3)
	case tea.KeyPgUp:
		out = tilde(5)
	case tea.KeyPgDown:
		out = tilde(6)
	case tea.KeyF1, tea.KeyF2, tea.KeyF3, tea.KeyF4:
		fin := []byte{'P', 'Q', 'R', 'S'}[k.Code-tea.KeyF1]
		if m > 1 {
			out = []byte(fmt.Sprintf("\x1b[1;%d%c", m, fin))
		} else {
			out = []byte{0x1b, 'O', fin}
		}
	case tea.KeyF5, tea.KeyF6, tea.KeyF7, tea.KeyF8, tea.KeyF9, tea.KeyF10, tea.KeyF11, tea.KeyF12:
		out = tilde([]int{15, 17, 18, 19, 20, 21, 23, 24}[k.Code-tea.KeyF5])
	default:
		r := keyRune(k)
		if r == 0 {
			return nil
		}
		if ctrl {
			if b, ok := ControlByte(r); ok {
				out = []byte{b}
			} else {
				out = []byte(string(r))
			}
		} else {
			out = []byte(string(r))
		}
	}
	if alt && isChar {
		out = append([]byte{0x1b}, out...)
	}
	return out
}

// EncodeMouse returns the bytes for a mouse event over a pane at origin of
// size, in the child's protocol. Empty when the child did not ask for this
// event.
func EncodeMouse(msg tea.MouseMsg, origin Point, size Size, modes Modes) []byte {
	mode := modes.Mouse()
	if mode == MouseNone {
		return nil
	}
	m := msg.Mouse()
	inside := m.X >= origin.X && m.Y >= origin.Y &&
		m.X < origin.X+size.Cols && m.Y < origin.Y+size.Rows
	if !inside {
		return nil
	}
	x, y := m.X-origin.X+1, m.Y-origin.Y+1

	code, release, ok := mouseCode(msg, mode)
	if !ok {
		return nil
	}
	if m.Mod&tea.ModShift != 0 {
		code += 4
	}
	if m.Mod&tea.ModAlt != 0 {
		code += 8
	}
	if m.Mod&tea.ModCtrl != 0 {
		code += 16
	}
	if modes.SGRMouse() {
		fin := byte('M')
		if release {
			fin = 'm'
		}
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", code, x, y, fin))
	}
	if release {
		code = 3
	}
	if x > 223 || y > 223 {
		return nil
	}
	return []byte{0x1b, '[', 'M', byte(32 + code), byte(32 + x), byte(32 + y)}
}

// mouseCode is the xterm button code for a Bubble Tea mouse message.
func mouseCode(msg tea.MouseMsg, mode MouseMode) (code int, release bool, ok bool) {
	button := func(b tea.MouseButton) (int, bool) {
		switch b {
		case tea.MouseLeft:
			return 0, true
		case tea.MouseMiddle:
			return 1, true
		case tea.MouseRight:
			return 2, true
		case tea.MouseWheelUp:
			return 64, true
		case tea.MouseWheelDown:
			return 65, true
		default:
			return 0, false
		}
	}
	switch msg.(type) {
	case tea.MouseClickMsg:
		c, ok := button(msg.Mouse().Button)
		return c, false, ok
	case tea.MouseReleaseMsg:
		if mode == MousePress {
			return 0, false, false
		}
		c, ok := button(msg.Mouse().Button)
		return c, true, ok
	case tea.MouseWheelMsg:
		c, ok := button(msg.Mouse().Button)
		return c, false, ok
	case tea.MouseMotionMsg:
		if mode != MouseButtonMotion && mode != MouseAnyMotion {
			return 0, false, false
		}
		b := msg.Mouse().Button
		if b == tea.MouseNone {
			if mode != MouseAnyMotion {
				return 0, false, false
			}
			return 35, false, true
		}
		c, ok := button(b)
		return 32 + c, false, ok
	default:
		return 0, false, false
	}
}

// EncodePaste returns text wrapped for bracketed paste only when the child
// enabled it.
func EncodePaste(text string, bracketed bool) []byte {
	if bracketed {
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	return []byte(text)
}

// Alternate-screen switches the raw tee drops, so a child cannot leave the
// TUI's own screen.
var altScreen = [][]byte{
	[]byte("\x1b[?1049h"), []byte("\x1b[?1049l"),
	[]byte("\x1b[?1047h"), []byte("\x1b[?1047l"),
	[]byte("\x1b[?47h"), []byte("\x1b[?47l"),
}

// AltScreenFilter drops alternate-screen switches from a byte stream, holding
// back a partial escape at the end of one read so a switch split across reads
// is still caught.
type AltScreenFilter struct {
	carry []byte
}

// Filter returns data without alternate-screen switches.
func (f *AltScreenFilter) Filter(data []byte) []byte {
	buf := append(f.carry, data...)
	f.carry = nil
	var out bytes.Buffer
	for i := 0; i < len(buf); {
		if buf[i] == 0x1b {
			rest := buf[i:]
			matched := false
			for _, seq := range altScreen {
				if bytes.HasPrefix(rest, seq) {
					i += len(seq)
					matched = true
					break
				}
				if bytes.HasPrefix(seq, rest) {
					f.carry = append(f.carry[:0], rest...)
					return out.Bytes()
				}
			}
			if matched {
				continue
			}
		}
		out.WriteByte(buf[i])
		i++
	}
	return out.Bytes()
}

// TakeFocusReports removes ESC[I and ESC[O from raw input and reports whether
// the last one said focused.
func TakeFocusReports(data []byte) ([]byte, *bool) {
	var rest []byte
	var focused *bool
	for i := 0; i < len(data); {
		switch {
		case bytes.HasPrefix(data[i:], []byte("\x1b[I")):
			on := true
			focused = &on
			i += 3
		case bytes.HasPrefix(data[i:], []byte("\x1b[O")):
			off := false
			focused = &off
			i += 3
		default:
			rest = append(rest, data[i])
			i++
		}
	}
	return rest, focused
}

// ResetChildModes is the sequence that takes a child's terminal modes back.
const ResetChildModes = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1005l\x1b[?1006l\x1b[?1015l\x1b[?2004l" +
	"\x1b[?1l\x1b>\x1b[?25h\x1b[0m\x1b[?1004l\x1b[<u\x1b[?2026l\x1b[0 q"

// ModeState is one mode for a takeover repaint.
type ModeState struct {
	DEC    bool
	Number int
	On     bool
}

// ModeSequence writes the modes in a state, skipping the alternate screen and
// synchronized output, which the host owns.
func ModeSequence(modes Modes) string {
	var b bytes.Buffer
	for n, on := range modes.DEC {
		if n == 47 || n == 1047 || n == 1049 || n == 2026 {
			continue
		}
		state := 'l'
		if on {
			state = 'h'
		}
		b.WriteString("\x1b[?")
		b.WriteString(strconv.Itoa(n))
		b.WriteByte(byte(state))
	}
	return b.String()
}
