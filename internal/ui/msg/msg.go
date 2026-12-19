// Package msg holds the tea.Msg types UI packages use to talk to each
// other. Views never call the Player directly for actions that need app
// coordination; they emit these and the app shell handles them.
//
// CONTRACT: owned by the integrator. Additive changes only.
package msg

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// Cmd wraps a message in a tea.Cmd.
func Cmd(m tea.Msg) tea.Cmd { return func() tea.Msg { return m } }

// PageKind identifies a page/route.
type PageKind int

const (
	PageHome PageKind = iota
	PageSearch
	PageQueue
	PageLiked
	PageRecent
	PageTop
	PageAlbums    // saved albums
	PageArtists   // followed artists
	PagePlaylists // user's playlists
	PageDevice
	PageNowPlaying
	PageAlbum    // ID = album id
	PageArtist   // ID = artist id
	PagePlaylist // ID = playlist id
	PageRadio    // ID = seed track id, Seed = the track
	PageProfile  // ID = user id ("" = you)
)

// Route is a page plus its parameters.
type Route struct {
	Page PageKind
	ID   string
	Name string // display name hint while loading
	// Seed is the track a PageRadio route starts from.
	Seed *spotify.Track
}

// NavigateMsg pushes Route onto the navigation stack (or switches to it
// when it is a top-level sidebar page).
type NavigateMsg struct{ Route Route }

// BackMsg pops the navigation stack.
type BackMsg struct{}

// PlayTrackMsg plays Track. ContextURI is the album/playlist URI it was
// selected from ("" when none, backend.LikedSongsURI for Liked Songs).
// TrackURIs is the ordered list shown (for contexts Spotify can't start).
type PlayTrackMsg struct {
	Track      spotify.Track
	ContextURI string
	TrackURIs  []string
}

// PlayURIMsg plays an album/playlist/artist URI from the start.
type PlayURIMsg struct {
	URI  string
	Name string
}

// QueueTrackMsg adds tracks to the playback queue.
type QueueTrackMsg struct{ Tracks []spotify.Track }

// ToggleLikeMsg likes the track if not liked, else unlikes it.
type ToggleLikeMsg struct{ Track spotify.Track }

// AddToPlaylistMsg opens the playlist picker for Tracks.
type AddToPlaylistMsg struct{ Tracks []spotify.Track }

// RemoveFromPlaylistMsg asks to remove Tracks from Playlist. The app shell
// checks the user may edit it, asks for confirmation, calls the API and
// then broadcasts PlaylistTracksRemovedMsg.
type RemoveFromPlaylistMsg struct {
	Playlist spotify.Playlist
	Tracks   []spotify.Track
}

// PlaylistTracksRemovedMsg is broadcast after tracks were removed from a
// playlist, so pages showing it can drop the rows.
type PlaylistTracksRemovedMsg struct {
	PlaylistID string
	SnapshotID string
	IDs        []string
}

// SaveAlbumMsg saves (Save=true) or removes an album.
type SaveAlbumMsg struct {
	Album spotify.Album
	Save  bool
}

// FollowArtistMsg follows / unfollows an artist.
type FollowArtistMsg struct {
	Artist spotify.Artist
	Follow bool
}

// FollowPlaylistMsg follows / unfollows a playlist.
type FollowPlaylistMsg struct {
	Playlist spotify.Playlist
	Follow   bool
}

// LikedChangedMsg is broadcast after like state changed (so lists redraw).
type LikedChangedMsg struct {
	IDs   []string
	Liked bool
}

// CopyMsg asks the app to copy Text (a Spotify link) to the clipboard.
type CopyMsg struct{ Text string }

// ToastLevel is a toast's severity.
type ToastLevel int

const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarning
	ToastError
)

// ToastMsg shows a transient notification.
type ToastMsg struct {
	Level ToastLevel
	Text  string
}

// Toast returns a command that shows a toast.
func Toast(level ToastLevel, text string) tea.Cmd { return Cmd(ToastMsg{level, text}) }

// ErrMsg reports a failed operation as an error toast.
type ErrMsg struct {
	Op  string // e.g. "load playlist"
	Err error
}

// PlayerEventMsg wraps an event from backend.Player. The app shell
// forwards every one to the active page and to the now-playing bar after
// folding it into Common.State.
type PlayerEventMsg struct{ Event soloist.Event }

// TickMsg is sent ~4x per second while playing (progress interpolation,
// spinners). Components should not start their own tickers.
type TickMsg struct{}
