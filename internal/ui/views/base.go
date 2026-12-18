package views

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// base holds what every page shares.
type base struct {
	c       *common.Common
	id      int
	w, h    int
	focused bool
	frame   int
}

func newBase(c *common.Common) base {
	return base{c: c, id: vkit.NextID(), focused: true}
}

func (b *base) lib() backend.Library {
	if b.c == nil {
		return nil
	}
	return b.c.Library
}

// call runs f in a tea.Cmd with a fresh context.
func call(f func(ctx context.Context) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return f(ctx)
	}
}

func errCmd(op string, err error) tea.Cmd {
	if err == nil {
		return nil
	}
	return msg.Cmd(msg.ErrMsg{Op: op, Err: err})
}

// pageHeader renders the two-line header of list pages: an icon + title
// on the left and muted info on the right, followed by a blank line.
func pageHeader(c *common.Common, glyph, title, info string, w int) []string {
	st := vkit.St(c)
	left := vkit.AccentStyle(st).Render(glyph) + "  " + vkit.TitleStyle(st).Render(title)
	right := vkit.MutedStyle(st).Render(info)
	lw := w - vkit.Width(right) - 2
	if lw < vkit.Width(left) {
		right = ""
		lw = w - 1
	}
	return []string{" " + vkit.PadRight(left, lw) + right, ""}
}

// listPage is a page made of a header and one list (tracks or a collection).
type listPage struct {
	base
	title, glyph string
	tracks       *tracklist.Model
	coll         *collection.Model
	info         func() string
	// onMsg lets a page react to extra messages (e.g. LikedChangedMsg).
	onMsg func(tea.Msg) tea.Cmd
}

func (p *listPage) headerH() int {
	if p.h >= 10 {
		return 2
	}
	return 0
}

func (p *listPage) Init() tea.Cmd {
	if p.lib() == nil {
		return nil
	}
	if p.tracks != nil {
		return p.tracks.Load()
	}
	return p.coll.Load()
}

func (p *listPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	var cmds []tea.Cmd
	if p.onMsg != nil {
		cmds = append(cmds, p.onMsg(m))
	}
	switch v := m.(type) {
	case msg.TickMsg:
		p.frame++
	case tea.KeyMsg:
		if !p.Capturing() && key.Matches(v, vkit.Km(p.c).Refresh) && p.lib() != nil {
			return p, p.Init()
		}
		if p.lib() == nil {
			if key.Matches(v, vkit.Km(p.c).Back) {
				return p, msg.Cmd(msg.BackMsg{})
			}
			return p, nil
		}
	case tea.MouseMsg:
		m = vkit.ShiftMouse(v, 0, p.headerH())
	}
	if p.tracks != nil {
		cmds = append(cmds, p.tracks.Update(m))
	} else {
		cmds = append(cmds, p.coll.Update(m))
	}
	return p, tea.Batch(cmds...)
}

func (p *listPage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic := vkit.St(p.c), vkit.Ic(p.c)
	if p.lib() == nil {
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	}
	var lines []string
	if hh := p.headerH(); hh > 0 {
		info := ""
		if p.info != nil {
			info = p.info()
		}
		lines = append(lines, pageHeader(p.c, p.glyph, p.title, info, p.w)...)
	}
	var body string
	if p.tracks != nil {
		body = p.tracks.View()
	} else {
		body = p.coll.View()
	}
	lines = append(lines, strings.Split(body, "\n")...)
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *listPage) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	bh := max(p.h-p.headerH(), 0)
	if p.tracks != nil {
		p.tracks.SetSize(p.w, bh)
	} else {
		p.coll.SetSize(p.w, bh)
	}
}

func (p *listPage) Title() string { return p.title }

func (p *listPage) Capturing() bool {
	if p.tracks != nil {
		return p.tracks.Capturing()
	}
	return p.coll.Capturing()
}

func (p *listPage) Focus() {
	p.focused = true
	if p.tracks != nil {
		p.tracks.Focus()
	} else {
		p.coll.Focus()
	}
}

func (p *listPage) Blur() {
	p.focused = false
	if p.tracks != nil {
		p.tracks.Blur()
	} else {
		p.coll.Blur()
	}
}

// trackInfo is "1,234 songs · 3 hr 20 min".
func trackInfo(t *tracklist.Model) string {
	if !t.Loaded() {
		return ""
	}
	n := t.Total()
	s := vkit.Plural(n, "song", "songs")
	if d := t.TotalDuration(); d > 0 && !t.HasMore() {
		s += vkit.Dot + vkit.FmtLongDuration(d)
	}
	return s
}

func staticTracks(f func(ctx context.Context) ([]spotify.Track, error)) tracklist.Loader {
	return func(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
		if offset > 0 {
			return spotify.Page[spotify.Track]{}, nil
		}
		ts, err := f(ctx)
		return spotify.Page[spotify.Track]{Items: ts, Total: len(ts)}, err
	}
}

// staticItems adapts a non-paged fetch into a collection loader.
func staticItems(f func(ctx context.Context) ([]collection.Item, error)) collection.Loader {
	return func(ctx context.Context, _ string, offset, _ int) (collection.Page, error) {
		if offset > 0 {
			return collection.Page{}, nil
		}
		items, err := f(ctx)
		return collection.Page{Items: items, Total: len(items)}, err
	}
}
