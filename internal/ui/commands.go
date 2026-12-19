package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// selectedTrack is the song selected on the active page, if any.
func (m *model) selectedTrack() (spotify.Track, bool) {
	if s, ok := m.activePage().(common.TrackSelector); ok {
		if t, ok := s.SelectedTrack(); ok && t.URI != "" {
			return t, true
		}
	}
	return spotify.Track{}, false
}

// openPlaylist is the playlist shown on the active page, if any.
func (m *model) openPlaylist() (spotify.Playlist, bool) {
	if v, ok := m.activePage().(common.PlaylistViewer); ok {
		return v.OpenPlaylist()
	}
	return spotify.Playlist{}, false
}

// playingPlaylist is the playlist the playing song was started from, as
// far as the sidebar knows it.
func (m *model) playingPlaylist() (spotify.Playlist, bool) {
	uri := m.c.State.Context.URI
	if spotify.KindFromURI(uri) != "playlist" {
		return spotify.Playlist{}, false
	}
	id := spotify.IDFromURI(uri)
	for _, pl := range m.playlists {
		if pl.ID == id {
			return pl, true
		}
	}
	return spotify.Playlist{}, false
}

func (m *model) goProfile() tea.Cmd {
	m.setFocus(focusMain)
	r := msg.Route{Page: msg.PageProfile}
	if m.meLoaded {
		r = views.ProfileRoute(m.me)
	}
	return m.navigate(r)
}

func (m *model) startRadio(t spotify.Track) tea.Cmd {
	if t.ID == "" || t.IsLocal {
		return msg.Toast(msg.ToastInfo, "Radio needs a Spotify song")
	}
	m.setFocus(focusMain)
	return m.navigate(views.RadioRoute(t))
}

// songPaletteItems are the palette commands for the selected and the
// playing song, and for the open playlist.
func (m *model) songPaletteItems() []paletteItem {
	k := m.c.Keys
	var items []paletteItem
	add := func(title, kind, hint string, run func(m *model) tea.Cmd) {
		items = append(items, paletteItem{title: title, kind: kind, hint: hint, run: run})
	}
	quote := func(t spotify.Track) string { return "“" + vkit.Trunc(t.Name, 40) + "”" }

	pl, onPlaylist := m.openPlaylist()
	if t, ok := m.selectedTrack(); ok {
		q := quote(t)
		ts := []spotify.Track{t}
		add("Add "+q+" to playlist…", "song", bk(k.AddToPlaylist), func(m *model) tea.Cmd { return m.openPicker(ts) })
		if onPlaylist {
			add("Remove "+q+" from this playlist", "song", bk(k.RemoveFromPlaylist), func(m *model) tea.Cmd {
				return m.removeFromPlaylist(msg.RemoveFromPlaylistMsg{Playlist: pl, Tracks: ts})
			})
		}
		add("Add "+q+" to queue", "song", bk(k.Queue), func(m *model) tea.Cmd { return msg.Cmd(msg.QueueTrackMsg{Tracks: ts}) })
		add("Play "+q, "song", bk(k.PlaySelected), func(m *model) tea.Cmd { return msg.Cmd(msg.PlayTrackMsg{Track: t}) })
		add("Like / unlike "+q, "song", bk(k.Like), func(m *model) tea.Cmd { return m.toggleLike(t) })
		add("Start radio from "+q, "song", bk(k.Radio), func(m *model) tea.Cmd { return m.startRadio(t) })
		if t.Album.ID != "" {
			r := msg.Route{Page: msg.PageAlbum, ID: t.Album.ID, Name: t.Album.Name}
			add("Go to album of "+q, "song", bk(k.GoAlbum), func(m *model) tea.Cmd { m.setFocus(focusMain); return m.navigate(r) })
		}
		if len(t.Artists) > 0 && t.Artists[0].ID != "" {
			r := msg.Route{Page: msg.PageArtist, ID: t.Artists[0].ID, Name: t.Artists[0].Name}
			add("Go to artist of "+q, "song", bk(k.GoArtist), func(m *model) tea.Cmd { m.setFocus(focusMain); return m.navigate(r) })
		}
		add("Copy link to "+q, "song", bk(k.CopyLink), func(m *model) tea.Cmd { return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(t.URI)}) })
	}

	if t, ok := m.playingTrack(); ok {
		ts := []spotify.Track{t}
		add("Add playing song to playlist…", "playing", "", func(m *model) tea.Cmd { return m.openPicker(ts) })
		if cur, ok := m.playingPlaylist(); ok {
			add("Remove playing song from “"+cur.Name+"”", "playing", "", func(m *model) tea.Cmd {
				return m.removeFromPlaylist(msg.RemoveFromPlaylistMsg{Playlist: cur, Tracks: ts})
			})
		}
		add("Add playing song to queue", "playing", "", func(m *model) tea.Cmd { return msg.Cmd(msg.QueueTrackMsg{Tracks: ts}) })
		add("Start radio from playing song", "playing", "", func(m *model) tea.Cmd { return m.startRadio(t) })
		if len(t.Artists) > 0 && t.Artists[0].ID != "" {
			r := msg.Route{Page: msg.PageArtist, ID: t.Artists[0].ID, Name: t.Artists[0].Name}
			add("Go to playing artist", "playing", "", func(m *model) tea.Cmd { m.setFocus(focusMain); return m.navigate(r) })
		}
		add("Copy link to playing song", "playing", "", func(m *model) tea.Cmd { return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(t.URI)}) })
	}

	if onPlaylist {
		add("Play this playlist", "playlist", "", func(m *model) tea.Cmd { return msg.Cmd(msg.PlayURIMsg{URI: pl.URI, Name: pl.Name}) })
		add("Copy link to this playlist", "playlist", "", func(m *model) tea.Cmd { return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(pl.URI)}) })
		if pl.Owner.ID != "" {
			r := views.ProfileRoute(pl.Owner)
			add("Go to "+pl.Owner.Name()+"'s profile", "playlist", bk(k.Owner), func(m *model) tea.Cmd { m.setFocus(focusMain); return m.navigate(r) })
		}
	}
	add("Go to your profile", "page", bk(k.Profile), func(m *model) tea.Cmd { return m.goProfile() })
	return items
}
