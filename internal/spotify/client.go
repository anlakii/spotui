package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrNotLoggedIn is returned when no usable token is available.
var ErrNotLoggedIn = errors.New("spotify: not logged in")

// UserAgent is sent with every request. Set it once at startup, e.g.
// spotify.UserAgent = "spotui/" + version.
var UserAgent = "spotui/dev"

// Client is a Web API client. Safe for concurrent use. It refreshes the
// access token automatically, retries 429 using Retry-After (max 3 tries),
// and returns *APIError for non-2xx responses.
type Client struct {
	auth    *Authenticator
	hc      *http.Client
	baseURL string
	sleep   func(context.Context, time.Duration) error

	images *imageCache

	albumMu    sync.Mutex
	albumCache *lru[string, Album]

	topTracksGone atomic.Bool // GET /artists/{id}/top-tracks unavailable
	recsGone      atomic.Bool // GET /recommendations unavailable
}

// APIError is a Web API error response.
type APIError struct {
	Status  int
	Message string
	// Reason is the optional error.reason (e.g. "PREMIUM_REQUIRED",
	// "NO_ACTIVE_DEVICE", "QUOTA_EXCEEDED") or OAuth error code.
	Reason string
}

func (e *APIError) Error() string { return e.Message }

// IsStatus reports whether err is an *APIError with one of the statuses.
func IsStatus(err error, statuses ...int) bool {
	var ae *APIError
	if !errors.As(err, &ae) {
		return false
	}
	for _, s := range statuses {
		if ae.Status == s {
			return true
		}
	}
	return false
}

// NewClient builds a client from an Authenticator holding a token.
// httpClient may be nil.
func NewClient(auth *Authenticator, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		auth:       auth,
		hc:         httpClient,
		baseURL:    defaultAPIBaseURL,
		sleep:      sleepCtx,
		images:     newImageCache(imageCacheSize),
		albumCache: newLRU[string, Album](128),
	}
}

// WithBaseURL overrides the API base URL (default
// https://api.spotify.com/v1), for tests. Call before first use.
func (c *Client) WithBaseURL(u string) *Client {
	c.baseURL = strings.TrimRight(u, "/")
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// --- request core ---

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, q, nil, out)
}

// do sends a request with auth, retries and error mapping. body (if not
// nil) is JSON-encoded; out (if not nil) receives the decoded response.
func (c *Client) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if c.auth == nil {
		return ErrNotLoggedIn
	}
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	idempotent := method != http.MethodPost

	refreshed, retried5xx := false, false
	for tries429 := 1; ; {
		tok, err := c.auth.Token(ctx)
		if err != nil {
			return err
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		} else if method == http.MethodPut || method == http.MethodPost {
			req.ContentLength = 0
		}
		resp, err := c.hc.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("spotify: %s %s: %w", method, path, err)
		}
		data, rerr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()

		switch st := resp.StatusCode; {
		case st >= 200 && st < 300:
			if rerr != nil {
				return fmt.Errorf("spotify: %s %s: read body: %w", method, path, rerr)
			}
			if out == nil || len(bytes.TrimSpace(data)) == 0 {
				return nil
			}
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("spotify: %s %s: decode: %w", method, path, err)
			}
			return nil

		case st == http.StatusUnauthorized && !refreshed:
			refreshed = true
			if _, err := c.auth.forceRefresh(ctx, tok); err != nil {
				return err
			}
			continue

		case st == http.StatusTooManyRequests && tries429 < maxRateLimitTries:
			tries429++
			if err := c.sleep(ctx, retryAfter(resp.Header.Get("Retry-After"))); err != nil {
				return err
			}
			continue

		case st >= 500 && idempotent && !retried5xx:
			retried5xx = true
			if err := c.sleep(ctx, 500*time.Millisecond); err != nil {
				return err
			}
			continue
		}
		return parseAPIError(resp.StatusCode, data)
	}
}

func retryAfter(h string) time.Duration {
	d := time.Second
	if h != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && n >= 0 {
			d = time.Duration(n) * time.Second
		} else if t, err := http.ParseTime(h); err == nil {
			d = time.Until(t)
		}
	}
	if d < 0 {
		d = 0
	}
	if d > maxRetryAfter*time.Second {
		d = maxRetryAfter * time.Second
	}
	return d
}

func parseAPIError(status int, data []byte) *APIError {
	e := &APIError{Status: status}
	var obj struct {
		Error json.RawMessage `json:"error"`
		Desc  string          `json:"error_description"`
	}
	if json.Unmarshal(data, &obj) == nil && len(obj.Error) > 0 {
		var inner struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Reason  string `json:"reason"`
		}
		var code string
		if json.Unmarshal(obj.Error, &inner) == nil {
			e.Message, e.Reason = inner.Message, inner.Reason
		} else if json.Unmarshal(obj.Error, &code) == nil {
			e.Reason = code
			e.Message = obj.Desc
			if e.Message == "" {
				e.Message = code
			}
		}
	}
	if e.Message == "" {
		e.Message = http.StatusText(status)
		if e.Message == "" {
			e.Message = "HTTP " + strconv.Itoa(status)
		}
	}
	return e
}

func pageQuery(offset, limit, max int) url.Values {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampLimit(limit, max)))
	if offset > 0 {
		q.Set("offset", strconv.Itoa(offset))
	}
	return q
}

func clampLimit(limit, max int) int {
	if limit <= 0 || limit > max {
		return max
	}
	return limit
}

func esc(id string) string { return url.PathEscape(IDFromURI(id)) }

// toURI turns an ID (or URI) into "spotify:<kind>:<id>".
func toURI(kind, id string) string {
	if strings.HasPrefix(id, "spotify:") {
		return id
	}
	return "spotify:" + kind + ":" + id
}

func chunks(s []string, n int) [][]string {
	var out [][]string
	for len(s) > n {
		out = append(out, s[:n])
		s = s[n:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return out
}

// --- user ---

func (c *Client) Me(ctx context.Context) (User, error) {
	var u User
	err := c.get(ctx, pathMe, nil, &u)
	return u, err
}

// --- library ---

func (c *Client) MyPlaylists(ctx context.Context, offset, limit int) (Page[Playlist], error) {
	var raw rawPage[rawPlaylist]
	if err := c.get(ctx, pathMyPlaylists, pageQuery(offset, limit, maxMyPlaylists), &raw); err != nil {
		return Page[Playlist]{}, err
	}
	return mapPage(&raw, convPlaylist), nil
}

func (c *Client) Playlist(ctx context.Context, id string) (Playlist, error) {
	q := url.Values{}
	q.Set("market", marketFromToken)
	var raw rawPlaylist
	if err := c.get(ctx, fmt.Sprintf(pathPlaylist, esc(id)), q, &raw); err != nil {
		return Playlist{}, err
	}
	return raw.toPlaylist(), nil
}

// PlaylistTracks lists playlist items (tracks and episodes; local files
// and null items skipped), with AddedAt set. Because items are skipped,
// len(Items) may be less than Limit: advance by Limit, not len(Items).
func (c *Client) PlaylistTracks(ctx context.Context, id string, offset, limit int) (Page[Track], error) {
	q := pageQuery(offset, limit, maxPlaylistItems)
	q.Set("market", marketFromToken)
	q.Set("additional_types", "track,episode")
	var raw rawPage[rawPlaylistItem]
	if err := c.get(ctx, fmt.Sprintf(pathPlaylistItems, esc(id)), q, &raw); err != nil {
		return Page[Track]{}, err
	}
	return mapPage(&raw, convPlaylistItem), nil
}

func (c *Client) SavedTracks(ctx context.Context, offset, limit int) (Page[Track], error) {
	q := pageQuery(offset, limit, maxSavedTracks)
	q.Set("market", marketFromToken)
	var raw rawPage[rawSavedTrack]
	if err := c.get(ctx, pathSavedTracks, q, &raw); err != nil {
		return Page[Track]{}, err
	}
	return mapPage(&raw, convSavedTrack), nil
}

func (c *Client) SavedAlbums(ctx context.Context, offset, limit int) (Page[Album], error) {
	q := pageQuery(offset, limit, maxSavedAlbums)
	q.Set("market", marketFromToken)
	var raw rawPage[rawSavedAlbum]
	if err := c.get(ctx, pathSavedAlbums, q, &raw); err != nil {
		return Page[Album]{}, err
	}
	return mapPage(&raw, convSavedAlbum), nil
}

func (c *Client) FollowedArtists(ctx context.Context, after string, limit int) (CursorPage[Artist], error) {
	q := url.Values{}
	q.Set("type", "artist")
	q.Set("limit", strconv.Itoa(clampLimit(limit, maxFollowed)))
	if after != "" {
		q.Set("after", after)
	}
	var raw rawFollowed
	if err := c.get(ctx, pathFollowing, q, &raw); err != nil {
		return CursorPage[Artist]{}, err
	}
	out := CursorPage[Artist]{Items: make([]Artist, 0, len(raw.Artists.Items)), Total: raw.Artists.Total}
	for _, a := range raw.Artists.Items {
		if a != nil {
			out.Items = append(out.Items, *a)
		}
	}
	if raw.Artists.Next != nil && *raw.Artists.Next != "" {
		out.After = raw.Artists.Cursors.After
	}
	return out, nil
}

// RecentlyPlayed returns up to limit (max 50) tracks, PlayedAt set.
func (c *Client) RecentlyPlayed(ctx context.Context, limit int) ([]Track, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampLimit(limit, maxRecentlyPlayed)))
	var raw rawPage[rawPlayHistory]
	if err := c.get(ctx, pathRecentlyPlayed, q, &raw); err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(raw.Items))
	for _, it := range raw.Items {
		if it == nil || it.Track == nil {
			continue
		}
		t := it.Track.toTrack()
		t.PlayedAt = parseTime(it.PlayedAt)
		out = append(out, t)
	}
	return out, nil
}

func (c *Client) TopTracks(ctx context.Context, tr TimeRange, limit int) ([]Track, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampLimit(limit, maxTopItems)))
	if tr != "" {
		q.Set("time_range", string(tr))
	}
	var raw rawPage[rawTrack]
	if err := c.get(ctx, fmt.Sprintf(pathTopItems, "tracks"), q, &raw); err != nil {
		return nil, err
	}
	return mapPage(&raw, convTrack).Items, nil
}

func (c *Client) TopArtists(ctx context.Context, tr TimeRange, limit int) ([]Artist, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(clampLimit(limit, maxTopItems)))
	if tr != "" {
		q.Set("time_range", string(tr))
	}
	var raw rawPage[Artist]
	if err := c.get(ctx, fmt.Sprintf(pathTopItems, "artists"), q, &raw); err != nil {
		return nil, err
	}
	return mapPage(&raw, identity[Artist]).Items, nil
}

// --- browse ---

// Search queries track, album, artist and playlist at once. limit is per
// type and capped at 10 (the documented maximum since 2026).
func (c *Client) Search(ctx context.Context, query string, limit int) (SearchResults, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("type", "track,album,artist,playlist")
	q.Set("limit", strconv.Itoa(clampLimit(limit, maxSearch)))
	q.Set("market", marketFromToken)
	var raw rawSearch
	if err := c.get(ctx, pathSearch, q, &raw); err != nil {
		return SearchResults{}, err
	}
	var res SearchResults
	if raw.Tracks != nil {
		res.Tracks = mapPage(raw.Tracks, convTrack)
	}
	if raw.Albums != nil {
		res.Albums = mapPage(raw.Albums, identity[Album])
	}
	if raw.Artists != nil {
		res.Artists = mapPage(raw.Artists, identity[Artist])
	}
	if raw.Playlists != nil {
		res.Playlists = mapPage(raw.Playlists, convPlaylist)
	}
	return res, nil
}

func (c *Client) Album(ctx context.Context, id string) (Album, error) {
	q := url.Values{}
	q.Set("market", marketFromToken)
	var raw rawAlbum
	if err := c.get(ctx, fmt.Sprintf(pathAlbum, esc(id)), q, &raw); err != nil {
		return Album{}, err
	}
	a := raw.toAlbum()
	c.cacheAlbum(a)
	return a, nil
}

func (c *Client) cacheAlbum(a Album) {
	if a.ID == "" {
		return
	}
	a.Tracks = Page[Track]{}
	c.albumMu.Lock()
	c.albumCache.add(a.ID, a)
	c.albumMu.Unlock()
}

// albumMeta returns album metadata (without tracks), cached.
func (c *Client) albumMeta(ctx context.Context, id string) (Album, error) {
	c.albumMu.Lock()
	a, ok := c.albumCache.get(IDFromURI(id))
	c.albumMu.Unlock()
	if ok {
		return a, nil
	}
	a, err := c.Album(ctx, id)
	a.Tracks = Page[Track]{}
	return a, err
}

// AlbumTracks returns album tracks with Track.Album filled from the album.
func (c *Client) AlbumTracks(ctx context.Context, id string, offset, limit int) (Page[Track], error) {
	meta, err := c.albumMeta(ctx, id)
	if err != nil {
		return Page[Track]{}, err
	}
	q := pageQuery(offset, limit, maxAlbumTracks)
	q.Set("market", marketFromToken)
	var raw rawPage[rawTrack]
	if err := c.get(ctx, fmt.Sprintf(pathAlbumTracks, esc(id)), q, &raw); err != nil {
		return Page[Track]{}, err
	}
	return mapPage(&raw, func(r *rawTrack) (Track, bool) {
		t := r.toTrack()
		t.Album = meta
		return t, true
	}), nil
}

func (c *Client) Artist(ctx context.Context, id string) (Artist, error) {
	var a Artist
	err := c.get(ctx, fmt.Sprintf(pathArtist, esc(id)), nil, &a)
	return a, err
}

// ArtistTopTracks returns the artist's top tracks. GET
// /artists/{id}/top-tracks was removed for Development-mode / Personal
// tier apps in February 2026; when it answers 403/404 this falls back
// (and keeps falling back) to a track search for the artist's name,
// filtered to tracks credited to the artist.
func (c *Client) ArtistTopTracks(ctx context.Context, id string) ([]Track, error) {
	if !c.topTracksGone.Load() {
		q := url.Values{}
		q.Set("market", marketFromToken)
		var raw struct {
			Tracks []*rawTrack `json:"tracks"`
		}
		err := c.get(ctx, fmt.Sprintf(pathArtistTopTracks, esc(id)), q, &raw)
		if err == nil {
			out := make([]Track, 0, len(raw.Tracks))
			for _, t := range raw.Tracks {
				if t != nil {
					out = append(out, t.toTrack())
				}
			}
			return out, nil
		}
		if !IsStatus(err, http.StatusForbidden, http.StatusNotFound, http.StatusGone) {
			return nil, err
		}
		// Distinguish "endpoint gone" from "unknown artist" below.
		tracks, ferr := c.artistTopTracksFallback(ctx, id)
		if ferr != nil {
			return nil, err
		}
		c.topTracksGone.Store(true)
		return tracks, nil
	}
	return c.artistTopTracksFallback(ctx, id)
}

func (c *Client) artistTopTracksFallback(ctx context.Context, id string) ([]Track, error) {
	artist, err := c.Artist(ctx, id)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("q", `artist:"`+strings.ReplaceAll(artist.Name, `"`, ``)+`"`)
	q.Set("type", "track")
	q.Set("limit", strconv.Itoa(maxSearch))
	q.Set("market", marketFromToken)
	var raw rawSearch
	if err := c.get(ctx, pathSearch, q, &raw); err != nil {
		return nil, err
	}
	var out []Track
	if raw.Tracks == nil {
		return out, nil
	}
	want := IDFromURI(id)
	for _, rt := range raw.Tracks.Items {
		if rt == nil {
			continue
		}
		t := rt.toTrack()
		for _, a := range t.Artists {
			if a.ID == want {
				out = append(out, t)
				break
			}
		}
	}
	return out, nil
}

// ArtistAlbums lists albums and singles. limit is capped at 10, the
// documented maximum since 2026.
func (c *Client) ArtistAlbums(ctx context.Context, id string, offset, limit int) (Page[Album], error) {
	q := pageQuery(offset, limit, maxArtistAlbums)
	q.Set("include_groups", "album,single")
	q.Set("market", marketFromToken)
	var raw rawPage[Album]
	if err := c.get(ctx, fmt.Sprintf(pathArtistAlbums, esc(id)), q, &raw); err != nil {
		return Page[Album]{}, err
	}
	return mapPage(&raw, identity[Album]), nil
}

// --- edits (PUT/DELETE/GET /me/library with URIs, since Feb 2026) ---

func (c *Client) libraryEdit(ctx context.Context, method string, uris []string) error {
	for _, batch := range chunks(uris, maxLibraryURIs) {
		q := url.Values{}
		q.Set("uris", strings.Join(batch, ","))
		if err := c.do(ctx, method, pathLibrary, q, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func urisOf(kind string, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			out = append(out, toURI(kind, id))
		}
	}
	return out
}

func (c *Client) SaveTracks(ctx context.Context, ids ...string) error {
	return c.libraryEdit(ctx, http.MethodPut, urisOf("track", ids))
}

func (c *Client) RemoveTracks(ctx context.Context, ids ...string) error {
	return c.libraryEdit(ctx, http.MethodDelete, urisOf("track", ids))
}

// ContainsTracks reports, per id, whether it is in Liked Songs (batches
// of 40, the documented maximum of /me/library/contains).
func (c *Client) ContainsTracks(ctx context.Context, ids ...string) ([]bool, error) {
	out := make([]bool, 0, len(ids))
	for _, batch := range chunks(ids, maxLibraryURIs) {
		q := url.Values{}
		q.Set("uris", strings.Join(urisOf("track", batch), ","))
		var res []bool
		if err := c.get(ctx, pathLibraryContains, q, &res); err != nil {
			return nil, err
		}
		if len(res) != len(batch) {
			return nil, fmt.Errorf("spotify: contains: got %d results for %d ids", len(res), len(batch))
		}
		out = append(out, res...)
	}
	return out, nil
}

func (c *Client) SaveAlbum(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodPut, urisOf("album", []string{id}))
}
func (c *Client) RemoveAlbum(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodDelete, urisOf("album", []string{id}))
}
func (c *Client) FollowArtist(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodPut, urisOf("artist", []string{id}))
}
func (c *Client) UnfollowArtist(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodDelete, urisOf("artist", []string{id}))
}
func (c *Client) FollowPlaylist(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodPut, urisOf("playlist", []string{id}))
}
func (c *Client) UnfollowPlaylist(ctx context.Context, id string) error {
	return c.libraryEdit(ctx, http.MethodDelete, urisOf("playlist", []string{id}))
}

// AddToPlaylist appends track/episode URIs (batches of 100).
func (c *Client) AddToPlaylist(ctx context.Context, playlistID string, uris ...string) error {
	for _, batch := range chunks(uris, maxAddToPlaylist) {
		body := struct {
			URIs []string `json:"uris"`
		}{batch}
		if err := c.do(ctx, http.MethodPost, fmt.Sprintf(pathPlaylistItems, esc(playlistID)), nil, body, nil); err != nil {
			return err
		}
	}
	return nil
}

// RemoveFromPlaylist removes the given track/episode URIs from a playlist
// (DELETE /playlists/{id}/items, body {"items":[{"uri":...}], "snapshot_id"}).
// Every occurrence of a URI is removed. snapshotID may be "". It returns
// the playlist's new snapshot ID.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, snapshotID string, uris ...string) (string, error) {
	type item struct {
		URI string `json:"uri"`
	}
	snap := snapshotID
	for _, batch := range chunks(uris, maxRemoveFromPlaylist) {
		body := struct {
			Items      []item `json:"items"`
			SnapshotID string `json:"snapshot_id,omitempty"`
		}{SnapshotID: snap}
		for _, u := range batch {
			body.Items = append(body.Items, item{u})
		}
		var resp struct {
			SnapshotID string `json:"snapshot_id"`
		}
		if err := c.do(ctx, http.MethodDelete, fmt.Sprintf(pathPlaylistItems, esc(playlistID)), nil, body, &resp); err != nil {
			return snap, err
		}
		if resp.SnapshotID != "" {
			snap = resp.SnapshotID
		}
	}
	return snap, nil
}

// CreatePlaylist creates a playlist owned by the current user.
func (c *Client) CreatePlaylist(ctx context.Context, name, description string, public bool) (Playlist, error) {
	body := struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Public      bool   `json:"public"`
	}{name, description, public}
	var raw rawPlaylist
	if err := c.do(ctx, http.MethodPost, pathMyPlaylists, nil, body, &raw); err != nil {
		return Playlist{}, err
	}
	return raw.toPlaylist(), nil
}

// --- player (Web API side) ---

func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var raw struct {
		Devices []Device `json:"devices"`
	}
	if err := c.get(ctx, pathDevices, nil, &raw); err != nil {
		return nil, err
	}
	if raw.Devices == nil {
		raw.Devices = []Device{}
	}
	return raw.Devices, nil
}

type playOffset struct {
	URI string `json:"uri"`
}

type playBody struct {
	ContextURI string      `json:"context_uri,omitempty"`
	URIs       []string    `json:"uris,omitempty"`
	Offset     *playOffset `json:"offset,omitempty"`
}

// StartPlayback starts playback on deviceID. Either contextURI (with
// optional offsetURI naming the track to start at) or uris is set.
func (c *Client) StartPlayback(ctx context.Context, deviceID, contextURI, offsetURI string, uris []string) error {
	var q url.Values
	if deviceID != "" {
		q = url.Values{}
		q.Set("device_id", deviceID)
	}
	var body *playBody
	switch {
	case contextURI != "":
		body = &playBody{ContextURI: contextURI}
		// offset is only valid for album and playlist contexts.
		if offsetURI != "" && KindFromURI(contextURI) != "artist" {
			body.Offset = &playOffset{URI: offsetURI}
		}
	case len(uris) > 0:
		body = &playBody{URIs: uris}
		if offsetURI != "" {
			body.Offset = &playOffset{URI: offsetURI}
		}
	}
	if body == nil {
		return c.do(ctx, http.MethodPut, pathPlay, q, nil, nil)
	}
	return c.do(ctx, http.MethodPut, pathPlay, q, body, nil)
}

// TransferPlayback moves playback to deviceID.
func (c *Client) TransferPlayback(ctx context.Context, deviceID string, play bool) error {
	body := struct {
		DeviceIDs []string `json:"device_ids"`
		Play      bool     `json:"play"`
	}{[]string{deviceID}, play}
	return c.do(ctx, http.MethodPut, pathPlayer, nil, body, nil)
}
