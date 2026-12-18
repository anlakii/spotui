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

type artistLoadedMsg struct {
	pid    int
	artist spotify.Artist
	err    error
}

// artistPage: header, then [Popular] [Discography] tabs switched with
// [ / ]. Header actions: enter/x play, L follow / unfollow, y copy link.
type artistPage struct {
	base
	artistID  string
	name      string
	artist    *spotify.Artist
	following *bool
	hd        *header
	tab       int
	popular   *tracklist.Model
	disco     *collection.Model
	headFocus bool
	loading   bool
	err       error
}

func newArtist(c *common.Common, id, name string) *artistPage {
	p := &artistPage{base: newBase(c), artistID: id, name: orDefault(name, "Artist"),
		hd: newHeader(c, vkit.Ic(c).Artist)}
	uri := "spotify:artist:" + id
	p.popular = tracklist.New(c, tracklist.Options{ContextURI: uri, ContextName: name,
		EmptyText: "No popular tracks", Op: "load top tracks"})
	p.disco = collection.New(c, collection.Options{EmptyText: "No releases", Op: "load discography"})
	if lib := p.lib(); lib != nil {
		p.popular.SetLoader(staticTracks(func(ctx context.Context) ([]spotify.Track, error) {
			ts, err := lib.ArtistTopTracks(ctx, id)
			if len(ts) > 10 {
				ts = ts[:10]
			}
			return ts, err
		}))
		p.disco.SetLoader(func(ctx context.Context, _ string, offset, limit int) (collection.Page, error) {
			pg, err := lib.ArtistAlbums(ctx, id, offset, limit)
			if err != nil {
				return collection.Page{}, err
			}
			return collection.PageFrom(pg, func(a spotify.Album) collection.Item { return collection.FromAlbum(a, false) }), nil
		})
	}
	return p
}

func (p *artistPage) Title() string {
	if p.artist != nil && p.artist.Name != "" {
		return p.artist.Name
	}
	return p.name
}

func (p *artistPage) Init() tea.Cmd {
	lib := p.lib()
	if lib == nil {
		return nil
	}
	p.loading, p.err = true, nil
	id, pid := p.artistID, p.base.id
	return tea.Batch(call(func(ctx context.Context) tea.Msg {
		a, err := lib.Artist(ctx, id)
		return artistLoadedMsg{pid: pid, artist: a, err: err}
	}), p.popular.Load(), p.disco.Load())
}

func (p *artistPage) bodyTop() int {
	hh := p.hd.height(p.w, p.h)
	if hh > 1 {
		return hh + 3 // gap, tabs, gap
	}
	return hh + 1
}

func (p *artistPage) layout() {
	bh := max(p.h-p.bodyTop(), 0)
	p.popular.SetSize(p.w, bh)
	p.disco.SetSize(p.w, bh)
	active := p.focused && !p.headFocus
	if active && p.tab == 0 {
		p.popular.Focus()
	} else {
		p.popular.Blur()
	}
	if active && p.tab == 1 {
		p.disco.Focus()
	} else {
		p.disco.Blur()
	}
}

func (p *artistPage) refreshHeader() {
	a := p.artist
	if a == nil {
		return
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	p.hd.badge = "Artist"
	p.hd.title = a.Name
	p.hd.imageURL = spotify.PickImage(a.Images, 300)
	var parts []string
	if a.Followers.Total > 0 {
		parts = append(parts, vkit.Thousands(a.Followers.Total)+" followers")
	}
	if len(a.Genres) > 0 {
		g := a.Genres
		if len(g) > 4 {
			g = g[:4]
		}
		parts = append(parts, strings.Join(g, ", "))
	}
	p.hd.lines = nil
	if len(parts) > 0 {
		p.hd.lines = append(p.hd.lines, vkit.MutedStyle(st).Render(strings.Join(parts, vkit.Dot)))
	}
	follow := ic.HeartEmpty + " follow"
	if p.following != nil && *p.following {
		follow = ic.Heart + " following"
	}
	p.hd.actions = []vkit.HelpItem{
		vkit.H(km.PlayContext, "play"), vkit.H(km.Like, follow), vkit.H(km.CopyLink, "copy link"),
	}
	p.layout()
}

func (p *artistPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	km := vkit.Km(p.c)
	p.hd.update(m)
	switch v := m.(type) {
	case artistLoadedMsg:
		if v.pid != p.base.id {
			return p, nil
		}
		p.loading = false
		if v.err != nil {
			p.err = v.err
			return p, errCmd("load artist", v.err)
		}
		p.err = nil
		a := v.artist
		if a.URI == "" {
			a.URI = "spotify:artist:" + p.artistID
		}
		p.artist = &a
		p.popular.SetContext(a.URI, a.Name)
		p.refreshHeader()
		return p, p.hd.fetch(p.w, p.h)
	case msg.TickMsg:
		p.frame++
		return p, tea.Batch(p.popular.Update(m), p.disco.Update(m))
	case tracklist.LoadedMsg:
		return p, p.popular.Update(m)
	case collection.LoadedMsg:
		return p, p.disco.Update(m)
	case tea.KeyMsg:
		if p.lib() == nil {
			if key.Matches(v, km.Back) {
				return p, msg.Cmd(msg.BackMsg{})
			}
			return p, nil
		}
		if p.Capturing() {
			return p, p.active(m)
		}
		switch {
		case key.Matches(v, km.Refresh):
			return p, p.Init()
		case key.Matches(v, km.NextTab), key.Matches(v, km.PrevTab):
			p.tab = 1 - p.tab
			p.layout()
			return p, nil
		}
		if p.headFocus {
			return p, p.headerKey(v)
		}
		atTop := (p.tab == 0 && p.popular.AtTop() && !p.popular.Filtered()) ||
			(p.tab == 1 && p.disco.AtTop() && !p.disco.Filtered())
		if key.Matches(v, km.Up) && atTop {
			p.headFocus = true
			p.layout()
			return p, nil
		}
	case tea.MouseMsg:
		top := p.bodyTop()
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			p.headFocus = v.Y < top-2
			p.layout()
		}
		return p, p.active(vkit.ShiftMouse(v, 0, top))
	}
	return p, tea.Batch(p.active(m), p.hd.fetch(p.w, p.h))
}

func (p *artistPage) active(m tea.Msg) tea.Cmd {
	if p.tab == 0 {
		return p.popular.Update(m)
	}
	return p.disco.Update(m)
}

func (p *artistPage) headerKey(k tea.KeyMsg) tea.Cmd {
	km := vkit.Km(p.c)
	switch {
	case key.Matches(k, km.Down):
		p.headFocus = false
		p.layout()
		return nil
	case key.Matches(k, km.Back):
		return msg.Cmd(msg.BackMsg{})
	case key.Matches(k, km.Filter):
		p.headFocus = false
		p.layout()
		return p.active(k)
	}
	if p.artist == nil {
		return nil
	}
	a := *p.artist
	switch {
	case key.Matches(k, km.Enter), key.Matches(k, km.PlayContext):
		return msg.Cmd(msg.PlayURIMsg{URI: a.URI, Name: a.Name})
	case key.Matches(k, km.Like):
		f := p.following == nil || !*p.following
		p.following = &f
		p.refreshHeader()
		return msg.Cmd(msg.FollowArtistMsg{Artist: a, Follow: f})
	case key.Matches(k, km.CopyLink):
		return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(a.URI)})
	}
	return nil
}

func (p *artistPage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	switch {
	case p.lib() == nil:
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	case p.err != nil:
		return vkit.ErrorState(st, ic, km, "load artist", p.err, p.w, p.h)
	case p.loading && p.artist == nil:
		return vkit.Loading(st, p.frame, "Loading "+p.name+"…", p.w, p.h)
	}
	lines := strings.Split(p.hd.view(p.w, p.h, p.headFocus && p.focused), "\n")
	if len(lines) > 1 {
		lines = append(lines, "")
	}
	tabs := vkit.Tabs(st, []string{"Popular", "Discography"}, p.tab, p.w-20)
	hint := vkit.HelpLine(st, 18, vkit.HelpItem{Key: "[ ]", Desc: "switch"})
	lines = append(lines, vkit.PadRight(" "+tabs, p.w-vkit.Width(hint)-1)+hint)
	if len(lines) > 2 {
		lines = append(lines, "")
	}
	var body string
	if p.tab == 0 {
		body = p.popular.View()
	} else {
		body = p.disco.View()
	}
	lines = append(lines, strings.Split(body, "\n")...)
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *artistPage) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

func (p *artistPage) Capturing() bool {
	if p.tab == 0 {
		return p.popular.Capturing()
	}
	return p.disco.Capturing()
}

func (p *artistPage) Focus() { p.focused = true; p.layout() }
func (p *artistPage) Blur()  { p.focused = false; p.layout() }
