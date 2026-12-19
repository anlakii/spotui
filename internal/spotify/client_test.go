package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testEnv struct {
	c      *Client
	auth   *Authenticator
	srv    *httptest.Server
	mu     sync.Mutex
	sleeps []time.Duration
}

func (e *testEnv) slept() []time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]time.Duration(nil), e.sleeps...)
}

// newEnv starts an API server with h and a client holding a valid token "tok".
func newEnv(t *testing.T, h http.HandlerFunc) *testEnv {
	t.Helper()
	e := &testEnv{}
	e.srv = httptest.NewServer(h)
	t.Cleanup(e.srv.Close)
	e.auth = NewAuthenticator(AuthConfig{ClientID: "cid", TokenPath: filepath.Join(t.TempDir(), "t.json")})
	e.auth.setToken(&Token{AccessToken: "tok", RefreshToken: "r", Expiry: time.Now().Add(time.Hour)})
	e.c = NewClient(e.auth, nil).WithBaseURL(e.srv.URL + "/v1/")
	e.c.sleep = func(ctx context.Context, d time.Duration) error {
		e.mu.Lock()
		e.sleeps = append(e.sleeps, d)
		e.mu.Unlock()
		return nil
	}
	return e
}

func writeJSON(w http.ResponseWriter, status int, s string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, s)
}

func TestRequestHeadersAndMe(t *testing.T) {
	UserAgent = "spotui/test"
	defer func() { UserAgent = "spotui/dev" }()
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tok" || r.Header.Get("User-Agent") != "spotui/test" {
			t.Errorf("headers %v", r.Header)
		}
		writeJSON(w, 200, `{"id":"u1","display_name":"","uri":"spotify:user:u1"}`)
	})
	u, err := e.c.Me(context.Background())
	if err != nil || u.ID != "u1" || u.Name() != "u1" {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestNotLoggedIn(t *testing.T) {
	a := NewAuthenticator(AuthConfig{ClientID: "x", TokenPath: filepath.Join(t.TempDir(), "t.json")})
	c := NewClient(a, nil)
	if _, err := c.Me(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewClient(nil, nil).Me(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("nil auth err = %v", err)
	}
}

func TestUnauthorizedRefreshRetry(t *testing.T) {
	var refreshes atomic.Int32
	acc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshes.Add(1)
		writeJSON(w, 200, `{"access_token":"new","expires_in":3600,"refresh_token":"r2"}`)
	}))
	defer acc.Close()
	var calls atomic.Int32
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer new" {
			writeJSON(w, 401, `{"error":{"status":401,"message":"The access token expired"}}`)
			return
		}
		writeJSON(w, 200, `{"id":"me"}`)
	})
	e.auth.accountsURL = acc.URL
	u, err := e.c.Me(context.Background())
	if err != nil || u.ID != "me" {
		t.Fatalf("%v %v", u, err)
	}
	if refreshes.Load() != 1 || calls.Load() != 2 {
		t.Fatalf("refreshes=%d calls=%d", refreshes.Load(), calls.Load())
	}
	// Persistent 401: only one refresh+retry, then *APIError.
	e2 := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 401, `{"error":{"status":401,"message":"Invalid access token"}}`)
	})
	e2.auth.accountsURL = acc.URL
	_, err = e2.c.Me(context.Background())
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 401 || ae.Message != "Invalid access token" {
		t.Fatalf("err = %#v", err)
	}
}

func TestRateLimitRetryAfter(t *testing.T) {
	var calls atomic.Int32
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "2")
			writeJSON(w, 429, `{"error":{"status":429,"message":"rate"}}`)
		case 2:
			w.Header().Set("Retry-After", "120")
			writeJSON(w, 429, `{"error":{"status":429,"message":"rate"}}`)
		default:
			writeJSON(w, 200, `{"id":"ok"}`)
		}
	})
	if _, err := e.c.Me(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := e.slept()
	if len(got) != 2 || got[0] != 2*time.Second || got[1] != 10*time.Second {
		t.Fatalf("sleeps %v", got)
	}

	// Always 429: gives up after 3 tries.
	var n atomic.Int32
	e2 := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		writeJSON(w, 429, `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`)
	})
	_, err := e2.c.Me(context.Background())
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 || ae.Reason != "QUOTA_EXCEEDED" || n.Load() != 3 {
		t.Fatalf("err=%v calls=%d", err, n.Load())
	}
	if len(e2.slept()) != 2 || e2.slept()[0] != time.Second {
		t.Fatalf("sleeps %v (default should be 1s)", e2.slept())
	}
}

func TestServerErrorRetry(t *testing.T) {
	var calls atomic.Int32
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			writeJSON(w, 502, `bad gateway`)
			return
		}
		writeJSON(w, 200, `{"id":"ok"}`)
	})
	if _, err := e.c.Me(context.Background()); err != nil || calls.Load() != 2 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
	// POST is not retried on 5xx.
	calls.Store(0)
	e2 := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeJSON(w, 500, `{"error":{"status":500,"message":"Server error"}}`)
	})
	err := e2.c.AddToPlaylist(context.Background(), "p1", "spotify:track:a")
	if !IsStatus(err, 500) || calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
}

func TestParseAPIError(t *testing.T) {
	cases := []struct {
		status int
		body   string
		msg    string
		reason string
	}{
		{404, `{"error":{"status":404,"message":"Resource not found"}}`, "Resource not found", ""},
		{403, `{"error":{"status":403,"message":"Player command failed: Premium required","reason":"PREMIUM_REQUIRED"}}`, "Player command failed: Premium required", "PREMIUM_REQUIRED"},
		{400, `{"error":"invalid_client","error_description":"Invalid client"}`, "Invalid client", "invalid_client"},
		{503, `<html>oops</html>`, "Service Unavailable", ""},
	}
	for _, c := range cases {
		e := parseAPIError(c.status, []byte(c.body))
		if e.Status != c.status || e.Message != c.msg || e.Reason != c.reason || e.Error() != c.msg {
			t.Errorf("%s -> %+v", c.body, e)
		}
	}
}

func TestMyPlaylistsPagination(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/me/playlists" || q.Get("limit") != "50" {
			t.Errorf("req %s", r.URL)
		}
		if q.Get("offset") == "" {
			writeJSON(w, 200, `{"items":[
				{"id":"p1","name":"New","description":"Tom &amp; Jerry&#x27;s","owner":{"id":"u"},"items":{"href":"x","total":12}},
				null,
				{"id":"p2","name":"Old","tracks":{"href":"x","total":7},"followers":{"total":3}}
			],"total":4,"offset":0,"limit":50,"next":"https://api.spotify.com/v1/me/playlists?offset=50"}`)
			return
		}
		writeJSON(w, 200, `{"items":[{"id":"p3","name":"Last"}],"total":4,"offset":50,"limit":50,"next":null}`)
	})
	p, err := e.c.MyPlaylists(context.Background(), 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasNext || p.Total != 4 || len(p.Items) != 2 {
		t.Fatalf("%+v", p)
	}
	if p.Items[0].TrackCount != 12 || p.Items[0].Description != "Tom & Jerry's" {
		t.Errorf("p1 %+v", p.Items[0])
	}
	if p.Items[1].TrackCount != 7 || p.Items[1].Followers != 3 {
		t.Errorf("p2 %+v", p.Items[1])
	}
	p, err = e.c.MyPlaylists(context.Background(), 50, 50)
	if err != nil || p.HasNext || p.Offset != 50 || len(p.Items) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
}

const playlistItemsJSON = `{"href":"x","limit":100,"offset":0,"total":7,"next":null,"items":[
 {"added_at":"2024-05-01T10:00:00Z","is_local":false,"item":{"type":"track","id":"t1","uri":"spotify:track:t1","name":"New Shape","duration_ms":1000,"is_playable":false,
   "artists":[{"id":"a1","name":"A1"}],"album":{"id":"al1","name":"Alb","images":[{"url":"i","width":64,"height":64}]}}},
 {"added_at":"2023-01-02T03:04:05Z","is_local":false,"track":{"type":"track","id":"t2","uri":"spotify:track:t2","name":"Old Shape","artists":[{"name":"A2"}]}},
 {"added_at":"2023-01-02T03:04:05Z","is_local":false,"item":{"type":"track","id":"t3","uri":"spotify:track:t3","name":"Both"},"track":{"type":"track","id":"t3","uri":"spotify:track:t3","name":"Both"}},
 {"added_at":"2023-01-02T03:04:05Z","is_local":false,"item":null,"track":null},
 {"added_at":"2023-01-02T03:04:05Z","is_local":true,"item":{"type":"track","uri":"spotify:local:x:y:z:1","name":"Local","is_local":true}},
 null,
 {"added_at":"2022-02-02T00:00:00Z","is_local":false,"item":{"type":"episode","id":"e1","uri":"spotify:episode:e1","name":"Ep 1","duration_ms":5000,
   "release_date":"2022-01-30","images":[{"url":"epimg","width":640,"height":640}],
   "show":{"id":"s1","uri":"spotify:show:s1","name":"The Show","publisher":"Pub Inc","images":[{"url":"showimg"}]}}}
]}`

func TestPlaylistTracksDecoding(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/playlists/pl1/items" || q.Get("additional_types") != "track,episode" || q.Get("market") != "from_token" || q.Get("limit") != "100" || q.Get("offset") != "" {
			t.Errorf("req %s", r.URL)
		}
		writeJSON(w, 200, playlistItemsJSON)
	})
	p, err := e.c.PlaylistTracks(context.Background(), "spotify:playlist:pl1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 4 || p.HasNext || p.Total != 7 {
		t.Fatalf("items=%d %+v", len(p.Items), p)
	}
	t1 := p.Items[0]
	if t1.Name != "New Shape" || t1.Type != "track" || t1.Playable() || t1.Album.Name != "Alb" ||
		!t1.AddedAt.Equal(time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("t1 %+v", t1)
	}
	if p.Items[1].Name != "Old Shape" || p.Items[1].AddedAt.Year() != 2023 || !p.Items[1].Playable() {
		t.Errorf("t2 %+v", p.Items[1])
	}
	if p.Items[2].ID != "t3" {
		t.Errorf("t3 %+v", p.Items[2])
	}
	ep := p.Items[3]
	if ep.Type != "episode" || ep.Album.Name != "The Show" || ep.Album.URI != "spotify:show:s1" ||
		ep.ArtistNames() != "Pub Inc" || PickImage(ep.Album.Images, 0) != "epimg" || ep.Duration() != 5*time.Second {
		t.Errorf("episode %+v", ep)
	}
}

func TestSavedAndRecentAndTop(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/me/tracks":
			writeJSON(w, 200, `{"items":[{"added_at":"2020-01-01T00:00:00Z","track":{"id":"t","uri":"spotify:track:t","name":"S"}},{"added_at":"x","track":null}],"total":1,"limit":20,"offset":0,"next":null}`)
		case "/v1/me/albums":
			writeJSON(w, 200, `{"items":[{"added_at":"2020-01-01T00:00:00Z","album":{"id":"al","name":"A","total_tracks":2,"tracks":{"items":[{"id":"x","name":"X"}],"total":2,"next":"n"}}}],"total":1,"next":null}`)
		case "/v1/me/player/recently-played":
			if r.URL.Query().Get("limit") != "50" {
				t.Errorf("limit %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, `{"items":[{"track":{"id":"t","name":"R"},"played_at":"2025-06-01T12:00:00.123Z"}],"next":null,"cursors":{}}`)
		case "/v1/me/top/tracks":
			if r.URL.Query().Get("time_range") != "short_term" {
				t.Errorf("time_range %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, `{"items":[{"id":"t1"},{"id":"t2"}],"next":null}`)
		case "/v1/me/top/artists":
			writeJSON(w, 200, `{"items":[{"id":"a1","name":"Art"}],"next":null}`)
		case "/v1/me/following":
			q := r.URL.Query()
			if q.Get("type") != "artist" {
				t.Errorf("type %q", q.Get("type"))
			}
			if q.Get("after") == "" {
				writeJSON(w, 200, `{"artists":{"items":[{"id":"a1"},{"id":"a2"}],"total":3,"next":"https://x/?after=a2","cursors":{"after":"a2"}}}`)
			} else {
				writeJSON(w, 200, `{"artists":{"items":[{"id":"a3"}],"total":3,"next":null,"cursors":{"after":"a3"}}}`)
			}
		default:
			t.Errorf("unexpected %s", r.URL)
			writeJSON(w, 404, `{}`)
		}
	})
	ctx := context.Background()
	st, err := e.c.SavedTracks(ctx, 0, 20)
	if err != nil || len(st.Items) != 1 || st.Items[0].AddedAt.Year() != 2020 || st.Items[0].Type != "track" {
		t.Fatalf("saved tracks %+v %v", st, err)
	}
	sa, err := e.c.SavedAlbums(ctx, 0, 20)
	if err != nil || len(sa.Items) != 1 || sa.Items[0].Name != "A" || !sa.Items[0].Tracks.HasNext || sa.Items[0].Tracks.Items[0].Album.ID != "al" {
		t.Fatalf("saved albums %+v %v", sa, err)
	}
	rp, err := e.c.RecentlyPlayed(ctx, 100)
	if err != nil || len(rp) != 1 || rp[0].PlayedAt.IsZero() {
		t.Fatalf("recent %+v %v", rp, err)
	}
	tt, err := e.c.TopTracks(ctx, ShortTerm, 10)
	if err != nil || len(tt) != 2 {
		t.Fatalf("top tracks %+v %v", tt, err)
	}
	ta, err := e.c.TopArtists(ctx, LongTerm, 10)
	if err != nil || len(ta) != 1 || ta[0].Name != "Art" {
		t.Fatalf("top artists %+v %v", ta, err)
	}
	fa, err := e.c.FollowedArtists(ctx, "", 2)
	if err != nil || len(fa.Items) != 2 || fa.After != "a2" || fa.Total != 3 {
		t.Fatalf("followed %+v %v", fa, err)
	}
	fa, err = e.c.FollowedArtists(ctx, fa.After, 2)
	if err != nil || len(fa.Items) != 1 || fa.After != "" {
		t.Fatalf("followed page 2 %+v %v", fa, err)
	}
}

func TestSearchDecoding(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/search" || q.Get("q") != "daft punk" || q.Get("type") != "track,album,artist,playlist" || q.Get("limit") != "10" {
			t.Errorf("req %s", r.URL)
		}
		writeJSON(w, 200, `{
		 "tracks":{"items":[{"id":"t1","name":"One More Time","artists":[{"id":"a","name":"Daft Punk"}],"album":{"name":"Discovery"}}],"total":100,"limit":10,"offset":0,"next":"n"},
		 "albums":{"items":[{"id":"al","name":"Discovery","album_type":"album","release_date":"2001-03-07"}],"total":1,"next":null},
		 "artists":{"items":[{"id":"a","name":"Daft Punk","genres":["french house"]}],"total":1,"next":null},
		 "playlists":{"items":[null,{"id":"p","name":"This Is Daft Punk","items":{"total":50}},null],"total":3,"next":null}}`)
	})
	res, err := e.c.Search(context.Background(), "daft punk", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tracks.Items) != 1 || !res.Tracks.HasNext || res.Tracks.Items[0].ArtistNames() != "Daft Punk" {
		t.Errorf("tracks %+v", res.Tracks)
	}
	if len(res.Albums.Items) != 1 || res.Albums.Items[0].Year() != "2001" || res.Albums.HasNext {
		t.Errorf("albums %+v", res.Albums)
	}
	if len(res.Artists.Items) != 1 || res.Artists.Items[0].Genres[0] != "french house" {
		t.Errorf("artists %+v", res.Artists)
	}
	if len(res.Playlists.Items) != 1 || res.Playlists.Items[0].TrackCount != 50 {
		t.Errorf("playlists %+v", res.Playlists)
	}
}

func TestContainsTracksBatching(t *testing.T) {
	var mu sync.Mutex
	var batches []int
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me/library/contains" || r.Method != http.MethodGet {
			t.Errorf("req %s %s", r.Method, r.URL)
		}
		uris := strings.Split(r.URL.Query().Get("uris"), ",")
		mu.Lock()
		batches = append(batches, len(uris))
		mu.Unlock()
		res := make([]bool, len(uris))
		for i, u := range uris {
			if !strings.HasPrefix(u, "spotify:track:") {
				t.Errorf("bad uri %q", u)
			}
			res[i] = strings.HasSuffix(u, "7") // ids ending in 7 are saved
		}
		b, _ := json.Marshal(res)
		writeJSON(w, 200, string(b))
	})
	ids := make([]string, 95)
	for i := range ids {
		ids[i] = "id" + string(rune('0'+i%10))
	}
	ids[3] = "spotify:track:already7"
	got, err := e.c.ContainsTracks(context.Background(), ids...)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 95 {
		t.Fatalf("len %d", len(got))
	}
	for i, v := range got {
		if want := strings.HasSuffix(ids[i], "7"); v != want {
			t.Fatalf("got[%d]=%v want %v", i, v, want)
		}
	}
	if len(batches) != 3 || batches[0] != 40 || batches[1] != 40 || batches[2] != 15 {
		t.Fatalf("batches %v", batches)
	}
	if res, err := e.c.ContainsTracks(context.Background()); err != nil || len(res) != 0 {
		t.Fatalf("empty: %v %v", res, err)
	}
}

func TestLibraryEdits(t *testing.T) {
	type call struct{ method, path, uris, body string }
	var mu sync.Mutex
	var calls []call
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls = append(calls, call{r.Method, r.URL.Path, r.URL.Query().Get("uris"), string(b)})
		mu.Unlock()
		switch {
		case r.URL.Path == "/v1/me/playlists" && r.Method == http.MethodPost:
			writeJSON(w, 201, `{"id":"np","name":"Mix","public":false,"items":{"total":0}}`)
		case strings.HasSuffix(r.URL.Path, "/items"):
			writeJSON(w, 201, `{"snapshot_id":"s"}`)
		default:
			w.WriteHeader(200)
		}
	})
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.c.SaveTracks(ctx, "a", "b"))
	must(e.c.RemoveTracks(ctx, "c"))
	must(e.c.SaveAlbum(ctx, "al"))
	must(e.c.RemoveAlbum(ctx, "al"))
	must(e.c.FollowArtist(ctx, "ar"))
	must(e.c.UnfollowArtist(ctx, "ar"))
	must(e.c.FollowPlaylist(ctx, "pl"))
	must(e.c.UnfollowPlaylist(ctx, "pl"))
	uris := make([]string, 150)
	for i := range uris {
		uris[i] = "spotify:track:x"
	}
	must(e.c.AddToPlaylist(ctx, "pl", uris...))
	pl, err := e.c.CreatePlaylist(ctx, "Mix", "desc", false)
	must(err)
	if pl.ID != "np" || pl.Public {
		t.Fatalf("created %+v", pl)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []call{
		{"PUT", "/v1/me/library", "spotify:track:a,spotify:track:b", ""},
		{"DELETE", "/v1/me/library", "spotify:track:c", ""},
		{"PUT", "/v1/me/library", "spotify:album:al", ""},
		{"DELETE", "/v1/me/library", "spotify:album:al", ""},
		{"PUT", "/v1/me/library", "spotify:artist:ar", ""},
		{"DELETE", "/v1/me/library", "spotify:artist:ar", ""},
		{"PUT", "/v1/me/library", "spotify:playlist:pl", ""},
		{"DELETE", "/v1/me/library", "spotify:playlist:pl", ""},
	}
	if len(calls) != len(want)+3 {
		t.Fatalf("calls %+v", calls)
	}
	for i, w := range want {
		if calls[i] != w {
			t.Errorf("call %d = %+v, want %+v", i, calls[i], w)
		}
	}
	var add struct{ URIs []string }
	_ = json.Unmarshal([]byte(calls[8].body), &add)
	if calls[8].path != "/v1/playlists/pl/items" || calls[8].method != "POST" || len(add.URIs) != 100 {
		t.Errorf("add batch 1 %+v", calls[8].path)
	}
	_ = json.Unmarshal([]byte(calls[9].body), &add)
	if len(add.URIs) != 50 {
		t.Errorf("add batch 2 len %d", len(add.URIs))
	}
	var cp map[string]any
	_ = json.Unmarshal([]byte(calls[10].body), &cp)
	if cp["name"] != "Mix" || cp["description"] != "desc" || cp["public"] != false {
		t.Errorf("create body %s", calls[10].body)
	}
}

func TestStartPlaybackBody(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	var queries []string
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		queries = append(queries, r.URL.RawQuery)
		mu.Unlock()
		if r.Method != http.MethodPut {
			t.Errorf("method %s", r.Method)
		}
		w.WriteHeader(204)
	})
	ctx := context.Background()
	if err := e.c.StartPlayback(ctx, "dev1", "spotify:album:al", "spotify:track:t2", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.c.StartPlayback(ctx, "", "", "", []string{"spotify:track:a", "spotify:track:b"}); err != nil {
		t.Fatal(err)
	}
	if err := e.c.StartPlayback(ctx, "dev1", "spotify:artist:ar", "spotify:track:t2", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.c.StartPlayback(ctx, "dev1", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.c.TransferPlayback(ctx, "dev2", true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	decode := func(s string) map[string]any {
		m := map[string]any{}
		_ = json.Unmarshal([]byte(s), &m)
		return m
	}
	b0 := decode(bodies[0])
	if b0["context_uri"] != "spotify:album:al" || b0["offset"].(map[string]any)["uri"] != "spotify:track:t2" || b0["uris"] != nil || queries[0] != "device_id=dev1" {
		t.Errorf("context body %s ?%s", bodies[0], queries[0])
	}
	b1 := decode(bodies[1])
	if b1["context_uri"] != nil || len(b1["uris"].([]any)) != 2 || b1["offset"] != nil || queries[1] != "" {
		t.Errorf("uris body %s ?%s", bodies[1], queries[1])
	}
	if b2 := decode(bodies[2]); b2["offset"] != nil || b2["context_uri"] != "spotify:artist:ar" {
		t.Errorf("artist body %s", bodies[2])
	}
	if bodies[3] != "" {
		t.Errorf("resume body %q", bodies[3])
	}
	b4 := decode(bodies[4])
	if b4["play"] != true || b4["device_ids"].([]any)[0] != "dev2" {
		t.Errorf("transfer body %s", bodies[4])
	}
}

func TestDevices(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, `{"devices":[{"id":"d","name":"Soloist","type":"Computer","is_active":true,"volume_percent":40}]}`)
	})
	d, err := e.c.Devices(context.Background())
	if err != nil || len(d) != 1 || !d[0].IsActive || *d[0].VolumePercent != 40 {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestAlbumAndAlbumTracks(t *testing.T) {
	var albumCalls atomic.Int32
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/albums/al":
			albumCalls.Add(1)
			writeJSON(w, 200, `{"id":"al","uri":"spotify:album:al","name":"Alb","images":[{"url":"cover","width":300}],"total_tracks":3,
				"tracks":{"items":[{"id":"t1","name":"One","track_number":1}],"total":3,"limit":1,"offset":0,"next":"n"}}`)
		case "/v1/albums/al/tracks":
			if r.URL.Query().Get("offset") != "1" || r.URL.Query().Get("limit") != "2" {
				t.Errorf("q %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, `{"items":[{"id":"t2","name":"Two","track_number":2},{"id":"t3","name":"Three","track_number":3}],"total":3,"limit":2,"offset":1,"next":null}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		p, err := e.c.AlbumTracks(ctx, "al", 1, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Items) != 2 || p.HasNext || p.Items[0].Album.Name != "Alb" || p.Items[1].Album.URI != "spotify:album:al" || p.Items[0].Type != "track" {
			t.Fatalf("%+v", p)
		}
		if len(p.Items[0].Album.Tracks.Items) != 0 {
			t.Fatal("album tracks embedded in track.Album")
		}
	}
	if albumCalls.Load() != 1 {
		t.Fatalf("album fetched %d times", albumCalls.Load())
	}
	a, err := e.c.Album(ctx, "spotify:album:al")
	if err != nil || !a.Tracks.HasNext || a.Tracks.Items[0].Album.Name != "Alb" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestArtistEndpoints(t *testing.T) {
	var topCalls atomic.Int32
	gone := true
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/artists/ar":
			writeJSON(w, 200, `{"id":"ar","name":"The \"Band\"","genres":["rock"]}`)
		case "/v1/artists/ar/top-tracks":
			topCalls.Add(1)
			if gone {
				writeJSON(w, 403, `{"error":{"status":403,"message":"Forbidden"}}`)
				return
			}
			writeJSON(w, 200, `{"tracks":[{"id":"t"}]}`)
		case "/v1/search":
			q := r.URL.Query()
			if q.Get("type") != "track" || q.Get("q") != `artist:"The Band"` {
				t.Errorf("fallback q %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, `{"tracks":{"items":[{"id":"t1","artists":[{"id":"ar"}]},{"id":"t2","artists":[{"id":"other"}]},{"id":"t3","artists":[{"id":"x"},{"id":"ar"}]}],"next":null}}`)
		case "/v1/artists/ar/albums":
			q := r.URL.Query()
			if q.Get("include_groups") != "album,single" || q.Get("limit") != "10" {
				t.Errorf("albums q %s", r.URL.RawQuery)
			}
			writeJSON(w, 200, `{"items":[{"id":"a1"}],"total":30,"limit":10,"offset":0,"next":"n"}`)
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	ctx := context.Background()
	a, err := e.c.Artist(ctx, "ar")
	if err != nil || a.Genres[0] != "rock" {
		t.Fatalf("%+v %v", a, err)
	}
	for i := 0; i < 2; i++ {
		tt, err := e.c.ArtistTopTracks(ctx, "ar")
		if err != nil || len(tt) != 2 || tt[0].ID != "t1" || tt[1].ID != "t3" {
			t.Fatalf("top tracks %+v %v", tt, err)
		}
	}
	if topCalls.Load() != 1 {
		t.Fatalf("top-tracks endpoint called %d times after it was found gone", topCalls.Load())
	}
	al, err := e.c.ArtistAlbums(ctx, "ar", 0, 50)
	if err != nil || !al.HasNext || len(al.Items) != 1 {
		t.Fatalf("%+v %v", al, err)
	}
}

func pngBytes(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageCache(t *testing.T) {
	data := pngBytes(t)
	var hits atomic.Int32
	release := make(chan struct{})
	img := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("bearer token sent to image host")
		}
		if r.URL.Path == "/slow.png" {
			<-release
		}
		if r.URL.Path == "/missing.png" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer img.Close()
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {})
	ctx := context.Background()

	// Concurrent loads of one URL are de-duplicated.
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			im, err := e.c.Image(ctx, img.URL+"/slow.png")
			if err == nil && im.Bounds().Dx() != 4 {
				err = errors.New("bad image")
			}
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	// Cached.
	if _, err := e.c.Image(ctx, img.URL+"/slow.png"); err != nil || hits.Load() != 1 {
		t.Fatalf("cache miss: %v hits=%d", err, hits.Load())
	}
	// Errors are not cached.
	for i := 0; i < 2; i++ {
		if _, err := e.c.Image(ctx, img.URL+"/missing.png"); !IsStatus(err, 404) {
			t.Fatalf("err %v", err)
		}
	}
	if hits.Load() != 3 {
		t.Fatalf("hits %d", hits.Load())
	}
	if _, err := e.c.Image(ctx, ""); err == nil {
		t.Fatal("empty url accepted")
	}
	// A cancelled caller doesn't break the shared load.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.c.Image(cctx, img.URL+"/other.png"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	// LRU bound.
	e.c.images.mu.Lock()
	n := e.c.images.cache.len()
	e.c.images.mu.Unlock()
	if n > imageCacheSize {
		t.Fatalf("cache size %d", n)
	}
}

func TestLRU(t *testing.T) {
	l := newLRU[string, int](2)
	l.add("a", 1)
	l.add("b", 2)
	l.get("a") // a is now most recent
	l.add("c", 3)
	if _, ok := l.get("b"); ok {
		t.Fatal("b should be evicted")
	}
	if v, ok := l.get("a"); !ok || v != 1 {
		t.Fatal("a missing")
	}
	if l.len() != 2 {
		t.Fatal("len")
	}
}

func TestRetryAfterParse(t *testing.T) {
	if d := retryAfter(""); d != time.Second {
		t.Error(d)
	}
	if d := retryAfter("3"); d != 3*time.Second {
		t.Error(d)
	}
	if d := retryAfter("9999"); d != 10*time.Second {
		t.Error(d)
	}
	if d := retryAfter(time.Now().Add(-time.Minute).UTC().Format(http.TimeFormat)); d != 0 {
		t.Error(d)
	}
}

func TestHelpers(t *testing.T) {
	if toURI("track", "abc") != "spotify:track:abc" || toURI("track", "spotify:episode:x") != "spotify:episode:x" {
		t.Fatal("toURI")
	}
	if esc("spotify:playlist:a/b") != "a%2Fb" {
		t.Fatal(esc("spotify:playlist:a/b"))
	}
	if got := chunks([]string{"a", "b", "c"}, 2); len(got) != 2 || len(got[1]) != 1 {
		t.Fatal(got)
	}
}

func TestRemoveFromPlaylistBody(t *testing.T) {
	type req struct {
		Items []struct {
			URI string `json:"uri"`
		} `json:"items"`
		SnapshotID string `json:"snapshot_id"`
	}
	var mu sync.Mutex
	var reqs []req
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || !strings.HasSuffix(r.URL.Path, "/playlists/pl1/items") {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var b req
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Errorf("decode: %v", err)
		}
		mu.Lock()
		reqs = append(reqs, b)
		n := len(reqs)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"snapshot_id":"snap-%d"}`, n+1)
	})
	uris := make([]string, 150)
	for i := range uris {
		uris[i] = fmt.Sprintf("spotify:track:t%d", i)
	}
	snap, err := e.c.RemoveFromPlaylist(context.Background(), "pl1", "snap-1", uris...)
	if err != nil {
		t.Fatal(err)
	}
	if snap != "snap-3" {
		t.Errorf("snapshot = %q, want snap-3", snap)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reqs) != 2 || len(reqs[0].Items) != 100 || len(reqs[1].Items) != 50 {
		t.Fatalf("batches: %d requests", len(reqs))
	}
	if reqs[0].SnapshotID != "snap-1" || reqs[1].SnapshotID != "snap-2" {
		t.Errorf("snapshots sent: %q, %q", reqs[0].SnapshotID, reqs[1].SnapshotID)
	}
	if reqs[0].Items[0].URI != "spotify:track:t0" || reqs[1].Items[49].URI != "spotify:track:t149" {
		t.Errorf("uris out of order")
	}
}

func TestRadioFallsBackToMix(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path+"?"+r.URL.Query().Get("q"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/recommendations"):
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"status":404,"message":"gone"}}`)
		case strings.HasSuffix(p, "/artists/a1/top-tracks"):
			fmt.Fprint(w, `{"tracks":[{"id":"s","uri":"spotify:track:s","name":"Seed","artists":[{"id":"a1","name":"Band"}]},{"id":"t1","uri":"spotify:track:t1","name":"One","artists":[{"id":"a1","name":"Band"}]},{"id":"t2","uri":"spotify:track:t2","name":"Two","artists":[{"id":"a1","name":"Band"}]}]}`)
		case strings.HasSuffix(p, "/artists/a1"):
			fmt.Fprint(w, `{"id":"a1","name":"Band","genres":["shoegaze"]}`)
		case strings.HasSuffix(p, "/search"):
			fmt.Fprint(w, `{"tracks":{"items":[{"id":"g1","uri":"spotify:track:g1","name":"Genre One","artists":[{"id":"x","name":"Other"}]},{"id":"t1","uri":"spotify:track:t1","name":"One","artists":[{"id":"a1","name":"Band"}]}],"total":2}}`)
		default:
			w.WriteHeader(404)
		}
	})
	seed := Track{ID: "s", URI: "spotify:track:s", Name: "Seed", Artists: []Artist{{ID: "a1", Name: "Band"}}}
	got, err := e.c.Radio(context.Background(), seed, 50)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, t := range got {
		ids = append(ids, t.ID)
	}
	if strings.Join(ids, ",") != "s,g1,t1,t2" {
		t.Fatalf("mix = %v", ids)
	}
	if !e.c.recsGone.Load() {
		t.Error("recommendations should be remembered as gone")
	}
	mu.Lock()
	n := len(paths)
	mu.Unlock()
	if _, err := e.c.Radio(context.Background(), seed, 50); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range paths[n:] {
		if strings.Contains(p, "/recommendations") {
			t.Error("second radio should skip /recommendations")
		}
	}
	for _, p := range paths {
		if strings.Contains(p, "/search") && !strings.Contains(p, `genre:"shoegaze"`) {
			t.Errorf("unexpected search %s", p)
		}
	}
}

func TestRadioUsesRecommendations(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/recommendations") {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		if q := r.URL.Query(); q.Get("seed_tracks") != "s" || q.Get("seed_artists") != "a1" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"tracks":[{"id":"r1","uri":"spotify:track:r1","name":"Rec","artists":[{"id":"b","name":"B"}]}]}`)
	})
	got, err := e.c.Radio(context.Background(), Track{ID: "s", URI: "spotify:track:s", Name: "Seed", Artists: []Artist{{ID: "a1", Name: "Band"}}}, 10)
	if err != nil || len(got) != 2 || got[0].ID != "s" || got[1].ID != "r1" {
		t.Fatalf("got %v, %v", got, err)
	}
}
