package spotify

import (
	"html"
	"time"
)

// Wire-format types. They tolerate both the pre-2026 and the current
// response shapes (e.g. playlist "tracks" vs "items", item "track" vs
// "item") and map into the contract types in types.go.

type rawPage[T any] struct {
	Items  []*T    `json:"items"`
	Total  int     `json:"total"`
	Offset int     `json:"offset"`
	Limit  int     `json:"limit"`
	Next   *string `json:"next"`
}

func (p *rawPage[T]) hasNext() bool { return p.Next != nil && *p.Next != "" }

// mapPage converts a raw page, dropping null items and items for which
// conv returns ok=false.
func mapPage[R, T any](p *rawPage[R], conv func(*R) (T, bool)) Page[T] {
	out := Page[T]{
		Items:   make([]T, 0, len(p.Items)),
		Total:   p.Total,
		Offset:  p.Offset,
		Limit:   p.Limit,
		HasNext: p.hasNext(),
	}
	for _, it := range p.Items {
		if it == nil {
			continue
		}
		if v, ok := conv(it); ok {
			out.Items = append(out.Items, v)
		}
	}
	return out
}

func identity[T any](v *T) (T, bool) { return *v, true }

// rawShow is the show of an episode.
type rawShow struct {
	ID        string  `json:"id"`
	URI       string  `json:"uri"`
	Name      string  `json:"name"`
	Publisher string  `json:"publisher"`
	Images    []Image `json:"images"`
}

// rawTrack decodes a TrackObject, SimplifiedTrackObject, LocalTrackObject
// or EpisodeObject.
type rawTrack struct {
	Track
	Show        *rawShow `json:"show"`
	Images      []Image  `json:"images"` // episodes
	ReleaseDate string   `json:"release_date"`
}

func (r *rawTrack) toTrack() Track {
	t := r.Track
	if t.Type == "" {
		t.Type = KindFromURI(t.URI)
		if t.Type == "" {
			t.Type = "track"
		}
	}
	if t.Type == "episode" {
		alb := Album{AlbumType: "show", Images: r.Images, ReleaseDate: r.ReleaseDate}
		if r.Show != nil {
			alb.ID, alb.URI, alb.Name = r.Show.ID, r.Show.URI, r.Show.Name
			if len(alb.Images) == 0 {
				alb.Images = r.Show.Images
			}
			artist := r.Show.Publisher
			if artist == "" {
				artist = r.Show.Name
			}
			if len(t.Artists) == 0 {
				t.Artists = []Artist{{ID: r.Show.ID, URI: r.Show.URI, Name: artist}}
			}
		}
		if alb.ReleaseDate != "" && len(alb.ReleaseDate) == 4 {
			alb.ReleaseDatePrecision = "year"
		}
		t.Album = alb
	}
	t.Album.Tracks = Page[Track]{}
	return t
}

func convTrack(r *rawTrack) (Track, bool) { return r.toTrack(), true }

type rawPlaylist struct {
	Playlist
	Items     *struct{ Total int } `json:"items"`  // current shape
	Tracks    *struct{ Total int } `json:"tracks"` // pre-2026 shape
	Followers *struct{ Total int } `json:"followers"`
}

func (r *rawPlaylist) toPlaylist() Playlist {
	p := r.Playlist
	switch {
	case r.Items != nil:
		p.TrackCount = r.Items.Total
	case r.Tracks != nil:
		p.TrackCount = r.Tracks.Total
	}
	if r.Followers != nil {
		p.Followers = r.Followers.Total
	}
	p.Description = html.UnescapeString(p.Description)
	return p
}

func convPlaylist(r *rawPlaylist) (Playlist, bool) { return r.toPlaylist(), true }

type rawPlaylistItem struct {
	AddedAt string    `json:"added_at"`
	IsLocal bool      `json:"is_local"`
	Item    *rawTrack `json:"item"`  // current
	Track   *rawTrack `json:"track"` // deprecated
}

func convPlaylistItem(r *rawPlaylistItem) (Track, bool) {
	it := r.Item
	if it == nil {
		it = r.Track
	}
	if it == nil || r.IsLocal || it.IsLocal {
		return Track{}, false
	}
	t := it.toTrack()
	if t.Type == "local" {
		return Track{}, false
	}
	t.AddedAt = parseTime(r.AddedAt)
	return t, true
}

type rawSavedTrack struct {
	AddedAt string    `json:"added_at"`
	Track   *rawTrack `json:"track"`
}

func convSavedTrack(r *rawSavedTrack) (Track, bool) {
	if r.Track == nil || r.Track.IsLocal {
		return Track{}, false
	}
	t := r.Track.toTrack()
	t.AddedAt = parseTime(r.AddedAt)
	return t, true
}

type rawSavedAlbum struct {
	AddedAt string    `json:"added_at"`
	Album   *rawAlbum `json:"album"`
}

func convSavedAlbum(r *rawSavedAlbum) (Album, bool) {
	if r.Album == nil {
		return Album{}, false
	}
	return r.Album.toAlbum(), true
}

type rawPlayHistory struct {
	Track    *rawTrack `json:"track"`
	PlayedAt string    `json:"played_at"`
}

// rawAlbum is an AlbumObject whose embedded tracks page needs Album
// back-filled and HasNext computed.
type rawAlbum struct {
	Album
	Tracks rawPage[rawTrack] `json:"tracks"`
}

func (r *rawAlbum) toAlbum() Album {
	a := r.Album
	a.Tracks = Page[Track]{}
	meta := a // without tracks
	a.Tracks = mapPage(&r.Tracks, func(rt *rawTrack) (Track, bool) {
		t := rt.toTrack()
		if t.Album.ID == "" {
			t.Album = meta
		}
		return t, true
	})
	return a
}

type rawFollowed struct {
	Artists struct {
		Items   []*Artist `json:"items"`
		Total   int       `json:"total"`
		Next    *string   `json:"next"`
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
	} `json:"artists"`
}

type rawSearch struct {
	Tracks    *rawPage[rawTrack]    `json:"tracks"`
	Albums    *rawPage[Album]       `json:"albums"`
	Artists   *rawPage[Artist]      `json:"artists"`
	Playlists *rawPage[rawPlaylist] `json:"playlists"`
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
