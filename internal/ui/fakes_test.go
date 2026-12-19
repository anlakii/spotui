package ui

import (
	"context"
	"fmt"
	"image"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// fakePlayer records calls and exposes an in-memory event channel.
type fakePlayer struct {
	mu    sync.Mutex
	calls []string
	ev    chan soloist.Event
	info  backend.PlayerInfo
}

func newFakePlayer() *fakePlayer {
	return &fakePlayer{ev: make(chan soloist.Event, 16), info: backend.PlayerInfo{
		Backend: "soloist", DeviceName: "spotui-test", WSAddr: "127.0.0.1:1234", Version: "1.0", PID: 42,
	}}
}

func (f *fakePlayer) rec(format string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
	return nil
}

func (f *fakePlayer) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakePlayer) has(call string) bool {
	for _, c := range f.Calls() {
		if c == call {
			return true
		}
	}
	return false
}

func (f *fakePlayer) Events() <-chan soloist.Event              { return f.ev }
func (f *fakePlayer) Play(context.Context) error                { return f.rec("Play") }
func (f *fakePlayer) Pause(context.Context) error               { return f.rec("Pause") }
func (f *fakePlayer) PlayURI(_ context.Context, u string) error { return f.rec("PlayURI(%s)", u) }
func (f *fakePlayer) PlayInContext(_ context.Context, c, t string, uris []string) error {
	return f.rec("PlayInContext(%s,%s,%d)", c, t, len(uris))
}
func (f *fakePlayer) Next(context.Context) error               { return f.rec("Next") }
func (f *fakePlayer) Prev(context.Context) error               { return f.rec("Prev") }
func (f *fakePlayer) Seek(_ context.Context, ms int64) error   { return f.rec("Seek(%d)", ms) }
func (f *fakePlayer) SetVolume(_ context.Context, v int) error { return f.rec("SetVolume(%d)", v) }
func (f *fakePlayer) SetShuffle(_ context.Context, on bool) error {
	return f.rec("SetShuffle(%v)", on)
}
func (f *fakePlayer) SetRepeat(_ context.Context, m soloist.RepeatMode) error {
	return f.rec("SetRepeat(%s)", m)
}
func (f *fakePlayer) AddToQueue(_ context.Context, u string) error { return f.rec("AddToQueue(%s)", u) }
func (f *fakePlayer) Activate(context.Context) error               { return f.rec("Activate") }
func (f *fakePlayer) RefreshState(context.Context) error           { return f.rec("RefreshState") }
func (f *fakePlayer) RefreshQueue(_ context.Context, n int) error {
	return f.rec("RefreshQueue(%d)", n)
}
func (f *fakePlayer) Info() backend.PlayerInfo { return f.info }
func (f *fakePlayer) Close() error             { return nil }

// fakeLibrary implements backend.Library with canned data.
type fakeLibrary struct {
	mu        sync.Mutex
	calls     []string
	playlists []spotify.Playlist
}

func (f *fakeLibrary) rec(format string, a ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
}

func (f *fakeLibrary) has(call string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == call {
			return true
		}
	}
	return false
}

func (f *fakeLibrary) Me(context.Context) (spotify.User, error) {
	return spotify.User{ID: "me", DisplayName: "Tester"}, nil
}
func (f *fakeLibrary) MyPlaylists(_ context.Context, offset, limit int) (spotify.Page[spotify.Playlist], error) {
	end := min(len(f.playlists), offset+limit)
	if offset > end {
		offset = end
	}
	return spotify.Page[spotify.Playlist]{Items: f.playlists[offset:end], Total: len(f.playlists),
		Offset: offset, Limit: limit, HasNext: end < len(f.playlists)}, nil
}
func (f *fakeLibrary) Playlist(context.Context, string) (spotify.Playlist, error) {
	return spotify.Playlist{}, nil
}
func (f *fakeLibrary) PlaylistTracks(context.Context, string, int, int) (spotify.Page[spotify.Track], error) {
	return spotify.Page[spotify.Track]{}, nil
}
func (f *fakeLibrary) SavedTracks(context.Context, int, int) (spotify.Page[spotify.Track], error) {
	return spotify.Page[spotify.Track]{}, nil
}
func (f *fakeLibrary) SavedAlbums(context.Context, int, int) (spotify.Page[spotify.Album], error) {
	return spotify.Page[spotify.Album]{}, nil
}
func (f *fakeLibrary) FollowedArtists(context.Context, string, int) (spotify.CursorPage[spotify.Artist], error) {
	return spotify.CursorPage[spotify.Artist]{}, nil
}
func (f *fakeLibrary) RecentlyPlayed(context.Context, int) ([]spotify.Track, error) { return nil, nil }
func (f *fakeLibrary) TopTracks(context.Context, spotify.TimeRange, int) ([]spotify.Track, error) {
	return nil, nil
}
func (f *fakeLibrary) TopArtists(context.Context, spotify.TimeRange, int) ([]spotify.Artist, error) {
	return nil, nil
}
func (f *fakeLibrary) Search(context.Context, string, int) (spotify.SearchResults, error) {
	return spotify.SearchResults{}, nil
}
func (f *fakeLibrary) Album(context.Context, string) (spotify.Album, error) {
	return spotify.Album{}, nil
}
func (f *fakeLibrary) AlbumTracks(context.Context, string, int, int) (spotify.Page[spotify.Track], error) {
	return spotify.Page[spotify.Track]{}, nil
}
func (f *fakeLibrary) Artist(context.Context, string) (spotify.Artist, error) {
	return spotify.Artist{}, nil
}
func (f *fakeLibrary) ArtistTopTracks(context.Context, string) ([]spotify.Track, error) {
	return nil, nil
}
func (f *fakeLibrary) ArtistAlbums(context.Context, string, int, int) (spotify.Page[spotify.Album], error) {
	return spotify.Page[spotify.Album]{}, nil
}
func (f *fakeLibrary) SaveTracks(_ context.Context, ids ...string) error {
	f.rec("SaveTracks(%s)", strings.Join(ids, ","))
	return nil
}
func (f *fakeLibrary) RemoveTracks(_ context.Context, ids ...string) error {
	f.rec("RemoveTracks(%s)", strings.Join(ids, ","))
	return nil
}
func (f *fakeLibrary) ContainsTracks(_ context.Context, ids ...string) ([]bool, error) {
	return make([]bool, len(ids)), nil
}
func (f *fakeLibrary) SaveAlbum(_ context.Context, id string) error {
	f.rec("SaveAlbum(%s)", id)
	return nil
}
func (f *fakeLibrary) RemoveAlbum(_ context.Context, id string) error {
	f.rec("RemoveAlbum(%s)", id)
	return nil
}
func (f *fakeLibrary) FollowArtist(_ context.Context, id string) error {
	f.rec("FollowArtist(%s)", id)
	return nil
}
func (f *fakeLibrary) UnfollowArtist(_ context.Context, id string) error {
	f.rec("UnfollowArtist(%s)", id)
	return nil
}
func (f *fakeLibrary) FollowPlaylist(_ context.Context, id string) error {
	f.rec("FollowPlaylist(%s)", id)
	return nil
}
func (f *fakeLibrary) UnfollowPlaylist(_ context.Context, id string) error {
	f.rec("UnfollowPlaylist(%s)", id)
	return nil
}
func (f *fakeLibrary) Radio(_ context.Context, seed spotify.Track, _ int) ([]spotify.Track, error) {
	f.rec("Radio(%s)", seed.ID)
	return []spotify.Track{seed}, nil
}
func (f *fakeLibrary) User(_ context.Context, id string) (spotify.User, error) {
	return spotify.User{ID: id, DisplayName: id}, nil
}
func (f *fakeLibrary) UserPlaylists(context.Context, string, int, int) (spotify.Page[spotify.Playlist], error) {
	return spotify.Page[spotify.Playlist]{}, nil
}
func (f *fakeLibrary) RemoveFromPlaylist(_ context.Context, id, snap string, uris ...string) (string, error) {
	f.rec("RemoveFromPlaylist(%s,%s,%s)", id, snap, strings.Join(uris, ","))
	return "snap-2", nil
}
func (f *fakeLibrary) AddToPlaylist(_ context.Context, id string, uris ...string) error {
	f.rec("AddToPlaylist(%s,%s)", id, strings.Join(uris, ","))
	return nil
}
func (f *fakeLibrary) CreatePlaylist(_ context.Context, name, _ string, _ bool) (spotify.Playlist, error) {
	f.rec("CreatePlaylist(%s)", name)
	return spotify.Playlist{ID: "new1", Name: name, Owner: spotify.User{ID: "me"}}, nil
}
func (f *fakeLibrary) Image(context.Context, string) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil
}

var _ backend.Player = (*fakePlayer)(nil)
var _ backend.Library = (*fakeLibrary)(nil)

// ---------------------------------------------------------------------------
// harness

// execCmd runs cmd and returns the messages it produced. Commands that
// block (the event pump, ticks) are abandoned after a short timeout.
func execCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var res tea.Msg
	select {
	case res = <-ch:
	case <-time.After(40 * time.Millisecond):
		return nil
	}
	if res == nil {
		return nil
	}
	if b, ok := res.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, execCmd(c)...)
		}
		return out
	}
	// tea.Sequence's message is an unexported []tea.Cmd
	v := reflect.ValueOf(res)
	if v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)) {
		var out []tea.Msg
		for i := 0; i < v.Len(); i++ {
			c, _ := v.Index(i).Interface().(tea.Cmd)
			out = append(out, execCmd(c)...)
		}
		return out
	}
	return []tea.Msg{res}
}

// send delivers messages to the model and recursively processes the
// resulting commands (bounded).
func send(t *testing.T, m *model, msgs ...tea.Msg) {
	t.Helper()
	queue := append([]tea.Msg(nil), msgs...)
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 500 {
			t.Fatalf("message loop did not settle")
		}
		next := queue[0]
		queue = queue[1:]
		if _, ok := next.(tea.QuitMsg); ok {
			continue
		}
		_, cmd := m.Update(next)
		queue = append(queue, execCmd(cmd)...)
	}
}

func keyRunes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	keySpace = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyTab   = tea.KeyMsg{Type: tea.KeyTab}
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
)

func typeText(t *testing.T, m *model, s string) {
	t.Helper()
	for _, r := range s {
		if r == ' ' {
			send(t, m, keySpace)
		} else {
			send(t, m, keyRunes(string(r)))
		}
	}
}

// newTestModel builds a ready model of size w x h.
func newTestModel(t *testing.T, w, h int, lib backend.Library) (*model, *fakePlayer) {
	t.Helper()
	p := newFakePlayer()
	opts := Options{Player: p, Theme: "spotify", Icons: "unicode", VolumeStep: 5, SeekStep: 5 * time.Second}
	if lib != nil {
		opts.Library = lib
	}
	m := newModel(opts)
	send(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	send(t, m, execCmd(m.Init())...)
	return m, p
}

func playingState() soloist.PlaybackState {
	return soloist.PlaybackState{
		Status: soloist.StatusPlaying,
		Item: soloist.Entity{URI: "spotify:track:t1", EntityType: "track", Decorations: soloist.Decorations{
			Identity: &soloist.Identity{Name: "Song"},
			Playback: &soloist.PlaybackInfo{DurationMS: 200000},
			Creators: []soloist.EntityRef{{Entity: soloist.Entity{URI: "spotify:artist:a1",
				Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: "Band"}}}}},
		}},
		Context:  soloist.Entity{URI: "spotify:album:al1", Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: "Record"}}},
		Position: soloist.Position{PositionMS: 10000, TimestampMS: time.Now().UnixMilli(), Speed: 1},
		Volume:   50,
	}
}

// waitFor polls cond briefly (player calls happen in goroutines that
// execCmd already waited for, but keep this robust).
func waitFor(cond func() bool) bool {
	for i := 0; i < 50; i++ {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}
