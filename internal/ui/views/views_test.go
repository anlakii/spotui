package views

import (
	"strings"
	"testing"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
)

type ctor struct {
	name string
	mk   func(c *common.Common) common.Page
}

var ctors = []ctor{
	{"home", NewHome}, {"search", NewSearch}, {"queue", NewQueue}, {"liked", NewLiked},
	{"recent", NewRecent}, {"top", NewTop}, {"albums", NewAlbums}, {"artists", NewArtists},
	{"playlists", NewPlaylists},
	{"album", func(c *common.Common) common.Page { return NewAlbum(c, "alb1", "Hint") }},
	{"artist", func(c *common.Common) common.Page { return NewArtist(c, "art1", "Hint") }},
	{"playlist", func(c *common.Common) common.Page { return NewPlaylist(c, "pl1", "Hint") }},
}

var sizes = [][2]int{{120, 40}, {80, 24}, {60, 30}, {44, 12}, {30, 8}, {20, 5}, {10, 3}, {1, 1}, {0, 0}}

func TestPagesNeverOverflow(t *testing.T) {
	for _, zero := range []bool{true, false} {
		for _, cover := range []bool{false, true} {
			for _, withLib := range []bool{true, false} {
				for _, ct := range ctors {
					var lib *fakeLib
					if withLib {
						lib = newFakeLib()
					}
					c := newCommon(lib, zero)
					c.CoverArt = cover
					c.State.Item = soloist.Entity{URI: "spotify:track:l002"}
					c.State.Status = soloist.StatusPlaying
					p := ct.mk(c)
					p.SetSize(80, 24)
					p.Focus()
					drive(t, p, p.Init())
					for _, sz := range sizes {
						p.SetSize(sz[0], sz[1])
						checkSize(t, ct.name, p.View(), sz[0], sz[1])
						send(t, p, keyMsg("down"))
						send(t, p, msg.TickMsg{})
						checkSize(t, ct.name+"/down", p.View(), sz[0], sz[1])
					}
					p.SetSize(80, 24)
					p.Blur()
					checkSize(t, ct.name+"/blur", p.View(), 80, 24)
					if p.Title() == "" {
						t.Errorf("%s: empty title", ct.name)
					}
					if !withLib && ct.name != "queue" && !strings.Contains(p.View(), "Not logged in") {
						t.Errorf("%s: expected not-logged-in state", ct.name)
					}
				}
			}
		}
	}
}

func TestLikedEnterPlaysWithContext(t *testing.T) {
	lib := newFakeLib()
	p := NewLiked(newCommon(lib, false))
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	send(t, p, keyMsg("down"))
	out := send(t, p, keyMsg("enter"))
	pm, ok := findMsg[msg.PlayTrackMsg](out)
	if !ok {
		t.Fatalf("no PlayTrackMsg in %#v", out)
	}
	if pm.ContextURI != backend.LikedSongsURI {
		t.Errorf("context = %q", pm.ContextURI)
	}
	if pm.Track.ID != lib.liked[1].ID {
		t.Errorf("played %q, want %q", pm.Track.ID, lib.liked[1].ID)
	}
	if len(pm.TrackURIs) < 50 {
		t.Errorf("TrackURIs has %d entries", len(pm.TrackURIs))
	}
	if !strings.Contains(p.View(), "Liked Songs") {
		t.Error("header missing")
	}
}

func TestAlbumEnterUsesAlbumContextAndDiscs(t *testing.T) {
	lib := newFakeLib()
	p := NewAlbum(newCommon(lib, false), "alb1", "")
	p.SetSize(100, 40)
	drive(t, p, p.Init())
	v := p.View()
	if !strings.Contains(v, "Double Album") {
		t.Errorf("album name missing:\n%s", v)
	}
	out := send(t, p, keyMsg("enter"))
	pm, ok := findMsg[msg.PlayTrackMsg](out)
	if !ok || pm.ContextURI != "spotify:album:alb1" {
		t.Fatalf("bad play msg %#v", out)
	}
	if pm.Track.Album.ID != "alb1" {
		t.Errorf("track album not filled: %#v", pm.Track.Album)
	}
	// page to the end: album has 30 tracks, first page 20
	for i := 0; i < 40; i++ {
		send(t, p, keyMsg("down"))
	}
	ap := p.(*albumPage)
	if n := len(ap.list.Tracks()); n != 30 {
		t.Errorf("album tracks = %d, want 30", n)
	}
	if !strings.Contains(p.View(), "Disc 2") && !strings.Contains(p.View(), "Disc 3") {
		t.Errorf("no disc separator:\n%s", p.View())
	}
	// header focus + save toggle
	send(t, p, keyMsg("g"))
	send(t, p, keyMsg("up"))
	out = send(t, p, keyMsg("L"))
	if sm, ok := findMsg[msg.SaveAlbumMsg](out); !ok || !sm.Save {
		t.Errorf("expected SaveAlbumMsg{Save:true}, got %#v", out)
	}
	out = send(t, p, keyMsg("x"))
	if um, ok := findMsg[msg.PlayURIMsg](out); !ok || um.URI != "spotify:album:alb1" {
		t.Errorf("expected PlayURIMsg for album, got %#v", out)
	}
}

func TestPlaylistPagingAppendsByLimit(t *testing.T) {
	lib := newFakeLib()
	lib.pageLimit = 10 // client clamps
	lib.dropEvery = 7  // pages return fewer items than Limit
	p := NewPlaylist(newCommon(lib, false), "pl1", "Road Trip")
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	pp := p.(*playlistPage)
	first := len(pp.list.Tracks())
	if first == 0 {
		t.Fatal("no tracks loaded")
	}
	for i := 0; i < 300; i++ {
		send(t, p, keyMsg("down"))
	}
	want := 0
	for i := 0; i < len(lib.playlist); i++ {
		if i%7 != 6 {
			want++
		}
	}
	got := len(pp.list.Tracks())
	if got != want {
		t.Errorf("loaded %d tracks, want %d (first page %d)", got, want, first)
	}
	seen := map[string]bool{}
	for _, tr := range pp.list.Tracks() {
		if seen[tr.ID] {
			t.Fatalf("duplicate track %s", tr.ID)
		}
		seen[tr.ID] = true
	}
	out := send(t, p, keyMsg("enter"))
	if pm, ok := findMsg[msg.PlayTrackMsg](out); !ok || pm.ContextURI != "spotify:playlist:pl1" {
		t.Errorf("bad play msg %#v", out)
	}
	if !strings.Contains(p.View(), "driving & more") {
		t.Errorf("description not stripped:\n%s", p.View())
	}
}

func TestFilter(t *testing.T) {
	lib := newFakeLib()
	p := NewLiked(newCommon(lib, false))
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	send(t, p, keyMsg("f"))
	if !p.Capturing() {
		t.Fatal("not capturing after filter key")
	}
	typeText(t, p, "zeta")
	lp := p.(*listPage)
	sel, ok := lp.tracks.Selected()
	if !ok || sel.Name != "Zeta Unique Tune" {
		t.Errorf("selected %q", sel.Name)
	}
	checkSize(t, "filter", p.View(), 100, 30)
	if !strings.Contains(p.View(), "Unique Tune") {
		t.Error("filtered row not shown")
	}
	send(t, p, keyMsg("enter"))
	if p.Capturing() {
		t.Error("still capturing after enter")
	}
	out := send(t, p, keyMsg("enter"))
	if pm, ok := findMsg[msg.PlayTrackMsg](out); !ok || pm.Track.Name != "Zeta Unique Tune" {
		t.Errorf("bad play after filter: %#v", out)
	}
	// esc (Back) clears an applied filter instead of navigating back
	out = send(t, p, keyMsg("esc"))
	if _, ok := findMsg[msg.BackMsg](out); ok {
		t.Error("esc navigated back instead of clearing filter")
	}
	if lp.tracks.Filtered() {
		t.Error("filter not cleared")
	}
	out = send(t, p, keyMsg("esc"))
	if _, ok := findMsg[msg.BackMsg](out); !ok {
		t.Error("expected BackMsg")
	}
}

func TestTrackActions(t *testing.T) {
	lib := newFakeLib()
	p := NewLiked(newCommon(lib, false))
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	if _, ok := findMsg[msg.QueueTrackMsg](send(t, p, keyMsg("a"))); !ok {
		t.Error("queue")
	}
	if _, ok := findMsg[msg.ToggleLikeMsg](send(t, p, keyMsg("L"))); !ok {
		t.Error("like")
	}
	if _, ok := findMsg[msg.AddToPlaylistMsg](send(t, p, keyMsg("P"))); !ok {
		t.Error("add to playlist")
	}
	if n, ok := findMsg[msg.NavigateMsg](send(t, p, keyMsg("o"))); !ok || n.Route.Page != msg.PageAlbum {
		t.Error("go album")
	}
	if n, ok := findMsg[msg.NavigateMsg](send(t, p, keyMsg("i"))); !ok || n.Route.Page != msg.PageArtist {
		t.Error("go artist")
	}
	if c, ok := findMsg[msg.CopyMsg](send(t, p, keyMsg("y"))); !ok || !strings.HasPrefix(c.Text, "https://open.spotify.com/track/") {
		t.Error("copy")
	}
	// liked hearts got fetched
	if _, known := p.(*listPage).c.Liked.Get(lib.liked[0].ID); !known {
		t.Error("liked state not fetched for visible rows")
	}
	// LikedChangedMsg(false) removes the track from Liked Songs
	id := lib.liked[0].ID
	send(t, p, msg.LikedChangedMsg{IDs: []string{id}, Liked: false})
	for _, tr := range p.(*listPage).tracks.Tracks() {
		if tr.ID == id {
			t.Error("unliked track still listed")
		}
	}
}

func TestSearchDebounceAndResults(t *testing.T) {
	lib := newFakeLib()
	p := NewSearch(newCommon(lib, false))
	p.SetSize(100, 40)
	drive(t, p, p.Init())
	if !p.Capturing() {
		t.Fatal("search input should capture on open")
	}
	typeText(t, p, "abba")
	sp := p.(*searchPage)
	if sp.query != "abba" {
		t.Errorf("debounced query = %q", sp.query)
	}
	send(t, p, keyMsg("enter"))
	if p.Capturing() {
		t.Error("still capturing after enter")
	}
	if !strings.Contains(p.View(), "Top result") {
		t.Errorf("no top result:\n%s", p.View())
	}
	// top result is the exact artist; Down goes to the results
	send(t, p, keyMsg("down"))
	out := send(t, p, keyMsg("enter"))
	pm, ok := findMsg[msg.PlayTrackMsg](out)
	if !ok || !strings.HasPrefix(pm.Track.Name, "abba result") {
		t.Fatalf("bad play msg %#v", out)
	}
	send(t, p, keyMsg("]"))
	if sp.tab != 1 {
		t.Errorf("tab = %d", sp.tab)
	}
	out = send(t, p, keyMsg("enter"))
	if n, ok := findMsg[msg.NavigateMsg](out); !ok || n.Route.Page != msg.PageAlbum {
		t.Errorf("album nav: %#v", out)
	}
	send(t, p, keyMsg("/"))
	if !p.Capturing() {
		t.Error("/ should refocus the input")
	}
	// remembered query
	p2 := NewSearch(newCommon(lib, false))
	p2.SetSize(100, 40)
	drive(t, p2, p2.Init())
	if p2.(*searchPage).query != "abba" {
		t.Error("last query not remembered")
	}
	lastSearch = ""
}

func TestQueuePage(t *testing.T) {
	c := newCommon(newFakeLib(), false)
	ent := func(uri, name string) soloist.Entity {
		return soloist.Entity{URI: uri, EntityType: "track", Decorations: soloist.Decorations{
			Identity: &soloist.Identity{Name: name},
			Parent:   &soloist.EntityRef{Entity: soloist.Entity{URI: "spotify:album:q", Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: "Q Album"}}}},
			Creators: []soloist.EntityRef{{Entity: soloist.Entity{URI: "spotify:artist:qa", Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: "Q Artist"}}}}},
			Playback: &soloist.PlaybackInfo{DurationMS: 200000},
		}}
	}
	c.State.Item = ent("spotify:track:now", "Now Song")
	c.State.Context = soloist.Entity{URI: "spotify:playlist:ctx", Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: "Ctx List"}}}
	p := NewQueue(c)
	p.SetSize(100, 30)
	q := soloist.Queue{
		Upcoming: []soloist.QueueEntry{{Source: "queue", Item: ent("spotify:track:q1", "Queued One")},
			{Source: "context", Item: ent("spotify:track:c1", "Context One")}},
		Previous: []soloist.QueueEntry{{Source: "context", Item: ent("spotify:track:p1", "Prev One")}},
	}
	send(t, p, msg.PlayerEventMsg{Event: soloist.QueueChangedEvent{Queue: q}})
	v := p.View()
	for _, s := range []string{"Now playing", "Next in queue", "Next from: Ctx List", "Queued One", "Recently played"} {
		if !strings.Contains(v, s) {
			t.Errorf("queue view missing %q:\n%s", s, v)
		}
	}
	if strings.Contains(v, "Prev One") {
		t.Error("history should be collapsed")
	}
	send(t, p, keyMsg("]"))
	if !strings.Contains(p.View(), "Prev One") {
		t.Error("history not expanded")
	}
	send(t, p, keyMsg("down"))
	out := send(t, p, keyMsg("enter"))
	pm, ok := findMsg[msg.PlayTrackMsg](out)
	if !ok || pm.Track.URI != "spotify:track:q1" || pm.ContextURI != "spotify:playlist:ctx" {
		t.Errorf("bad queue play %#v", out)
	}
	checkSize(t, "queue", p.View(), 100, 30)
}

func TestHomeDashboard(t *testing.T) {
	lib := newFakeLib()
	lib.failTop = true // top artists unavailable: section hidden
	p := NewHome(newCommon(lib, false))
	p.SetSize(110, 45)
	drive(t, p, p.Init())
	v := p.View()
	for _, s := range []string{"Laki", "Quick access", "Liked Songs", "Recently played", "Jump back in"} {
		if !strings.Contains(v, s) {
			t.Errorf("home missing %q:\n%s", s, v)
		}
	}
	if strings.Contains(v, "Your top artists") {
		t.Error("failed section should be hidden")
	}
	out := send(t, p, keyMsg("enter"))
	if n, ok := findMsg[msg.NavigateMsg](out); !ok || n.Route.Page != msg.PageLiked {
		t.Errorf("enter on first card: %#v", out)
	}
	send(t, p, keyMsg("]"))
	out = send(t, p, keyMsg("enter"))
	if _, ok := findMsg[msg.PlayTrackMsg](out); !ok {
		t.Errorf("enter on recent track: %#v", out)
	}
	for i := 0; i < 20; i++ {
		send(t, p, keyMsg("down"))
		checkSize(t, "home", p.View(), 110, 45)
	}
	p.SetSize(60, 15)
	checkSize(t, "home-small", p.View(), 60, 15)
}

func TestTopTabsAndRanges(t *testing.T) {
	p := NewTop(newCommon(newFakeLib(), false))
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	if !strings.Contains(p.View(), "T Song 1") {
		t.Errorf("top tracks missing:\n%s", p.View())
	}
	send(t, p, keyMsg("]"))
	if !strings.Contains(p.View(), "Top One") {
		t.Errorf("top artists missing:\n%s", p.View())
	}
	send(t, p, keyMsg("right"))
	if p.(*topPage).rng != 2 || !strings.Contains(p.View(), "Top One") {
		t.Error("range switch failed")
	}
}

func TestArtistPage(t *testing.T) {
	p := NewArtist(newCommon(newFakeLib(), false), "art1", "")
	p.SetSize(100, 40)
	drive(t, p, p.Init())
	ap := p.(*artistPage)
	if n := len(ap.popular.Tracks()); n != 10 {
		t.Errorf("popular = %d", n)
	}
	out := send(t, p, keyMsg("enter"))
	if pm, ok := findMsg[msg.PlayTrackMsg](out); !ok || pm.ContextURI != "spotify:artist:art1" {
		t.Errorf("bad play %#v", out)
	}
	send(t, p, keyMsg("]"))
	for i := 0; i < 30; i++ {
		send(t, p, keyMsg("down"))
	}
	if n := len(ap.disco.Items()); n != 23 {
		t.Errorf("discography = %d, want 23", n)
	}
	send(t, p, keyMsg("g"))
	send(t, p, keyMsg("up"))
	out = send(t, p, keyMsg("L"))
	if f, ok := findMsg[msg.FollowArtistMsg](out); !ok || !f.Follow {
		t.Errorf("follow: %#v", out)
	}
	if strings.Contains(p.View(), "0 followers") {
		t.Error("zero followers rendered")
	}
}

func TestCollectionsPaging(t *testing.T) {
	lib := newFakeLib()
	p := NewArtists(newCommon(lib, false))
	p.SetSize(80, 24)
	drive(t, p, p.Init())
	for i := 0; i < 40; i++ {
		send(t, p, keyMsg("down"))
	}
	if n := len(p.(*listPage).coll.Items()); n != 30 {
		t.Errorf("followed artists = %d, want 30", n)
	}
	out := send(t, p, keyMsg("enter"))
	if n, ok := findMsg[msg.NavigateMsg](out); !ok || n.Route.Page != msg.PageArtist {
		t.Errorf("artist nav: %#v", out)
	}
	pl := NewPlaylists(newCommon(lib, false))
	pl.SetSize(80, 24)
	drive(t, pl, pl.Init())
	if !strings.Contains(pl.View(), "by you") {
		t.Errorf("owner not shown:\n%s", pl.View())
	}
	out = send(t, pl, keyMsg("x"))
	if u, ok := findMsg[msg.PlayURIMsg](out); !ok || u.URI != "spotify:playlist:pl0" {
		t.Errorf("play playlist: %#v", out)
	}
}

func TestTracklistNarrowColumns(t *testing.T) {
	c := newCommon(newFakeLib(), false)
	l := tracklist.New(c, tracklist.Options{ShowAdded: true})
	l.SetTracks([]spotify.Track{mkTrack(1, "n")}, false, 0)
	for _, w := range []int{140, 90, 70, 50, 30, 12} {
		l.SetSize(w, 10)
		checkSize(t, "tracklist", l.View(), w, 10)
	}
	l.SetSize(140, 10)
	if !strings.Contains(l.View(), "Album") {
		t.Error("wide list should show album column")
	}
	l.SetSize(60, 10)
	if strings.Contains(l.View(), "Album") {
		t.Error("narrow list should drop album column")
	}
}

func TestPlaylistRemoveTrack(t *testing.T) {
	lib := newFakeLib()
	p := NewPlaylist(newCommon(lib, false), "pl1", "Road Trip")
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	pp := p.(*playlistPage)
	send(t, p, keyMsg("down"))
	sel, ok := pp.list.Selected()
	if !ok {
		t.Fatal("no selection")
	}
	before := pp.list.Total()

	rm, ok := findMsg[msg.RemoveFromPlaylistMsg](send(t, p, keyMsg("d")))
	if !ok {
		t.Fatal("d did not emit RemoveFromPlaylistMsg")
	}
	if rm.Playlist.ID != "pl1" || len(rm.Tracks) != 1 || rm.Tracks[0].ID != sel.ID {
		t.Fatalf("unexpected message %+v", rm)
	}

	// another playlist's removal is ignored
	send(t, p, msg.PlaylistTracksRemovedMsg{PlaylistID: "other", IDs: []string{sel.ID}})
	if pp.list.Total() != before {
		t.Fatal("removal for another playlist changed this one")
	}
	send(t, p, msg.PlaylistTracksRemovedMsg{PlaylistID: "pl1", SnapshotID: "snap-9", IDs: []string{sel.ID}})
	if pp.list.Total() != before-1 {
		t.Fatalf("total = %d, want %d", pp.list.Total(), before-1)
	}
	for _, tr := range pp.list.Tracks() {
		if tr.ID == sel.ID {
			t.Fatal("removed track still listed")
		}
	}
	if pp.pl.SnapshotID != "snap-9" {
		t.Fatalf("snapshot not updated: %q", pp.pl.SnapshotID)
	}

	// header focus: d does nothing
	send(t, p, keyMsg("g"))
	send(t, p, keyMsg("up"))
	if _, ok := findMsg[msg.RemoveFromPlaylistMsg](send(t, p, keyMsg("d"))); ok {
		t.Fatal("d on the header should not remove")
	}
}

func TestRadioPage(t *testing.T) {
	lib := newFakeLib()
	seed := mkTrack(3, "seed")
	p := ForRoute(newCommon(lib, false), msg.Route{Page: msg.PageRadio, ID: seed.ID, Name: seed.Name, Seed: &seed})
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	rp := p.(*listPage)
	got := rp.tracks.Tracks()
	if len(got) != 13 || got[0].ID != seed.ID {
		t.Fatalf("radio tracks = %d, first %q", len(got), got[0].ID)
	}
	if !strings.Contains(p.View(), seed.Name+" Radio") {
		t.Fatalf("title missing:\n%s", p.View())
	}
	// plays the radio list in order, not a context
	send(t, p, keyMsg("down"))
	pm, ok := findMsg[msg.PlayTrackMsg](send(t, p, keyMsg("enter")))
	if !ok || pm.ContextURI != "" || len(pm.TrackURIs) != 13 {
		t.Fatalf("play message %+v", pm)
	}
}

func TestTrackActionRadio(t *testing.T) {
	lib := newFakeLib()
	p := NewLiked(newCommon(lib, false))
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	nav, ok := findMsg[msg.NavigateMsg](send(t, p, keyMsg("w")))
	if !ok || nav.Route.Page != msg.PageRadio || nav.Route.Seed == nil {
		t.Fatalf("w should open radio: %+v", nav)
	}
}

func TestProfilePage(t *testing.T) {
	lib := newFakeLib()
	c := newCommon(lib, false)

	// you: your own public or collaborative playlists
	p := ForRoute(c, msg.Route{Page: msg.PageProfile})
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	pp := p.(*profilePage)
	if pp.Title() != "Laki (you)" || !pp.self {
		t.Fatalf("title %q self %v", pp.Title(), pp.self)
	}
	want := 0
	for i := 0; i < 25; i++ {
		if i%2 == 0 || i%5 == 0 {
			want++
		}
	}
	if pp.coll.Total() != want {
		t.Fatalf("own playlists = %d, want %d", pp.coll.Total(), want)
	}

	// someone else, with the user endpoints unavailable: falls back
	p2 := ForRoute(c, msg.Route{Page: msg.PageProfile, ID: "other", Name: "Other Person"})
	p2.SetSize(100, 30)
	drive(t, p2, p2.Init())
	op := p2.(*profilePage)
	if !op.limited || op.Title() != "Other Person" {
		t.Fatalf("limited %v title %q", op.limited, op.Title())
	}
	if !strings.Contains(p2.View(), "playlists in your library") {
		t.Fatalf("fallback note missing:\n%s", p2.View())
	}
}

func TestPlaylistOwnerKey(t *testing.T) {
	lib := newFakeLib()
	p := NewPlaylist(newCommon(lib, false), "pl1", "Road Trip")
	p.SetSize(100, 30)
	drive(t, p, p.Init())
	nav, ok := findMsg[msg.NavigateMsg](send(t, p, keyMsg("u")))
	if !ok || nav.Route.Page != msg.PageProfile || nav.Route.ID != "u" {
		t.Fatalf("u should open the owner's profile: %+v", nav)
	}
}
