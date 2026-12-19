// Package backend defines what the UI needs from playback and from the
// music library, so the UI can run against Soloist + the Spotify Web API
// or against the offline demo backend.
//
// CONTRACT FILE: owned by the integrator.
package backend

import (
	"context"
	"image"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// Player controls playback. All methods are safe for concurrent use and
// return quickly (they only dispatch); state changes arrive on Events().
type Player interface {
	// Events streams soloist.Event values, including ConnectionEvent,
	// DaemonLogEvent and DaemonExitEvent. Closed on Close.
	Events() <-chan soloist.Event

	Play(ctx context.Context) error
	Pause(ctx context.Context) error
	// PlayURI plays a track, album, playlist, artist or episode URI.
	PlayURI(ctx context.Context, uri string) error
	// PlayInContext plays trackURI inside contextURI (album/playlist), so
	// that the rest of the context follows. contextURI may be "", or a
	// pseudo context (see LikedSongsURI); implementations fall back to
	// queueing when the Web API cannot start the context on this device.
	// trackURIs, when non-nil, is the ordered list the track came from,
	// used for contexts Spotify cannot play directly (Liked Songs, search
	// results, top tracks).
	PlayInContext(ctx context.Context, contextURI, trackURI string, trackURIs []string) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMS int64) error
	SetVolume(ctx context.Context, volume int) error
	SetShuffle(ctx context.Context, on bool) error
	SetRepeat(ctx context.Context, mode soloist.RepeatMode) error
	AddToQueue(ctx context.Context, uri string) error
	Activate(ctx context.Context) error
	RefreshState(ctx context.Context) error
	RefreshQueue(ctx context.Context, limit int) error

	// Info describes the playback backend for the status screen.
	Info() PlayerInfo
	Close() error
}

// LikedSongsURI is the pseudo context URI for the user's Liked Songs.
const LikedSongsURI = "spotify:collection:tracks"

// PlayerInfo is shown in the "Device" view.
type PlayerInfo struct {
	Backend    string // "soloist" or "demo"
	Managed    bool   // spotui started the daemon
	Binary     string
	Version    string
	DeviceName string
	WSAddr     string
	DataDir    string
	PID        int
	Logs       []soloist.DaemonLogEvent
}

// Library is the user's Spotify data. *spotify.Client implements it.
type Library interface {
	Me(ctx context.Context) (spotify.User, error)

	MyPlaylists(ctx context.Context, offset, limit int) (spotify.Page[spotify.Playlist], error)
	Playlist(ctx context.Context, id string) (spotify.Playlist, error)
	PlaylistTracks(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error)
	SavedTracks(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error)
	SavedAlbums(ctx context.Context, offset, limit int) (spotify.Page[spotify.Album], error)
	FollowedArtists(ctx context.Context, after string, limit int) (spotify.CursorPage[spotify.Artist], error)
	RecentlyPlayed(ctx context.Context, limit int) ([]spotify.Track, error)
	TopTracks(ctx context.Context, tr spotify.TimeRange, limit int) ([]spotify.Track, error)
	TopArtists(ctx context.Context, tr spotify.TimeRange, limit int) ([]spotify.Artist, error)

	Search(ctx context.Context, query string, limit int) (spotify.SearchResults, error)
	Album(ctx context.Context, id string) (spotify.Album, error)
	AlbumTracks(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Track], error)
	Artist(ctx context.Context, id string) (spotify.Artist, error)
	ArtistTopTracks(ctx context.Context, id string) ([]spotify.Track, error)
	ArtistAlbums(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Album], error)

	SaveTracks(ctx context.Context, ids ...string) error
	RemoveTracks(ctx context.Context, ids ...string) error
	ContainsTracks(ctx context.Context, ids ...string) ([]bool, error)
	SaveAlbum(ctx context.Context, id string) error
	RemoveAlbum(ctx context.Context, id string) error
	FollowArtist(ctx context.Context, id string) error
	UnfollowArtist(ctx context.Context, id string) error
	FollowPlaylist(ctx context.Context, id string) error
	UnfollowPlaylist(ctx context.Context, id string) error
	AddToPlaylist(ctx context.Context, playlistID string, uris ...string) error
	// RemoveFromPlaylist removes every occurrence of uris and returns the
	// playlist's new snapshot ID.
	RemoveFromPlaylist(ctx context.Context, playlistID, snapshotID string, uris ...string) (string, error)
	CreatePlaylist(ctx context.Context, name, description string, public bool) (spotify.Playlist, error)

	// Radio returns songs to play after seed (seed first): recommendations
	// where the API offers them, else a mix of the seed's artists and genres.
	Radio(ctx context.Context, seed spotify.Track, limit int) ([]spotify.Track, error)
	// User and UserPlaylists read another user's public profile; Spotify
	// answers 403/404 for Personal-tier apps.
	User(ctx context.Context, id string) (spotify.User, error)
	UserPlaylists(ctx context.Context, id string, offset, limit int) (spotify.Page[spotify.Playlist], error)

	Image(ctx context.Context, url string) (image.Image, error)
}

var _ Library = (*spotify.Client)(nil)
