package views

import (
	"context"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

type playlistLoadedMsg struct {
	pid  int
	pl   spotify.Playlist
	meID string // "" when unknown
	err  error
}

// playlistPage shows a playlist. Header actions: enter/x play, L follow /
// unfollow, y copy link.
type playlistPage struct {
	trackDetail
	plID      string
	pl        *spotify.Playlist
	following *bool
	meID      string // current user, to know if the playlist is editable
}

// editable reports whether you may change the playlist (unknown counts
// as yes; Spotify has the final word).
func (p *playlistPage) editable() bool {
	return p.pl != nil && (p.pl.Collaborative || p.meID == "" || p.pl.Owner.ID == "" || p.pl.Owner.ID == p.meID)
}

func newPlaylist(c *common.Common, id, name string) *playlistPage {
	p := &playlistPage{plID: id}
	p.trackDetail = trackDetail{base: newBase(c), name: orDefault(name, "Playlist"), op: "load playlist",
		hd: newHeader(c, vkit.Ic(c).Playlist)}
	p.list = tracklist.New(c, tracklist.Options{
		ContextURI: "spotify:playlist:" + id, ContextName: name,
		ShowAdded: true, EmptyText: "This playlist is empty", Op: "load playlist tracks",
	})
	if lib := p.lib(); lib != nil {
		p.list.SetLoader(func(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
			return lib.PlaylistTracks(ctx, id, offset, limit)
		})
	}
	p.load = p.fetch
	p.headerKey = p.onHeaderKey
	return p
}

func (p *playlistPage) fetch() tea.Cmd {
	lib, id, pid := p.lib(), p.plID, p.base.id
	return tea.Batch(call(func(ctx context.Context) tea.Msg {
		pl, err := lib.Playlist(ctx, id)
		r := playlistLoadedMsg{pid: pid, pl: pl, err: err}
		if err == nil {
			if me, merr := lib.Me(ctx); merr == nil {
				r.meID = me.ID
			}
		}
		return r
	}), p.list.Load())
}

func (p *playlistPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	switch v := m.(type) {
	case tea.KeyMsg:
		if p.pl != nil && !p.list.Capturing() && p.pl.Owner.ID != "" && key.Matches(v, vkit.Km(p.c).Owner) {
			return p, msg.Cmd(msg.NavigateMsg{Route: ProfileRoute(p.pl.Owner)})
		}
		if p.pl != nil && !p.headFocus && !p.list.Capturing() && key.Matches(v, vkit.Km(p.c).RemoveFromPlaylist) {
			if t, ok := p.list.Selected(); ok {
				return p, msg.Cmd(msg.RemoveFromPlaylistMsg{Playlist: *p.pl, Tracks: []spotify.Track{t}})
			}
			return p, nil
		}
	case msg.PlaylistTracksRemovedMsg:
		if v.PlaylistID != p.plID {
			return p, nil
		}
		before := p.list.Total()
		p.list.RemoveIDs(v.IDs)
		if p.pl != nil {
			if v.SnapshotID != "" {
				p.pl.SnapshotID = v.SnapshotID
			}
			if n := before - p.list.Total(); n > 0 && p.pl.TrackCount >= n {
				p.pl.TrackCount -= n
			}
		}
		p.refreshHeader()
		return p, nil
	}
	if v, ok := m.(playlistLoadedMsg); ok {
		if v.pid != p.base.id {
			return p, nil
		}
		p.loading = false
		if v.err != nil {
			p.err = v.err
			return p, errCmd(p.op, v.err)
		}
		p.err = nil
		p.meID = v.meID
		pl := v.pl
		if pl.URI == "" {
			pl.URI = "spotify:playlist:" + p.plID
		}
		p.pl = &pl
		p.list.SetContext(pl.URI, pl.Name)
		p.refreshHeader()
		return p, p.hd.fetch(p.w, p.h)
	}
	cmd := p.update(m)
	if _, ok := m.(tracklist.LoadedMsg); ok {
		p.refreshHeader()
	}
	return p, cmd
}

func (p *playlistPage) refreshHeader() {
	pl := p.pl
	if pl == nil {
		return
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	badge := "Playlist"
	switch {
	case pl.Collaborative:
		badge = "Collaborative playlist"
	case pl.Public:
		badge = "Public playlist"
	}
	p.hd.badge = badge
	p.hd.title = pl.Name
	p.hd.imageURL = spotify.PickImage(pl.Images, 300)
	p.hd.lines = nil
	if d := vkit.StripHTML(pl.Description); d != "" {
		p.hd.lines = append(p.hd.lines, vkit.SubStyle(st).Render(d))
	}
	n := max(pl.TrackCount, p.list.Total())
	meta := vkit.Plural(n, "song", "songs")
	if d := p.list.TotalDuration(); d > 0 {
		if p.list.HasMore() {
			meta += ", " + vkit.FmtLongDuration(d) + "+"
		} else {
			meta += ", " + vkit.FmtLongDuration(d)
		}
	}
	var fol string
	if pl.Followers > 0 {
		fol = vkit.Plural(pl.Followers, "save", "saves")
	}
	p.hd.lines = append(p.hd.lines,
		vkit.TextStyle(st).Bold(true).Render(pl.Owner.Name())+
			vkit.MutedStyle(st).Render(vkit.Dot+vkit.JoinNonEmpty(vkit.Dot, fol, meta)))
	follow := ic.HeartEmpty + " follow"
	if p.following != nil && *p.following {
		follow = ic.Heart + " following"
	}
	p.hd.actions = []vkit.HelpItem{
		vkit.H(km.PlayContext, "play"), vkit.H(km.Like, follow), vkit.H(km.CopyLink, "copy link"),
	}
	if p.editable() {
		p.hd.actions = append(p.hd.actions, vkit.H(km.RemoveFromPlaylist, "remove song"))
	}
	if pl.Owner.ID != "" && pl.Owner.ID != p.meID {
		p.hd.actions = append(p.hd.actions, vkit.H(km.Owner, pl.Owner.Name()))
	}
	p.layout()
}

func (p *playlistPage) onHeaderKey(k tea.KeyMsg) tea.Cmd {
	km := vkit.Km(p.c)
	if p.pl == nil {
		return nil
	}
	pl := *p.pl
	switch {
	case key.Matches(k, km.Enter), key.Matches(k, km.PlayContext):
		return msg.Cmd(msg.PlayURIMsg{URI: pl.URI, Name: pl.Name})
	case key.Matches(k, km.Like):
		f := p.following == nil || !*p.following
		p.following = &f
		p.refreshHeader()
		return msg.Cmd(msg.FollowPlaylistMsg{Playlist: pl, Follow: f})
	case key.Matches(k, km.CopyLink):
		return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(pl.URI)})
	case key.Matches(k, km.Queue):
		return msg.Cmd(msg.QueueTrackMsg{Tracks: p.list.Tracks()})
	}
	return nil
}
