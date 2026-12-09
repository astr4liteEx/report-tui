package ui

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astr4liteEx/chainkit/tui"
	"github.com/astr4liteEx/rpt-tui/internal/images"
	"github.com/astr4liteEx/rpt-tui/internal/report"
)

func (a *App) evidencePreview() preview {
	e := a.selectedEvidence()
	if e == nil {
		return preview{title: "Evidence", lines: []string{a.Theme.Muted("No evidence files.")}}
	}
	title := e.Shown
	lines := []string{}
	path := e.Record.File
	info, infoErr := evidenceInfo(path, e.Record.Exists)
	if !e.Record.Exists {
		if path == "" {
			lines = append(lines, a.Theme.Error("✘ outside the report: rpt reads only files inside it"))
		} else {
			lines = append(lines, a.Theme.Error("✘ missing: no such file"))
		}
	} else if infoErr != nil {
		lines = append(lines, a.Theme.Error("✘ unreadable: rpt sees it, but it can't be read"))
	} else {
		what := "binary"
		if info.image {
			what = info.format + " image"
			if info.width > 0 {
				what += fmt.Sprintf("   %d×%d", info.width, info.height)
			}
		} else if info.text {
			what = "text"
		}
		caption := a.Theme.Paint(tui.TokenText, what) + a.Theme.Muted(fmt.Sprintf("   %s", humanSize(info.bytes)))
		if !info.modified.IsZero() {
			caption += a.Theme.Muted("   modified " + info.modified.Format("2006-01-02 15:04"))
		}
		lines = append(lines, caption)
	}
	lines = append(lines, "")
	refs := a.evidenceRefs(e)
	if len(refs) == 0 {
		lines = append(lines, a.Theme.Style(tui.TokenWarn).Render("⚠ Orphan: no finding or page references it"))
	} else {
		lines = append(lines, a.Theme.Accent("Referenced by"))
		for _, ref := range refs {
			lines = append(lines, a.Theme.Paint(tui.TokenText, " "+ref.owner+"  ")+a.Theme.Muted(ref.source))
		}
	}
	if infoErr == nil && info.text && !info.image {
		lines = append(lines, "")
		for _, line := range info.head {
			lines = append(lines, a.Theme.Paint(tui.TokenText, line))
		}
	}
	if infoErr == nil && info.image {
		// The caption stays above; the image sits below everything else so a
		// wrapped caption pushes it down instead of being covered.
		if art := a.evidenceImage(path, info.width, info.height); len(art) > 0 {
			lines = append(lines, "")
			lines = append(lines, art...)
		}
	}
	return preview{title: title, lines: lines}
}

// evidenceImage draws an image when the environment and config allow it;
// nil means the caption alone.
func (a *App) evidenceImage(path string, width, height int) []string {
	if !a.ImageCellSet || a.ImageCell.Width <= 0 || a.ImageCell.Height <= 0 {
		return nil
	}
	getenv := a.ImageEnv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	protocol := images.Choose(a.Config.Images, getenv, a.ImageCell)
	if protocol == images.None {
		return nil
	}
	cols := max(2, min(a.previewWidth()-2, 40))
	rows := 1
	if width > 0 && height > 0 {
		rows = max(1, min(12, cols*height/(width*2)))
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	key := fmt.Sprintf("%s|%d|%d|%d|%s|%d|%d", path, st.Size(), st.ModTime().UnixNano(), a.ImageCell.Width, protocol, cols, rows)
	for _, entry := range a.ImageCache {
		if entry.key == key {
			return entry.lines
		}
	}
	art := images.Draw(path, protocol, cols, rows)
	if images.LeavesPixels(protocol) {
		a.ImageLeavesPix = true
		a.FullRedraw = true
	}
	a.ImageCache = append(a.ImageCache, imageCacheEntry{key: key, lines: art})
	if len(a.ImageCache) > 8 {
		a.ImageCache = a.ImageCache[1:]
	}
	return art
}

// TakeFullRedraw reports and clears a pending full redraw.
func (a *App) TakeFullRedraw() bool {
	redraw := a.FullRedraw
	a.FullRedraw = false
	return redraw
}

type imageCacheEntry struct {
	key   string
	lines []string
}

type evidenceDetails struct {
	image    bool
	text     bool
	format   string
	width    int
	height   int
	bytes    int64
	modified time.Time
	head     []string
}

type refLine struct {
	owner  string
	source string
}

func evidenceInfo(path string, exists bool) (*evidenceDetails, error) {
	if !exists || path == "" {
		return nil, fmt.Errorf("no file")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	d := &evidenceDetails{bytes: st.Size(), modified: st.ModTime()}
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		if cfg, format, err := image.DecodeConfig(f); err == nil {
			d.image = true
			d.format = strings.ToUpper(format)
			d.width, d.height = cfg.Width, cfg.Height
		}
	}
	if !d.image {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if isText(data) {
			d.text = true
			lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
			d.head = lines[:min(len(lines), 6)]
			if len(d.head) == 0 {
				d.head = []string{""}
			}
		}
	}
	return d, nil
}

func isText(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return true
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
}

func (a *App) evidenceRefs(selected *report.EvidenceEntry) []refLine {
	var out []refLine
	for _, g := range a.Report.Evidence {
		if g.Owner == "" {
			continue
		}
		for _, e := range g.Files {
			same := e.Shown == selected.Shown
			if e.Record.Path != "" && selected.Record.Path != "" {
				same = e.Record.Path == selected.Record.Path
			}
			if !same {
				continue
			}
			out = append(out, refLine{owner: g.Owner, source: e.Record.Source})
		}
	}
	return out
}

func evidenceExtension(path string) string {
	return strings.ToLower(filepath.Ext(path))
}
