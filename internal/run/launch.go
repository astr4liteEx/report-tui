package run

import (
	"fmt"
	"strings"
)

// Launch is what to run: its command line, its folder, environment changes,
// the colours it is told about, and how much transcript to keep.
type Launch struct {
	Argv          []string
	Dir           string
	Env           []string // KEY=VALUE entries added last
	Unset         []string // variables taken out of the inherited environment
	Colors        Colors
	TranscriptCap int
	// ResultFiles, for a chain, is each step's JSON-records path parallel to
	// its steps ("" when the step keeps no typed result).
	ResultFiles []string
}

// NewLaunch starts a launch with the default colours and transcript size.
func NewLaunch(argv []string, dir string) *Launch {
	return &Launch{
		Argv:          append([]string(nil), argv...),
		Dir:           dir,
		Colors:        DefaultColors(),
		TranscriptCap: TranscriptCap,
	}
}

// EnvFor builds a child environment: the inherited one, TERM and COLORTERM,
// then Unset removals, then Env. Later duplicates win, as exec's environment
// lookup uses the last value.
func (l *Launch) EnvFor(inherited []string) ([]string, error) {
	env := append([]string(nil), inherited...)
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	drop := map[string]bool{}
	for _, k := range l.Unset {
		drop[k] = true
	}
	kept := env[:0]
	for _, entry := range env {
		key := entry
		if i := strings.IndexByte(entry, '='); i >= 0 {
			key = entry[:i]
		}
		if !drop[key] {
			kept = append(kept, entry)
		}
	}
	env = kept
	for _, entry := range l.Env {
		if !strings.Contains(entry, "=") {
			return nil, fmt.Errorf("environment entry %q has no =", entry)
		}
		env = append(env, entry)
	}
	return env, nil
}
