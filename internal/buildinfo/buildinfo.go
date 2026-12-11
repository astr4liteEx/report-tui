// Package buildinfo is the version report-tui reports and the version
// statements its chain packs are checked against.
package buildinfo

import (
	"runtime/debug"
	"strconv"
	"strings"
)

// Interface is report-tui's documented interface version. It is what
// --describe reports for a checkout build, where the main module has no
// release version; a module-aware build reports its own version instead.
const Interface = "v0.3.0"

// Version returns the version to show: the build's main module version when it
// has one, else Interface. A prerelease or pseudo-version is kept as is.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return Interface
}

// Compare compares two dotted versions, ignoring a leading v and anything from
// the first '-' onward (prerelease and build metadata). It returns -1, 0 or 1.
// Missing numeric parts count as zero.
func Compare(a, b string) int {
	as, bs := parts(a), parts(b)
	n := max(len(as), len(bs))
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

// Satisfies reports whether version v is in requirement. A requirement is one
// or more comparisons separated by commas or spaces, for example
// ">=0.3.0 <1.0.0". The operators are >=, >, <=, < and =; a bare version means
// =. An empty requirement or an unknown operator is an error.
func Satisfies(requirement, v string) (bool, error) {
	fields := strings.Fields(strings.ReplaceAll(requirement, ",", " "))
	if len(fields) == 0 {
		return false, errBadRequirement
	}
	for _, term := range fields {
		op := "="
		want := term
		for _, candidate := range []string{">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(term, candidate) {
				op = candidate
				want = strings.TrimSpace(strings.TrimPrefix(term, candidate))
				break
			}
		}
		if !validVersion(want) {
			return false, errBadRequirement
		}
		cmp := Compare(v, want)
		ok := false
		switch op {
		case ">=":
			ok = cmp >= 0
		case ">":
			ok = cmp > 0
		case "<=":
			ok = cmp <= 0
		case "<":
			ok = cmp < 0
		case "=":
			ok = cmp == 0
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func validVersion(v string) bool {
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return false
	}
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	for _, part := range strings.Split(v, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

var errBadRequirement = &badRequirement{}

type badRequirement struct{}

func (*badRequirement) Error() string { return "not a version requirement" }
