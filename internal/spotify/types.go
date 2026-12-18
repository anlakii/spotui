// Package spotify is a small Spotify Web API client (library, search,
// browsing, saving) with OAuth 2.0 PKCE login. Playback itself goes
// through Soloist; this package only browses and edits the user's data,
// plus StartPlayback for context+offset playback on a Connect device.
//
// CONTRACT FILE: owned by the integrator.
package spotify

import (
	"strings"
	"time"
)

type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// PickImage returns the URL of the smallest image at least minWidth wide,
// else the largest one, else "".
func PickImage(imgs []Image, minWidth int) string {
	best := ""
	bestW := 0
	largest, largestW := "", -1
	for _, im := range imgs {
		w := im.Width
		if w == 0 {
			w = 300 // unknown size: assume medium
		}
		if w > largestW {
			largest, largestW = im.URL, w
		}
		if w >= minWidth && (best == "" || w < bestW) {
			best, bestW = im.URL, w
		}
	}
	if best != "" {
		return best
	}
	return largest
}

type User struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	URI         string  `json:"uri"`
	Product     string  `json:"product"` // "premium", "free", ...
	Country     string  `json:"country"`
	Images      []Image `json:"images"`
	Followers   struct {
		Total int `json:"total"`
	} `json:"followers"`
}

func (u User) Name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.ID
}

type Artist struct {
	ID         string   `json:"id"`
	URI        string   `json:"uri"`
	Name       string   `json:"name"`
	Genres     []string `json:"genres,omitempty"`
	Images     []Image  `json:"images,omitempty"`
	Popularity int      `json:"popularity,omitempty"`
	Followers  struct {
		Total int `json:"total"`
	} `json:"followers"`
}

type Album struct {
	ID                   string   `json:"id"`
	URI                  string   `json:"uri"`
	Name                 string   `json:"name"`
	AlbumType            string   `json:"album_type"` // album, single, compilation
	Artists              []Artist `json:"artists"`
	Images               []Image  `json:"images"`
	ReleaseDate          string   `json:"release_date"`
	ReleaseDatePrecision string   `json:"release_date_precision"`
	TotalTracks          int      `json:"total_tracks"`
	Label                string   `json:"label,omitempty"`
	Genres               []string `json:"genres,omitempty"`
	Popularity           int      `json:"popularity,omitempty"`
	// Tracks is populated by Client.Album (first page only).
	Tracks Page[Track] `json:"tracks"`
}

// Year returns the release year, or "".
func (a Album) Year() string {
	if len(a.ReleaseDate) >= 4 {
		return a.ReleaseDate[:4]
	}
	return a.ReleaseDate
}

type Track struct {
	ID          string   `json:"id"`
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	Artists     []Artist `json:"artists"`
	Album       Album    `json:"album"` // may be zero for album-track listings
	DurationMS  int64    `json:"duration_ms"`
	Explicit    bool     `json:"explicit"`
	TrackNumber int      `json:"track_number"`
	DiscNumber  int      `json:"disc_number"`
	Popularity  int      `json:"popularity,omitempty"`
	IsPlayable  *bool    `json:"is_playable,omitempty"`
	IsLocal     bool     `json:"is_local"`
	Type        string   `json:"type"` // "track" or "episode"
	// AddedAt is set for saved tracks and playlist items.
	AddedAt time.Time `json:"-"`
	// PlayedAt is set for recently-played items.
	PlayedAt time.Time `json:"-"`
}

func (t Track) Duration() time.Duration { return time.Duration(t.DurationMS) * time.Millisecond }

// ArtistNames joins artist names with ", ".
func (t Track) ArtistNames() string {
	names := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// Playable is false only when the API says the track is unplayable.
func (t Track) Playable() bool { return t.IsPlayable == nil || *t.IsPlayable }

type Playlist struct {
	ID            string  `json:"id"`
	URI           string  `json:"uri"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Owner         User    `json:"owner"`
	Images        []Image `json:"images"`
	Public        bool    `json:"public"`
	Collaborative bool    `json:"collaborative"`
	SnapshotID    string  `json:"snapshot_id"`
	// TrackCount is the total number of items in the playlist.
	TrackCount int `json:"-"`
	Followers  int `json:"-"`
}

// Page is an offset-paginated list.
type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	// HasNext reports whether another page exists.
	HasNext bool `json:"-"`
}

// CursorPage is a cursor-paginated list (followed artists).
type CursorPage[T any] struct {
	Items []T    `json:"items"`
	Total int    `json:"total"`
	After string `json:"after"` // "" when no next page
}

type SearchResults struct {
	Tracks    Page[Track]    `json:"tracks"`
	Albums    Page[Album]    `json:"albums"`
	Artists   Page[Artist]   `json:"artists"`
	Playlists Page[Playlist] `json:"playlists"`
}

// Device is a Spotify Connect device as seen by the Web API.
type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	IsActive      bool   `json:"is_active"`
	IsRestricted  bool   `json:"is_restricted"`
	VolumePercent *int   `json:"volume_percent"`
}

// TimeRange for top items.
type TimeRange string

const (
	ShortTerm  TimeRange = "short_term"
	MediumTerm TimeRange = "medium_term"
	LongTerm   TimeRange = "long_term"
)

// IDFromURI returns the last ':'-separated part of a Spotify URI.
func IDFromURI(uri string) string {
	if i := strings.LastIndexByte(uri, ':'); i >= 0 {
		return uri[i+1:]
	}
	return uri
}

// KindFromURI returns the type part of "spotify:<kind>:<id>".
func KindFromURI(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) >= 3 {
		return parts[len(parts)-2]
	}
	return ""
}
