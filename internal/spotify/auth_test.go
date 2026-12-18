package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPKCEChallengeRFC7636(t *testing.T) {
	// RFC 7636 Appendix B.
	got := pkceChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
	if want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"; got != want {
		t.Fatalf("challenge = %q, want %q", got, want)
	}
}

func TestAuthURL(t *testing.T) {
	a := NewAuthenticator(AuthConfig{ClientID: "cid", TokenPath: filepath.Join(t.TempDir(), "t.json"), AccountsURL: "https://acc.example"})
	raw, verifier, state, err := a.AuthURL()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(verifier); n < 43 || n > 128 {
		t.Fatalf("verifier length %d", n)
	}
	for _, r := range verifier {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~", r) {
			t.Fatalf("verifier has invalid char %q", r)
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "acc.example" || u.Path != "/authorize" {
		t.Fatalf("bad url %s", raw)
	}
	q := u.Query()
	checks := map[string]string{
		"client_id":             "cid",
		"response_type":         "code",
		"redirect_uri":          DefaultRedirectURI,
		"code_challenge_method": "S256",
		"code_challenge":        pkceChallenge(verifier),
		"state":                 state,
	}
	for k, v := range checks {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if !strings.Contains(q.Get("scope"), "user-library-modify") || !strings.Contains(q.Get("scope"), " ") {
		t.Errorf("scope = %q", q.Get("scope"))
	}
	if q.Get("code_verifier") != "" {
		t.Error("verifier leaked into authorize URL")
	}
	_, v2, s2, _ := a.AuthURL()
	if v2 == verifier || s2 == state {
		t.Error("verifier/state not random")
	}
	if _, _, _, err := NewAuthenticator(AuthConfig{}).AuthURL(); err == nil {
		t.Error("expected error without client ID")
	}
}

// fakeAccounts is a token endpoint.
type fakeAccounts struct {
	mu       sync.Mutex
	calls    int
	forms    []url.Values
	respond  func(n int, form url.Values) (int, any)
	srv      *httptest.Server
	inFlight atomic.Int32
	maxConc  atomic.Int32
}

func newFakeAccounts(t *testing.T, respond func(n int, form url.Values) (int, any)) *fakeAccounts {
	f := &fakeAccounts{respond: respond}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("content-type %q", ct)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("PKCE token request must not send Authorization")
		}
		cur := f.inFlight.Add(1)
		for {
			m := f.maxConc.Load()
			if cur <= m || f.maxConc.CompareAndSwap(m, cur) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		f.inFlight.Add(-1)
		_ = r.ParseForm()
		f.mu.Lock()
		f.calls++
		n := f.calls
		f.forms = append(f.forms, r.PostForm)
		f.mu.Unlock()
		st, body := f.respond(n, r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(st)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAccounts) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func readTokenFile(t *testing.T, path string) Token {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tok Token
	if err := json.Unmarshal(b, &tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestTokenRefreshPersistAndRotate(t *testing.T) {
	acc := newFakeAccounts(t, func(n int, form url.Values) (int, any) {
		if form.Get("grant_type") != "refresh_token" || form.Get("client_id") != "cid" {
			return 400, map[string]string{"error": "invalid_request"}
		}
		switch n {
		case 1:
			if form.Get("refresh_token") != "r1" {
				return 400, map[string]string{"error": "invalid_grant"}
			}
			return 200, map[string]any{"access_token": "a2", "token_type": "Bearer", "expires_in": 3600, "refresh_token": "r2"}
		default:
			if form.Get("refresh_token") != "r2" {
				return 400, map[string]string{"error": "invalid_grant", "error_description": "wrong refresh token"}
			}
			return 200, map[string]any{"access_token": "a3", "token_type": "Bearer", "expires_in": 3600}
		}
	})
	dir := filepath.Join(t.TempDir(), "nested", "spotui")
	path := filepath.Join(dir, "token.json")
	a := NewAuthenticator(AuthConfig{ClientID: "cid", TokenPath: path, AccountsURL: acc.srv.URL})
	if a.LoggedIn() {
		t.Fatal("logged in without token")
	}
	if _, err := a.Token(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("err = %v, want ErrNotLoggedIn", err)
	}
	if err := a.Load(); err != nil { // missing file is fine
		t.Fatal(err)
	}
	// Seed: expires in 30s (< 60s margin) so it must refresh.
	if err := a.save(&Token{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().Add(30 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Load(); err != nil {
		t.Fatal(err)
	}
	if !a.LoggedIn() {
		t.Fatal("not logged in after load")
	}

	// Concurrent callers: exactly one refresh.
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := a.Token(context.Background())
			if err == nil && tok != "a2" {
				err = errors.New("got token " + tok)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if acc.count() != 1 {
		t.Fatalf("refresh calls = %d, want 1", acc.count())
	}
	saved := readTokenFile(t, path)
	if saved.AccessToken != "a2" || saved.RefreshToken != "r2" {
		t.Fatalf("persisted %+v", saved)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(path)
		if st.Mode().Perm() != 0o600 {
			t.Errorf("token perms %v", st.Mode().Perm())
		}
		dst, _ := os.Stat(dir)
		if dst.Mode().Perm() != 0o700 {
			t.Errorf("dir perms %v", dst.Mode().Perm())
		}
	}

	// Fresh token: no refresh.
	if tok, _ := a.Token(context.Background()); tok != "a2" || acc.count() != 1 {
		t.Fatalf("unexpected refresh: %s %d", tok, acc.count())
	}

	// Forced refresh with no rotation keeps r2.
	tok, err := a.forceRefresh(context.Background(), "a2")
	if err != nil || tok != "a3" {
		t.Fatalf("force refresh = %q, %v", tok, err)
	}
	saved = readTokenFile(t, path)
	if saved.AccessToken != "a3" || saved.RefreshToken != "r2" {
		t.Fatalf("persisted after non-rotating refresh %+v", saved)
	}
	// A stale force refresh (someone already refreshed) is a no-op.
	if tok, _ := a.forceRefresh(context.Background(), "a2"); tok != "a3" || acc.count() != 2 {
		t.Fatalf("stale force refresh: %q calls=%d", tok, acc.count())
	}

	// Logout removes the file.
	if err := a.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("token file still exists")
	}
	if a.LoggedIn() {
		t.Fatal("still logged in")
	}
}

func TestRefreshInvalidGrant(t *testing.T) {
	acc := newFakeAccounts(t, func(int, url.Values) (int, any) {
		return 400, map[string]string{"error": "invalid_grant", "error_description": "Refresh token revoked"}
	})
	a := NewAuthenticator(AuthConfig{ClientID: "cid", TokenPath: filepath.Join(t.TempDir(), "t.json"), AccountsURL: acc.srv.URL})
	a.setToken(&Token{AccessToken: "a", RefreshToken: "r", Expiry: time.Now().Add(-time.Hour)})
	_, err := a.Token(context.Background())
	if !errors.Is(err, ErrNotLoggedIn) || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("err = %v", err)
	}
}

func freeLoopbackPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func TestLoginSuccess(t *testing.T) {
	acc := newFakeAccounts(t, func(_ int, form url.Values) (int, any) {
		if form.Get("grant_type") != "authorization_code" {
			return 400, map[string]string{"error": "unsupported_grant_type"}
		}
		return 200, map[string]any{"access_token": "acc", "refresh_token": "ref", "expires_in": 3600, "token_type": "Bearer", "scope": "x"}
	})
	redirect := "http://" + freeLoopbackPort(t) + "/callback"
	path := filepath.Join(t.TempDir(), "cfg", "token.json")
	a := NewAuthenticator(AuthConfig{ClientID: "cid", RedirectURI: redirect, TokenPath: path, AccountsURL: acc.srv.URL})

	var challenge string
	var page string
	var status int
	err := a.Login(context.Background(), func(authURL string) {
		u, _ := url.Parse(authURL)
		q := u.Query()
		challenge = q.Get("code_challenge")
		// favicon and other paths are not the callback
		if resp, err := http.Get(strings.Replace(redirect, "/callback", "/favicon.ico", 1)); err == nil {
			if resp.StatusCode != 404 {
				t.Errorf("favicon status %d", resp.StatusCode)
			}
			resp.Body.Close()
		}
		resp, err := http.Get(q.Get("redirect_uri") + "?code=thecode&state=" + url.QueryEscape(q.Get("state")))
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		page, status = string(b), resp.StatusCode
	})
	if err != nil {
		t.Fatal(err)
	}
	if status != 200 || !strings.Contains(page, "logged in") {
		t.Fatalf("page %d %q", status, page)
	}
	acc.mu.Lock()
	form := acc.forms[0]
	acc.mu.Unlock()
	gotVerifier, gotCode, gotRedirect := form.Get("code_verifier"), form.Get("code"), form.Get("redirect_uri")
	if gotCode != "thecode" || gotRedirect != redirect || pkceChallenge(gotVerifier) != challenge {
		t.Fatalf("exchange code=%q redirect=%q verifier mismatch=%v", gotCode, gotRedirect, pkceChallenge(gotVerifier) != challenge)
	}
	if tok := readTokenFile(t, path); tok.AccessToken != "acc" || tok.RefreshToken != "ref" || tok.Expiry.Before(time.Now()) {
		t.Fatalf("saved %+v", tok)
	}
	if tok, err := a.Token(context.Background()); err != nil || tok != "acc" {
		t.Fatalf("Token() = %q, %v", tok, err)
	}
	// Server is shut down after login.
	if resp, err := http.Get(redirect); err == nil {
		resp.Body.Close()
		t.Fatal("callback server still running")
	}
}

func TestLoginStateMismatch(t *testing.T) {
	acc := newFakeAccounts(t, func(int, url.Values) (int, any) {
		return 200, map[string]any{"access_token": "acc", "refresh_token": "ref", "expires_in": 3600}
	})
	redirect := "http://" + freeLoopbackPort(t) + "/callback"
	a := NewAuthenticator(AuthConfig{ClientID: "cid", RedirectURI: redirect, TokenPath: filepath.Join(t.TempDir(), "t.json"), AccountsURL: acc.srv.URL})
	var status int
	err := a.Login(context.Background(), func(string) {
		resp, err := http.Get(redirect + "?code=evil&state=forged")
		if err != nil {
			t.Error(err)
			return
		}
		status = resp.StatusCode
		resp.Body.Close()
	})
	if err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Fatalf("err = %v", err)
	}
	if status != http.StatusBadRequest {
		t.Fatalf("status %d", status)
	}
	if acc.count() != 0 {
		t.Fatal("code was exchanged despite state mismatch")
	}
	if a.LoggedIn() {
		t.Fatal("logged in")
	}
}

func TestLoginContextCancel(t *testing.T) {
	redirect := "http://" + freeLoopbackPort(t) + "/callback"
	a := NewAuthenticator(AuthConfig{ClientID: "cid", RedirectURI: redirect, TokenPath: filepath.Join(t.TempDir(), "t.json")})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := a.Login(ctx, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoginDenied(t *testing.T) {
	redirect := "http://" + freeLoopbackPort(t) + "/callback"
	a := NewAuthenticator(AuthConfig{ClientID: "cid", RedirectURI: redirect, TokenPath: filepath.Join(t.TempDir(), "t.json")})
	err := a.Login(context.Background(), func(authURL string) {
		u, _ := url.Parse(authURL)
		resp, err := http.Get(redirect + "?error=access_denied&state=" + url.QueryEscape(u.Query().Get("state")))
		if err == nil {
			resp.Body.Close()
		}
	})
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenBrowserRejectsNonHTTP(t *testing.T) {
	if err := OpenBrowser("file:///etc/passwd"); err == nil {
		t.Fatal("expected error")
	}
}
