package demo

import (
	"context"
	"fmt"
	"image"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
)

const likedSongsURI = backend.LikedSongsURI

// Library is the demo backend.Library.
type Library struct {
	s *store
	// latency simulates network delay per call (0 = none).
	latency func() time.Duration
}

var _ backend.Library = (*Library)(nil)

// NewLibrary returns the demo library. All demo libraries and players in
// a process share one in-memory catalog, so edits are visible everywhere.
func NewLibrary() backend.Library {
	return &Library{s: shared(), latency: func() time.Duration {
		return time.Duration(30+rand.IntN(120)) * time.Millisecond
	}}
}

func newTestLibrary(s *store) *Library { return &Library{s: s} }

// wait simulates latency and honours ctx.
func (l *Library) wait(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if l.latency == nil {
		return ctx.Err()
	}
	t := time.NewTimer(l.latency())
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func notFound(kind, id string) error {
	return &spotify.APIError{Status: http.StatusNotFound, Message: fmt.Sprintf("%s %q not found (demo)", kind, id)}
}

func badRequest(msg string) error {
	return &spotify.APIError{Status: http.StatusBadRequest, Message: msg}
}

// paginate slices items the way the Web API does: limit <= 0 means 20,
// limit is capped at 50.
func paginate[T any](items []T, offset, limit int) spotify.Page[T] {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	total := len(items)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	out := make([]T, end-offset)
	copy(out, items[offset:end])
	return spotify.Page[T]{Items: out, Total: total, Offset: offset, Limit: limit, HasNext: end < total}
}

func capLimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

func (l *Library) Me(ctx context.Context) (spotify.User, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.User{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	return l.s.user, nil
}

// --- library ---

func (l *Library) MyPlaylists(ctx context.Context, offset, limit int) (spotify.Page[spotify.Playlist], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Playlist]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	all := make([]spotify.Playlist, 0, len(l.s.myPlaylists))
	for _, id := range l.s.myPlaylists {
		all = append(all, l.s.playlists[id].Playlist)
	}
	return paginate(all, offset, limit), nil
}

func (l *Library) Playlist(ctx context.Context, id string) (spotify.Playlist, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Playlist{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	pl, ok := l.s.playlists[id]
	if !ok {
		return spotify.Playlist{}, notFound("playlist", id)
	}
	return pl.Playlist, nil
}

func (l *Library) PlaylistTracks(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Track]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	pl, ok := l.s.playlists[id]
	if !ok {
		return spotify.Page[spotify.Track]{}, notFound("playlist", id)
	}
	return paginate(l.s.savedTracks(pl.items), offset, limit), nil
}

// savedTracks resolves saved items to tracks with AddedAt set.
func (s *store) savedTracks(items []saved) []spotify.Track {
	out := make([]spotify.Track, 0, len(items))
	for _, it := range items {
		if t, ok := s.tracks[it.id]; ok {
			t.AddedAt = it.at
			out = append(out, t)
		}
	}
	return out
}

func (l *Library) SavedTracks(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Track]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	return paginate(l.s.savedTracks(l.s.liked), offset, limit), nil
}

func (l *Library) SavedAlbums(ctx context.Context, offset, limit int) (spotify.Page[spotify.Album], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Album]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	all := make([]spotify.Album, 0, len(l.s.savedAlbums))
	for _, sa := range l.s.savedAlbums {
		if a, ok := l.s.album(sa.id); ok {
			all = append(all, a)
		}
	}
	return paginate(all, offset, limit), nil
}

func (l *Library) FollowedArtists(ctx context.Context, after string, limit int) (spotify.CursorPage[spotify.Artist], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.CursorPage[spotify.Artist]{}, err
	}
	limit = capLimit(limit, 20, 50)
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	start := 0
	if after != "" {
		for i, id := range l.s.followed {
			if id == after {
				start = i + 1
				break
			}
		}
	}
	page := spotify.CursorPage[spotify.Artist]{Total: len(l.s.followed)}
	end := start + limit
	if end > len(l.s.followed) {
		end = len(l.s.followed)
	}
	for _, id := range l.s.followed[start:end] {
		if a, ok := l.s.artist(id); ok {
			page.Items = append(page.Items, a)
		}
	}
	if end < len(l.s.followed) && end > 0 {
		page.After = l.s.followed[end-1]
	}
	return page, nil
}

func (l *Library) RecentlyPlayed(ctx context.Context, limit int) ([]spotify.Track, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	limit = capLimit(limit, 20, 50)
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	var out []spotify.Track
	for _, p := range l.s.recent {
		if len(out) >= limit {
			break
		}
		if t, ok := l.s.tracks[p.id]; ok {
			t.PlayedAt = p.at
			out = append(out, t)
		}
	}
	return out, nil
}

func rangeOrDefault(tr spotify.TimeRange) spotify.TimeRange {
	switch tr {
	case spotify.ShortTerm, spotify.LongTerm:
		return tr
	}
	return spotify.MediumTerm
}

func (l *Library) TopTracks(ctx context.Context, tr spotify.TimeRange, limit int) ([]spotify.Track, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	limit = capLimit(limit, 20, 50)
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	var out []spotify.Track
	for _, id := range l.s.topTracks[rangeOrDefault(tr)] {
		if len(out) >= limit {
			break
		}
		out = append(out, l.s.tracks[id])
	}
	return out, nil
}

func (l *Library) TopArtists(ctx context.Context, tr spotify.TimeRange, limit int) ([]spotify.Artist, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	limit = capLimit(limit, 20, 50)
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	var out []spotify.Artist
	for _, id := range l.s.topArtists[rangeOrDefault(tr)] {
		if len(out) >= limit {
			break
		}
		a, _ := l.s.artist(id)
		out = append(out, a)
	}
	return out, nil
}

// --- browse ---

// Search matches query (case-insensitive substring) against track, album,
// artist and playlist names. Tracks and albums also match on artist name.
func (l *Library) Search(ctx context.Context, query string, limit int) (spotify.SearchResults, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.SearchResults{}, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return spotify.SearchResults{}, badRequest("No search query")
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	artistMatch := func(as []spotify.Artist) bool {
		for _, a := range as {
			if containsFold(a.Name, q) {
				return true
			}
		}
		return false
	}
	var res spotify.SearchResults
	var tracks []spotify.Track
	for _, id := range l.s.trackOrder {
		t := l.s.tracks[id]
		if containsFold(t.Name, q) || containsFold(t.Album.Name, q) || artistMatch(t.Artists) {
			tracks = append(tracks, t)
		}
	}
	var albums []spotify.Album
	for _, a := range l.s.albums {
		if containsFold(a.Name, q) || artistMatch(a.Artists) {
			albums = append(albums, a)
		}
	}
	var artists []spotify.Artist
	for _, a := range l.s.artists {
		if containsFold(a.Name, q) {
			artists = append(artists, a)
		}
	}
	var pls []spotify.Playlist
	for _, id := range l.s.sortedPlaylistIDs() {
		p := l.s.playlists[id]
		if containsFold(p.Name, q) || containsFold(p.Description, q) {
			pls = append(pls, p.Playlist)
		}
	}
	res.Tracks = paginate(tracks, 0, limit)
	res.Albums = paginate(albums, 0, limit)
	res.Artists = paginate(artists, 0, limit)
	res.Playlists = paginate(pls, 0, limit)
	return res, nil
}

// sortedPlaylistIDs returns the user's playlists first, then any others.
func (s *store) sortedPlaylistIDs() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(s.playlists))
	for _, id := range s.myPlaylists {
		seen[id] = true
		out = append(out, id)
	}
	for id := range s.playlists {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func (l *Library) Album(ctx context.Context, id string) (spotify.Album, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Album{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	a, ok := l.s.album(id)
	if !ok {
		return spotify.Album{}, notFound("album", id)
	}
	a.Tracks = paginate(l.s.albumTrackList(id), 0, 50)
	return a, nil
}

func (s *store) albumTrackList(id string) []spotify.Track {
	ids := s.albumTracks[id]
	out := make([]spotify.Track, 0, len(ids))
	for _, tid := range ids {
		out = append(out, s.tracks[tid])
	}
	return out
}

func (l *Library) AlbumTracks(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Track]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	if _, ok := l.s.album(id); !ok {
		return spotify.Page[spotify.Track]{}, notFound("album", id)
	}
	return paginate(l.s.albumTrackList(id), offset, limit), nil
}

func (l *Library) Artist(ctx context.Context, id string) (spotify.Artist, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Artist{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	a, ok := l.s.artist(id)
	if !ok {
		return spotify.Artist{}, notFound("artist", id)
	}
	return a, nil
}

func (l *Library) ArtistTopTracks(ctx context.Context, id string) ([]spotify.Track, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	if _, ok := l.s.artist(id); !ok {
		return nil, notFound("artist", id)
	}
	ids := l.s.artistTrackIDs(id)
	if len(ids) > 10 {
		ids = ids[:10]
	}
	out := make([]spotify.Track, len(ids))
	for i, tid := range ids {
		out[i] = l.s.tracks[tid]
	}
	return out, nil
}

func (l *Library) ArtistAlbums(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Album], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Album]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	if _, ok := l.s.artist(id); !ok {
		return spotify.Page[spotify.Album]{}, notFound("artist", id)
	}
	ids := l.s.artistAlbum[id]
	all := make([]spotify.Album, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- { // newest first
		a, _ := l.s.album(ids[i])
		all = append(all, a)
	}
	return paginate(all, offset, limit), nil
}

// --- edits ---

func (l *Library) SaveTracks(ctx context.Context, ids ...string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	now := time.Now()
	for _, id := range ids {
		if _, ok := l.s.tracks[id]; !ok {
			return notFound("track", id)
		}
		if indexSaved(l.s.liked, id) < 0 {
			l.s.liked = append([]saved{{id: id, at: now}}, l.s.liked...)
		}
	}
	return nil
}

func (l *Library) RemoveTracks(ctx context.Context, ids ...string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	for _, id := range ids {
		if i := indexSaved(l.s.liked, id); i >= 0 {
			l.s.liked = append(l.s.liked[:i:i], l.s.liked[i+1:]...)
		}
	}
	return nil
}

func indexSaved(xs []saved, id string) int {
	for i, x := range xs {
		if x.id == id {
			return i
		}
	}
	return -1
}

func indexString(xs []string, id string) int {
	for i, x := range xs {
		if x == id {
			return i
		}
	}
	return -1
}

func (l *Library) ContainsTracks(ctx context.Context, ids ...string) ([]bool, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	set := make(map[string]bool, len(l.s.liked))
	for _, s := range l.s.liked {
		set[s.id] = true
	}
	out := make([]bool, len(ids))
	for i, id := range ids {
		out[i] = set[id]
	}
	return out, nil
}

func (l *Library) SaveAlbum(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if _, ok := l.s.album(id); !ok {
		return notFound("album", id)
	}
	if indexSaved(l.s.savedAlbums, id) < 0 {
		l.s.savedAlbums = append([]saved{{id: id, at: time.Now()}}, l.s.savedAlbums...)
	}
	return nil
}

func (l *Library) RemoveAlbum(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if i := indexSaved(l.s.savedAlbums, id); i >= 0 {
		l.s.savedAlbums = append(l.s.savedAlbums[:i:i], l.s.savedAlbums[i+1:]...)
	}
	return nil
}

func (l *Library) FollowArtist(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if _, ok := l.s.artist(id); !ok {
		return notFound("artist", id)
	}
	if indexString(l.s.followed, id) < 0 {
		l.s.followed = append([]string{id}, l.s.followed...)
	}
	return nil
}

func (l *Library) UnfollowArtist(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if i := indexString(l.s.followed, id); i >= 0 {
		l.s.followed = append(l.s.followed[:i:i], l.s.followed[i+1:]...)
	}
	return nil
}

func (l *Library) FollowPlaylist(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if _, ok := l.s.playlists[id]; !ok {
		return notFound("playlist", id)
	}
	if indexString(l.s.myPlaylists, id) < 0 {
		l.s.myPlaylists = append([]string{id}, l.s.myPlaylists...)
	}
	return nil
}

// UnfollowPlaylist removes the playlist from the user's list. Like
// Spotify, the playlist itself still exists (and can be followed again).
func (l *Library) UnfollowPlaylist(ctx context.Context, id string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	if i := indexString(l.s.myPlaylists, id); i >= 0 {
		l.s.myPlaylists = append(l.s.myPlaylists[:i:i], l.s.myPlaylists[i+1:]...)
	}
	return nil
}

func (l *Library) AddToPlaylist(ctx context.Context, playlistID string, uris ...string) error {
	if err := l.wait(ctx); err != nil {
		return err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	pl, ok := l.s.playlists[playlistID]
	if !ok {
		return notFound("playlist", playlistID)
	}
	if pl.Owner.ID != l.s.user.ID && !pl.Collaborative {
		return &spotify.APIError{Status: http.StatusForbidden, Message: "You cannot add tracks to a playlist you don't own."}
	}
	now := time.Now()
	add := make([]saved, 0, len(uris))
	for _, u := range uris {
		id := spotify.IDFromURI(u)
		if spotify.KindFromURI(u) != "track" {
			return badRequest(fmt.Sprintf("Invalid track uri: %s", u))
		}
		if _, ok := l.s.tracks[id]; !ok {
			return badRequest(fmt.Sprintf("Invalid track uri: %s", u))
		}
		add = append(add, saved{id: id, at: now})
	}
	pl.items = append(pl.items, add...)
	pl.TrackCount = len(pl.items)
	l.s.seq++
	pl.SnapshotID = fmt.Sprintf("snap-%d", l.s.seq+1)
	return nil
}

func (l *Library) RemoveFromPlaylist(ctx context.Context, playlistID, snapshotID string, uris ...string) (string, error) {
	if err := l.wait(ctx); err != nil {
		return "", err
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	pl, ok := l.s.playlists[playlistID]
	if !ok {
		return "", notFound("playlist", playlistID)
	}
	if pl.Owner.ID != l.s.user.ID && !pl.Collaborative {
		return "", &spotify.APIError{Status: http.StatusForbidden, Message: "You cannot remove tracks from a playlist you don't own."}
	}
	drop := map[string]bool{}
	for _, u := range uris {
		drop[spotify.IDFromURI(u)] = true
	}
	kept := pl.items[:0]
	for _, it := range pl.items {
		if !drop[it.id] {
			kept = append(kept, it)
		}
	}
	pl.items = kept
	pl.TrackCount = len(pl.items)
	l.s.seq++
	pl.SnapshotID = fmt.Sprintf("snap-%d", l.s.seq+1)
	return pl.SnapshotID, nil
}

func (l *Library) CreatePlaylist(ctx context.Context, name, description string, public bool) (spotify.Playlist, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Playlist{}, err
	}
	if strings.TrimSpace(name) == "" {
		return spotify.Playlist{}, badRequest("Missing playlist name")
	}
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	l.s.seq++
	id := fmt.Sprintf("demoNewPlaylist%07d", l.s.seq)
	pl := &playlist{Playlist: spotify.Playlist{
		ID: id, URI: "spotify:playlist:" + id, Name: name, Description: description,
		Owner: l.s.user, Public: public, SnapshotID: "snap-1",
		Images: coverImages(fmt.Sprintf("playlist-new-%d", l.s.seq)),
	}}
	l.s.playlists[id] = pl
	l.s.myPlaylists = append([]string{id}, l.s.myPlaylists...)
	return pl.Playlist, nil
}

// Image renders demo://cover/<seed> URLs.
func (l *Library) Image(ctx context.Context, url string) (image.Image, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return l.s.image(url)
}

// addRecent records a play (called by the player).
func (s *store) addRecent(id string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.recent) > 0 && s.recent[0].id == id {
		return
	}
	s.recent = append([]played{{id: id, at: at}}, s.recent...)
	if len(s.recent) > 50 {
		s.recent = s.recent[:50]
	}
}

// --- discovery ---

// Radio mixes the seed artists' songs with songs of artists that share a
// genre with the lead artist.
func (l *Library) Radio(ctx context.Context, seed spotify.Track, limit int) ([]spotify.Track, error) {
	if err := l.wait(ctx); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	var sources [][]string
	genres := map[string]bool{}
	seedArtists := map[string]bool{}
	for _, a := range seed.Artists {
		seedArtists[a.ID] = true
		if full, ok := l.s.artist(a.ID); ok {
			sources = append(sources, l.s.artistTrackIDs(a.ID))
			for _, g := range full.Genres {
				genres[g] = true
			}
		}
	}
	for _, a := range l.s.artists {
		if seedArtists[a.ID] {
			continue
		}
		for _, g := range a.Genres {
			if genres[g] {
				ids := l.s.artistTrackIDs(a.ID)
				sources = append(sources, ids[:min(len(ids), 6)])
				break
			}
		}
	}
	seen := map[string]bool{}
	var out []spotify.Track
	if t, ok := l.s.tracks[seed.ID]; ok {
		out, seen[seed.ID] = append(out, t), true
	}
	for i := 0; len(out) < limit; i++ {
		more := false
		for _, s := range sources {
			if i < len(s) && len(out) < limit {
				more = true
				if !seen[s[i]] {
					seen[s[i]] = true
					out = append(out, l.s.tracks[s[i]])
				}
			}
		}
		if !more {
			break
		}
	}
	return out, nil
}

func (l *Library) User(ctx context.Context, id string) (spotify.User, error) {
	if err := l.wait(ctx); err != nil {
		return spotify.User{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	if id == l.s.user.ID {
		return l.s.user, nil
	}
	for _, pl := range l.s.playlists {
		if pl.Owner.ID == id {
			u := pl.Owner
			u.Followers.Total = 4200
			return u, nil
		}
	}
	return spotify.User{}, notFound("user", id)
}

func (l *Library) UserPlaylists(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Playlist], error) {
	if err := l.wait(ctx); err != nil {
		return spotify.Page[spotify.Playlist]{}, err
	}
	l.s.mu.RLock()
	defer l.s.mu.RUnlock()
	var all []spotify.Playlist
	for _, pid := range l.s.sortedPlaylistIDs() {
		pl := l.s.playlists[pid]
		if pl.Owner.ID == id && pl.Public {
			all = append(all, pl.Playlist)
		}
	}
	return paginate(all, offset, limit), nil
}
