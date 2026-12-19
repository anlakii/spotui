package spotify

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Radio returns a list of songs to play after seed, seed first.
//
// It asks GET /recommendations first. That endpoint is deprecated and
// unavailable to Personal-tier apps since 2026; when it answers 403/404/410
// Radio remembers that and builds a mix instead: the seed artists' top
// tracks interleaved with tracks of the lead artist's genres (or, without
// genres, a plain search for the artist's name).
func (c *Client) Radio(ctx context.Context, seed Track, limit int) ([]Track, error) {
	if limit <= 0 || limit > maxRecommendations {
		limit = maxRecommendations
	}
	if seed.ID != "" && !c.recsGone.Load() {
		recs, err := c.recommendations(ctx, seed, limit)
		switch {
		case err == nil && len(recs) > 0:
			return mixTracks(seed, limit, recs), nil
		case err != nil && !IsStatus(err, http.StatusForbidden, http.StatusNotFound, http.StatusGone):
			return nil, err
		case err != nil:
			c.recsGone.Store(true)
		}
	}
	return c.radioMix(ctx, seed, limit)
}

func (c *Client) recommendations(ctx context.Context, seed Track, limit int) ([]Track, error) {
	q := url.Values{}
	q.Set("seed_tracks", seed.ID)
	var artists []string
	for _, a := range seed.Artists {
		if a.ID != "" && len(artists) < 2 {
			artists = append(artists, a.ID)
		}
	}
	if len(artists) > 0 {
		q.Set("seed_artists", strings.Join(artists, ","))
	}
	q.Set("limit", strconv.Itoa(limit))
	q.Set("market", marketFromToken)
	var raw struct {
		Tracks []*rawTrack `json:"tracks"`
	}
	if err := c.get(ctx, pathRecommendations, q, &raw); err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(raw.Tracks))
	for _, t := range raw.Tracks {
		if t != nil {
			out = append(out, t.toTrack())
		}
	}
	return out, nil
}

func (c *Client) radioMix(ctx context.Context, seed Track, limit int) ([]Track, error) {
	var sources [][]Track
	var firstErr error
	keep := func(ts []Track, err error) {
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		sources = append(sources, ts)
	}
	var lead Artist
	n := 0
	for _, a := range seed.Artists {
		if a.ID == "" || n == 2 {
			continue
		}
		n++
		keep(c.ArtistTopTracks(ctx, a.ID))
		if lead.ID == "" {
			if full, err := c.Artist(ctx, a.ID); err == nil {
				lead = full
			}
		}
	}
	for i, g := range lead.Genres {
		if i == 2 {
			break
		}
		g = strings.ReplaceAll(g, `"`, ``)
		keep(c.searchTracks(ctx, `genre:"`+g+`"`, 0))
		keep(c.searchTracks(ctx, `genre:"`+g+`"`, maxSearch))
	}
	if len(lead.Genres) == 0 && len(seed.Artists) > 0 {
		keep(c.searchTracks(ctx, strings.ReplaceAll(seed.Artists[0].Name, `"`, ``), 0))
	}
	if len(sources) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return mixTracks(seed, limit, sources...), nil
}

func (c *Client) searchTracks(ctx context.Context, query string, offset int) ([]Track, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("type", "track")
	q.Set("limit", strconv.Itoa(maxSearch))
	if offset > 0 {
		q.Set("offset", strconv.Itoa(offset))
	}
	q.Set("market", marketFromToken)
	var raw rawSearch
	if err := c.get(ctx, pathSearch, q, &raw); err != nil {
		return nil, err
	}
	var out []Track
	if raw.Tracks != nil {
		for _, rt := range raw.Tracks.Items {
			if rt != nil {
				out = append(out, rt.toTrack())
			}
		}
	}
	return out, nil
}

// mixTracks puts seed first, then takes the sources in turn (one track
// from each), skipping duplicates (same ID, or same title and lead artist)
// and unplayable tracks, until limit songs.
func mixTracks(seed Track, limit int, sources ...[]Track) []Track {
	seen := map[string]bool{}
	var out []Track
	add := func(t Track) {
		k := strings.ToLower(t.Name)
		if len(t.Artists) > 0 {
			k += "\x00" + strings.ToLower(t.Artists[0].Name)
		}
		if (t.ID != "" && seen[t.ID]) || seen[k] || !t.Playable() || len(out) >= limit {
			return
		}
		seen[t.ID], seen[k] = true, true
		out = append(out, t)
	}
	if seed.ID != "" || seed.URI != "" {
		add(seed)
	}
	for i := 0; ; i++ {
		more := false
		for _, s := range sources {
			if i < len(s) {
				more = true
				add(s[i])
			}
		}
		if !more || len(out) >= limit {
			return out
		}
	}
}

// User returns a Spotify user's public profile (GET /users/{id}). Not
// available to Personal-tier apps since February 2026 (403/404).
func (c *Client) User(ctx context.Context, id string) (User, error) {
	var u User
	err := c.get(ctx, fmt.Sprintf(pathUser, esc(id)), nil, &u)
	return u, err
}

// UserPlaylists lists a user's public playlists (GET
// /users/{id}/playlists). Not available to Personal-tier apps since
// February 2026 (403/404).
func (c *Client) UserPlaylists(ctx context.Context, id string, offset, limit int) (Page[Playlist], error) {
	var raw rawPage[rawPlaylist]
	if err := c.get(ctx, fmt.Sprintf(pathUserPlaylists, esc(id)), pageQuery(offset, limit, maxMyPlaylists), &raw); err != nil {
		return Page[Playlist]{}, err
	}
	return mapPage(&raw, convPlaylist), nil
}
