package run

import (
	"bytes"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func key(code rune, text string, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text, Mod: mod}
}

func TestPrintableCharactersAreUTF8(t *testing.T) {
	if got := EncodeKey(key('a', "a", 0), false); string(got) != "a" {
		t.Errorf("a = %q", got)
	}
	if got := EncodeKey(key('a', "A", tea.ModShift), false); string(got) != "A" {
		t.Errorf("shift a = %q", got)
	}
	if got := EncodeKey(key('é', "é", 0), false); string(got) != "é" {
		t.Errorf("é = %q", got)
	}
}

func TestControlAndAltCombinations(t *testing.T) {
	cases := []struct {
		msg  tea.KeyPressMsg
		want []byte
	}{
		{key('a', "", tea.ModCtrl), []byte{0x01}},
		{key('c', "", tea.ModCtrl), []byte{0x03}},
		{key(' ', " ", tea.ModCtrl), []byte{0}},
		{key('x', "x", tea.ModAlt), []byte("\x1bx")},
		{key('a', "", tea.ModCtrl|tea.ModAlt), []byte("\x1b\x01")},
	}
	for _, c := range cases {
		if got := EncodeKey(c.msg, false); !bytes.Equal(got, c.want) {
			t.Errorf("%v = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestEditingKeys(t *testing.T) {
	cases := []struct {
		msg  tea.KeyPressMsg
		want string
	}{
		{key(tea.KeyEnter, "", 0), "\r"},
		{key(tea.KeyTab, "", 0), "\t"},
		{key(tea.KeyTab, "", tea.ModShift), "\x1b[Z"},
		{key(tea.KeyBackspace, "", 0), "\x7f"},
		{key(tea.KeyEsc, "", 0), "\x1b"},
		{key(tea.KeyDelete, "", 0), "\x1b[3~"},
		{key(tea.KeyInsert, "", 0), "\x1b[2~"},
		{key(tea.KeyPgUp, "", 0), "\x1b[5~"},
		{key(tea.KeyPgDown, "", 0), "\x1b[6~"},
	}
	for _, c := range cases {
		if got := string(EncodeKey(c.msg, false)); got != c.want {
			t.Errorf("%v = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestCursorKeysFollowApplicationMode(t *testing.T) {
	if got := string(EncodeKey(key(tea.KeyUp, "", 0), false)); got != "\x1b[A" {
		t.Errorf("up = %q", got)
	}
	if got := string(EncodeKey(key(tea.KeyLeft, "", 0), false)); got != "\x1b[D" {
		t.Errorf("left = %q", got)
	}
	if got := string(EncodeKey(key(tea.KeyHome, "", 0), false)); got != "\x1b[H" {
		t.Errorf("home = %q", got)
	}
	if got := string(EncodeKey(key(tea.KeyUp, "", 0), true)); got != "\x1bOA" {
		t.Errorf("app up = %q", got)
	}
	if got := string(EncodeKey(key(tea.KeyEnd, "", 0), true)); got != "\x1bOF" {
		t.Errorf("app end = %q", got)
	}
}

func TestModifiedCursorAndTildeKeys(t *testing.T) {
	cases := []struct {
		msg  tea.KeyPressMsg
		want string
	}{
		{key(tea.KeyUp, "", tea.ModShift), "\x1b[1;2A"},
		{key(tea.KeyRight, "", tea.ModCtrl), "\x1b[1;5C"},
		{key(tea.KeyDelete, "", tea.ModCtrl), "\x1b[3;5~"},
	}
	for _, c := range cases {
		if got := string(EncodeKey(c.msg, false)); got != c.want {
			t.Errorf("%v = %q, want %q", c.msg, got, c.want)
		}
	}
	if got := string(EncodeKey(key(tea.KeyUp, "", tea.ModAlt), true)); got != "\x1b[1;3A" {
		t.Errorf("a modifier wins over application mode: %q", got)
	}
}

func TestFunctionKeys(t *testing.T) {
	cases := []struct {
		msg  tea.KeyPressMsg
		want string
	}{
		{key(tea.KeyF1, "", 0), "\x1bOP"},
		{key(tea.KeyF4, "", 0), "\x1bOS"},
		{key(tea.KeyF5, "", 0), "\x1b[15~"},
		{key(tea.KeyF12, "", 0), "\x1b[24~"},
		{key(tea.KeyF1, "", tea.ModShift), "\x1b[1;2P"},
	}
	for _, c := range cases {
		if got := string(EncodeKey(c.msg, false)); got != c.want {
			t.Errorf("%v = %q, want %q", c.msg, got, c.want)
		}
	}
}

func modes(dec ...int) Modes {
	m := NewModes()
	for _, n := range dec {
		m.DEC[n] = true
	}
	return m
}

func TestMouseEncoding(t *testing.T) {
	origin := Point{X: 10, Y: 3}
	pane := Size{Rows: 10, Cols: 40}
	enc := func(msg tea.MouseMsg, m Modes) []byte { return EncodeMouse(msg, origin, pane, m) }
	leftDown := tea.MouseClickMsg{X: 12, Y: 5, Button: tea.MouseLeft}
	leftUp := tea.MouseReleaseMsg{X: 12, Y: 5, Button: tea.MouseLeft}

	if got := enc(leftDown, NewModes()); len(got) != 0 {
		t.Errorf("nothing unless asked: %q", got)
	}
	if got := string(enc(leftDown, modes(1000, 1006))); got != "\x1b[<0;3;3M" {
		t.Errorf("sgr down = %q", got)
	}
	if got := string(enc(leftUp, modes(1000, 1006))); got != "\x1b[<0;3;3m" {
		t.Errorf("sgr up = %q", got)
	}
	if got := string(enc(tea.MouseClickMsg{X: 10, Y: 3, Button: tea.MouseRight}, modes(1000, 1006))); got != "\x1b[<2;1;1M" {
		t.Errorf("sgr right = %q", got)
	}
	if got := string(enc(leftDown, modes(1000))); got != "\x1b[M ##" {
		t.Errorf("x10 down = %q", got)
	}
	if got := string(enc(leftUp, modes(1000))); got != "\x1b[M###" {
		t.Errorf("x10 up = %q", got)
	}
	if got := enc(leftUp, modes(1000)); string(got) != "\x1b[M###" {
		t.Errorf("x10 release = %q", got)
	}
	if got := enc(leftUp, modes(1000)); len(got) == 0 {
		t.Error("press-release should send release")
	}
	if got := enc(leftUp, modes(9, 1006)); len(got) != 0 {
		t.Errorf("press-only drops releases: %q", got)
	}
	if got := enc(tea.MouseMotionMsg{X: 12, Y: 5, Button: tea.MouseLeft}, modes(1000, 1006)); len(got) != 0 {
		t.Errorf("press-release drops drags: %q", got)
	}
	if got := string(enc(tea.MouseMotionMsg{X: 12, Y: 5, Button: tea.MouseLeft}, modes(1002, 1006))); got != "\x1b[<32;3;3M" {
		t.Errorf("drag = %q", got)
	}
	if got := string(enc(tea.MouseMotionMsg{X: 12, Y: 5}, modes(1003, 1006))); got != "\x1b[<35;3;3M" {
		t.Errorf("motion = %q", got)
	}
	if got := string(enc(tea.MouseWheelMsg{X: 12, Y: 5, Button: tea.MouseWheelUp}, modes(1000, 1006))); got != "\x1b[<64;3;3M" {
		t.Errorf("wheel up = %q", got)
	}
	if got := string(enc(tea.MouseWheelMsg{X: 12, Y: 5, Button: tea.MouseWheelDown}, modes(1000, 1006))); got != "\x1b[<65;3;3M" {
		t.Errorf("wheel down = %q", got)
	}
	ctrl := tea.MouseClickMsg{X: 12, Y: 5, Button: tea.MouseLeft, Mod: tea.ModCtrl}
	if got := string(enc(ctrl, modes(1000, 1006))); got != "\x1b[<16;3;3M" {
		t.Errorf("ctrl click = %q", got)
	}
	for _, msg := range []tea.MouseMsg{
		tea.MouseClickMsg{X: 9, Y: 5, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 50, Y: 5, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 12, Y: 13, Button: tea.MouseLeft},
	} {
		if got := enc(msg, modes(1000, 1006)); len(got) != 0 {
			t.Errorf("outside the pane: %q", got)
		}
	}
}

func TestPasteIsBracketedOnlyWhenEnabled(t *testing.T) {
	if got := string(EncodePaste("ls -l", true)); got != "\x1b[200~ls -l\x1b[201~" {
		t.Errorf("bracketed = %q", got)
	}
	if got := string(EncodePaste("ls -l", false)); got != "ls -l" {
		t.Errorf("plain = %q", got)
	}
}

func TestAltScreenFilter(t *testing.T) {
	for _, seq := range []string{"\x1b[?1049h", "\x1b[?1049l", "\x1b[?1047h", "\x1b[?1047l", "\x1b[?47h", "\x1b[?47l"} {
		var f AltScreenFilter
		if got := string(f.Filter([]byte("a" + seq + "b"))); got != "ab" {
			t.Errorf("%q = %q", seq, got)
		}
	}
	var f AltScreenFilter
	if got := string(f.Filter([]byte("x\x1b[?10"))); got != "x" {
		t.Errorf("first half = %q", got)
	}
	if got := string(f.Filter([]byte("49lhello\x1b[1m"))); got != "hello\x1b[1m" {
		t.Errorf("second half = %q", got)
	}
	var g AltScreenFilter
	if got := string(g.Filter([]byte("\x1b[?10"))); got != "" {
		t.Errorf("lookalike held = %q", got)
	}
	if got := string(g.Filter([]byte("00h"))); got != "\x1b[?1000h" {
		t.Errorf("lookalike = %q", got)
	}
	if got := string(g.Filter([]byte("\x1b"))); got != "" {
		t.Errorf("escape held = %q", got)
	}
	if got := string(g.Filter([]byte("[2J"))); got != "\x1b[2J" {
		t.Errorf("csi passed = %q", got)
	}
}

func TestTakeFocusReports(t *testing.T) {
	rest, got := TakeFocusReports([]byte("ab\x1b[Oc\x1b[I\x1b[Od"))
	if string(rest) != "abcd" || got == nil || *got != false {
		t.Errorf("rest=%q got=%v", rest, got)
	}
	rest, got = TakeFocusReports([]byte("\x1b[A\x1b[I"))
	if string(rest) != "\x1b[A" || got == nil || *got != true {
		t.Errorf("arrow rest=%q got=%v", rest, got)
	}
	rest, got = TakeFocusReports([]byte("plain"))
	if string(rest) != "plain" || got != nil {
		t.Errorf("plain rest=%q got=%v", rest, got)
	}
}
