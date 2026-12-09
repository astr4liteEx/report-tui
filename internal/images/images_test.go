package images

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestChooseKnowsTerminalsAndKeepsUnsupportedOnesOnTheCaption(t *testing.T) {
	cell := CellSize{Width: 9, Height: 18}
	tests := []struct {
		setting string
		vars    map[string]string
		cell    CellSize
		want    Protocol
	}{
		{"auto", map[string]string{"TERM": "xterm-kitty"}, cell, Kitty},
		{"auto", map[string]string{"KITTY_WINDOW_ID": "1"}, cell, Kitty},
		{"auto", map[string]string{"TERM_PROGRAM": "ghostty"}, cell, Kitty},
		{"auto", map[string]string{"TERM_PROGRAM": "iTerm.app"}, cell, Iterm2},
		{"auto", map[string]string{"TERM_PROGRAM": "WezTerm"}, cell, Iterm2},
		{"auto", map[string]string{"TERM": "xterm-256color"}, cell, None},
		{"sixel", map[string]string{"TERM": "foot"}, cell, Sixel},
		{"kitty", map[string]string{"TERM": "foot"}, cell, Kitty},
		{"iterm2", map[string]string{"TERM": "foot"}, cell, Iterm2},
		{"off", map[string]string{"TERM": "xterm-kitty"}, cell, None},
		{"kitty", map[string]string{"TERM": "xterm-kitty"}, CellSize{}, None},
		{"kitty", map[string]string{"TERM": "tmux-256color", "KITTY_WINDOW_ID": "1"}, cell, None},
		{"kitty", map[string]string{"TMUX": "/tmp/tmux,1,0"}, cell, None},
		{"sixel", map[string]string{"TERM": "screen"}, cell, None},
	}
	for _, tt := range tests {
		if got := Choose(tt.setting, env(tt.vars), tt.cell); got != tt.want {
			t.Fatalf("Choose(%q, %v) = %q, want %q", tt.setting, tt.vars, got, tt.want)
		}
	}
}

func writePNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shot.png")
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAProtocolDrawsAndTheCaptionAloneDrawsNothing(t *testing.T) {
	path := writePNG(t)
	if got := Draw(path, Kitty, 10, 5); len(got) == 0 || !strings.Contains(got[0], "\x1b_G") || len(got) != 5 {
		t.Fatalf("kitty = %q", got)
	}
	if got := Draw(path, Iterm2, 10, 5); len(got) == 0 || !strings.Contains(got[0], "\x1b]1337;File=inline=1") {
		t.Fatalf("iterm2 = %q", got)
	}
	if got := Draw(path, Sixel, 10, 5); len(got) == 0 || !strings.HasPrefix(got[0], "\x1bPq") {
		t.Fatalf("sixel = %q", got)
	}
	if got := Draw(path, None, 10, 5); got != nil {
		t.Fatalf("none drew %q", got)
	}
	if got := Draw(path, Kitty, 1, 5); got != nil {
		t.Fatalf("no room drew %q", got)
	}
}

func TestImageProtocolsKeepTheFileBytesAndFitTheRoom(t *testing.T) {
	path := writePNG(t)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	kittyLines := Draw(path, Kitty, 8, 4)
	if len(kittyLines) != 4 {
		t.Fatalf("kitty rows = %d", len(kittyLines))
	}
	var payload strings.Builder
	for _, line := range kittyLines {
		for {
			at := strings.Index(line, "\x1b_G")
			if at < 0 {
				break
			}
			end := strings.Index(line[at:], "\x1b\\")
			if end < 0 {
				t.Fatalf("unterminated kitty chunk: %q", line)
			}
			body := line[at+2 : at+end]
			_, data, ok := strings.Cut(body, ";")
			if !ok {
				t.Fatalf("kitty chunk has no payload: %q", body)
			}
			payload.WriteString(data)
			line = line[at+end+2:]
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(payload.String())
	if err != nil || string(decoded) != string(original) {
		t.Fatalf("kitty bytes differ: err=%v, %d bytes", err, len(decoded))
	}
	if !strings.Contains(kittyLines[0], "a=T,f=100") || !strings.Contains(kittyLines[0], "c=8,r=4") {
		t.Fatalf("kitty placement: %q", kittyLines[0])
	}

	iterm := Draw(path, Iterm2, 8, 4)
	if len(iterm) != 4 || !strings.Contains(iterm[0], "width=8;height=4;preserveAspectRatio=1") {
		t.Fatalf("iterm2 fit = %q", iterm)
	}
	body := iterm[0]
	start := strings.Index(body, ":") + 1
	end := strings.LastIndex(body, "\a")
	decoded, err = base64.StdEncoding.DecodeString(body[start:end])
	if err != nil || string(decoded) != string(original) {
		t.Fatalf("iterm2 bytes differ: err=%v, %d bytes", err, len(decoded))
	}

	// 40×20 at 8 columns and 4 rows: twice the room's pixels wide, then
	// sampled down to 16×8, which is 2 rows of sixel bands.
	sixel := Draw(path, Sixel, 8, 4)
	if len(sixel) != 1 || !strings.HasPrefix(sixel[0], "\x1bPq\"1;1;16;8") {
		t.Fatalf("sixel fit = %q", sixel)
	}
}

func TestAFileThatDoesNotDecodeDrawsNoImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-an-image.png")
	if err := os.WriteFile(path, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, protocol := range []Protocol{Kitty, Iterm2, Sixel} {
		if got := Draw(path, protocol, 10, 5); got != nil {
			t.Fatalf("%s drew %q", protocol, got)
		}
	}
	if got := Draw(filepath.Join(t.TempDir(), "missing.png"), Kitty, 10, 5); got != nil {
		t.Fatalf("missing file drew %q", got)
	}
}
