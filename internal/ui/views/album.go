package views

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// trackDetail is the shared skeleton of the album and playlist pages: a
// hero header (focusable: Up from the first track) above a track list.
type trackDetail struct {
	base
	name      string
	hd        *header
	list      *tracklist.Model
	headFocus bool
	loading   bool
	err       error
	op        string
	// hooks
	load      func() tea.Cmd
	headerKey func(k tea.KeyMsg) tea.Cmd
}

func (p *trackDetail) bodyTop() int {
	hh := p.hd.height(p.w, p.h)
	if hh > 1 {
		return hh + 1
	}
	return hh
}

func (p *trackDetail) layout() {
	p.list.SetSize(p.w, max(p.h-p.bodyTop(), 0))
	if p.focused && !p.headFocus {
		p.list.Focus()
	} else {
		p.list.Blur()
	}
}

func (p *trackDetail) Init() tea.Cmd {
	if p.lib() == nil {
		return nil
	}
	p.loading, p.err = true, nil
	return p.load()
}

func (p *trackDetail) update(m tea.Msg) tea.Cmd {
	km := vkit.Km(p.c)
	p.hd.update(m)
	switch v := m.(type) {
	case msg.TickMsg:
		p.frame++
	case tea.KeyMsg:
		if p.lib() == nil {
			if key.Matches(v, km.Back) {
				return msg.Cmd(msg.BackMsg{})
			}
			return nil
		}
		if p.list.Capturing() {
			return p.list.Update(m)
		}
		if key.Matches(v, km.Refresh) {
			return p.Init()
		}
		if p.headFocus {
			switch {
			case key.Matches(v, km.Down):
				p.headFocus = false
				p.layout()
				return nil
			case key.Matches(v, km.Back):
				return msg.Cmd(msg.BackMsg{})
			case key.Matches(v, km.Filter):
				p.headFocus = false
				p.layout()
				return p.list.Update(m)
			}
			return p.headerKey(v)
		}
		if key.Matches(v, km.Up) && p.list.AtTop() && !p.list.Filtered() {
			p.headFocus = true
			p.layout()
			return nil
		}
		if key.Matches(v, km.Top) {
			p.headFocus = false
		}
	case tea.MouseMsg:
		top := p.bodyTop()
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			p.headFocus = v.Y < top
			p.layout()
		}
		return p.list.Update(vkit.ShiftMouse(v, 0, top))
	}
	return tea.Batch(p.list.Update(m), p.hd.fetch(p.w, p.h))
}

func (p *trackDetail) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	switch {
	case p.lib() == nil:
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	case p.err != nil:
		return vkit.ErrorState(st, ic, km, p.op, p.err, p.w, p.h)
	case p.loading && p.hd.title == "":
		return vkit.Loading(st, p.frame, "Loading "+p.name+"…", p.w, p.h)
	}
	lines := strings.Split(p.hd.view(p.w, p.h, p.headFocus && p.focused), "\n")
	if len(lines) > 1 {
		lines = append(lines, "")
	}
	lines = append(lines, strings.Split(p.list.View(), "\n")...)
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *trackDetail) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

func (p *trackDetail) Capturing() bool { return p.list.Capturing() }
func (p *trackDetail) Focus()          { p.focused = true; p.layout() }
func (p *trackDetail) Blur()           { p.focused = false; p.layout() }

func (p *trackDetail) Title() string {
	if p.hd.title != "" {
		return p.hd.title
	}
	return p.name
}

// ---------------------------------------------------------------------------

type albumLoadedMsg struct {
	pid   int
	album spotify.Album
	err   error
}

// albumPage shows an album. Header actions (Up from the first track to
// focus the header): enter/x play, L save/remove, i artist, y copy link.
type albumPage struct {
	trackDetail
	id    string
	album *spotify.Album
	saved *bool
}

func newAlbum(c *common.Common, id, name string) *albumPage {
	p := &albumPage{id: id}
	p.trackDetail = trackDetail{base: newBase(c), name: orDefault(name, "Album"), op: "load album",
		hd: newHeader(c, vkit.Ic(c).Album)}
	p.list = tracklist.New(c, tracklist.Options{
		ContextURI: "spotify:album:" + id, ContextName: name,
		HideAlbum: true, TrackNumbers: true, DiscSeparators: true,
		EmptyText: "This album has no tracks", Op: "load album tracks",
	})
	p.load = p.fetch
	p.headerKey = p.onHeaderKey
	return p
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func (p *albumPage) fetch() tea.Cmd {
	lib, id, pid := p.lib(), p.id, p.id0()
	return call(func(ctx context.Context) tea.Msg {
		a, err := lib.Album(ctx, id)
		return albumLoadedMsg{pid: pid, album: a, err: err}
	})
}

func (p *albumPage) id0() int { return p.base.id }

func (p *albumPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	if v, ok := m.(albumLoadedMsg); ok {
		if v.pid != p.base.id {
			return p, nil
		}
		p.loading = false
		if v.err != nil {
			p.err = v.err
			return p, errCmd(p.op, v.err)
		}
		p.err = nil
		p.setAlbum(v.album)
		cmd := tea.Cmd(nil)
		if len(v.album.Tracks.Items) == 0 && v.album.TotalTracks > 0 {
			cmd = p.list.Load()
		}
		return p, tea.Batch(cmd, p.hd.fetch(p.w, p.h), p.list.Update(nil))
	}
	cmd := p.update(m)
	if _, ok := m.(tracklist.LoadedMsg); ok {
		p.refreshHeader()
	}
	return p, cmd
}

func (p *albumPage) setAlbum(a spotify.Album) {
	al := a
	al.Tracks = spotify.Page[spotify.Track]{}
	p.album = &al
	if a.ID != "" {
		p.id = a.ID
	}
	if a.URI == "" {
		a.URI = "spotify:album:" + p.id
		al.URI = a.URI
	}
	fill := func(ts []spotify.Track) []spotify.Track {
		out := make([]spotify.Track, len(ts))
		for i, t := range ts {
			if t.Album.ID == "" {
				t.Album = al
			}
			out[i] = t
		}
		return out
	}
	lib, id := p.lib(), p.id
	p.list.SetLoader(func(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
		pg, err := lib.AlbumTracks(ctx, id, offset, limit)
		pg.Items = fill(pg.Items)
		return pg, err
	})
	p.list.SetContext(a.URI, a.Name)
	pg := a.Tracks
	p.list.SetTracks(fill(pg.Items), pg.HasNext, max(pg.Total, a.TotalTracks))
	if pg.Limit > 0 {
		p.list.SetNextOffset(pg.Offset + pg.Limit)
	}
	p.refreshHeader()
}

func (p *albumPage) refreshHeader() {
	a := p.album
	if a == nil {
		return
	}
	st := vkit.St(p.c)
	ic := vkit.Ic(p.c)
	p.hd.badge = vkit.AlbumKind(*a)
	p.hd.title = a.Name
	p.hd.imageURL = spotify.PickImage(a.Images, 300)
	n := max(a.TotalTracks, p.list.Total())
	meta := vkit.JoinNonEmpty(vkit.Dot, a.Year(), vkit.Plural(n, "song", "songs"))
	if d := p.list.TotalDuration(); d > 0 && !p.list.HasMore() {
		meta += ", " + vkit.FmtLongDuration(d)
	}
	p.hd.lines = []string{
		vkit.TextStyle(st).Bold(true).Render(vkit.ArtistNames(a.Artists)) + vkit.MutedStyle(st).Render(vkit.Dot+meta),
	}
	if a.Label != "" {
		p.hd.lines = append(p.hd.lines, vkit.MutedStyle(st).Render("℗ "+a.Label))
	}
	km := vkit.Km(p.c)
	save := ic.HeartEmpty + " save"
	if p.saved != nil && *p.saved {
		save = ic.Heart + " saved"
	}
	p.hd.actions = []vkit.HelpItem{
		vkit.H(km.PlayContext, "play album"), vkit.H(km.Like, save),
		vkit.H(km.GoArtist, "artist"), vkit.H(km.CopyLink, "copy link"),
	}
	p.layout()
}

func (p *albumPage) onHeaderKey(k tea.KeyMsg) tea.Cmd {
	km := vkit.Km(p.c)
	if p.album == nil {
		return nil
	}
	a := *p.album
	switch {
	case key.Matches(k, km.Enter), key.Matches(k, km.PlayContext):
		return msg.Cmd(msg.PlayURIMsg{URI: a.URI, Name: a.Name})
	case key.Matches(k, km.Like):
		save := p.saved == nil || !*p.saved
		p.saved = &save
		p.refreshHeader()
		return msg.Cmd(msg.SaveAlbumMsg{Album: a, Save: save})
	case key.Matches(k, km.GoArtist):
		if len(a.Artists) > 0 && a.Artists[0].ID != "" {
			return msg.Cmd(msg.NavigateMsg{Route: msg.Route{Page: msg.PageArtist, ID: a.Artists[0].ID, Name: a.Artists[0].Name}})
		}
	case key.Matches(k, km.CopyLink):
		return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(a.URI)})
	case key.Matches(k, km.Queue):
		return msg.Cmd(msg.QueueTrackMsg{Tracks: p.list.Tracks()})
	case key.Matches(k, km.AddToPlaylist):
		return msg.Cmd(msg.AddToPlaylistMsg{Tracks: p.list.Tracks()})
	}
	return nil
}
