// Package images chooses a terminal graphics protocol from the environment,
// and turns an evidence image into terminal output. It never asks the
// terminal anything, so no reply can be lost or swallow keys; when anything
// is missing it returns nothing and the caller keeps the caption.
package images

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	_ "image/png"
	"os"
	"strings"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// Protocol is how an image can be drawn.
type Protocol string

const (
	// None means the caption only.
	None Protocol = ""
	// Kitty uses kitty's graphics protocol.
	Kitty Protocol = "kitty"
	// Sixel uses sixel graphics.
	Sixel Protocol = "sixel"
	// Iterm2 uses iTerm2's inline images.
	Iterm2 Protocol = "iterm2"
)

// CellSize is the terminal cell's pixel size.
type CellSize struct {
	Width, Height int
}

// Choose picks a protocol from images: and the environment. No pixel size,
// tmux/screen, off, or auto in an unknown terminal gives None.
func Choose(setting string, getenv func(string) string, cell CellSize) Protocol {
	if setting == "off" || cell.Width <= 0 || cell.Height <= 0 {
		return None
	}
	env := func(k string) string { return getenv(k) }
	term := env("TERM")
	muxed := env("TMUX") != "" || env("STY") != "" ||
		strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "screen") ||
		env("TERM_PROGRAM") == "tmux"
	if muxed {
		return None
	}
	switch setting {
	case "kitty":
		return Kitty
	case "sixel":
		return Sixel
	case "iterm2":
		return Iterm2
	case "auto":
		switch {
		case env("KITTY_WINDOW_ID") != "" || term == "xterm-kitty":
			return Kitty
		case term == "xterm-ghostty" || env("TERM_PROGRAM") == "ghostty":
			return Kitty
		case env("TERM_PROGRAM") == "iTerm.app" || env("LC_TERMINAL") == "iTerm2":
			return Iterm2
		case env("TERM_PROGRAM") == "WezTerm":
			return Iterm2
		}
	}
	return None
}

// CellSizeFrom returns a terminal's cell size in pixels from TIOCGWINSZ on
// f. A terminal that reports no pixels gives ok false.
func CellSizeFrom(f *os.File) (CellSize, bool) {
	if f == nil {
		return CellSize{}, false
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 || ws.Xpixel == 0 || ws.Ypixel == 0 {
		return CellSize{}, false
	}
	return CellSize{Width: int(ws.Xpixel) / int(ws.Col), Height: int(ws.Ypixel) / int(ws.Row)}, true
}

// EnvSetting reads the terminal environment once.
func EnvSetting(k string) string { return os.Getenv(k) }

// LeavesPixels reports whether drawing over an image leaves its pixels
// behind, so the screen must be cleared when what is shown changes. Kitty's
// placeholders are text and need no clear.
func LeavesPixels(p Protocol) bool { return p == Sixel || p == Iterm2 }

// Limits on what may be decoded: image evidence comes from the report, and a
// decompression bomb is cheap.
const (
	MaxSide  = 16_384
	MaxBytes = 32 << 20
)

var imageID atomic.Uint32

// Draw returns lines that show path, or nil when it cannot be decoded or the
// protocol is unavailable. cols and rows are the room the caller has.
func Draw(path string, protocol Protocol, cols, rows int) []string {
	if protocol == None || path == "" || cols < 2 || rows < 1 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() > MaxBytes {
		return nil
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil
	}
	switch protocol {
	case Kitty:
		data, err := pngBytes(f, format)
		if err != nil {
			return nil
		}
		return kitty(data, cols, rows)
	case Iterm2:
		data, err := os.ReadFile(path)
		if err != nil || len(data) > MaxBytes {
			return nil
		}
		return iterm2(data, cols, rows)
	case Sixel:
		img, _, err := image.Decode(f)
		if err != nil {
			return nil
		}
		return sixel(img, cols, rows)
	}
	return nil
}

func pngBytes(r *os.File, format string) ([]byte, error) {
	if format == "png" {
		data, err := os.ReadFile(r.Name())
		if err != nil || len(data) > MaxBytes {
			return nil, fmt.Errorf("read")
		}
		return data, nil
	}
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// kitty sends the image once and displays it at the cursor. The lines after
// it reserve its cells, so following text is not written over it.
func kitty(data []byte, cols, rows int) []string {
	id := imageID.Add(1)
	payload := base64.StdEncoding.EncodeToString(data)
	const chunk = 4096
	lines := make([]string, 0, rows)
	var first strings.Builder
	for at := 0; at < len(payload); at += chunk {
		end := min(at+chunk, len(payload))
		more := 0
		if end < len(payload) {
			more = 1
		}
		first.WriteString("\x1b_G")
		if at == 0 {
			fmt.Fprintf(&first, "a=T,f=100,i=%d,c=%d,r=%d,q=2,m=%d;", id, cols, rows, more)
		} else {
			fmt.Fprintf(&first, "m=%d;", more)
		}
		first.WriteString(payload[at:end])
		first.WriteString("\x1b\\")
	}
	first.WriteString(strings.Repeat(" ", cols))
	lines = append(lines, first.String())
	for i := 1; i < rows; i++ {
		lines = append(lines, strings.Repeat(" ", cols))
	}
	return lines
}

func iterm2(data []byte, cols, rows int) []string {
	lines := []string{fmt.Sprintf("\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1:%s\a",
		cols, rows, base64.StdEncoding.EncodeToString(data))}
	for i := 1; i < rows; i++ {
		lines = append(lines, "")
	}
	return lines
}

// sixel writes a small sixel image with a 6x6x6 colour cube. Rows are
// sampled down to the caller's room so a large screenshot does not make the
// escape enormous.
func sixel(img image.Image, cols, rows int) []string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	maxW := max(1, cols*2)
	maxH := max(1, rows*6)
	outW, outH := w, h
	if outW > maxW {
		outH = max(1, outH*maxW/outW)
		outW = maxW
	}
	if outH > maxH {
		outW = max(1, outW*maxH/outH)
		outH = maxH
	}
	// Sixel bands are six pixels high; the width and height are in pixels.
	bands := (outH + 5) / 6
	var s strings.Builder
	fmt.Fprintf(&s, "\x1bPq\"1;1;%d;%d", outW, outH)
	for band := 0; band < bands; band++ {
		// One colour pass per band; the cube maps each pixel to its colour.
		present := map[int]bool{}
		grid := make([][]int, outW)
		for x := 0; x < outW; x++ {
			grid[x] = make([]int, 6)
			sx := b.Min.X + x*w/outW
			for bit := 0; bit < 6; bit++ {
				sy := b.Min.Y + (band*6+bit)*h/outH
				if band*6+bit >= outH {
					continue
				}
				r, g, bl, _ := img.At(sx, sy).RGBA()
				ci := int(r>>8)/86*36 + int(g>>8)/86*6 + int(bl>>8)/86
				grid[x][bit] = ci
				present[ci] = true
			}
		}
		for ci := 0; ci < 216; ci++ {
			if !present[ci] {
				continue
			}
			r := (ci / 36) * 86
			g := (ci / 6 % 6) * 86
			bl := (ci % 6) * 86
			fmt.Fprintf(&s, "#%d;2;%d;%d;%d", ci, r*100/255, g*100/255, bl*100/255)
			for x := 0; x < outW; x++ {
				mask := 0
				for bit := 0; bit < 6; bit++ {
					if grid[x][bit] == ci {
						mask |= 1 << bit
					}
				}
				s.WriteByte(byte(0x3f + mask))
			}
			s.WriteByte('$')
		}
		s.WriteByte('-')
	}
	s.WriteString("\x1b\\")
	return []string{s.String()}
}
