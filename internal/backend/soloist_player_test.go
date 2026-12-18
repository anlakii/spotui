package backend

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

type fakeClient struct {
	mu     sync.Mutex
	events chan soloist.Event
	calls  []string
	closed bool
}

func newFakeClient() *fakeClient { return &fakeClient{events: make(chan soloist.Event, 16)} }

func (f *fakeClient) rec(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, s)
	return nil
}
func (f *fakeClient) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
func (f *fakeClient) Events() <-chan soloist.Event { return f.events }
func (f *fakeClient) Addr() string                 { return "127.0.0.1:1234" }
func (f *fakeClient) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.events)
	}
	return nil
}
func (f *fakeClient) Play(context.Context) error                { return f.rec("play") }
func (f *fakeClient) PlayURI(_ context.Context, u string) error { return f.rec("play " + u) }
func (f *fakeClient) Pause(context.Context) error               { return f.rec("pause") }
func (f *fakeClient) Next(context.Context) error                { return f.rec("next") }
func (f *fakeClient) Prev(context.Context) error                { return f.rec("prev") }
func (f *fakeClient) Seek(_ context.Context, ms int64) error {
	return f.rec(fmt.Sprint("seek ", ms))
}
func (f *fakeClient) SetVolume(_ context.Context, v int) error { return f.rec(fmt.Sprint("vol ", v)) }
func (f *fakeClient) SetShuffle(_ context.Context, on bool) error {
	return f.rec(fmt.Sprint("shuffle ", on))
}
func (f *fakeClient) SetRepeat(_ context.Context, m soloist.RepeatMode) error {
	return f.rec("repeat " + string(m))
}
func (f *fakeClient) AddToQueue(_ context.Context, u string) error { return f.rec("queue " + u) }
func (f *fakeClient) Activate(context.Context) error               { return f.rec("activate") }
func (f *fakeClient) GetState(context.Context) error               { return f.rec("state") }
func (f *fakeClient) GetQueue(_ context.Context, n int) error {
	return f.rec(fmt.Sprint("getqueue ", n))
}
func (f *fakeClient) GetAuthState(context.Context) error { return f.rec("auth") }

type startCall struct {
	device, context, offset string
	uris                    []string
}

type fakeWeb struct {
	mu         sync.Mutex
	devices    []spotify.Device
	devicesErr error
	failIDs    map[string]bool
	starts     []startCall
	deviceReqs int
}

func (w *fakeWeb) Devices(context.Context) ([]spotify.Device, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.deviceReqs++
	return w.devices, w.devicesErr
}

func (w *fakeWeb) StartPlayback(_ context.Context, id, ctxURI, offset string, uris []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.starts = append(w.starts, startCall{id, ctxURI, offset, uris})
	if w.failIDs[id] {
		return &spotify.APIError{Status: 404, Message: "Device not found"}
	}
	return nil
}

type fakeDaemon struct {
	logs    chan soloist.Event
	stopped bool
}

func (d *fakeDaemon) Addr() string               { return "127.0.0.1:1234" }
func (d *fakeDaemon) PID() int                   { return 42 }
func (d *fakeDaemon) Logs() <-chan soloist.Event { return d.logs }
func (d *fakeDaemon) RecentLogs() []soloist.DaemonLogEvent {
	return []soloist.DaemonLogEvent{{Line: "hi"}}
}
func (d *fakeDaemon) Stop() error { d.stopped = true; close(d.logs); return nil }

func tracks(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("spotify:track:t%03d", i)
	}
	return out
}

func TestURIWindow(t *testing.T) {
	list := tracks(250)
	w := uriWindow(list, list[10], maxPlaybackURIs)
	if len(w) != 100 || w[0] != list[10] || w[99] != list[109] {
		t.Errorf("window: len %d first %s last %s", len(w), w[0], w[len(w)-1])
	}
	w = uriWindow(list, list[240], maxPlaybackURIs)
	if len(w) != 10 || w[0] != list[240] {
		t.Errorf("tail window len %d", len(w))
	}
	if w := uriWindow(list, "spotify:track:zzz", 100); !reflect.DeepEqual(w, []string{"spotify:track:zzz"}) {
		t.Errorf("missing start: %v", w)
	}
	if w := uriWindow(nil, "spotify:track:a", 100); len(w) != 1 {
		t.Errorf("nil list: %v", w)
	}
}

func TestFollowingTracks(t *testing.T) {
	list := tracks(30)
	list[5] = "spotify:episode:e1"
	got := followingTracks(list, list[2], 20)
	if len(got) != 20 || got[0] != list[3] {
		t.Fatalf("got %v", got)
	}
	for _, u := range got {
		if u == "spotify:episode:e1" {
			t.Error("episode queued")
		}
	}
	if got := followingTracks(list, "nope", 20); got != nil {
		t.Errorf("unknown start: %v", got)
	}
}

func TestIsDirectContext(t *testing.T) {
	for uri, want := range map[string]bool{
		"spotify:album:x":    true,
		"spotify:playlist:x": true,
		"spotify:artist:x":   true,
		LikedSongsURI:        false,
		"":                   false,
		"spotify:track:x":    false,
		"search":             false,
	} {
		if got := isDirectContext(uri); got != want {
			t.Errorf("%q: got %v", uri, got)
		}
	}
}

func TestPlayInContextWebAlbum(t *testing.T) {
	c := newFakeClient()
	w := &fakeWeb{devices: []spotify.Device{{ID: "other", Name: "Phone"}, {ID: "dev1", Name: "SPOTUI (box)"}}}
	p := newSoloistPlayer(c, w, nil, "spotui (box)")
	defer p.Close()

	if err := p.PlayInContext(context.Background(), "spotify:album:a1", "spotify:track:t1", nil); err != nil {
		t.Fatal(err)
	}
	if len(w.starts) != 1 || !reflect.DeepEqual(w.starts[0], startCall{device: "dev1", context: "spotify:album:a1", offset: "spotify:track:t1"}) {
		t.Fatalf("starts %+v", w.starts)
	}
	// Second call uses the cached id.
	_ = p.PlayInContext(context.Background(), "spotify:playlist:p1", "spotify:track:t2", nil)
	if w.deviceReqs != 1 {
		t.Errorf("device list fetched %d times", w.deviceReqs)
	}
	if len(c.Calls()) != 0 {
		t.Errorf("soloist client used: %v", c.Calls())
	}
}

func TestPlayInContextLikedSongsWindow(t *testing.T) {
	c := newFakeClient()
	w := &fakeWeb{devices: []spotify.Device{{ID: "dev1", Name: "spotui"}}}
	p := newSoloistPlayer(c, w, nil, "spotui")
	defer p.Close()
	list := tracks(150)
	if err := p.PlayInContext(context.Background(), LikedSongsURI, list[20], list); err != nil {
		t.Fatal(err)
	}
	s := w.starts[0]
	if s.context != "" || len(s.uris) != 100 || s.uris[0] != list[20] {
		t.Errorf("start %+v (len %d)", s.context, len(s.uris))
	}
}

func TestPlayInContextUsesAuthStateDeviceName(t *testing.T) {
	c := newFakeClient()
	w := &fakeWeb{devices: []spotify.Device{{ID: "dev9", Name: "Renamed"}}}
	p := newSoloistPlayer(c, w, nil, "spotui")
	defer p.Close()
	c.events <- soloist.AuthStateEvent{AuthState: soloist.AuthState{LoggedIn: true, DeviceName: "Renamed"}}
	select {
	case <-p.Events():
	case <-time.After(time.Second):
		t.Fatal("event not forwarded")
	}
	if err := p.PlayInContext(context.Background(), "spotify:album:a", "spotify:track:t", nil); err != nil {
		t.Fatal(err)
	}
	if w.starts[0].device != "dev9" {
		t.Errorf("device %q", w.starts[0].device)
	}
}

func TestPlayInContextReResolvesStaleDevice(t *testing.T) {
	c := newFakeClient()
	w := &fakeWeb{devices: []spotify.Device{{ID: "old", Name: "spotui"}}, failIDs: map[string]bool{}}
	p := newSoloistPlayer(c, w, nil, "spotui")
	defer p.Close()
	ctx := context.Background()
	if err := p.PlayInContext(ctx, "spotify:album:a", "spotify:track:t", nil); err != nil {
		t.Fatal(err)
	}
	// The daemon restarted: old id is gone, a new one is listed.
	w.mu.Lock()
	w.failIDs["old"] = true
	w.devices = []spotify.Device{{ID: "new", Name: "spotui"}}
	w.mu.Unlock()
	if err := p.PlayInContext(ctx, "spotify:album:a", "spotify:track:t", nil); err != nil {
		t.Fatal(err)
	}
	last := w.starts[len(w.starts)-1]
	if last.device != "new" {
		t.Errorf("did not re-resolve: %+v", w.starts)
	}
}

func TestPlayInContextFallback(t *testing.T) {
	c := newFakeClient()
	w := &fakeWeb{devices: []spotify.Device{{ID: "x", Name: "someone else"}}}
	p := newSoloistPlayer(c, w, nil, "spotui")
	defer p.Close()
	list := tracks(40)
	err := p.PlayInContext(context.Background(), "spotify:album:a", list[3], list)
	if !errors.Is(err, ErrDegraded) {
		t.Fatalf("want ErrDegraded, got %v", err)
	}
	if !errors.Is(err, ErrDeviceNotFound) {
		t.Errorf("cause not wrapped: %v", err)
	}
	var de *DegradedError
	if !errors.As(err, &de) || de.Queued != 20 {
		t.Errorf("queued %+v", de)
	}
	calls := c.Calls()
	if calls[0] != "play "+list[3] || calls[1] != "queue "+list[4] || len(calls) != 21 {
		t.Errorf("calls %v", calls)
	}
}

func TestPlayInContextNoWeb(t *testing.T) {
	c := newFakeClient()
	p := newSoloistPlayer(c, nil, nil, "spotui")
	defer p.Close()
	err := p.PlayInContext(context.Background(), "", "spotify:track:a", []string{"spotify:track:a", "spotify:track:b"})
	var de *DegradedError
	if !errors.As(err, &de) || de.Cause != nil || de.Queued != 1 {
		t.Fatalf("err %v", err)
	}
	// Whole context, no track: Soloist plays it directly, no warning.
	if err := p.PlayInContext(context.Background(), "spotify:playlist:p", "", nil); err != nil {
		t.Fatal(err)
	}
	calls := c.Calls()
	if calls[len(calls)-1] != "play spotify:playlist:p" {
		t.Errorf("calls %v", calls)
	}
}

func TestEventsMergedAndClose(t *testing.T) {
	c := newFakeClient()
	d := &fakeDaemon{logs: make(chan soloist.Event, 4)}
	p := newSoloistPlayer(c, nil, d, "spotui")
	d.logs <- soloist.DaemonLogEvent{Line: "starting"}
	c.events <- soloist.VolumeChangedEvent{Volume: 30}
	got := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case ev := <-p.Events():
			got[fmt.Sprintf("%T", ev)] = true
		case <-time.After(time.Second):
			t.Fatal("timeout")
		}
	}
	if !got["soloist.DaemonLogEvent"] || !got["soloist.VolumeChangedEvent"] {
		t.Errorf("got %v", got)
	}
	info := p.Info()
	if !info.Managed || info.PID != 42 || len(info.Logs) != 1 || info.Backend != "soloist" {
		t.Errorf("info %+v", info)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if !d.stopped {
		t.Error("daemon not stopped")
	}
	select {
	case _, ok := <-p.Events():
		for ok {
			_, ok = <-p.Events()
		}
	case <-time.After(time.Second):
		t.Fatal("events not closed")
	}
	_ = p.Close() // idempotent
}

func TestKeepRunning(t *testing.T) {
	c := newFakeClient()
	d := &fakeDaemon{logs: make(chan soloist.Event, 4)}
	p := newSoloistPlayer(c, nil, d, "spotui")
	p.keepRunning = true
	p.Close()
	if d.stopped {
		t.Error("daemon stopped despite KeepRunning")
	}
}

func TestDelegation(t *testing.T) {
	c := newFakeClient()
	p := newSoloistPlayer(c, nil, nil, "")
	defer p.Close()
	ctx := context.Background()
	_ = p.Play(ctx)
	_ = p.SetVolume(ctx, 140)
	_ = p.SetRepeat(ctx, soloist.RepeatTrack)
	_ = p.RefreshQueue(ctx, 10)
	want := []string{"play", "vol 100", "repeat track", "getqueue 10"}
	if !reflect.DeepEqual(c.Calls(), want) {
		t.Errorf("calls %v", c.Calls())
	}
}
