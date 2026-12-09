package run

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// TranscriptCap is how many bytes of a run's output are kept by default: the
// end of it.
const TranscriptCap = 10 * 1024 * 1024

// Plain converts a coloured transcript to plain text.
func Plain(transcript string) string { return ansi.Strip(transcript) }

// Tail returns about max bytes from the end of text, starting at a line start
// when it has to cut. The SGR state in force at the cut goes first, so the
// kept text looks as it did.
func Tail(text string, maxBytes int) string {
	if maxBytes <= 0 || len(text) <= maxBytes {
		return text
	}
	from := len(text) - maxBytes
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	if at := strings.IndexByte(text[from:], '\n'); at >= 0 {
		from += at + 1
	}
	var b strings.Builder
	b.WriteString(sgrInForce(text[:from]))
	b.WriteString(text[from:])
	return b.String()
}

// sgrInForce is the SGR sequences since the last reset in text.
func sgrInForce(text string) string {
	var sinceReset []string
	rest := text
	for {
		at := strings.Index(rest, "\x1b[")
		if at < 0 {
			break
		}
		after := rest[at+2:]
		i := 0
		for i < len(after) && ((after[i] >= '0' && after[i] <= '9') || after[i] == ';') {
			i++
		}
		if i < len(after) && after[i] == 'm' {
			params := after[:i]
			if params == "" || params == "0" {
				sinceReset = nil
			} else {
				sinceReset = append(sinceReset, rest[at:at+2+i+1])
			}
		}
		rest = after[i:]
	}
	return strings.Join(sinceReset, "")
}
