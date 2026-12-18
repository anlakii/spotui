package spotify

// STUB: owned by the "spotify" agent. Exported signatures are a contract.

import (
	"context"
	"time"
)

// Scopes requested at login.
var Scopes = []string{
	"user-read-private",
	"user-read-email",
	"user-library-read",
	"user-library-modify",
	"user-follow-read",
	"user-follow-modify",
	"user-read-recently-played",
	"user-top-read",
	"playlist-read-private",
	"playlist-read-collaborative",
	"playlist-modify-private",
	"playlist-modify-public",
	"user-read-playback-state",
	"user-modify-playback-state",
}

// Token is the persisted OAuth token.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	Scope        string    `json:"scope"`
	Expiry       time.Time `json:"expiry"`
}

// AuthConfig configures PKCE login.
type AuthConfig struct {
	ClientID string
	// RedirectURI must be registered in the Spotify app, e.g.
	// "http://127.0.0.1:8898/callback" (Spotify requires a loopback IP
	// literal, not "localhost").
	RedirectURI string
	// TokenPath is where the token JSON is stored (0600).
	TokenPath string
}

// Authenticator owns the token: loads/saves it and refreshes it.
type Authenticator struct{}

func NewAuthenticator(cfg AuthConfig) *Authenticator { return &Authenticator{} }

// LoggedIn reports whether a token (possibly expired but refreshable) is loaded.
func (a *Authenticator) LoggedIn() bool { return false }

// Load reads the stored token, if any. Missing file is not an error.
func (a *Authenticator) Load() error { return errNotImplemented }

// AuthURL builds the authorize URL (PKCE S256) and returns it with the
// verifier and state needed by Exchange.
func (a *Authenticator) AuthURL() (url, verifier, state string, err error) {
	return "", "", "", errNotImplemented
}

// Login runs the whole flow: starts a loopback server on RedirectURI's
// host:port, calls openURL(url) (open a browser; the URL is also meant to
// be shown to the user), waits for the callback (serving a small styled
// success page), exchanges the code and saves the token. Blocks until done
// or ctx is cancelled.
func (a *Authenticator) Login(ctx context.Context, openURL func(url string)) error {
	return errNotImplemented
}

// Token returns a valid access token, refreshing and persisting if needed.
func (a *Authenticator) Token(ctx context.Context) (string, error) { return "", errNotImplemented }

// Logout deletes the stored token.
func (a *Authenticator) Logout() error { return errNotImplemented }

// OpenBrowser opens url in the default browser on Windows, macOS and Linux.
func OpenBrowser(url string) error { return errNotImplemented }
