package views

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

var topRanges = []struct {
	label string
	tr    spotify.TimeRange
}{
	{"4 weeks", spotify.ShortTerm},
	{"6 months", spotify.MediumTerm},
	{"All time", spotify.LongTerm},
}

// topPage shows top tracks / artists with a time-range switcher.
// [ / ] switch Tracks/Artists; ←/→ switch the time range.
type topPage struct {
	base
	tab     int // 0 tracks, 1 artists
	rng     int
	tracks  [3]*tracklist.Model
	artists [3]*collection.Model
}

func newTop(c *common.Common) *topPage {
	return &topPage{base: newBase(c), rng: 1}
}

func (p *topPage) Title() string { return "Top Tracks & Artists" }

func (p *topPage) headerH() int {
	if p.h >= 12 {
		return 4 // header (2) + tabs + blank
	}
	return 1 // tabs only
}

func (p *topPage) current() (*tracklist.Model, *collection.Model, tea.Cmd) {
	tr := topRanges[p.rng].tr
	lib := p.lib()
	var cmd tea.Cmd
	if p.tab == 0 {
		if p.tracks[p.rng] == nil {
			t := tracklist.New(p.c, tracklist.Options{EmptyText: "Not enough listening history yet", Op: "load top tracks"})
			if lib != nil {
				t.SetLoader(staticTracks(func(ctx context.Context) ([]spotify.Track, error) {
					return lib.TopTracks(ctx, tr, 50)
				}))
				cmd = t.Load()
			}
			p.tracks[p.rng] = t
		}
		t := p.tracks[p.rng]
		p.size(t, nil)
		return t, nil, cmd
	}
	if p.artists[p.rng] == nil {
		a := collection.New(p.c, collection.Options{EmptyText: "Not enough listening history yet", Op: "load top artists"})
		if lib != nil {
			a.SetLoader(staticItems(func(ctx context.Context) ([]collection.Item, error) {
				as, err := lib.TopArtists(ctx, tr, 50)
				items := make([]collection.Item, 0, len(as))
				for _, ar := range as {
					items = append(items, collection.FromArtist(ar))
				}
				return items, err
			}))
			cmd = a.Load()
		}
		p.artists[p.rng] = a
	}
	a := p.artists[p.rng]
	p.size(nil, a)
	return nil, a, cmd
}

func (p *topPage) size(t *tracklist.Model, a *collection.Model) {
	bh := max(p.h-p.headerH(), 0)
	if t != nil {
		t.SetSize(p.w, bh)
		if p.focused {
			t.Focus()
		} else {
			t.Blur()
		}
	}
	if a != nil {
		a.SetSize(p.w, bh)
		if p.focused {
			a.Focus()
		} else {
			a.Blur()
		}
	}
}

func (p *topPage) Init() tea.Cmd {
	if p.lib() == nil {
		return nil
	}
	_, _, cmd := p.current()
	return cmd
}

func (p *topPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	km := vkit.Km(p.c)
	t, a, c0 := p.current()
	switch v := m.(type) {
	case msg.TickMsg:
		p.frame++
		var cmds []tea.Cmd
		for i := range p.tracks {
			if p.tracks[i] != nil {
				cmds = append(cmds, p.tracks[i].Update(m))
			}
			if p.artists[i] != nil {
				cmds = append(cmds, p.artists[i].Update(m))
			}
		}
		return p, tea.Batch(cmds...)
	case tracklist.LoadedMsg, collection.LoadedMsg:
		var cmds []tea.Cmd
		for i := range p.tracks {
			if p.tracks[i] != nil {
				cmds = append(cmds, p.tracks[i].Update(m))
			}
			if p.artists[i] != nil {
				cmds = append(cmds, p.artists[i].Update(m))
			}
		}
		return p, tea.Batch(cmds...)
	case tea.KeyMsg:
		if p.lib() == nil {
			if key.Matches(v, km.Back) {
				return p, msg.Cmd(msg.BackMsg{})
			}
			return p, nil
		}
		if !p.Capturing() {
			switch {
			case key.Matches(v, km.NextTab), key.Matches(v, km.PrevTab):
				p.tab = 1 - p.tab
				_, _, cmd := p.current()
				return p, cmd
			case key.Matches(v, km.Right):
				p.rng = (p.rng + 1) % len(topRanges)
				_, _, cmd := p.current()
				return p, cmd
			case key.Matches(v, km.Left):
				p.rng = (p.rng + len(topRanges) - 1) % len(topRanges)
				_, _, cmd := p.current()
				return p, cmd
			case key.Matches(v, km.Refresh):
				if p.tab == 0 {
					return p, t.Load()
				}
				return p, a.Load()
			}
		}
	case tea.MouseMsg:
		m = vkit.ShiftMouse(v, 0, p.headerH())
	}
	if t != nil {
		return p, tea.Batch(c0, t.Update(m))
	}
	return p, tea.Batch(c0, a.Update(m))
}

func (p *topPage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic := vkit.St(p.c), vkit.Ic(p.c)
	if p.lib() == nil {
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	}
	t, a := p.get()
	var lines []string
	if p.headerH() > 1 {
		lines = append(lines, pageHeader(p.c, ic.Top, "Your top "+[]string{"tracks", "artists"}[p.tab], "", p.w)...)
	}
	tabs := vkit.Tabs(st, []string{"Tracks", "Artists"}, p.tab, p.w)
	var rs []string
	for i, r := range topRanges {
		if i == p.rng {
			rs = append(rs, vkit.AccentStyle(st).Bold(true).Render(r.label))
		} else {
			rs = append(rs, vkit.MutedStyle(st).Render(r.label))
		}
	}
	ranges := strings.Join(rs, vkit.MutedStyle(st).Render(" · ")) + "  " + vkit.HelpLine(st, 20, vkit.HelpItem{Key: "←/→", Desc: "range"})
	gapW := p.w - 1 - vkit.Width(tabs) - vkit.Width(ranges) - 1
	if gapW >= 2 {
		lines = append(lines, " "+tabs+strings.Repeat(" ", gapW)+ranges)
	} else {
		lines = append(lines, " "+tabs+"  "+ranges)
	}
	if p.headerH() > 1 {
		lines = append(lines, "")
	}
	switch {
	case t != nil:
		lines = append(lines, strings.Split(t.View(), "\n")...)
	case a != nil:
		lines = append(lines, strings.Split(a.View(), "\n")...)
	default:
		lines = append(lines, vkit.Lines(vkit.Loading(st, p.frame, "", p.w, max(p.h-len(lines), 0)))...)
	}
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *topPage) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	for i := range p.tracks {
		bh := max(p.h-p.headerH(), 0)
		if p.tracks[i] != nil {
			p.tracks[i].SetSize(p.w, bh)
		}
		if p.artists[i] != nil {
			p.artists[i].SetSize(p.w, bh)
		}
	}
}

func (p *topPage) Capturing() bool {
	if p.tab == 0 && p.tracks[p.rng] != nil {
		return p.tracks[p.rng].Capturing()
	}
	if p.tab == 1 && p.artists[p.rng] != nil {
		return p.artists[p.rng].Capturing()
	}
	return false
}

func (p *topPage) get() (*tracklist.Model, *collection.Model) {
	if p.tab == 0 {
		if t := p.tracks[p.rng]; t != nil {
			p.size(t, nil)
			return t, nil
		}
		return nil, nil
	}
	if a := p.artists[p.rng]; a != nil {
		p.size(nil, a)
		return nil, a
	}
	return nil, nil
}

func (p *topPage) Focus() { p.focused = true; p.get() }
func (p *topPage) Blur()  { p.focused = false; p.get() }
