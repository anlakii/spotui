package views

import (
	"context"
	"net/http"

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

// ---------------------------------------------------------------------------
// song radio

// RadioRoute is the route of the radio for t.
func RadioRoute(t spotify.Track) msg.Route {
	seed := t
	return msg.Route{Page: msg.PageRadio, ID: t.ID, Name: t.Name + " Radio", Seed: &seed}
}

func newRadio(c *common.Common, r msg.Route) *listPage {
	seed := spotify.Track{ID: r.ID}
	if r.Seed != nil {
		seed = *r.Seed
	}
	title := r.Name
	if seed.Name != "" && r.Seed != nil {
		title = seed.Name + " Radio"
	}
	if title == "" {
		title = "Radio"
	}
	p := &listPage{base: newBase(c), title: title, glyph: vkit.Ic(c).Radio}
	p.tracks = tracklist.New(c, tracklist.Options{
		ContextName: title,
		EmptyText:   "No songs like this one were found",
		Op:          "build song radio",
	})
	if lib := p.lib(); lib != nil {
		p.tracks.SetLoader(staticTracks(func(ctx context.Context) ([]spotify.Track, error) {
			return lib.Radio(ctx, seed, 50)
		}))
	}
	p.info = func() string {
		if !p.tracks.Loaded() {
			return ""
		}
		return trackInfo(p.tracks)
	}
	return p
}

// ---------------------------------------------------------------------------
// profiles

// ProfileRoute is the route of a user's profile ("" for you).
func ProfileRoute(u spotify.User) msg.Route {
	return msg.Route{Page: msg.PageProfile, ID: u.ID, Name: u.Name()}
}

type profileLoadedMsg struct {
	pid     int
	user    spotify.User
	self    bool
	limited bool
	items   []collection.Item
	err     error
}

// profilePage shows a user (name, followers) and their public playlists.
// Spotify stopped serving other users' profiles to Personal-tier apps in
// 2026; then the page shows what it knows: their playlists in your
// library.
type profilePage struct {
	*listPage
	userID  string
	user    *spotify.User
	self    bool
	limited bool
}

func newProfile(c *common.Common, id, name string) *profilePage {
	p := &profilePage{userID: id}
	title := name
	if title == "" {
		title = "Profile"
	}
	p.listPage = &listPage{base: newBase(c), title: title, glyph: vkit.Ic(c).User}
	p.coll = collection.New(c, collection.Options{EmptyText: "No public playlists", Op: "load profile"})
	p.info = p.infoLine
	return p
}

func (p *profilePage) Init() tea.Cmd {
	lib := p.lib()
	if lib == nil {
		return nil
	}
	id, pid, hint := p.userID, p.base.id, p.title
	return call(func(ctx context.Context) tea.Msg {
		r := loadProfile(ctx, lib, id, hint)
		r.pid = pid
		return r
	})
}

func loadProfile(ctx context.Context, lib backend.Library, id, hint string) profileLoadedMsg {
	var r profileLoadedMsg
	me, err := lib.Me(ctx)
	if err != nil {
		r.err = err
		return r
	}
	if id == "" {
		id = me.ID
	}
	r.self = id == me.ID
	r.user = me
	if !r.self {
		if u, err := lib.User(ctx, id); err == nil {
			r.user = u
		} else {
			r.user = spotify.User{ID: id, DisplayName: hint, URI: "spotify:user:" + id}
		}
	}

	var pls []spotify.Playlist
	if !r.self {
		for off := 0; off < 200; off += 50 {
			pg, err := lib.UserPlaylists(ctx, id, off, 50)
			if err != nil {
				if !spotify.IsStatus(err, http.StatusForbidden, http.StatusNotFound, http.StatusGone) {
					r.err = err
					return r
				}
				r.limited, pls = true, nil
				break
			}
			pls = append(pls, pg.Items...)
			if !pg.HasNext || len(pg.Items) == 0 {
				break
			}
		}
	}
	if r.self || r.limited {
		// yours, or theirs as far as your library knows
		for off := 0; off < 1000; off += 50 {
			pg, err := lib.MyPlaylists(ctx, off, 50)
			if err != nil {
				r.err = err
				return r
			}
			for _, pl := range pg.Items {
				if pl.Owner.ID == id && (!r.self || pl.Public || pl.Collaborative) {
					pls = append(pls, pl)
				}
			}
			if !pg.HasNext || len(pg.Items) == 0 {
				break
			}
		}
	}
	for _, pl := range pls {
		r.items = append(r.items, collection.FromPlaylist(pl, me.ID))
	}
	return r
}

func (p *profilePage) infoLine() string {
	var parts []string
	if p.user != nil && p.user.Followers.Total > 0 {
		parts = append(parts, vkit.Plural(p.user.Followers.Total, "follower", "followers"))
	}
	if p.coll.Loaded() {
		if p.limited {
			parts = append(parts, vkit.Plural(p.coll.Total(), "playlist", "playlists")+" in your library")
		} else {
			parts = append(parts, vkit.Plural(p.coll.Total(), "public playlist", "public playlists"))
		}
	}
	return vkit.JoinNonEmpty(vkit.Dot, parts...)
}

func (p *profilePage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	switch v := m.(type) {
	case profileLoadedMsg:
		if v.pid != p.base.id {
			return p, nil
		}
		if v.err != nil {
			return p, errCmd("load profile", v.err)
		}
		u := v.user
		p.user, p.self, p.limited = &u, v.self, v.limited
		p.title = u.Name()
		if p.self {
			p.title += " (you)"
		}
		if v.limited {
			// Spotify doesn't serve other users' profiles to this app
			p.coll = collection.New(p.c, collection.Options{
				EmptyText: "Spotify doesn't let this app list " + u.Name() + "'s playlists; ones you follow show here",
				Op:        "load profile",
			})
			p.SetSize(p.w, p.h)
			if p.focused {
				p.coll.Focus()
			} else {
				p.coll.Blur()
			}
		}
		items := v.items
		p.coll.SetLoader(staticItems(func(context.Context) ([]collection.Item, error) { return items, nil }))
		return p, p.coll.Load()
	case tea.KeyMsg:
		km := vkit.Km(p.c)
		if !p.Capturing() && p.lib() != nil && key.Matches(v, km.Refresh) {
			return p, p.Init()
		}
		if !p.Capturing() && p.user != nil && key.Matches(v, km.CopyLink) {
			if _, ok := p.coll.Selected(); !ok {
				return p, msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(p.user.URI)})
			}
		}
	}
	_, cmd := p.listPage.Update(m)
	return p, cmd
}

// ---------------------------------------------------------------------------
// selection, for the command palette

func (p *listPage) SelectedTrack() (spotify.Track, bool) {
	if p.tracks == nil {
		return spotify.Track{}, false
	}
	return p.tracks.Selected()
}

func (p *trackDetail) SelectedTrack() (spotify.Track, bool) {
	if p.headFocus {
		return spotify.Track{}, false
	}
	return p.list.Selected()
}

func (p *queuePage) SelectedTrack() (spotify.Track, bool) { return p.list.Selected() }

func (p *topPage) SelectedTrack() (spotify.Track, bool) {
	if t, _ := p.get(); t != nil {
		return t.Selected()
	}
	return spotify.Track{}, false
}

func (p *playlistPage) OpenPlaylist() (spotify.Playlist, bool) {
	if p.pl == nil {
		return spotify.Playlist{}, false
	}
	return *p.pl, true
}
