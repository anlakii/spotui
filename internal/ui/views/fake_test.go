package views

import (
	"context"
	"errors"
	"fmt"
	"image"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/theme"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// fakeLib is a small in-memory backend.Library.
type fakeLib struct {
	mu         sync.Mutex
	liked      []spotify.Track
	playlist   []spotify.Track
	pageLimit  int // forced Limit (simulates client clamping); 0 = requested
	dropEvery  int // drop every Nth item from pages (simulates filtered nulls)
	calls      map[string]int
	failTop    bool
	searchHits int
}

func mkTrack(i int, prefix string) spotify.Track {
	id := fmt.Sprintf("%s%03d", prefix, i)
	return spotify.Track{
		ID: id, URI: "spotify:track:" + id,
		Name:        fmt.Sprintf("%s Song %d", strings.ToUpper(prefix), i),
		Artists:     []spotify.Artist{{ID: "ar" + id, URI: "spotify:artist:ar" + id, Name: fmt.Sprintf("Artist %d", i%7)}},
		Album:       spotify.Album{ID: "al" + id, URI: "spotify:album:al" + id, Name: fmt.Sprintf("Album %d", i%5)},
		DurationMS:  int64(180000 + i*1000),
		Explicit:    i%4 == 0,
		TrackNumber: i%12 + 1,
		DiscNumber:  1 + i/12,
		AddedAt:     time.Now().Add(-time.Duration(i) * time.Hour),
		PlayedAt:    time.Now().Add(-time.Duration(i) * time.Minute),
		Type:        "track",
	}
}

func newFakeLib() *fakeLib {
	f := &fakeLib{calls: map[string]int{}}
	for i := 0; i < 120; i++ {
		f.liked = append(f.liked, mkTrack(i, "l"))
	}
	f.liked[3].Name = "Zeta Unique Tune"
	for i := 0; i < 130; i++ {
		f.playlist = append(f.playlist, mkTrack(i, "p"))
	}
	return f
}

func (f *fakeLib) hit(name string) {
	f.mu.Lock()
	f.calls[name]++
	f.mu.Unlock()
}

func (f *fakeLib) count(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[name]
}

func page[T any](all []T, offset, limit, forced, drop int) spotify.Page[T] {
	if forced > 0 {
		limit = forced
	}
	end := min(offset+limit, len(all))
	var items []T
	for i := offset; i < end; i++ {
		if drop > 0 && i%drop == drop-1 {
			continue
		}
		items = append(items, all[i])
	}
	return spotify.Page[T]{Items: items, Total: len(all), Offset: offset, Limit: limit, HasNext: end < len(all)}
}

func (f *fakeLib) Me(context.Context) (spotify.User, error) {
	return spotify.User{ID: "me", DisplayName: "Laki"}, nil
}
func (f *fakeLib) MyPlaylists(_ context.Context, offset, limit int) (spotify.Page[spotify.Playlist], error) {
	var all []spotify.Playlist
	for i := 0; i < 25; i++ {
		all = append(all, spotify.Playlist{ID: fmt.Sprintf("pl%d", i), URI: fmt.Sprintf("spotify:playlist:pl%d", i),
			Name: fmt.Sprintf("Playlist %d", i), Owner: spotify.User{ID: "me", DisplayName: "Laki"}, TrackCount: i * 3,
			Collaborative: i%5 == 0, Public: i%2 == 0})
	}
	return page(all, offset, limit, f.pageLimit, 0), nil
}
func (f *fakeLib) Playlist(_ context.Context, id string) (spotify.Playlist, error) {
	return spotify.Playlist{ID: id, URI: "spotify:playlist:" + id, Name: "Road Trip",
		Description: "Songs for <b>driving</b> &amp; more", Owner: spotify.User{ID: "u", DisplayName: "Someone"},
		TrackCount: len(f.playlist)}, nil
}
func (f *fakeLib) PlaylistTracks(_ context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error) {
	f.hit("PlaylistTracks")
	return page(f.playlist, offset, limit, f.pageLimit, f.dropEvery), nil
}
func (f *fakeLib) SavedTracks(_ context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
	f.hit("SavedTracks")
	return page(f.liked, offset, limit, f.pageLimit, 0), nil
}
func (f *fakeLib) SavedAlbums(_ context.Context, offset, limit int) (spotify.Page[spotify.Album], error) {
	var all []spotify.Album
	for i := 0; i < 15; i++ {
		all = append(all, spotify.Album{ID: fmt.Sprintf("al%d", i), URI: fmt.Sprintf("spotify:album:al%d", i),
			Name: fmt.Sprintf("Saved Album %d", i), AlbumType: "album", ReleaseDate: "2019-01-01", TotalTracks: 10,
			Artists: []spotify.Artist{{ID: "a1", Name: "Band"}}})
	}
	return page(all, offset, limit, f.pageLimit, 0), nil
}
func (f *fakeLib) FollowedArtists(_ context.Context, after string, limit int) (spotify.CursorPage[spotify.Artist], error) {
	start := 0
	if after != "" {
		fmt.Sscanf(after, "c%d", &start)
	}
	var out spotify.CursorPage[spotify.Artist]
	for i := start; i < min(start+limit, 30); i++ {
		out.Items = append(out.Items, spotify.Artist{ID: fmt.Sprintf("ar%d", i), URI: fmt.Sprintf("spotify:artist:ar%d", i),
			Name: fmt.Sprintf("Followed %d", i), Genres: []string{"rock", "indie"}})
	}
	if start+limit < 30 {
		out.After = fmt.Sprintf("c%d", start+limit)
	}
	out.Total = 30
	return out, nil
}
func (f *fakeLib) RecentlyPlayed(context.Context, int) ([]spotify.Track, error) {
	var out []spotify.Track
	for i := 0; i < 20; i++ {
		out = append(out, mkTrack(i%12, "r"))
	}
	return out, nil
}
func (f *fakeLib) TopTracks(context.Context, spotify.TimeRange, int) ([]spotify.Track, error) {
	if f.failTop {
		return nil, errors.New("forbidden")
	}
	return []spotify.Track{mkTrack(1, "t"), mkTrack(2, "t")}, nil
}
func (f *fakeLib) TopArtists(context.Context, spotify.TimeRange, int) ([]spotify.Artist, error) {
	if f.failTop {
		return nil, errors.New("forbidden")
	}
	return []spotify.Artist{{ID: "x1", URI: "spotify:artist:x1", Name: "Top One"}, {ID: "x2", URI: "spotify:artist:x2", Name: "Top Two"}}, nil
}
func (f *fakeLib) Search(_ context.Context, q string, limit int) (spotify.SearchResults, error) {
	f.mu.Lock()
	f.searchHits++
	f.mu.Unlock()
	var r spotify.SearchResults
	for i := 0; i < min(limit, 10); i++ {
		t := mkTrack(i, "s")
		t.Name = q + fmt.Sprintf(" result %d", i)
		r.Tracks.Items = append(r.Tracks.Items, t)
	}
	r.Artists.Items = []spotify.Artist{{ID: "sa", URI: "spotify:artist:sa", Name: q}}
	r.Albums.Items = []spotify.Album{{ID: "sal", URI: "spotify:album:sal", Name: "An Album", AlbumType: "single"}}
	r.Playlists.Items = []spotify.Playlist{{ID: "spl", URI: "spotify:playlist:spl", Name: "A Playlist"}}
	return r, nil
}
func (f *fakeLib) Album(_ context.Context, id string) (spotify.Album, error) {
	a := spotify.Album{ID: id, URI: "spotify:album:" + id, Name: "Double Album", AlbumType: "album",
		ReleaseDate: "2001-05-05", TotalTracks: 30, Label: "Label Co",
		Artists: []spotify.Artist{{ID: "ab", URI: "spotify:artist:ab", Name: "The Band"}}}
	var all []spotify.Track
	for i := 0; i < 30; i++ {
		t := mkTrack(i, "a")
		t.Album = spotify.Album{}
		all = append(all, t)
	}
	a.Tracks = page(all, 0, 20, 0, 0)
	return a, nil
}
func (f *fakeLib) AlbumTracks(_ context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error) {
	f.hit("AlbumTracks")
	var all []spotify.Track
	for i := 0; i < 30; i++ {
		t := mkTrack(i, "a")
		t.Album = spotify.Album{}
		all = append(all, t)
	}
	return page(all, offset, limit, 0, 0), nil
}
func (f *fakeLib) Artist(_ context.Context, id string) (spotify.Artist, error) {
	return spotify.Artist{ID: id, URI: "spotify:artist:" + id, Name: "Famous Artist", Genres: []string{"pop"}}, nil
}
func (f *fakeLib) ArtistTopTracks(context.Context, string) ([]spotify.Track, error) {
	var out []spotify.Track
	for i := 0; i < 12; i++ {
		out = append(out, mkTrack(i, "x"))
	}
	return out, nil
}
func (f *fakeLib) ArtistAlbums(_ context.Context, id string, offset, limit int) (spotify.Page[spotify.Album], error) {
	var all []spotify.Album
	for i := 0; i < 23; i++ {
		all = append(all, spotify.Album{ID: fmt.Sprintf("d%d", i), URI: fmt.Sprintf("spotify:album:d%d", i),
			Name: fmt.Sprintf("Release %d", i), AlbumType: "single", ReleaseDate: "2020"})
	}
	return page(all, offset, limit, 10, 0), nil
}
func (f *fakeLib) SaveTracks(context.Context, ...string) error   { return nil }
func (f *fakeLib) RemoveTracks(context.Context, ...string) error { return nil }
func (f *fakeLib) ContainsTracks(_ context.Context, ids ...string) ([]bool, error) {
	out := make([]bool, len(ids))
	for i := range ids {
		out[i] = i%2 == 0
	}
	return out, nil
}
func (f *fakeLib) SaveAlbum(context.Context, string) error        { return nil }
func (f *fakeLib) RemoveAlbum(context.Context, string) error      { return nil }
func (f *fakeLib) FollowArtist(context.Context, string) error     { return nil }
func (f *fakeLib) UnfollowArtist(context.Context, string) error   { return nil }
func (f *fakeLib) FollowPlaylist(context.Context, string) error   { return nil }
func (f *fakeLib) UnfollowPlaylist(context.Context, string) error { return nil }
func (f *fakeLib) Radio(_ context.Context, seed spotify.Track, limit int) ([]spotify.Track, error) {
	out := []spotify.Track{seed}
	for i := 0; i < 12 && len(out) < limit; i++ {
		out = append(out, mkTrack(i, "radio"))
	}
	return out, nil
}
func (f *fakeLib) User(_ context.Context, id string) (spotify.User, error) {
	return spotify.User{}, &spotify.APIError{Status: 404, Message: "gone"}
}
func (f *fakeLib) UserPlaylists(context.Context, string, int, int) (spotify.Page[spotify.Playlist], error) {
	return spotify.Page[spotify.Playlist]{}, &spotify.APIError{Status: 403, Message: "Personal tier"}
}
func (f *fakeLib) RemoveFromPlaylist(context.Context, string, string, ...string) (string, error) {
	return "snap-2", nil
}
func (f *fakeLib) AddToPlaylist(context.Context, string, ...string) error {
	return nil
}
func (f *fakeLib) CreatePlaylist(context.Context, string, string, bool) (spotify.Playlist, error) {
	return spotify.Playlist{}, nil
}
func (f *fakeLib) Image(context.Context, string) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 4, 4)), nil
}

// harness ----------------------------------------------------------------------

func newCommon(lib *fakeLib, zeroStyles bool) *common.Common {
	c := &common.Common{
		Icons: icons.Unicode(),
		Keys:  keys.Default(),
		Liked: common.NewLikedCache(),
	}
	if zeroStyles {
		c.Styles = &theme.Styles{}
	} else {
		c.Styles = theme.NewStyles(theme.Get(theme.Default))
	}
	if lib != nil {
		c.Library = lib
	}
	return c
}

const msgPkg = "github.com/anlakii/spotui/internal/ui/msg"

// run executes cmd (recursively through batches) and returns the produced
// messages. Ticks longer than limit are skipped.
func run(cmd tea.Cmd, limit time.Duration) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var m tea.Msg
	select {
	case m = <-ch:
	case <-time.After(limit):
		return nil
	}
	switch v := m.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range v {
			out = append(out, run(c, limit)...)
		}
		return out
	}
	return []tea.Msg{m}
}

// drive feeds cmd's results back into the page until quiescent; it
// returns the app-level (msg package) messages emitted.
func drive(t *testing.T, p common.Page, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	var app []tea.Msg
	queue := run(cmd, 400*time.Millisecond)
	for i := 0; len(queue) > 0 && i < 500; i++ {
		m := queue[0]
		queue = queue[1:]
		if reflect.TypeOf(m).PkgPath() == msgPkg {
			app = append(app, m)
			continue
		}
		var c tea.Cmd
		p, c = p.Update(m)
		queue = append(queue, run(c, 400*time.Millisecond)...)
	}
	return app
}

func send(t *testing.T, p common.Page, m tea.Msg) []tea.Msg {
	t.Helper()
	_, cmd := p.Update(m)
	return drive(t, p, cmd)
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeText(t *testing.T, p common.Page, s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, send(t, p, keyMsg(string(r)))...)
	}
	return out
}

func checkSize(t *testing.T, name string, view string, w, h int) {
	t.Helper()
	if w <= 0 || h <= 0 {
		return
	}
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		t.Errorf("%s %dx%d: got %d lines", name, w, h, len(lines))
	}
	for i, l := range lines {
		if lw := vkit.Width(l); lw > w {
			t.Errorf("%s %dx%d: line %d is %d wide: %q", name, w, h, i, lw, l)
		}
	}
}

func findMsg[T any](ms []tea.Msg) (T, bool) {
	for _, m := range ms {
		if v, ok := m.(T); ok {
			return v, true
		}
	}
	var z T
	return z, false
}
