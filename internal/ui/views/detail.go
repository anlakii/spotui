package views

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// header is the hero header of album / artist / playlist pages:
//
//	┌────────┐  ALBUM
//	│ cover  │  Name
//	│        │  Artist · 2021 · 12 songs, 45 min
//	└────────┘  enter play · L save · …
type header struct {
	c        *common.Common
	badge    string
	title    string
	lines    []string // pre-styled info lines
	imageURL string
	glyph    string
	actions  []vkit.HelpItem
	art      map[string]string
	asked    map[string]bool
}

func newHeader(c *common.Common, glyph string) *header {
	return &header{c: c, glyph: glyph, art: map[string]string{}, asked: map[string]bool{}}
}

// coverSize picks the cover size for a page of w x h.
func (hd *header) coverSize(w, h int) (int, int) {
	if hd.c == nil || !hd.c.CoverArt {
		return 0, 0
	}
	switch {
	case w >= 70 && h >= 30:
		return 20, 10
	case w >= 56 && h >= 20:
		return 12, 6
	case w >= 48 && h >= 16:
		return 8, 4
	}
	return 0, 0
}

// height returns the header height (without the gap below it).
func (hd *header) height(w, h int) int {
	if h < 10 {
		return 1
	}
	_, ch := hd.coverSize(w, h)
	n := 3 + len(hd.lines)
	if ch > n {
		return ch
	}
	return n
}

// fetch requests the cover if needed.
func (hd *header) fetch(w, h int) tea.Cmd {
	cw, ch := hd.coverSize(w, h)
	if cw == 0 || hd.imageURL == "" || hd.c.Library == nil {
		return nil
	}
	k := collection.ArtKey(hd.imageURL, cw, ch)
	if hd.asked[k] {
		return nil
	}
	hd.asked[k] = true
	if _, ok := coverart.Cached(hd.imageURL, cw, ch); ok {
		return nil
	}
	return coverart.Fetch(hd.c.Library, hd.imageURL, cw, ch)
}

func (hd *header) update(m tea.Msg) {
	if v, ok := m.(coverart.LoadedMsg); ok && v.Err == nil && v.Art != "" {
		hd.art[collection.ArtKey(v.URL, v.Width, v.Height)] = v.Art
	}
}

// view renders the header block, exactly w x height(w,h).
func (hd *header) view(w, h int, focused bool) string {
	st := vkit.St(hd.c)
	hh := hd.height(w, h)
	if hh == 1 {
		line := vkit.Badge(st, hd.badge) + "  " + vkit.TitleStyle(st).Render(hd.title)
		return vkit.Fit(" "+line, w, 1)
	}
	cw, ch := hd.coverSize(w, h)
	textW := w - 2
	if cw > 0 {
		textW = w - 1 - cw - 3
	}
	var text []string
	mark := "  "
	if focused {
		mark = vkit.AccentStyle(st).Render("▌") + " "
	}
	text = append(text, "  "+vkit.Badge(st, strings.ToUpper(hd.badge)))
	text = append(text, mark+vkit.TitleStyle(st).Render(vkit.Trunc(hd.title, textW-2)))
	for _, l := range hd.lines {
		text = append(text, "  "+vkit.Trunc(l, textW-2))
	}
	if len(hd.actions) > 0 {
		help := vkit.HelpLine(st, textW-2, hd.actions...)
		text = append(text, "  "+help)
	}
	// bottom-align text against the cover
	for len(text) < hh {
		text = append([]string{""}, text...)
	}
	if cw == 0 {
		return vkit.FitLines(text, w, hh)
	}
	cover := collection.Thumb(hd.imageURL, cw, ch, hd.glyph, hd.art)
	coverLines := strings.Split(cover, "\n")
	for len(coverLines) < hh {
		coverLines = append(coverLines, strings.Repeat(" ", cw))
	}
	out := make([]string, hh)
	for i := range out {
		out[i] = " " + vkit.PadRight(coverLines[i], cw) + " " + vkit.PadRight(text[i], textW+2)
	}
	return vkit.FitLines(out, w, hh)
}
