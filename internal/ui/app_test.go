package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

func assertSize(t *testing.T, view string, w, h int, label string) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		t.Fatalf("%s: got %d lines, want %d", label, len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Fatalf("%s: line %d width %d, want %d: %q", label, i, got, w, ansi.Strip(l))
		}
	}
}

func testLibrary() *fakeLibrary {
	return &fakeLibrary{playlists: []spotify.Playlist{
		{ID: "p1", URI: "spotify:playlist:p1", Name: "Mine", Owner: spotify.User{ID: "me"}},
		{ID: "p2", URI: "spotify:playlist:p2", Name: "Someone else's", Owner: spotify.User{ID: "other"}},
		{ID: "p3", URI: "spotify:playlist:p3", Name: "Collab", Owner: spotify.User{ID: "other"}, Collaborative: true},
	}}
}

func TestViewDimensions(t *testing.T) {
	sizes := [][2]int{{120, 40}, {80, 24}, {79, 24}, {60, 20}, {40, 12}, {39, 11}, {10, 3}, {200, 60}, {100, 15}, {45, 13}}
	m, _ := newTestModel(t, 100, 30, testLibrary())
	send(t, m, msg.PlayerEventMsg{Event: soloist.PlaybackStateEvent{PlaybackState: playingState()}})
	for _, sz := range sizes {
		send(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertSize(t, m.View(), sz[0], sz[1], "plain")
	}
	// with overlays and a pushed page
	send(t, m, msg.NavigateMsg{Route: msg.Route{Page: msg.PageAlbum, ID: "x", Name: "A very long album name that will not fit anywhere at all"}})
	send(t, m, msg.ToastMsg{Level: msg.ToastSuccess, Text: "hello"})
	for _, open := range []tea.Msg{keyRunes("?"), keyRunes(":"), msg.AddToPlaylistMsg{Tracks: []spotify.Track{{URI: "spotify:track:1"}}}} {
		send(t, m, keyEsc) // close previous overlay
		send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
		send(t, m, open)
		if m.overlay == nil {
			t.Fatalf("overlay not open after %v", open)
		}
		for _, sz := range sizes {
			send(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			assertSize(t, m.View(), sz[0], sz[1], "overlay")
		}
	}
	send(t, m, keyEsc)
	send(t, m, msg.NavigateMsg{Route: msg.Route{Page: msg.PageDevice}})
	for _, sz := range sizes {
		send(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertSize(t, m.View(), sz[0], sz[1], "device")
	}
}

func TestTooSmall(t *testing.T) {
	m, _ := newTestModel(t, 30, 10, nil)
	if !strings.Contains(ansi.Strip(m.View()), "Terminal too small") {
		t.Fatalf("expected too-small message")
	}
}

func TestPlayPause(t *testing.T) {
	m, p := newTestModel(t, 100, 30, nil)
	send(t, m, msg.PlayerEventMsg{Event: soloist.PlaybackStateEvent{PlaybackState: playingState()}})
	send(t, m, keySpace)
	if !waitFor(func() bool { return p.has("Pause") }) {
		t.Fatalf("space while playing should Pause; calls=%v", p.Calls())
	}
	if m.c.State.Playing() {
		t.Fatalf("optimistic pause not applied")
	}
	send(t, m, keySpace)
	if !waitFor(func() bool { return p.has("Play") }) {
		t.Fatalf("space while paused should Play; calls=%v", p.Calls())
	}
	if !m.c.State.Playing() {
		t.Fatalf("optimistic play not applied")
	}
}

func TestVolumeClamp(t *testing.T) {
	m, p := newTestModel(t, 100, 30, nil)
	m.c.State.Volume = 98
	send(t, m, keyRunes("+"))
	if m.c.State.Volume != 100 || !p.has("SetVolume(100)") {
		t.Fatalf("volume up should clamp to 100: vol=%d calls=%v", m.c.State.Volume, p.Calls())
	}
	m.c.State.Volume = 3
	send(t, m, keyRunes("-"))
	if m.c.State.Volume != 0 || !p.has("SetVolume(0)") {
		t.Fatalf("volume down should clamp to 0: vol=%d calls=%v", m.c.State.Volume, p.Calls())
	}
	// mute restores the previous volume
	m.c.State.Volume = 40
	send(t, m, keyRunes("m"))
	if m.c.State.Volume != 0 {
		t.Fatalf("mute: vol=%d", m.c.State.Volume)
	}
	send(t, m, keyRunes("m"))
	if m.c.State.Volume != 40 || !p.has("SetVolume(40)") {
		t.Fatalf("unmute should restore 40: vol=%d calls=%v", m.c.State.Volume, p.Calls())
	}
}

func TestSeekClamp(t *testing.T) {
	m, p := newTestModel(t, 100, 30, nil)
	st := playingState()
	st.Status = soloist.StatusPaused
	st.Position = soloist.Position{PositionMS: 2000}
	send(t, m, msg.PlayerEventMsg{Event: soloist.PlaybackStateEvent{PlaybackState: st}})
	send(t, m, keyRunes(","))
	if !p.has("Seek(0)") {
		t.Fatalf("seek back should clamp to 0: %v", p.Calls())
	}
	m.c.State.Position = soloist.Position{PositionMS: 198000}
	send(t, m, keyRunes("."))
	if !p.has("Seek(200000)") {
		t.Fatalf("seek fwd should clamp to duration: %v", p.Calls())
	}
}

func TestRepeatAndShuffle(t *testing.T) {
	m, p := newTestModel(t, 100, 30, nil)
	want := []soloist.RepeatMode{soloist.RepeatContext, soloist.RepeatTrack, soloist.RepeatOff}
	for _, w := range want {
		send(t, m, keyRunes("r"))
		if m.c.State.Options.Repeat != w {
			t.Fatalf("repeat = %q, want %q", m.c.State.Options.Repeat, w)
		}
		if !p.has("SetRepeat(" + string(w) + ")") {
			t.Fatalf("missing SetRepeat(%s): %v", w, p.Calls())
		}
	}
	send(t, m, keyRunes("s"))
	if !m.c.State.Options.Shuffle || !p.has("SetShuffle(true)") {
		t.Fatalf("shuffle toggle failed: %v", p.Calls())
	}
}

func TestNextPrevAndCapturing(t *testing.T) {
	m, p := newTestModel(t, 100, 30, nil)
	send(t, m, keyRunes("n"), keyRunes("p"))
	if !p.has("Next") || !p.has("Prev") {
		t.Fatalf("next/prev: %v", p.Calls())
	}
	// a capturing page gets single keys instead of global bindings
	cp := &testPage{capturing: true}
	m.stack = append(m.stack, &navEntry{id: 999, route: msg.Route{Page: msg.PageAlbum}, page: cp})
	before := len(p.Calls())
	send(t, m, keySpace, keyRunes("q"))
	if len(p.Calls()) != before {
		t.Fatalf("global keys fired while capturing: %v", p.Calls())
	}
	if len(cp.keys) != 2 {
		t.Fatalf("capturing page got %d keys, want 2", len(cp.keys))
	}
}

func TestThemeCycle(t *testing.T) {
	m, _ := newTestModel(t, 100, 30, nil)
	var saved []string
	m.opts.SaveTheme = func(n string) error { saved = append(saved, n); return nil }
	stylesPtr := m.c.Styles
	names := theme.Names()
	start := m.themeName
	for i := 0; i < len(names); i++ {
		send(t, m, keyRunes("T"))
	}
	if m.themeName != start {
		t.Fatalf("cycling %d themes should return to %q, got %q", len(names), start, m.themeName)
	}
	if len(saved) != len(names) {
		t.Fatalf("SaveTheme called %d times, want %d", len(saved), len(names))
	}
	if m.c.Styles != stylesPtr {
		t.Fatalf("styles must be rebuilt in place")
	}
	if len(names) > 1 && saved[0] != names[1%len(names)] && start == names[0] {
		t.Fatalf("first theme switch went to %q", saved[0])
	}
}

func TestRouting(t *testing.T) {
	m, _ := newTestModel(t, 100, 30, nil)
	if m.active().route.Page != msg.PageHome {
		t.Fatalf("start page = %v", m.active().route.Page)
	}
	home := m.active().page
	send(t, m, msg.NavigateMsg{Route: msg.Route{Page: msg.PageAlbum, ID: "a1", Name: "Album"}})
	send(t, m, msg.NavigateMsg{Route: msg.Route{Page: msg.PageArtist, ID: "ar1", Name: "Artist"}})
	if len(m.stack) != 3 {
		t.Fatalf("stack depth = %d, want 3", len(m.stack))
	}
	send(t, m, msg.BackMsg{})
	if len(m.stack) != 2 || m.active().route.Page != msg.PageAlbum {
		t.Fatalf("back should pop to album: depth=%d", len(m.stack))
	}
	send(t, m, keyEsc)
	if len(m.stack) != 1 || m.active().page != home {
		t.Fatalf("esc should pop to home")
	}
	// top-level switch resets and caches
	send(t, m, keyRunes("Q"))
	if m.active().route.Page != msg.PageQueue || len(m.stack) != 1 {
		t.Fatalf("Q should open queue")
	}
	send(t, m, keyRunes("1"))
	if m.active().page != home {
		t.Fatalf("home page should be cached")
	}
	send(t, m, keyRunes("5"))
	if m.active().route.Page != msg.PageLiked {
		t.Fatalf("jump 5 should open Liked Songs, got %v", m.active().route.Page)
	}
	send(t, m, keyRunes("D"))
	if _, ok := m.active().page.(*devicePage); !ok {
		t.Fatalf("D should open device page")
	}
	// go to playing context
	send(t, m, msg.PlayerEventMsg{Event: soloist.PlaybackStateEvent{PlaybackState: playingState()}})
	send(t, m, keyRunes("c"))
	if r := m.active().route; r.Page != msg.PageAlbum || r.ID != "al1" {
		t.Fatalf("c should open playing album, got %+v", r)
	}
}

func TestFocusAndSidebar(t *testing.T) {
	m, _ := newTestModel(t, 120, 40, testLibrary())
	send(t, m, keyTab)
	if m.focus != focusSidebar {
		t.Fatalf("tab should focus sidebar")
	}
	// move to the second entry (Search) and open it
	send(t, m, keyRunes("1"))
	send(t, m, keyTab)
	if m.focus != focusSidebar {
		t.Fatalf("expected sidebar focus")
	}
	send(t, m, keyDown, keyEnter)
	if m.active().route.Page != msg.PageSearch || m.focus != focusMain {
		t.Fatalf("sidebar enter should open Search and focus main, got %v", m.active().route.Page)
	}
	if len(m.playlists) != 3 {
		t.Fatalf("playlists not loaded: %d", len(m.playlists))
	}
	// narrow terminal hides the sidebar
	send(t, m, tea.WindowSizeMsg{Width: 70, Height: 30})
	send(t, m, keyTab)
	if m.focus != focusMain {
		t.Fatalf("sidebar hidden: focus must stay on main")
	}
}

func TestSidebarMouse(t *testing.T) {
	m, _ := newTestModel(t, 120, 40, testLibrary())
	rows := m.sidebar.rows(m)
	target := -1
	for i, r := range rows {
		if r.kind == sbEntry && r.route.Page == msg.PageAlbums {
			target = i
		}
	}
	st := m.c.Styles.Panel
	y := m.layout.sidebar.y + st.GetBorderTopSize() + st.GetMarginTop() + st.GetPaddingTop() + logoHeight + target - m.sidebar.offset
	send(t, m, tea.MouseMsg{X: 3, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.active().route.Page != msg.PageAlbums {
		t.Fatalf("click should open Albums, got %v", m.active().route.Page)
	}
}

func TestPalette(t *testing.T) {
	m, _ := newTestModel(t, 100, 30, testLibrary())
	send(t, m, keyRunes(":"))
	pal, ok := m.overlay.(*palette)
	if !ok {
		t.Fatalf("palette not open")
	}
	total := pal.list.len()
	typeText(t, m, "Go to Queue")
	if pal.list.len() >= total || pal.list.len() == 0 {
		t.Fatalf("filter did not narrow: %d of %d", pal.list.len(), total)
	}
	idx, _ := pal.list.selected()
	if pal.items[idx].title != "Go to Queue" {
		t.Fatalf("top match = %q", pal.items[idx].title)
	}
	send(t, m, keyEnter)
	if m.overlay != nil {
		t.Fatalf("palette should close on enter")
	}
	if m.active().route.Page != msg.PageQueue {
		t.Fatalf("palette should navigate to queue")
	}
	// playlists appear as commands
	send(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})
	typeText(t, m, "Playlist: Collab")
	pal = m.overlay.(*palette)
	idx, _ = pal.list.selected()
	if pal.items[idx].title != "Playlist: Collab" {
		t.Fatalf("top match = %q", pal.items[idx].title)
	}
	send(t, m, keyEnter)
	if r := m.active().route; r.Page != msg.PagePlaylist || r.ID != "p3" {
		t.Fatalf("expected playlist p3, got %+v", r)
	}
	// esc closes
	send(t, m, keyRunes(":"), keyEsc)
	if m.overlay != nil {
		t.Fatalf("esc should close palette")
	}
}

func TestPicker(t *testing.T) {
	lib := testLibrary()
	m, _ := newTestModel(t, 100, 30, lib)
	tr := spotify.Track{ID: "t9", URI: "spotify:track:t9", Name: "Tune"}
	send(t, m, msg.AddToPlaylistMsg{Tracks: []spotify.Track{tr}})
	pk, ok := m.overlay.(*picker)
	if !ok {
		t.Fatalf("picker not open")
	}
	// new + Mine + Collab (not someone else's)
	if len(pk.items) != 3 {
		t.Fatalf("picker items = %d (%v), want 3", len(pk.items), pk.titles)
	}
	typeText(t, m, "Mine")
	send(t, m, keyEnter)
	if m.overlay != nil {
		t.Fatalf("picker should close after adding")
	}
	if !waitFor(func() bool { return lib.has("AddToPlaylist(p1,spotify:track:t9)") }) {
		t.Fatalf("AddToPlaylist not called: %v", lib.calls)
	}
	// new playlist flow
	send(t, m, msg.AddToPlaylistMsg{Tracks: []spotify.Track{tr}})
	send(t, m, keyEnter) // "＋ New playlist…" is first
	pk = m.overlay.(*picker)
	if !pk.naming {
		t.Fatalf("expected naming mode")
	}
	typeText(t, m, "Fresh")
	send(t, m, keyEnter)
	if !lib.has("CreatePlaylist(Fresh)") || !lib.has("AddToPlaylist(new1,spotify:track:t9)") {
		t.Fatalf("create flow: %v", lib.calls)
	}
}

func TestEvents(t *testing.T) {
	p := newFakePlayer()
	st := playingState()
	p.ev <- soloist.ConnectionEvent{State: soloist.ConnConnected}
	p.ev <- soloist.PlaybackStateEvent{PlaybackState: st}
	m := newModel(Options{Player: p})
	send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(t, m, execCmd(m.Init())...)
	if m.c.Conn != soloist.ConnConnected {
		t.Fatalf("conn = %v", m.c.Conn)
	}
	if m.c.State.Item.URI != "spotify:track:t1" || !m.c.State.Playing() {
		t.Fatalf("state not applied: %+v", m.c.State.Item)
	}
	send(t, m,
		msg.PlayerEventMsg{Event: soloist.VolumeChangedEvent{Volume: 77}},
		msg.PlayerEventMsg{Event: soloist.QueueChangedEvent{Queue: soloist.Queue{Upcoming: []soloist.QueueEntry{{UID: "1"}, {UID: "2"}}}}},
		msg.PlayerEventMsg{Event: soloist.AuthStateEvent{AuthState: soloist.AuthState{LoggedIn: true, DeviceName: "dev"}}},
		msg.PlayerEventMsg{Event: soloist.DaemonLogEvent{Line: "hello", Stderr: true}},
		msg.PlayerEventMsg{Event: soloist.PlaybackChangedEvent{Status: soloist.StatusPaused}},
	)
	if m.c.State.Volume != 77 || len(m.c.Queue.Upcoming) != 2 || !m.c.Auth.LoggedIn || m.c.Auth.DeviceName != "dev" {
		t.Fatalf("events not folded: vol=%d q=%d auth=%+v", m.c.State.Volume, len(m.c.Queue.Upcoming), m.c.Auth)
	}
	if m.logs.len() != 1 {
		t.Fatalf("log ring = %d", m.logs.len())
	}
	if m.needsTick() {
		t.Fatalf("paused + connected should not tick")
	}
	send(t, m, msg.PlayerEventMsg{Event: soloist.DaemonExitEvent{Code: 2}})
	if !strings.Contains(m.statusText, "code 2") {
		t.Fatalf("status = %q", m.statusText)
	}
	if !strings.Contains(ansi.Strip(m.View()), "Queue (2)") {
		t.Fatalf("sidebar should show queue count")
	}
}

func TestLikeCurrent(t *testing.T) {
	lib := testLibrary()
	m, _ := newTestModel(t, 100, 30, lib)
	send(t, m, msg.PlayerEventMsg{Event: soloist.PlaybackStateEvent{PlaybackState: playingState()}})
	send(t, m, tea.KeyMsg{Type: tea.KeyCtrlL})
	if liked, _ := m.c.Liked.Get("t1"); !liked || !lib.has("SaveTracks(t1)") {
		t.Fatalf("like current failed: %v", lib.calls)
	}
	send(t, m, msg.ToggleLikeMsg{Track: spotify.Track{ID: "t1"}})
	if liked, _ := m.c.Liked.Get("t1"); liked || !lib.has("RemoveTracks(t1)") {
		t.Fatalf("unlike failed: %v", lib.calls)
	}
}

func TestAppMessages(t *testing.T) {
	m, p := newTestModel(t, 100, 30, testLibrary())
	send(t, m,
		msg.PlayTrackMsg{Track: spotify.Track{URI: "spotify:track:x"}, ContextURI: "spotify:album:y", TrackURIs: []string{"a", "b"}},
		msg.PlayURIMsg{URI: "spotify:playlist:z"},
		msg.QueueTrackMsg{Tracks: []spotify.Track{{URI: "u1"}, {URI: "u2"}}},
	)
	for _, c := range []string{"PlayInContext(spotify:album:y,spotify:track:x,2)", "PlayURI(spotify:playlist:z)", "AddToQueue(u1)", "AddToQueue(u2)"} {
		if !p.has(c) {
			t.Fatalf("missing %s: %v", c, p.Calls())
		}
	}
}

// testPage records keys and returns a private async message.
type testPage struct {
	capturing bool
	keys      []tea.KeyMsg
	got       []tea.Msg
}

type privateMsg struct{ n int }

func (p *testPage) Init() tea.Cmd { return func() tea.Msg { return privateMsg{1} } }
func (p *testPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	switch t := m.(type) {
	case tea.KeyMsg:
		p.keys = append(p.keys, t)
	case privateMsg:
		p.got = append(p.got, t)
	}
	return p, nil
}
func (p *testPage) View() string     { return "test" }
func (p *testPage) SetSize(int, int) {}
func (p *testPage) Title() string    { return "Test" }
func (p *testPage) Capturing() bool  { return p.capturing }
func (p *testPage) Focus()           {}
func (p *testPage) Blur()            {}

func TestRoutedMessages(t *testing.T) {
	m, _ := newTestModel(t, 100, 30, nil)
	tp := &testPage{}
	e := &navEntry{id: 500, route: msg.Route{Page: msg.PageAlbum, ID: "t"}, page: tp}
	m.stack = append(m.stack, e)
	cmd := routeCmd(e.id, tp.Init())
	// navigate away before the result arrives
	send(t, m, keyRunes("Q"))
	m.stack = append(m.stack, e) // keep it live (e.g. cached) but inactive
	m.stack[0], m.stack[1] = m.stack[1], m.stack[0]
	send(t, m, execCmd(cmd)...)
	if len(tp.got) != 1 {
		t.Fatalf("private message should be routed to its page, got %d", len(tp.got))
	}
}

func TestMergedRunesAreSplit(t *testing.T) {
	m, p := newTestModel(t, 120, 40, nil)
	send(t, m, keyRunes("nn"))
	n := 0
	for _, c := range p.Calls() {
		if c == "Next" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want 2 Next calls from merged \"nn\", got %d (%v)", n, p.Calls())
	}
}

func TestRemoveFromPlaylist(t *testing.T) {
	lib := testLibrary()
	m, _ := newTestModel(t, 100, 30, lib)
	tr := spotify.Track{ID: "t9", URI: "spotify:track:t9", Name: "Tune"}
	mine := spotify.Playlist{ID: "p1", Name: "Mine", SnapshotID: "snap-1", Owner: spotify.User{ID: "me"}}

	// cancel
	send(t, m, msg.RemoveFromPlaylistMsg{Playlist: mine, Tracks: []spotify.Track{tr}})
	if _, ok := m.overlay.(*confirmOverlay); !ok {
		t.Fatalf("confirm dialog not open: %T", m.overlay)
	}
	if v := m.View(); !strings.Contains(v, "Remove “Tune” from “Mine”?") {
		t.Fatalf("confirm text missing:\n%s", v)
	}
	send(t, m, keyRunes("n"))
	if m.overlay != nil || lib.has("RemoveFromPlaylist(p1,snap-1,spotify:track:t9)") {
		t.Fatalf("cancel should close without removing: %v", lib.calls)
	}

	// confirm
	send(t, m, msg.RemoveFromPlaylistMsg{Playlist: mine, Tracks: []spotify.Track{tr}})
	send(t, m, keyRunes("y"))
	if m.overlay != nil {
		t.Fatal("dialog should close after confirming")
	}
	if !waitFor(func() bool { return lib.has("RemoveFromPlaylist(p1,snap-1,spotify:track:t9)") }) {
		t.Fatalf("RemoveFromPlaylist not called: %v", lib.calls)
	}

	// someone else's playlist: refused without asking
	theirs := spotify.Playlist{ID: "p2", Name: "Theirs", Owner: spotify.User{ID: "other"}}
	send(t, m, msg.RemoveFromPlaylistMsg{Playlist: theirs, Tracks: []spotify.Track{tr}})
	if m.overlay != nil {
		t.Fatal("should not offer to edit someone else's playlist")
	}
}

// songPage is a page with a selected song on a playlist.
type songPage struct {
	testPage
	t  spotify.Track
	pl spotify.Playlist
}

func (p *songPage) SelectedTrack() (spotify.Track, bool)   { return p.t, true }
func (p *songPage) OpenPlaylist() (spotify.Playlist, bool) { return p.pl, true }
func (p *songPage) Update(tea.Msg) (common.Page, tea.Cmd)  { return p, nil }

func TestPaletteSongCommands(t *testing.T) {
	lib := testLibrary()
	m, _ := newTestModel(t, 100, 30, lib)
	sp := &songPage{
		t:  spotify.Track{ID: "t9", URI: "spotify:track:t9", Name: "Tune", Artists: []spotify.Artist{{ID: "a1", Name: "Band"}}},
		pl: spotify.Playlist{ID: "p1", Name: "Mine", Owner: spotify.User{ID: "me", DisplayName: "Tester"}},
	}
	m.stack = append(m.stack, &navEntry{id: 600, route: msg.Route{Page: msg.PagePlaylist, ID: "p1"}, page: sp})

	titles := map[string]bool{}
	for _, it := range m.paletteItems() {
		titles[it.title] = true
	}
	for _, want := range []string{
		"Add “Tune” to playlist…", "Remove “Tune” from this playlist", "Add “Tune” to queue",
		"Start radio from “Tune”", "Go to artist of “Tune”", "Go to Tester's profile", "Go to your profile",
	} {
		if !titles[want] {
			t.Errorf("palette lacks %q", want)
		}
	}

	send(t, m, keyRunes(":"))
	typeText(t, m, "Remove “Tune”")
	send(t, m, keyEnter)
	if _, ok := m.overlay.(*confirmOverlay); !ok {
		t.Fatalf("remove command should ask first, overlay %T", m.overlay)
	}
	send(t, m, keyEsc)

	send(t, m, keyRunes(":"))
	typeText(t, m, "Start radio from “Tune”")
	send(t, m, keyEnter)
	if r := m.active().route; r.Page != msg.PageRadio || r.ID != "t9" || r.Seed == nil {
		t.Fatalf("radio route = %+v", r)
	}
	if !waitFor(func() bool { return lib.has("Radio(t9)") }) {
		t.Fatalf("radio not loaded: %v", lib.calls)
	}
}

func TestProfileKey(t *testing.T) {
	m, _ := newTestModel(t, 100, 30, testLibrary())
	send(t, m, keyRunes("@"))
	if r := m.active().route; r.Page != msg.PageProfile {
		t.Fatalf("@ should open your profile, got %+v", r)
	}
	assertSize(t, m.View(), 100, 30, "profile")
}

func TestLightThemePaintsBackground(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	m, _ := newTestModel(t, 100, 30, nil)
	m.setTheme("github-light") // Base #FFFFFF
	out := m.View()
	lines := strings.Split(out, "\n")
	for i, ln := range lines {
		if !strings.HasPrefix(ln, "\x1b[48;2;255;255;255m") {
			t.Fatalf("line %d of a light theme does not start with its background: %q", i, ln[:min(40, len(ln))])
		}
	}
	m.setTheme("github-dark")
	if strings.Contains(m.View(), "48;2;13;17;23m") {
		t.Fatalf("dark themes must keep the terminal's own background")
	}
}
