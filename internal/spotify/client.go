package spotify

// STUB: owned by the "spotify" agent. Exported signatures are a contract;
// implement the bodies and add unexported helpers / extra files freely.

import (
	"context"
	"errors"
	"image"
	"net/http"
)

var errNotImplemented = errors.New("spotify: not implemented")

// ErrNotLoggedIn is returned when no usable token is available.
var ErrNotLoggedIn = errors.New("spotify: not logged in")

// Client is a Web API client. Safe for concurrent use. It refreshes the
// access token automatically, retries 429 using Retry-After (max 3 tries),
// and returns *APIError for non-2xx responses.
type Client struct{}

// APIError is a Web API error response.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

// NewClient builds a client from an Authenticator holding a token.
// httpClient may be nil.
func NewClient(auth *Authenticator, httpClient *http.Client) *Client { return &Client{} }

func (c *Client) Me(ctx context.Context) (User, error) { return User{}, errNotImplemented }

// --- library ---

func (c *Client) MyPlaylists(ctx context.Context, offset, limit int) (Page[Playlist], error) {
	return Page[Playlist]{}, errNotImplemented
}
func (c *Client) Playlist(ctx context.Context, id string) (Playlist, error) {
	return Playlist{}, errNotImplemented
}

// PlaylistTracks lists playlist items (tracks and episodes; local files
// and null items skipped), with AddedAt set.
func (c *Client) PlaylistTracks(ctx context.Context, id string, offset, limit int) (Page[Track], error) {
	return Page[Track]{}, errNotImplemented
}
func (c *Client) SavedTracks(ctx context.Context, offset, limit int) (Page[Track], error) {
	return Page[Track]{}, errNotImplemented
}
func (c *Client) SavedAlbums(ctx context.Context, offset, limit int) (Page[Album], error) {
	return Page[Album]{}, errNotImplemented
}
func (c *Client) FollowedArtists(ctx context.Context, after string, limit int) (CursorPage[Artist], error) {
	return CursorPage[Artist]{}, errNotImplemented
}

// RecentlyPlayed returns up to limit (max 50) tracks, PlayedAt set.
func (c *Client) RecentlyPlayed(ctx context.Context, limit int) ([]Track, error) {
	return nil, errNotImplemented
}
func (c *Client) TopTracks(ctx context.Context, tr TimeRange, limit int) ([]Track, error) {
	return nil, errNotImplemented
}
func (c *Client) TopArtists(ctx context.Context, tr TimeRange, limit int) ([]Artist, error) {
	return nil, errNotImplemented
}

// --- browse ---

// Search queries track, album, artist and playlist at once.
func (c *Client) Search(ctx context.Context, query string, limit int) (SearchResults, error) {
	return SearchResults{}, errNotImplemented
}
func (c *Client) Album(ctx context.Context, id string) (Album, error) {
	return Album{}, errNotImplemented
}

// AlbumTracks returns album tracks with Track.Album filled from the album.
func (c *Client) AlbumTracks(ctx context.Context, id string, offset, limit int) (Page[Track], error) {
	return Page[Track]{}, errNotImplemented
}
func (c *Client) Artist(ctx context.Context, id string) (Artist, error) {
	return Artist{}, errNotImplemented
}
func (c *Client) ArtistTopTracks(ctx context.Context, id string) ([]Track, error) {
	return nil, errNotImplemented
}

// ArtistAlbums lists albums and singles.
func (c *Client) ArtistAlbums(ctx context.Context, id string, offset, limit int) (Page[Album], error) {
	return Page[Album]{}, errNotImplemented
}

// --- edits ---

func (c *Client) SaveTracks(ctx context.Context, ids ...string) error   { return errNotImplemented }
func (c *Client) RemoveTracks(ctx context.Context, ids ...string) error { return errNotImplemented }

// ContainsTracks reports, per id, whether it is in Liked Songs (batches of 50).
func (c *Client) ContainsTracks(ctx context.Context, ids ...string) ([]bool, error) {
	return nil, errNotImplemented
}
func (c *Client) SaveAlbum(ctx context.Context, id string) error        { return errNotImplemented }
func (c *Client) RemoveAlbum(ctx context.Context, id string) error      { return errNotImplemented }
func (c *Client) FollowArtist(ctx context.Context, id string) error     { return errNotImplemented }
func (c *Client) UnfollowArtist(ctx context.Context, id string) error   { return errNotImplemented }
func (c *Client) FollowPlaylist(ctx context.Context, id string) error   { return errNotImplemented }
func (c *Client) UnfollowPlaylist(ctx context.Context, id string) error { return errNotImplemented }
func (c *Client) AddToPlaylist(ctx context.Context, playlistID string, uris ...string) error {
	return errNotImplemented
}

// CreatePlaylist creates a playlist owned by the current user.
func (c *Client) CreatePlaylist(ctx context.Context, name, description string, public bool) (Playlist, error) {
	return Playlist{}, errNotImplemented
}

// --- player (Web API side) ---

func (c *Client) Devices(ctx context.Context) ([]Device, error) { return nil, errNotImplemented }

// StartPlayback starts playback on deviceID. Either contextURI (with
// optional offsetURI naming the track to start at) or uris is set.
func (c *Client) StartPlayback(ctx context.Context, deviceID, contextURI, offsetURI string, uris []string) error {
	return errNotImplemented
}

// TransferPlayback moves playback to deviceID.
func (c *Client) TransferPlayback(ctx context.Context, deviceID string, play bool) error {
	return errNotImplemented
}

// --- images ---

// Image downloads and decodes a JPEG/PNG image (cached in memory, LRU 256).
func (c *Client) Image(ctx context.Context, url string) (image.Image, error) {
	return nil, errNotImplemented
}
