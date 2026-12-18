package spotify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
	// literal, not "localhost"). Empty means DefaultRedirectURI.
	RedirectURI string
	// TokenPath is where the token JSON is stored (0600). Empty means
	// <UserConfigDir>/spotui/token.json.
	TokenPath string
	// AccountsURL overrides https://accounts.spotify.com (tests).
	AccountsURL string
	// HTTPClient is used for token requests; nil means a default client.
	HTTPClient *http.Client
}

// refreshMargin: a token with less than this left is refreshed first.
const refreshMargin = 60 * time.Second

// Authenticator owns the token: loads/saves it and refreshes it.
// Safe for concurrent use; refreshes are single-flight.
type Authenticator struct {
	cfg         AuthConfig
	accountsURL string
	hc          *http.Client
	now         func() time.Time

	mu  sync.Mutex // guards tok
	tok *Token

	refreshMu sync.Mutex // serialises refreshes (single flight)
}

func NewAuthenticator(cfg AuthConfig) *Authenticator {
	if cfg.RedirectURI == "" {
		cfg.RedirectURI = DefaultRedirectURI
	}
	if cfg.TokenPath == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			cfg.TokenPath = filepath.Join(dir, "spotui", "token.json")
		}
	}
	a := &Authenticator{
		cfg:         cfg,
		accountsURL: strings.TrimRight(cfg.AccountsURL, "/"),
		hc:          cfg.HTTPClient,
		now:         time.Now,
	}
	if a.accountsURL == "" {
		a.accountsURL = defaultAccountsBaseURL
	}
	if a.hc == nil {
		a.hc = &http.Client{Timeout: 30 * time.Second}
	}
	return a
}

// LoggedIn reports whether a token (possibly expired but refreshable) is loaded.
func (a *Authenticator) LoggedIn() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == nil {
		return false
	}
	return a.tok.RefreshToken != "" || (a.tok.AccessToken != "" && a.now().Before(a.tok.Expiry))
}

// Load reads the stored token, if any. Missing file is not an error.
func (a *Authenticator) Load() error {
	if a.cfg.TokenPath == "" {
		return nil
	}
	b, err := os.ReadFile(a.cfg.TokenPath)
	if errors.Is(err, os.ErrNotExist) {
		a.setToken(nil)
		return nil
	}
	if err != nil {
		return fmt.Errorf("spotify: read token: %w", err)
	}
	var t Token
	if err := json.Unmarshal(b, &t); err != nil {
		return fmt.Errorf("spotify: parse token file %s: %w", a.cfg.TokenPath, err)
	}
	if t.AccessToken == "" && t.RefreshToken == "" {
		a.setToken(nil)
		return nil
	}
	a.setToken(&t)
	return nil
}

// AuthURL builds the authorize URL (PKCE S256) and returns it with the
// verifier and state needed by Exchange.
func (a *Authenticator) AuthURL() (authURL, verifier, state string, err error) {
	if a.cfg.ClientID == "" {
		return "", "", "", errors.New("spotify: no client ID configured")
	}
	if verifier, err = randomString(64); err != nil { // 86 chars, within 43..128
		return "", "", "", err
	}
	if state, err = randomString(16); err != nil {
		return "", "", "", err
	}
	q := url.Values{}
	q.Set("client_id", a.cfg.ClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", a.cfg.RedirectURI)
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", pkceChallenge(verifier))
	q.Set("state", state)
	q.Set("scope", strings.Join(Scopes, " "))
	return a.accountsURL + pathAuthorize + "?" + q.Encode(), verifier, state, nil
}

// Exchange trades an authorization code for a token and saves it.
func (a *Authenticator) Exchange(ctx context.Context, code, verifier string) error {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", a.cfg.RedirectURI)
	form.Set("client_id", a.cfg.ClientID)
	form.Set("code_verifier", verifier)
	t, err := a.tokenRequest(ctx, form)
	if err != nil {
		return err
	}
	a.setToken(t)
	return a.save(t)
}

// Login runs the whole flow: starts a loopback server on RedirectURI's
// host:port, calls openURL(url) (open a browser; the URL is also meant to
// be shown to the user), waits for the callback (serving a small styled
// success page), exchanges the code and saves the token. Blocks until done
// or ctx is cancelled.
func (a *Authenticator) Login(ctx context.Context, openURL func(url string)) error {
	redir, err := url.Parse(a.cfg.RedirectURI)
	if err != nil || redir.Host == "" {
		return fmt.Errorf("spotify: invalid redirect URI %q", a.cfg.RedirectURI)
	}
	if redir.Scheme != "http" {
		return fmt.Errorf("spotify: redirect URI %q must use http:// on a loopback address", a.cfg.RedirectURI)
	}
	authURL, verifier, state, err := a.AuthURL()
	if err != nil {
		return err
	}
	host := redir.Host
	if redir.Port() == "" {
		host = net.JoinHostPort(redir.Hostname(), "80")
	}
	ln, err := net.Listen("tcp", host)
	if err != nil {
		return fmt.Errorf("spotify: cannot listen on %s for the login callback: %w", host, err)
	}
	cbPath := redir.Path
	if cbPath == "" {
		cbPath = "/"
	}

	result := make(chan error, 1)
	report := func(err error) {
		select {
		case result <- err:
		default:
		}
	}
	var once sync.Once
	mux := http.NewServeMux()
	mux.HandleFunc(cbPath, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cbPath {
			http.NotFound(w, r)
			return
		}
		handled := false
		once.Do(func() {
			handled = true
			err := a.handleCallback(ctx, r.URL.Query(), state, verifier)
			if err != nil {
				writeLoginPage(w, http.StatusBadRequest, false, err.Error())
			} else {
				writeLoginPage(w, http.StatusOK, true, "")
			}
			report(err)
		})
		if !handled {
			writeLoginPage(w, http.StatusGone, false, "This login link was already used. Return to your terminal.")
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			report(fmt.Errorf("spotify: login callback server: %w", err))
		}
	}()
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	if openURL != nil {
		openURL(authURL)
	}
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *Authenticator) handleCallback(ctx context.Context, q url.Values, wantState, verifier string) error {
	got := q.Get("state")
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(wantState)) != 1 {
		return errors.New("spotify: login failed: state mismatch (possible CSRF); please try again")
	}
	if e := q.Get("error"); e != "" {
		if e == "access_denied" {
			return errors.New("spotify: login cancelled: access was denied")
		}
		return fmt.Errorf("spotify: login failed: %s", e)
	}
	code := q.Get("code")
	if code == "" {
		return errors.New("spotify: login failed: no authorization code in callback")
	}
	return a.Exchange(ctx, code, verifier)
}

// Token returns a valid access token, refreshing and persisting if needed.
func (a *Authenticator) Token(ctx context.Context) (string, error) {
	t := a.current()
	if t == nil {
		return "", ErrNotLoggedIn
	}
	if t.AccessToken != "" && a.now().Add(refreshMargin).Before(t.Expiry) {
		return t.AccessToken, nil
	}
	return a.refresh(ctx, t.AccessToken, false)
}

// forceRefresh refreshes after the API rejected stale (e.g. on 401),
// unless another goroutine already replaced it.
func (a *Authenticator) forceRefresh(ctx context.Context, stale string) (string, error) {
	return a.refresh(ctx, stale, true)
}

func (a *Authenticator) refresh(ctx context.Context, seen string, force bool) (string, error) {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()

	t := a.current()
	if t == nil {
		return "", ErrNotLoggedIn
	}
	// Someone else refreshed while we waited for the lock.
	if t.AccessToken != seen && t.AccessToken != "" && a.now().Add(refreshMargin).Before(t.Expiry) {
		return t.AccessToken, nil
	}
	if !force && t.AccessToken != "" && a.now().Add(refreshMargin).Before(t.Expiry) {
		return t.AccessToken, nil
	}
	if t.RefreshToken == "" {
		return "", ErrNotLoggedIn
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", t.RefreshToken)
	form.Set("client_id", a.cfg.ClientID)
	nt, err := a.tokenRequest(ctx, form)
	if err != nil {
		return "", err
	}
	if nt.RefreshToken == "" { // not rotated: keep the old one
		nt.RefreshToken = t.RefreshToken
	}
	if nt.Scope == "" {
		nt.Scope = t.Scope
	}
	a.setToken(nt)
	if err := a.save(nt); err != nil {
		// The new token is usable in memory; persisting failed.
		return nt.AccessToken, err
	}
	return nt.AccessToken, nil
}

// Logout deletes the stored token.
func (a *Authenticator) Logout() error {
	a.setToken(nil)
	if a.cfg.TokenPath == "" {
		return nil
	}
	if err := os.Remove(a.cfg.TokenPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("spotify: remove token: %w", err)
	}
	return nil
}

func (a *Authenticator) current() *Token {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok == nil {
		return nil
	}
	t := *a.tok
	return &t
}

func (a *Authenticator) setToken(t *Token) {
	a.mu.Lock()
	a.tok = t
	a.mu.Unlock()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`

	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (a *Authenticator) tokenRequest(ctx context.Context, form url.Values) (*Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.accountsURL+pathToken, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	start := a.now()
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("spotify: token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("spotify: token response: %w", err)
	}
	var tr tokenResponse
	_ = json.Unmarshal(body, &tr)
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		msg := tr.ErrorDescription
		if msg == "" {
			msg = tr.Error
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		err := &APIError{Status: resp.StatusCode, Message: "spotify: token request failed: " + msg, Reason: tr.Error}
		if tr.Error == "invalid_grant" {
			return nil, fmt.Errorf("%w (%s); please log in again", ErrNotLoggedIn, msg)
		}
		return nil, err
	}
	exp := tr.ExpiresIn
	if exp <= 0 {
		exp = 3600
	}
	return &Token{
		AccessToken:  tr.AccessToken,
		RefreshToken: tr.RefreshToken,
		TokenType:    tr.TokenType,
		Scope:        tr.Scope,
		Expiry:       start.Add(time.Duration(exp) * time.Second),
	}, nil
}

// save writes the token atomically with 0600 permissions (dir 0700).
func (a *Authenticator) save(t *Token) error {
	if a.cfg.TokenPath == "" {
		return nil
	}
	dir := filepath.Dir(a.cfg.TokenPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("spotify: create token dir: %w", err)
	}
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".token-*.json")
	if err != nil {
		return fmt.Errorf("spotify: save token: %w", err)
	}
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	if err := f.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		f.Close()
		cleanup()
		return fmt.Errorf("spotify: save token: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		cleanup()
		return fmt.Errorf("spotify: save token: %w", err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return fmt.Errorf("spotify: save token: %w", err)
	}
	if err := os.Rename(tmp, a.cfg.TokenPath); err != nil {
		cleanup()
		return fmt.Errorf("spotify: save token: %w", err)
	}
	return nil
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("spotify: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// pkceChallenge is BASE64URL-NOPAD(SHA256(verifier)).
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// OpenBrowser opens url in the default browser on Windows, macOS and
// Linux. It never blocks waiting for the browser and never writes to the
// terminal.
func OpenBrowser(u string) error {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("spotify: refusing to open non-http URL")
	}
	var candidates [][]string
	switch runtime.GOOS {
	case "windows":
		candidates = [][]string{{"rundll32", "url.dll,FileProtocolHandler", u}}
	case "darwin":
		candidates = [][]string{{"open", u}}
	default: // linux, *bsd, ...
		candidates = [][]string{{"xdg-open", u}, {"x-www-browser", u}, {"www-browser", u}, {"wslview", u}}
	}
	var lastErr error
	for _, c := range candidates {
		path, err := exec.LookPath(c[0])
		if err != nil {
			lastErr = err
			continue
		}
		cmd := exec.Command(path, c[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
		if err := cmd.Start(); err != nil {
			lastErr = err
			continue
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("no browser opener found")
	}
	return fmt.Errorf("spotify: open browser: %w", lastErr)
}
