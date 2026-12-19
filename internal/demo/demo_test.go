package demo

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

var ctx = context.Background()

func TestCatalogShape(t *testing.T) {
	s := newStore(time.Now())
	if len(s.artists) != 12 {
		t.Errorf("artists %d", len(s.artists))
	}
	if len(s.albums) != 30 {
		t.Errorf("albums %d", len(s.albums))
	}
	if n := len(s.tracks); n < 250 || n > 350 {
		t.Errorf("tracks %d", n)
	}
	if len(s.playlists) != 10 {
		t.Errorf("playlists %d", len(s.playlists))
	}
	// Deterministic.
	s2 := newStore(time.Now())
	if s.albums[5].Name != s2.albums[5].Name || s.trackOrder[100] != s2.trackOrder[100] {
		t.Error("catalog not deterministic")
	}
	explicit := 0
	for _, tr := range s.tracks {
		if tr.Explicit {
			explicit++
		}
		if tr.Album.ID == "" || len(tr.Artists) == 0 || tr.DurationMS <= 0 {
			t.Fatalf("incomplete track %+v", tr)
		}
	}
	if explicit == 0 {
		t.Error("no explicit tracks")
	}
}

func TestPagination(t *testing.T) {
	l := newTestLibrary(newStore(time.Now()))
	p1, err := l.SavedTracks(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.Items) != 50 || !p1.HasNext || p1.Total != 96 {
		t.Fatalf("page1 %d %v %d", len(p1.Items), p1.HasNext, p1.Total)
	}
	p2, _ := l.SavedTracks(ctx, 50, 50)
	if len(p2.Items) != 46 || p2.HasNext || p2.Offset != 50 {
		t.Fatalf("page2 %d %v", len(p2.Items), p2.HasNext)
	}
	if p1.Items[0].AddedAt.Before(p2.Items[0].AddedAt) {
		t.Error("liked songs not newest first")
	}
	p3, _ := l.SavedTracks(ctx, 500, 10)
	if len(p3.Items) != 0 || p3.HasNext {
		t.Error("past end")
	}
	if p, _ := l.MyPlaylists(ctx, 0, 0); p.Limit != 20 || len(p.Items) != 10 {
		t.Errorf("default limit %d items %d", p.Limit, len(p.Items))
	}

	// Cursor pagination of followed artists.
	var all []spotify.Artist
	after := ""
	for i := 0; i < 10; i++ {
		cp, err := l.FollowedArtists(ctx, after, 3)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, cp.Items...)
		if cp.After == "" {
			break
		}
		after = cp.After
	}
	if len(all) != 8 {
		t.Errorf("followed %d", len(all))
	}
}

func TestSearch(t *testing.T) {
	l := newTestLibrary(newStore(time.Now()))
	res, err := l.Search(ctx, "VELVET", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Artists.Items) == 0 || res.Artists.Items[0].Name != "Velvet Cartographers" {
		t.Errorf("artists %+v", res.Artists.Items)
	}
	if len(res.Tracks.Items) == 0 {
		t.Error("no tracks")
	}
	for _, tr := range res.Tracks.Items {
		hay := strings.ToLower(tr.Name + tr.Album.Name + tr.ArtistNames())
		if !strings.Contains(hay, "velvet") {
			t.Errorf("non-matching track %q", tr.Name)
		}
	}
	res, _ = l.Search(ctx, "late night", 5)
	if len(res.Playlists.Items) != 1 {
		t.Errorf("playlists %+v", res.Playlists.Items)
	}
	res, _ = l.Search(ctx, "zzzzqqq", 5)
	if res.Tracks.Total+res.Albums.Total+res.Artists.Total+res.Playlists.Total != 0 {
		t.Error("expected no results")
	}
}

func TestEdits(t *testing.T) {
	s := newStore(time.Now())
	l := newTestLibrary(s)
	tid := s.trackOrder[0]
	has, _ := l.ContainsTracks(ctx, tid)
	if has[0] {
		_ = l.RemoveTracks(ctx, tid)
	}
	if err := l.SaveTracks(ctx, tid); err != nil {
		t.Fatal(err)
	}
	has, _ = l.ContainsTracks(ctx, tid, "nope")
	if !has[0] || has[1] {
		t.Errorf("contains %v", has)
	}
	_ = l.RemoveTracks(ctx, tid)
	if has, _ = l.ContainsTracks(ctx, tid); has[0] {
		t.Error("not removed")
	}

	pl, err := l.CreatePlaylist(ctx, "Mine", "desc", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddToPlaylist(ctx, pl.ID, "spotify:track:"+tid, "spotify:track:"+s.trackOrder[1]); err != nil {
		t.Fatal(err)
	}
	got, _ := l.PlaylistTracks(ctx, pl.ID, 0, 10)
	if got.Total != 2 || got.Items[0].ID != tid {
		t.Errorf("playlist tracks %+v", got)
	}
	mine, _ := l.MyPlaylists(ctx, 0, 1)
	if mine.Items[0].ID != pl.ID {
		t.Error("new playlist not first")
	}
	if err := l.AddToPlaylist(ctx, pl.ID, "spotify:album:x"); err == nil {
		t.Error("expected error for non-track uri")
	}
	if _, err := l.Album(ctx, "missing"); err == nil {
		t.Error("expected not found")
	}
}

func TestImages(t *testing.T) {
	l := newTestLibrary(newStore(time.Now()))
	a, err := l.Image(ctx, "demo://cover/album-01")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := l.Image(ctx, "demo://cover/album-02")
	if a.Bounds().Dx() != 300 || a.Bounds().Dy() != 300 {
		t.Errorf("bounds %v", a.Bounds())
	}
	same := true
	for _, pt := range [][2]int{{10, 10}, {150, 150}, {290, 40}, {40, 290}} {
		if a.At(pt[0], pt[1]) != b.At(pt[0], pt[1]) {
			same = false
		}
	}
	if same {
		t.Error("different seeds produced identical images")
	}
	for _, seed := range []string{"artist-03", "playlist-04"} {
		if _, err := l.Image(ctx, "demo://cover/"+seed); err != nil {
			t.Error(err)
		}
	}
	if _, err := l.Image(ctx, "https://example.com/x.jpg"); err == nil {
		t.Error("expected error")
	}
}

// collector drains events in the background.
type collector struct {
	mu  sync.Mutex
	evs []soloist.Event
	wg  sync.WaitGroup
}

func collect(p backend.Player) *collector {
	c := &collector{}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for ev := range p.Events() {
			c.mu.Lock()
			c.evs = append(c.evs, ev)
			c.mu.Unlock()
		}
	}()
	return c
}

func (c *collector) waitFor(t *testing.T, pred func(soloist.Event) bool) soloist.Event {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	seen := 0
	for time.Now().Before(deadline) {
		c.mu.Lock()
		for ; seen < len(c.evs); seen++ {
			if pred(c.evs[seen]) {
				ev := c.evs[seen]
				c.mu.Unlock()
				return ev
			}
		}
		c.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("event not seen")
	return nil
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestPlayerConnectSequence(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	p := newPlayer(newStore(clk.Now()), clk.Now)
	c := collect(p)
	p.start(false)
	c.waitFor(t, func(e soloist.Event) bool {
		ce, ok := e.(soloist.ConnectionEvent)
		return ok && ce.State == soloist.ConnConnected
	})
	as := c.waitFor(t, func(e soloist.Event) bool { _, ok := e.(soloist.AuthStateEvent); return ok }).(soloist.AuthStateEvent)
	if !as.LoggedIn || !as.IsActive || as.DeviceName != DeviceName {
		t.Errorf("auth %+v", as)
	}
	ps := c.waitFor(t, func(e soloist.Event) bool { _, ok := e.(soloist.PlaybackStateEvent); return ok }).(soloist.PlaybackStateEvent)
	if ps.Item.Name() == "" || ps.Item.CoverURL("large") == "" || len(ps.Item.CreatorNames()) == 0 || ps.Context.Name() != "Late Night Drive" {
		t.Errorf("state %+v", ps.PlaybackState)
	}
	if !ps.Playing() {
		t.Error("not playing at start")
	}
	p.Close()
	c.wg.Wait()
}

func TestPlayerAdvances(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	s := newStore(clk.Now())
	p := newPlayer(s, clk.Now)
	c := collect(p)
	defer func() { p.Close(); c.wg.Wait() }()

	album := s.albums[0]
	ids := s.albumTracks[album.ID]
	if err := p.PlayInContext(ctx, album.URI, "spotify:track:"+ids[1], nil); err != nil {
		t.Fatal(err)
	}
	c.waitFor(t, func(e soloist.Event) bool {
		tc, ok := e.(soloist.TrackChangedEvent)
		return ok && tc.Item.URI == "spotify:track:"+ids[1]
	})
	ctxEv := c.waitFor(t, func(e soloist.Event) bool { _, ok := e.(soloist.ContextChangedEvent); return ok }).(soloist.ContextChangedEvent)
	if ctxEv.Context.URI != album.URI {
		t.Errorf("context %q", ctxEv.Context.URI)
	}

	// Let the track run out.
	clk.Add(s.tracks[ids[1]].Duration() + time.Second)
	p.tick()
	c.waitFor(t, func(e soloist.Event) bool {
		tc, ok := e.(soloist.TrackChangedEvent)
		return ok && tc.Item.URI == "spotify:track:"+ids[2]
	})

	// Manual queue takes priority.
	other := s.trackOrder[len(s.trackOrder)-1]
	if err := p.AddToQueue(ctx, "spotify:track:"+other); err != nil {
		t.Fatal(err)
	}
	q := c.waitFor(t, func(e soloist.Event) bool {
		qc, ok := e.(soloist.QueueChangedEvent)
		return ok && len(qc.Upcoming) > 0 && qc.Upcoming[0].Source == "queue"
	}).(soloist.QueueChangedEvent)
	if q.Upcoming[0].Item.URI != "spotify:track:"+other || len(q.Previous) == 0 {
		t.Errorf("queue %+v", q.Queue)
	}
	_ = p.Next(ctx)
	c.waitFor(t, func(e soloist.Event) bool {
		tc, ok := e.(soloist.TrackChangedEvent)
		return ok && tc.Item.URI == "spotify:track:"+other
	})
	// After the queued track, the context resumes.
	_ = p.Next(ctx)
	c.waitFor(t, func(e soloist.Event) bool {
		tc, ok := e.(soloist.TrackChangedEvent)
		return ok && tc.Item.URI == "spotify:track:"+ids[3]
	})

	// Repeat track replays the same track.
	_ = p.SetRepeat(ctx, soloist.RepeatTrack)
	clk.Add(s.tracks[ids[3]].Duration() + time.Second)
	p.tick()
	p.mu.Lock()
	cur, pos := p.current, p.elapsedLocked(clk.Now())
	p.mu.Unlock()
	if cur != ids[3] || pos > time.Second {
		t.Errorf("repeat track: current %s pos %v", cur, pos)
	}

	// Seek and pause produce position syncs.
	_ = p.Seek(ctx, 30_000)
	c.waitFor(t, func(e soloist.Event) bool {
		ps, ok := e.(soloist.PositionSyncEvent)
		return ok && ps.Position.PositionMS == 30_000
	})
	_ = p.Pause(ctx)
	c.waitFor(t, func(e soloist.Event) bool {
		pc, ok := e.(soloist.PlaybackChangedEvent)
		return ok && pc.Status == soloist.StatusPaused
	})
}

func TestPlayerEndOfContextAndShuffle(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	s := newStore(clk.Now())
	p := newPlayer(s, clk.Now)
	c := collect(p)
	defer func() { p.Close(); c.wg.Wait() }()

	ids := []string{s.trackOrder[3], s.trackOrder[50], s.trackOrder[90]}
	uris := make([]string, len(ids))
	for i, id := range ids {
		uris[i] = "spotify:track:" + id
	}
	if err := p.PlayInContext(ctx, backend.LikedSongsURI, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := p.PlayInContext(ctx, "", uris[1], uris); err != nil {
		t.Fatal(err)
	}
	_ = p.Next(ctx)
	p.mu.Lock()
	if p.current != ids[2] {
		t.Errorf("current %s", p.current)
	}
	p.mu.Unlock()
	// End of the list without repeat: pauses.
	_ = p.Next(ctx)
	p.mu.Lock()
	if p.status != soloist.StatusPaused || p.current != ids[0] {
		t.Errorf("end: status %s current %s", p.status, p.current)
	}
	p.mu.Unlock()

	// Shuffle keeps the current track and permutes the rest.
	_ = p.PlayURI(ctx, s.albums[1].URI)
	_ = p.SetShuffle(ctx, true)
	p.mu.Lock()
	if p.list[p.order[p.pos]] != p.current || len(p.order) != len(p.list) {
		t.Error("shuffle lost current track")
	}
	seen := map[int]bool{}
	for _, i := range p.order {
		seen[i] = true
	}
	if len(seen) != len(p.list) {
		t.Error("order is not a permutation")
	}
	p.mu.Unlock()
	o := c.waitFor(t, func(e soloist.Event) bool { _, ok := e.(soloist.OptionsChangedEvent); return ok }).(soloist.OptionsChangedEvent)
	if !o.Options.Shuffle {
		t.Error("options not updated")
	}
}

func TestPublicConstructors(t *testing.T) {
	p := NewPlayer()
	l := NewLibrary()
	c := collect(p)
	c.waitFor(t, func(e soloist.Event) bool { _, ok := e.(soloist.PlaybackStateEvent); return ok })
	if _, err := l.Me(ctx); err != nil {
		t.Fatal(err)
	}
	if p.Info().Backend != "demo" {
		t.Error("info")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	c.wg.Wait() // Events closed
}

func TestRemoveFromPlaylist(t *testing.T) {
	ctx := context.Background()
	lib := NewLibrary()
	pl, err := lib.CreatePlaylist(ctx, "Scratch", "", false)
	if err != nil {
		t.Fatal(err)
	}
	tracks, err := lib.SavedTracks(ctx, 0, 3)
	if err != nil || len(tracks.Items) < 3 {
		t.Fatalf("saved tracks: %v", err)
	}
	var uris []string
	for _, tr := range tracks.Items {
		uris = append(uris, tr.URI)
	}
	if err := lib.AddToPlaylist(ctx, pl.ID, append(uris, uris[0])...); err != nil {
		t.Fatal(err)
	}
	snap, err := lib.RemoveFromPlaylist(ctx, pl.ID, "", uris[0])
	if err != nil {
		t.Fatal(err)
	}
	if snap == "" || snap == pl.SnapshotID {
		t.Fatalf("snapshot not advanced: %q", snap)
	}
	got, err := lib.PlaylistTracks(ctx, pl.ID, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 {
		t.Fatalf("want 2 tracks left (both copies of the first removed), got %d", len(got.Items))
	}
	for _, tr := range got.Items {
		if tr.URI == uris[0] {
			t.Fatal("removed track still present")
		}
	}
}

func TestRadioAndProfiles(t *testing.T) {
	ctx := context.Background()
	lib := NewLibrary()
	liked, err := lib.SavedTracks(ctx, 0, 1)
	if err != nil || len(liked.Items) == 0 {
		t.Fatal(err)
	}
	seed := liked.Items[0]
	radio, err := lib.Radio(ctx, seed, 30)
	if err != nil || len(radio) < 10 || radio[0].ID != seed.ID {
		t.Fatalf("radio: %d tracks, %v", len(radio), err)
	}
	seen := map[string]bool{}
	for _, tr := range radio {
		if seen[tr.ID] {
			t.Fatalf("duplicate %s", tr.ID)
		}
		seen[tr.ID] = true
	}
	me, _ := lib.Me(ctx)
	if u, err := lib.User(ctx, me.ID); err != nil || u.ID != me.ID {
		t.Fatalf("user me: %v", err)
	}
	if _, err := lib.User(ctx, "nobody"); err == nil {
		t.Fatal("unknown user should fail")
	}
	pls, err := lib.UserPlaylists(ctx, "spotui-curators", 0, 50)
	if err != nil || len(pls.Items) == 0 {
		t.Fatalf("curator playlists: %d, %v", len(pls.Items), err)
	}
	for _, pl := range pls.Items {
		if !pl.Public || pl.Owner.ID != "spotui-curators" {
			t.Fatalf("unexpected playlist %+v", pl.Owner)
		}
	}
}
