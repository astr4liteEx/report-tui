package run

import "image/color"

// RGB is a colour the child can be told about in OSC 10 and 11.
type RGB struct {
	R, G, B uint8
}

// Colour implements color.Color.
func (c RGB) Colour() color.Color {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
}

// Colors are the default foreground and background the child hears about.
type Colors struct {
	FG RGB
	BG RGB
}

// DefaultColors is a light grey on near-black, as in the Rust version.
func DefaultColors() Colors {
	return Colors{FG: RGB{0xdd, 0xdd, 0xdd}, BG: RGB{0x1a, 0x1a, 0x24}}
}
