package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// toggleSidebarKey collapses / expands the sidebar (app-local binding).
var toggleSidebarKey = key.NewBinding(key.WithKeys("ctrl+b"), key.WithHelp("ctrl+b", "toggle sidebar"))

// errNoPlayer is reported when no playback backend is configured.
var errNoPlayer = errors.New("no playback backend")

// errNoLibrary is reported when the Web API library is unavailable.
var errNoLibrary = errors.New("Spotify library unavailable")

// ---------------------------------------------------------------------------
// keys

func (m *model) setFocus(f focusArea) {
	if f == focusSidebar && !m.sidebarVisible() {
		f = focusMain
	}
	if m.focus == f {
		return
	}
	m.focus = f
	if f == focusSidebar {
		m.sidebar.syncTo(m)
	}
	m.focusActive()
}

func (m *model) handleKey(k tea.KeyMsg) tea.Cmd {
	km := m.c.Keys
	ks := k.String()
	if ks == "ctrl+c" {
		return tea.Quit
	}
	if m.overlay != nil {
		var cmd tea.Cmd
		m.overlay, cmd = m.overlay.Update(m, k)
		if m.overlay == nil {
			m.focusActive()
		}
		return cmd
	}

	capturing := m.capturing()
	// ctrl combos work even while a page captures text
	switch {
	case keyMatches(k, km.Palette) && (!capturing || strings.HasPrefix(ks, "ctrl+")):
		return m.openOverlay(newPalette(m))
	case keyMatches(k, km.LikeCurrent):
		return m.likeCurrent()
	case keyMatches(k, toggleSidebarKey):
		m.sidebarOff = !m.sidebarOff
		if !m.sidebarVisible() {
			m.setFocus(focusMain)
		}
		return nil
	}
	if capturing {
		return m.updateEntry(m.active(), k)
	}

	if cmd, ok := m.globalKey(k); ok {
		return cmd
	}
	if m.focus == focusSidebar {
		if cmd, ok := m.sidebar.handleKey(m, k); ok {
			return cmd
		}
		return nil
	}
	return m.updateEntry(m.active(), k)
}

// globalKey handles single-key global bindings (not while capturing).
func (m *model) globalKey(k tea.KeyMsg) (tea.Cmd, bool) {
	km := m.c.Keys
	switch {
	case keyMatches(k, km.Quit):
		return tea.Quit, true
	case keyMatches(k, km.Help):
		return m.openOverlay(newHelp(m)), true
	case keyMatches(k, km.Theme):
		return m.cycleTheme(), true
	case keyMatches(k, km.FocusNext, km.FocusPrev):
		if m.focus == focusMain {
			m.setFocus(focusSidebar)
		} else {
			m.setFocus(focusMain)
		}
		return nil, true
	case keyMatches(k, km.Back):
		if m.focus == focusSidebar {
			m.setFocus(focusMain)
			return nil, true
		}
		// Pages get Back first: they may clear an applied filter or leave
		// a header/section, and emit msg.BackMsg when there is nothing
		// left to undo. The shell's own pages don't, so pop directly.
		switch m.activePage().(type) {
		case *devicePage, *fallbackPage, nil:
			return m.back(), true
		}
		return m.updateEntry(m.active(), k), true
	case keyMatches(k, km.Search):
		if _, onSearch := m.activePage().(interface{ IsSearch() bool }); onSearch && m.focus == focusMain {
			// already on Search: let the page refocus its input
			return m.updateEntry(m.active(), k), true
		}
		m.setFocus(focusMain)
		return m.navigate(msg.Route{Page: msg.PageSearch}), true
	case keyMatches(k, km.QueueView):
		m.setFocus(focusMain)
		return m.navigate(msg.Route{Page: msg.PageQueue}), true
	case keyMatches(k, km.NowPlaying):
		m.setFocus(focusMain)
		return m.navigate(msg.Route{Page: msg.PageNowPlaying}), true
	case keyMatches(k, km.Profile):
		return m.goProfile(), true
	case keyMatches(k, km.DeviceView):
		m.setFocus(focusMain)
		return m.navigate(msg.Route{Page: msg.PageDevice}), true

	case keyMatches(k, km.PlayPause):
		return m.playPause(), true
	case keyMatches(k, km.Next):
		return m.playerCmd("skip to next track", func(ctx context.Context, p backend.Player) error { return p.Next(ctx) }), true
	case keyMatches(k, km.Prev):
		return m.playerCmd("skip to previous track", func(ctx context.Context, p backend.Player) error { return p.Prev(ctx) }), true
	case keyMatches(k, km.SeekBack):
		return m.seekBy(-m.c.SeekStep), true
	case keyMatches(k, km.SeekFwd):
		return m.seekBy(m.c.SeekStep), true
	case keyMatches(k, km.VolDown):
		return m.setVolume(m.c.State.Volume - m.c.VolumeStep), true
	case keyMatches(k, km.VolUp):
		return m.setVolume(m.c.State.Volume + m.c.VolumeStep), true
	case keyMatches(k, km.Mute):
		return m.toggleMute(), true
	case keyMatches(k, km.Shuffle):
		return m.toggleShuffle(), true
	case keyMatches(k, km.Repeat):
		return m.cycleRepeat(), true
	case keyMatches(k, km.GoCurrentContext):
		return m.goCurrentContext(), true
	}
	for i, b := range km.Jump {
		if keyMatches(k, b) {
			routes := jumpRoutes()
			if i < len(routes) {
				m.setFocus(focusMain)
				return m.navigate(routes[i]), true
			}
			return nil, true
		}
	}
	return nil, false
}

// ---------------------------------------------------------------------------
// playback

// playerCmd runs f against the player off the UI goroutine; errors are
// reported as ErrMsg.
func (m *model) playerCmd(op string, f func(context.Context, backend.Player) error) tea.Cmd {
	p := m.c.Player
	if p == nil {
		return msg.Cmd(msg.ErrMsg{Op: op, Err: errNoPlayer})
	}
	c := m.c
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		if err := f(ctx, p); err != nil {
			return msg.ErrMsg{Op: op, Err: err}
		}
		return nil
	}
}

// libraryCmd runs f against the library; on success it returns the
// message produced by f (may be nil).
func (m *model) libraryCmd(op string, f func(context.Context, backend.Library) (tea.Msg, error)) tea.Cmd {
	lib := m.c.Library
	if lib == nil {
		text := errNoLibrary.Error()
		if m.opts.LibraryError != "" {
			text += ": " + m.opts.LibraryError
		}
		return msg.Toast(msg.ToastWarning, text)
	}
	c := m.c
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		res, err := f(ctx, lib)
		if err != nil {
			return msg.ErrMsg{Op: op, Err: err}
		}
		return res
	}
}

func (m *model) playPause() tea.Cmd {
	s := &m.c.State
	if s.Playing() {
		s.Position = soloist.Position{PositionMS: s.Elapsed(m.now()).Milliseconds()}
		s.Status = soloist.StatusPaused
		return m.playerCmd("pause", func(ctx context.Context, p backend.Player) error { return p.Pause(ctx) })
	}
	if !s.Item.IsZero() {
		s.Status = soloist.StatusPlaying
		s.Position = soloist.Position{PositionMS: s.Position.PositionMS, TimestampMS: m.now().UnixMilli(), Speed: 1}
	}
	return tea.Batch(
		m.playerCmd("play", func(ctx context.Context, p backend.Player) error { return p.Play(ctx) }),
		m.ensureTick(),
	)
}

func (m *model) seekBy(d time.Duration) tea.Cmd {
	s := &m.c.State
	if s.Item.IsZero() {
		return nil
	}
	pos := s.Elapsed(m.now()) + d
	if pos < 0 {
		pos = 0
	}
	if dur := s.Item.Duration(); dur > 0 && pos > dur {
		pos = dur
	}
	return m.seekTo(pos)
}

func (m *model) seekTo(pos time.Duration) tea.Cmd {
	s := &m.c.State
	ms := pos.Milliseconds()
	speed := 0.0
	ts := int64(0)
	if s.Playing() {
		speed = s.Position.Speed
		if speed == 0 {
			speed = 1
		}
		ts = m.now().UnixMilli()
	}
	s.Position = soloist.Position{PositionMS: ms, TimestampMS: ts, Speed: speed}
	return m.playerCmd("seek", func(ctx context.Context, p backend.Player) error { return p.Seek(ctx, ms) })
}

func clampVolume(v int) int { return max(0, min(100, v)) }

func (m *model) setVolume(v int) tea.Cmd {
	v = clampVolume(v)
	if v > 0 {
		m.prevVolume = v
	}
	m.c.State.Volume = v
	return m.playerCmd("set volume", func(ctx context.Context, p backend.Player) error { return p.SetVolume(ctx, v) })
}

func (m *model) toggleMute() tea.Cmd {
	if m.c.State.Volume > 0 {
		m.prevVolume = m.c.State.Volume
		v := 0
		m.c.State.Volume = 0
		return m.playerCmd("mute", func(ctx context.Context, p backend.Player) error { return p.SetVolume(ctx, v) })
	}
	v := m.prevVolume
	if v <= 0 {
		v = 50
	}
	return m.setVolume(v)
}

func (m *model) toggleShuffle() tea.Cmd {
	on := !m.c.State.Options.Shuffle
	m.c.State.Options.Shuffle = on
	label := "off"
	if on {
		label = "on"
	}
	return tea.Batch(
		m.playerCmd("toggle shuffle", func(ctx context.Context, p backend.Player) error { return p.SetShuffle(ctx, on) }),
		msg.Toast(msg.ToastInfo, m.c.Icons.Shuffle+" Shuffle "+label),
	)
}

func (m *model) cycleRepeat() tea.Cmd {
	mode := m.c.State.Options.Repeat.Next()
	m.c.State.Options.Repeat = mode
	label := map[soloist.RepeatMode]string{
		soloist.RepeatOff: "Repeat off", soloist.RepeatContext: "Repeat all", soloist.RepeatTrack: "Repeat one",
	}[mode]
	icon := m.c.Icons.Repeat
	if mode == soloist.RepeatTrack {
		icon = m.c.Icons.RepeatOne
	}
	return tea.Batch(
		m.playerCmd("set repeat", func(ctx context.Context, p backend.Player) error { return p.SetRepeat(ctx, mode) }),
		msg.Toast(msg.ToastInfo, icon+" "+label),
	)
}

// playingTrack returns the playing item as a spotify.Track.
func (m *model) playingTrack() (spotify.Track, bool) {
	item := m.c.State.Item
	if item.URI == "" || spotify.KindFromURI(item.URI) != "track" {
		return spotify.Track{}, false
	}
	t := spotify.Track{ID: spotify.IDFromURI(item.URI), URI: item.URI, Name: item.Name(),
		DurationMS: item.Duration().Milliseconds()}
	for _, cr := range item.Creators() {
		t.Artists = append(t.Artists, spotify.Artist{Name: cr.Name(), URI: cr.URI, ID: spotify.IDFromURI(cr.URI)})
	}
	return t, true
}

func (m *model) likeCurrent() tea.Cmd {
	t, ok := m.playingTrack()
	if !ok {
		return msg.Toast(msg.ToastInfo, "Nothing to like: no track playing")
	}
	return m.toggleLike(t)
}

// routeForURI maps a Spotify URI to a page.
func routeForURI(uri, name string) (msg.Route, bool) {
	if uri == "" {
		return msg.Route{}, false
	}
	if strings.Contains(uri, ":collection") {
		return msg.Route{Page: msg.PageLiked}, true
	}
	id := spotify.IDFromURI(uri)
	switch spotify.KindFromURI(uri) {
	case "album":
		return msg.Route{Page: msg.PageAlbum, ID: id, Name: name}, true
	case "playlist":
		return msg.Route{Page: msg.PagePlaylist, ID: id, Name: name}, true
	case "artist":
		return msg.Route{Page: msg.PageArtist, ID: id, Name: name}, true
	}
	return msg.Route{}, false
}

func (m *model) goCurrentContext() tea.Cmd {
	r, ok := contextRoute(m.c.State)
	if !ok {
		return msg.Toast(msg.ToastInfo, "Nothing playing")
	}
	m.setFocus(focusMain)
	return m.navigate(r)
}

func (m *model) cycleTheme() tea.Cmd {
	names := theme.Names()
	if len(names) == 0 {
		return nil
	}
	next := names[0]
	for i, n := range names {
		if n == m.themeName {
			next = names[(i+1)%len(names)]
			break
		}
	}
	return m.setTheme(next)
}

// setTheme rebuilds the shared styles in place so every component that
// holds c.Styles sees the new theme.
func (m *model) setTheme(name string) tea.Cmd {
	pal := theme.Get(name)
	*m.c.Styles = *theme.NewStyles(pal)
	m.themeName = name
	var cmds []tea.Cmd
	if m.opts.SaveTheme != nil {
		save := m.opts.SaveTheme
		cmds = append(cmds, func() tea.Msg {
			if err := save(name); err != nil {
				return msg.ErrMsg{Op: "save theme", Err: err}
			}
			return nil
		})
	}
	cmds = append(cmds, msg.Toast(msg.ToastInfo, "Theme: "+name))
	return tea.Batch(cmds...)
}

func (m *model) setIcons(name string) tea.Cmd {
	m.iconsName = name
	m.c.Icons = icons.ByName(name)
	var cmds []tea.Cmd
	if m.opts.SaveIcons != nil {
		save := m.opts.SaveIcons
		cmds = append(cmds, func() tea.Msg {
			if err := save(name); err != nil {
				return msg.ErrMsg{Op: "save icon set", Err: err}
			}
			return nil
		})
	}
	cmds = append(cmds, msg.Toast(msg.ToastInfo, "Icons: "+name))
	return tea.Batch(cmds...)
}

// ---------------------------------------------------------------------------
// app-level messages

// likeFailedMsg reverts an optimistic like toggle.
type likeFailedMsg struct {
	id    string
	liked bool // value to restore
	err   error
}

// playlistsLoadedMsg / meLoadedMsg carry library data for the shell.
type playlistsLoadedMsg struct {
	items []spotify.Playlist
	err   error
}

type meLoadedMsg struct {
	user spotify.User
	err  error
}

// playlistCreatedMsg is returned after the picker created a playlist.
type playlistCreatedMsg struct{ pl spotify.Playlist }

func (m *model) handleAppMsg(tm tea.Msg) (tea.Cmd, bool) {
	switch t := tm.(type) {
	case msg.NavigateMsg:
		return m.navigate(t.Route), true
	case msg.BackMsg:
		return m.back(), true
	case msg.ToastMsg:
		var cmd tea.Cmd
		m.toasts, cmd = m.toasts.Push(t.Level, t.Text)
		return cmd, true
	case msg.ErrMsg:
		text := "Couldn't " + t.Op
		if t.Err != nil {
			text += ": " + t.Err.Error()
		}
		var cmd tea.Cmd
		m.toasts, cmd = m.toasts.Push(msg.ToastError, text)
		return cmd, true

	case msg.PlayTrackMsg:
		ctxURI, uri, uris := t.ContextURI, t.Track.URI, t.TrackURIs
		return m.playerCmd("play track", func(ctx context.Context, p backend.Player) error {
			return p.PlayInContext(ctx, ctxURI, uri, uris)
		}), true
	case msg.PlayURIMsg:
		uri := t.URI
		return m.playerCmd("play "+nameOr(t.Name, "item"), func(ctx context.Context, p backend.Player) error {
			return p.PlayURI(ctx, uri)
		}), true
	case msg.QueueTrackMsg:
		return m.queueTracks(t.Tracks), true
	case msg.ToggleLikeMsg:
		return m.toggleLike(t.Track), true
	case likeFailedMsg:
		m.c.Liked.Set(t.id, t.liked)
		return tea.Batch(
			m.broadcastAll(msg.LikedChangedMsg{IDs: []string{t.id}, Liked: t.liked}),
			msg.Cmd(msg.ErrMsg{Op: "update Liked Songs", Err: t.err}),
		), true
	case msg.LikedChangedMsg, common.LikedLoadedMsg, coverart.LoadedMsg:
		return m.broadcastAll(tm), true
	case msg.AddToPlaylistMsg:
		return m.openPicker(t.Tracks), true
	case msg.RemoveFromPlaylistMsg:
		return m.removeFromPlaylist(t), true
	case tracksRemovedMsg:
		return m.onTracksRemoved(t), true
	case msg.SaveAlbumMsg:
		return m.saveAlbum(t), true
	case msg.FollowArtistMsg:
		return m.followArtist(t), true
	case msg.FollowPlaylistMsg:
		return m.followPlaylist(t), true
	case msg.CopyMsg:
		return copyToClipboard(t.Text), true

	case playlistsLoadedMsg:
		m.plLoading = false
		if t.err != nil {
			m.plLoaded = true
			return msg.Cmd(msg.ErrMsg{Op: "load playlists", Err: t.err}), true
		}
		m.playlists = t.items
		m.plLoaded = true
		var cmd tea.Cmd
		if p, ok := m.overlay.(*picker); ok {
			p.refresh(m)
		}
		if m.focus != focusSidebar {
			m.sidebar.syncTo(m)
		}
		return cmd, true
	case meLoadedMsg:
		if t.err == nil {
			m.me, m.meLoaded = t.user, true
			if p, ok := m.overlay.(*picker); ok {
				p.refresh(m)
			}
		}
		return nil, true
	case playlistCreatedMsg:
		return m.loadPlaylists(), true
	}
	return nil, false
}

func nameOr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return "“" + s + "”"
}

func (m *model) queueTracks(tracks []spotify.Track) tea.Cmd {
	var uris []string
	for _, t := range tracks {
		if t.URI != "" {
			uris = append(uris, t.URI)
		}
	}
	if len(uris) == 0 {
		return nil
	}
	text := fmt.Sprintf("Added %d tracks to queue", len(uris))
	if len(uris) == 1 {
		text = "Added " + nameOr(tracks[0].Name, "1 track") + " to queue"
	}
	p := m.c.Player
	if p == nil {
		return msg.Cmd(msg.ErrMsg{Op: "add to queue", Err: errNoPlayer})
	}
	c := m.c
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		for i, u := range uris {
			if err := p.AddToQueue(ctx, u); err != nil {
				if i > 0 {
					err = fmt.Errorf("%w (added %d of %d)", err, i, len(uris))
				}
				return msg.ErrMsg{Op: "add to queue", Err: err}
			}
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: text}
	}
}

func (m *model) toggleLike(t spotify.Track) tea.Cmd {
	id := t.ID
	if id == "" {
		id = spotify.IDFromURI(t.URI)
	}
	if id == "" {
		return nil
	}
	if m.c.Library == nil {
		return m.libraryCmd("", nil)
	}
	liked, _ := m.c.Liked.Get(id)
	want := !liked
	m.c.Liked.Set(id, want)
	name := nameOr(t.Name, "track")
	text := "Added " + name + " to Liked Songs"
	if !want {
		text = "Removed " + name + " from Liked Songs"
	}
	lib := m.c.Library
	c := m.c
	heart := m.c.Icons.Heart
	call := func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		var err error
		if want {
			err = lib.SaveTracks(ctx, id)
		} else {
			err = lib.RemoveTracks(ctx, id)
		}
		if err != nil {
			return likeFailedMsg{id: id, liked: liked, err: err}
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: heart + " " + text}
	}
	return tea.Batch(m.broadcastAll(msg.LikedChangedMsg{IDs: []string{id}, Liked: want}), call)
}

func (m *model) saveAlbum(t msg.SaveAlbumMsg) tea.Cmd {
	id := t.Album.ID
	if id == "" {
		id = spotify.IDFromURI(t.Album.URI)
	}
	name := nameOr(t.Album.Name, "album")
	return m.libraryCmd("update saved albums", func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		if t.Save {
			if err := lib.SaveAlbum(ctx, id); err != nil {
				return nil, err
			}
			return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Saved " + name + " to your library"}, nil
		}
		if err := lib.RemoveAlbum(ctx, id); err != nil {
			return nil, err
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Removed " + name + " from your library"}, nil
	})
}

func (m *model) followArtist(t msg.FollowArtistMsg) tea.Cmd {
	id := t.Artist.ID
	if id == "" {
		id = spotify.IDFromURI(t.Artist.URI)
	}
	name := nameOr(t.Artist.Name, "artist")
	return m.libraryCmd("update followed artists", func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		if t.Follow {
			if err := lib.FollowArtist(ctx, id); err != nil {
				return nil, err
			}
			return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Following " + name}, nil
		}
		if err := lib.UnfollowArtist(ctx, id); err != nil {
			return nil, err
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Unfollowed " + name}, nil
	})
}

func (m *model) followPlaylist(t msg.FollowPlaylistMsg) tea.Cmd {
	id := t.Playlist.ID
	if id == "" {
		id = spotify.IDFromURI(t.Playlist.URI)
	}
	name := nameOr(t.Playlist.Name, "playlist")
	cmd := m.libraryCmd("update followed playlists", func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		if t.Follow {
			if err := lib.FollowPlaylist(ctx, id); err != nil {
				return nil, err
			}
			return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Added " + name + " to your playlists"}, nil
		}
		if err := lib.UnfollowPlaylist(ctx, id); err != nil {
			return nil, err
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Removed " + name + " from your playlists"}, nil
	})
	if m.c.Library == nil {
		return cmd
	}
	// reload the sidebar after the change lands
	return tea.Sequence(cmd, m.loadPlaylists())
}

// loadPlaylists fetches every playlist of the user (paged).
func (m *model) loadPlaylists() tea.Cmd {
	lib := m.c.Library
	if lib == nil || m.plLoading {
		return nil
	}
	m.plLoading = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var all []spotify.Playlist
		offset := 0
		for page := 0; page < 40; page++ {
			res, err := lib.MyPlaylists(ctx, offset, 50)
			if err != nil {
				if len(all) > 0 {
					break
				}
				return playlistsLoadedMsg{err: err}
			}
			all = append(all, res.Items...)
			offset += len(res.Items)
			if !res.HasNext || len(res.Items) == 0 || (res.Total > 0 && offset >= res.Total) {
				break
			}
		}
		return playlistsLoadedMsg{items: all}
	}
}

func (m *model) loadMe() tea.Cmd {
	lib := m.c.Library
	if lib == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		u, err := lib.Me(ctx)
		return meLoadedMsg{user: u, err: err}
	}
}

// openOverlay shows a modal and blurs the page.
func (m *model) openOverlay(o overlay) tea.Cmd {
	m.overlay = o
	m.blurActive()
	return o.Init(m)
}

// ---------------------------------------------------------------------------
// mouse

func (m *model) handleMouse(mm tea.MouseMsg) tea.Cmd {
	l := m.layout
	if l.tooSmall {
		return nil
	}
	if m.overlay != nil {
		var cmd tea.Cmd
		m.overlay, cmd = m.overlay.Update(m, mm)
		if m.overlay == nil {
			m.focusActive()
		}
		return cmd
	}
	press := mm.Action == tea.MouseActionPress
	wheel := tea.MouseEvent(mm).IsWheel()
	switch {
	case l.sidebar.contains(mm.X, mm.Y):
		if wheel && press {
			switch mm.Button {
			case tea.MouseButtonWheelUp:
				m.sidebar.scroll(m, -3)
			case tea.MouseButtonWheelDown:
				m.sidebar.scroll(m, 3)
			}
			return nil
		}
		if press && mm.Button == tea.MouseButtonLeft {
			if i, ok := m.sidebar.rowAt(m, mm.Y); ok {
				m.sidebar.cursor = i
				return m.sidebar.open(m)
			}
			m.setFocus(focusSidebar)
		}
		return nil

	case l.bar.contains(mm.X, mm.Y):
		if press && mm.Button == tea.MouseButtonLeft {
			if frac, ok := m.bar.ClickSeek(mm.X-l.bar.x, mm.Y-l.bar.y); ok {
				dur := m.c.State.Item.Duration()
				if dur > 0 {
					frac = max(0, min(1, frac))
					return m.seekTo(time.Duration(float64(dur) * frac))
				}
			}
		}
		if wheel && press {
			switch mm.Button {
			case tea.MouseButtonWheelUp:
				return m.setVolume(m.c.State.Volume + m.c.VolumeStep)
			case tea.MouseButtonWheelDown:
				return m.setVolume(m.c.State.Volume - m.c.VolumeStep)
			}
		}
		var cmd tea.Cmd
		local := mm
		local.X -= l.bar.x
		local.Y -= l.bar.y
		m.bar, cmd = m.bar.Update(local)
		return cmd
	}

	pr := m.pageRect()
	if pr.contains(mm.X, mm.Y) || (l.main.contains(mm.X, mm.Y) && !press) {
		if press && mm.Button == tea.MouseButtonLeft {
			m.setFocus(focusMain)
		}
		local := mm
		local.X -= pr.x
		local.Y -= pr.y
		return m.updateEntry(m.active(), local)
	}
	if l.main.contains(mm.X, mm.Y) && press && mm.Button == tea.MouseButtonLeft {
		m.setFocus(focusMain)
	}
	return nil
}
