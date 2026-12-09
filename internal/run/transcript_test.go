package run

import (
	"strings"
	"testing"
	"time"
)

func finished(t *testing.T, dir, script string, cap int) *Run {
	t.Helper()
	l := NewLaunch([]string{"sh", "-c", script}, dir)
	l.TranscriptCap = cap
	r, err := Spawn(*l, Size{Rows: 5, Cols: 40})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	waitEnd(t, r, 20*time.Second)
	return r
}

func plainLines(transcript string) []string {
	var out []string
	for _, l := range strings.Split(Plain(transcript), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestEveryLineIsInTranscriptOnceInOrder(t *testing.T) {
	dir := t.TempDir()
	r := finished(t, dir, "seq 1 12000", TranscriptCap)
	got := plainLines(r.Transcript())
	if len(got) != 12000 {
		t.Fatalf("got %d lines, first %q last %q", len(got), got[0], got[len(got)-1])
	}
	for i, line := range got {
		if line != strings.TrimSpace(itoa(i+1)) {
			t.Fatalf("line %d = %q", i+1, line)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestColoursAreKeptAndPlainTextDropsThem(t *testing.T) {
	dir := t.TempDir()
	r := finished(t, dir, `printf '\033[31mred\033[0m plain\n'`, TranscriptCap)
	tr := r.Transcript()
	if !strings.Contains(tr, "\x1b[31m") || !strings.Contains(tr, "red") {
		t.Fatalf("colour lost: %q", tr)
	}
	if got := plainLines(tr); len(got) != 1 || got[0] != "red plain" {
		t.Fatalf("plain = %q", got)
	}
}

func TestTranscriptKeepsLastBytesFromLineStart(t *testing.T) {
	dir := t.TempDir()
	r := finished(t, dir, "seq 1 20000", 1000)
	tr := r.Transcript()
	if len(tr) > 1000 {
		t.Fatalf("%d bytes > 1000", len(tr))
	}
	lines := plainLines(tr)
	if lines[len(lines)-1] != "20000" {
		t.Fatalf("last line = %q", lines[len(lines)-1])
	}
	first := lines[0]
	for i := 1; i < len(lines); i++ {
		if lines[i] != itoa(atoi(first)+i) {
			t.Fatalf("gap: %q then %q", lines[i-1], lines[i])
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func TestFullScreenOutputIsLeftOutOfTranscript(t *testing.T) {
	dir := t.TempDir()
	r := finished(t, dir, `echo before; printf '\033[?1049h'; seq 101 140; printf '\033[?1049l'; echo after`, TranscriptCap)
	got := plainLines(r.Transcript())
	if len(got) != 2 || got[0] != "before" || got[1] != "after" {
		t.Fatalf("transcript = %q", got)
	}
}

func TestTailKeepsColourInForceAtTheCut(t *testing.T) {
	text := "\x1b[31mfirst line\nsecond line\nthird line\n"
	got := Tail(text, 25)
	if !strings.HasPrefix(got, "\x1b[31m") {
		t.Fatalf("colour at cut lost: %q", got)
	}
	if strings.Contains(got, "first line") {
		t.Fatalf("cut too early: %q", got)
	}
	if !strings.HasSuffix(Plain(got), "third line\n") {
		t.Fatalf("tail = %q", Plain(got))
	}
}
