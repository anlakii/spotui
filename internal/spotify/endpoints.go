package spotify

// Every Web API path and documented limit lives here, so that the next
// Spotify API change is a one-file edit.
//
// Checked against developer.spotify.com on 2026-12-18, including the
// February 2026 Development Mode migration (playlist "tracks" -> "items",
// /me/library for save/remove/contains/follow, POST /me/playlists, search
// limit 10, artist albums limit 10, artist top tracks removed) and the
// December 2026 changelog (Development Mode renamed "Personal tier";
// some fields and "several" endpoints restored).

const (
	defaultAPIBaseURL      = "https://api.spotify.com/v1"
	defaultAccountsBaseURL = "https://accounts.spotify.com"

	// DefaultRedirectURI is used when AuthConfig.RedirectURI is empty.
	// Spotify requires a loopback IP literal (not "localhost") for http.
	DefaultRedirectURI = "http://127.0.0.1:8898/callback"

	pathAuthorize = "/authorize"
	pathToken     = "/api/token"

	pathMe              = "/me"
	pathMyPlaylists     = "/me/playlists" // GET list, POST create
	pathPlaylist        = "/playlists/%s" // GET
	pathPlaylistItems   = "/playlists/%s/items"
	pathSavedTracks     = "/me/tracks"    // GET only (PUT/DELETE moved to /me/library)
	pathSavedAlbums     = "/me/albums"    // GET only
	pathFollowing       = "/me/following" // GET ?type=artist (PUT/DELETE moved to /me/library)
	pathRecentlyPlayed  = "/me/player/recently-played"
	pathTopItems        = "/me/top/%s" // artists | tracks
	pathSearch          = "/search"
	pathAlbum           = "/albums/%s"
	pathAlbumTracks     = "/albums/%s/tracks"
	pathArtist          = "/artists/%s"
	pathArtistTopTracks = "/artists/%s/top-tracks" // removed for dev-mode/Personal apps in Feb 2026
	pathArtistAlbums    = "/artists/%s/albums"
	pathLibrary         = "/me/library"         // PUT save, DELETE remove ?uris=
	pathRecommendations = "/recommendations"    // deprecated; not for Personal-tier apps
	pathUser            = "/users/%s"           // not for Personal-tier apps since Feb 2026
	pathUserPlaylists   = "/users/%s/playlists" // ditto
	pathLibraryContains = "/me/library/contains"
	pathDevices         = "/me/player/devices"
	pathPlay            = "/me/player/play"
	pathPlayer          = "/me/player" // PUT transfer

	// marketFromToken makes the API apply the user's country, which also
	// populates is_playable via track relinking.
	marketFromToken = "from_token"

	maxMyPlaylists    = 50
	maxPlaylistItems  = 100
	maxSavedTracks    = 50
	maxSavedAlbums    = 50
	maxFollowed       = 50
	maxRecentlyPlayed = 50
	maxTopItems       = 50
	maxSearch         = 10 // was 50 before Feb 2026
	maxAlbumTracks    = 50
	maxArtistAlbums   = 10 // documented max (default 5) since 2026
	maxLibraryURIs    = 40 // /me/library and /me/library/contains
	maxAddToPlaylist  = 100
	// DELETE /playlists/{id}/items takes at most 100 {"uri"} objects.
	maxRemoveFromPlaylist = 100
	maxRecommendations    = 50

	// Retry policy.
	maxRateLimitTries = 3
	maxRetryAfter     = 10 // seconds
)
