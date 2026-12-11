package ui

import (
	"strings"
	"testing"
)

func TestMatchGlobUsesPathMatch(t *testing.T) {
	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"*", "notes.txt", true},
		{"*", "a/b", false},
		{"*.txt", "notes.txt", true},
		{"*.txt", "notes.md", false},
		{"?.txt", "a.txt", true},
		{"?.txt", "ab.txt", false},
		{"[a-z].txt", "b.txt", true},
		{"[a-z].txt", "B.txt", false},
		{"[^a-z].txt", "1.txt", true},
		{`\*.txt`, "*.txt", true},
		{`\*.txt`, "x.txt", false},
		{"**", "a", true},
		{"**", "a/b", false},
		{"", "", true},
		{"[a-", "a", false},
		{"[", "a", false},
	}
	for _, c := range cases {
		if got := matchGlob(c.pattern, c.name); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatchingFilesUsesPathMatch(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		glob string
		want []string
	}{
		{"*.txt", []string{"findings/evidence/notes.txt", "findings/evidence/old-scan.txt", "pages/evidence/nmap.txt"}},
		{"findings/*.md", []string{"findings/sqli-login.md", "findings/tls-weak.md", "findings/xss-search.md"}},
		{"findings/evidence/*.txt", []string{"findings/evidence/notes.txt", "findings/evidence/old-scan.txt"}},
		{"findings/?vidence/notes.txt", []string{"findings/evidence/notes.txt"}},
		{"findings/**/notes.txt", []string{"findings/evidence/notes.txt"}},
		{"*.png", []string{"findings/evidence/login.png"}},
		{"[a-z]*.txt", []string{"findings/evidence/notes.txt", "findings/evidence/old-scan.txt", "pages/evidence/nmap.txt"}},
		{"[a-", nil},
	}
	for _, c := range cases {
		got := matchingFiles(f.root, c.glob)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("matchingFiles(%q) = %v, want %v", c.glob, got, c.want)
		}
	}
	if err := globError("[a-"); err == nil {
		t.Fatal("malformed glob was accepted")
	}
	if err := globError("*.txt"); err != nil {
		t.Fatalf("valid glob refused: %v", err)
	}
}

func TestPickerInvalidGlobToastsOnce(t *testing.T) {
	f := newFixture(t)
	writeConfig(t, f, `chains:
  pick:
    params:
      FILE: { kind: file, glob: "[a-" }
    steps: ['echo "$FILE"']
`)
	f.app.FilePicker = ""
	choosePickChain(f)
	pressCtrl(f.app, 'f')
	if f.app.ListPicker != nil {
		t.Fatal("a malformed glob opened the built-in list")
	}
	if !strings.Contains(f.app.toast, "invalid glob") {
		t.Fatalf("toast = %q", f.app.toast)
	}
}
