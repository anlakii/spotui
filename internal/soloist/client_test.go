package soloist

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"
)

const testTimeout = 5 * time.Second

func startFake(t *testing.T, loggedIn bool) *fakeSoloist {
	t.Helper()
	f, err := newFakeSoloist("", loggedIn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	return f
}

func dial(t *testing.T, opts ClientOptions) *Client {
	t.Helper()
	c, err := Dial(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// waitEvent returns the first event satisfying pred, failing on timeout or
// when the channel closes.
func waitEvent(t *testing.T, c *Client, what string, pred func(Event) bool) Event {
	t.Helper()
	deadline := time.After(testTimeout)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("events closed while waiting for %s", what)
			}
			if pred(ev) {
				return ev
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func isConn(state ConnState) func(Event) bool {
	return func(ev Event) bool {
		ce, ok := ev.(ConnectionEvent)
		return ok && ce.State == state
	}
}

func waitConnected(t *testing.T, c *Client) ConnectionEvent {
	t.Helper()
	return waitEvent(t, c, "connected", isConn(ConnConnected)).(ConnectionEvent)
}

func nextCmd(t *testing.T, f *fakeSoloist) map[string]any {
	t.Helper()
	select {
	case m := <-f.cmds:
		return m
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for a command")
		return nil
	}
}

// expectCmd skips the get_auth_state sent on connect.
func expectCmd(t *testing.T, f *fakeSoloist, want map[string]any) {
	t.Helper()
	for {
		got := nextCmd(t, f)
		if got["command"] == "get_auth_state" && want["command"] != "get_auth_state" {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("command = %v, want %v", got, want)
		}
		return
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func writeDiscovery(t *testing.T, dir, addr string) {
	t.Helper()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, wsAddrFile), []byte(host+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, wsPortFile), []byte(port+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClientConnectSequence(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})

	first := <-c.Events()
	if ce, ok := first.(ConnectionEvent); !ok || ce.State != ConnConnecting {
		t.Fatalf("first event = %#v, want connecting", first)
	}
	ce := waitConnected(t, c)
	if ce.Addr != f.Addr() || c.Addr() != f.Addr() {
		t.Fatalf("addr = %q / %q, want %q", ce.Addr, c.Addr(), f.Addr())
	}
	if !c.Connected() {
		t.Fatal("Connected() = false after connected event")
	}
	auth := waitEvent(t, c, "auth_state", func(ev Event) bool { _, ok := ev.(AuthStateEvent); return ok }).(AuthStateEvent)
	if !auth.LoggedIn || auth.DeviceName != "fake-device" || !auth.IsActive {
		t.Fatalf("auth = %+v", auth)
	}
	ps := waitEvent(t, c, "playback_state", func(ev Event) bool { _, ok := ev.(PlaybackStateEvent); return ok }).(PlaybackStateEvent)
	if ps.Item.Name() != "Song One" || ps.Volume != 55 || !ps.Playing() {
		t.Fatalf("playback state = %+v", ps.PlaybackState)
	}
	// The client asks for auth state after connecting.
	if m := nextCmd(t, f); m["command"] != "get_auth_state" || m["type"] != "command" {
		t.Fatalf("first command = %v, want get_auth_state", m)
	}
	waitEvent(t, c, "auth_state reply", func(ev Event) bool { _, ok := ev.(AuthStateEvent); return ok })
}

func TestClientCommands(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitConnected(t, c)
	ctx := context.Background()

	cases := []struct {
		name string
		call func() error
		want map[string]any
	}{
		{"play", func() error { return c.Play(ctx) }, map[string]any{"command": "play"}},
		{"play uri", func() error { return c.PlayURI(ctx, "spotify:album:x") }, map[string]any{"command": "play", "uri": "spotify:album:x"}},
		{"pause", func() error { return c.Pause(ctx) }, map[string]any{"command": "pause"}},
		{"next", func() error { return c.Next(ctx) }, map[string]any{"command": "skip_next"}},
		{"prev", func() error { return c.Prev(ctx) }, map[string]any{"command": "skip_prev"}},
		{"seek", func() error { return c.Seek(ctx, 12345) }, map[string]any{"command": "seek", "position_ms": 12345.0}},
		{"seek negative", func() error { return c.Seek(ctx, -5) }, map[string]any{"command": "seek", "position_ms": 0.0}},
		{"volume", func() error { return c.SetVolume(ctx, 42) }, map[string]any{"command": "set_volume", "volume": 42.0}},
		{"volume clamp", func() error { return c.SetVolume(ctx, 300) }, map[string]any{"command": "set_volume", "volume": 100.0}},
		{"shuffle", func() error { return c.SetShuffle(ctx, true) }, map[string]any{"command": "set_shuffle", "enabled": true}},
		{"queue", func() error { return c.AddToQueue(ctx, "spotify:track:abc") }, map[string]any{"command": "add_to_queue", "uri": "spotify:track:abc"}},
		{"activate", func() error { return c.Activate(ctx) }, map[string]any{"command": "activate"}},
		{"deactivate", func() error { return c.Deactivate(ctx) }, map[string]any{"command": "deactivate"}},
		{"get_state", func() error { return c.GetState(ctx) }, map[string]any{"command": "get_state"}},
		{"get_queue all", func() error { return c.GetQueue(ctx, 0) }, map[string]any{"command": "get_queue"}},
		{"get_queue limit", func() error { return c.GetQueue(ctx, 10) }, map[string]any{"command": "get_queue", "limit": 10.0}},
		{"get_auth_state", func() error { return c.GetAuthState(ctx) }, map[string]any{"command": "get_auth_state"}},
	}
	for _, tc := range cases {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		tc.want["type"] = "command"
		expectCmd(t, f, tc.want)
	}

	// Results arrive as events.
	if err := c.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, c, "command_result pause", func(ev Event) bool {
		r, ok := ev.(CommandResultEvent)
		return ok && r.Command == "pause"
	})
	if err := c.GetQueue(ctx, 0); err != nil {
		t.Fatal(err)
	}
	q := waitEvent(t, c, "queue", func(ev Event) bool { _, ok := ev.(QueueChangedEvent); return ok }).(QueueChangedEvent)
	if len(q.Upcoming) != 3 || len(q.Previous) != 1 || q.Upcoming[2].Source != "autoplay" {
		t.Fatalf("queue = %+v", q.Queue)
	}

	// Client-side validation.
	if err := c.AddToQueue(ctx, "spotify:album:x"); err == nil {
		t.Fatal("AddToQueue(album) succeeded")
	}
	if err := c.PlayURI(ctx, " "); err == nil {
		t.Fatal("PlayURI(empty) succeeded")
	}
}

func TestSetRepeatOrdering(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitConnected(t, c)
	ctx := context.Background()

	type step struct {
		cmd     string
		enabled bool
	}
	cases := []struct {
		mode RepeatMode
		want []step
	}{
		{RepeatOff, []step{{"set_repeat_track", false}, {"set_repeat_context", false}}},
		{RepeatContext, []step{{"set_repeat_track", false}, {"set_repeat_context", true}}},
		{RepeatTrack, []step{{"set_repeat_context", false}, {"set_repeat_track", true}}},
		{"", []step{{"set_repeat_track", false}, {"set_repeat_context", false}}},
	}
	for _, tc := range cases {
		if err := c.SetRepeat(ctx, tc.mode); err != nil {
			t.Fatal(err)
		}
		for _, s := range tc.want {
			expectCmd(t, f, map[string]any{"type": "command", "command": s.cmd, "enabled": s.enabled})
		}
	}

	// Concurrent SetRepeat calls must never interleave their pairs.
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mode := []RepeatMode{RepeatOff, RepeatContext, RepeatTrack}[i%3]
			if err := c.SetRepeat(ctx, mode); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for range 20 {
		a, b := nextCmd(t, f), nextCmd(t, f)
		pair := [4]any{a["command"], a["enabled"], b["command"], b["enabled"]}
		switch pair {
		case [4]any{"set_repeat_track", false, "set_repeat_context", false},
			[4]any{"set_repeat_track", false, "set_repeat_context", true},
			[4]any{"set_repeat_context", false, "set_repeat_track", true}:
		default:
			t.Fatalf("interleaved repeat commands: %v", pair)
		}
	}
}

func TestClientAuthError(t *testing.T) {
	f := startFake(t, false)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitConnected(t, c)
	auth := waitEvent(t, c, "auth_state", func(ev Event) bool { _, ok := ev.(AuthStateEvent); return ok }).(AuthStateEvent)
	if auth.LoggedIn {
		t.Fatal("logged in, want logged out")
	}
	if err := c.Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	ev := waitEvent(t, c, "error", func(ev Event) bool { _, ok := ev.(ErrorEvent); return ok }).(ErrorEvent)
	if ev.Message != "command requires authentication" {
		t.Fatalf("error = %q", ev.Message)
	}
	// Connection stays open.
	if err := c.GetAuthState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Connected() {
		t.Fatal("disconnected after error reply")
	}
}

func TestReconnectWithRediscovery(t *testing.T) {
	dir := t.TempDir()
	f1 := startFake(t, true)
	writeDiscovery(t, dir, f1.Addr())

	c := dial(t, ClientOptions{DataDir: dir, Reconnect: true})
	if got := waitConnected(t, c).Addr; got != f1.Addr() {
		t.Fatalf("connected to %q, want %q", got, f1.Addr())
	}

	f1.Close()
	ev := waitEvent(t, c, "disconnected", isConn(ConnDisconnected)).(ConnectionEvent)
	if ev.Err == nil {
		t.Fatal("disconnected event without error")
	}
	if err := c.Pause(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Pause while disconnected = %v, want ErrNotConnected", err)
	}

	// Soloist restarts on a different port and rewrites the files.
	f2 := startFake(t, true)
	writeDiscovery(t, dir, f2.Addr())
	if got := waitConnected(t, c).Addr; got != f2.Addr() {
		t.Fatalf("reconnected to %q, want %q", got, f2.Addr())
	}
	if err := c.Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	expectCmd(t, f2, map[string]any{"type": "command", "command": "pause"})
}

func TestReconnectSameAddr(t *testing.T) {
	f1 := startFake(t, true)
	addr := f1.Addr()
	c := dial(t, ClientOptions{Addr: addr, Reconnect: true})
	waitConnected(t, c)
	f1.Close()
	waitEvent(t, c, "disconnected", isConn(ConnDisconnected))
	f2, err := newFakeSoloist(addr, true)
	if err != nil {
		t.Skipf("cannot rebind %s: %v", addr, err)
	}
	t.Cleanup(f2.Close)
	waitConnected(t, c)
	waitEvent(t, c, "playback_state after reconnect", func(ev Event) bool { _, ok := ev.(PlaybackStateEvent); return ok })
}

func TestNoReconnectClosesEvents(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitConnected(t, c)
	f.Close()
	ev := waitEvent(t, c, "closed", isConn(ConnClosed)).(ConnectionEvent)
	if ev.Err == nil {
		t.Fatal("ConnClosed after drop should carry the error")
	}
	select {
	case _, ok := <-c.Events():
		if ok {
			t.Fatal("event after ConnClosed")
		}
	case <-time.After(testTimeout):
		t.Fatal("events not closed")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNoReconnectDialFailure(t *testing.T) {
	c := dial(t, ClientOptions{Addr: freeAddr(t)})
	ev := waitEvent(t, c, "closed", isConn(ConnClosed)).(ConnectionEvent)
	if ev.Err == nil {
		t.Fatal("want dial error")
	}
}

func TestNotConnectedAndClose(t *testing.T) {
	c := dial(t, ClientOptions{Addr: freeAddr(t), Reconnect: true})
	ev := waitEvent(t, c, "disconnected", isConn(ConnDisconnected)).(ConnectionEvent)
	if ev.Err == nil {
		t.Fatal("want dial error")
	}
	if c.Connected() {
		t.Fatal("Connected() = true")
	}
	if err := c.Play(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Play = %v, want ErrNotConnected", err)
	}

	// Concurrent, repeated Close.
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = c.Close() }()
	}
	wg.Wait()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	var last Event
	for ev := range c.Events() {
		last = ev
	}
	if ce, ok := last.(ConnectionEvent); !ok || ce.State != ConnClosed || ce.Err != nil {
		t.Fatalf("last event = %#v, want ConnClosed without error", last)
	}
	err := c.Play(context.Background())
	if !errors.Is(err, ErrClosed) || !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Play after Close = %v", err)
	}
}

func TestCloseWhileConnected(t *testing.T) {
	f := startFake(t, true)
	c, err := Dial(context.Background(), ClientOptions{Addr: f.Addr(), Reconnect: true})
	if err != nil {
		t.Fatal(err)
	}
	waitConnected(t, c)
	done := make(chan struct{})
	go func() { _ = c.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatal("Close hung")
	}
	for range c.Events() {
	}
	deadline := time.Now().Add(testTimeout)
	for f.NumConns() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.NumConns(); n != 0 {
		t.Fatalf("server still has %d connections", n)
	}
}

func TestDialContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c, err := Dial(ctx, ClientOptions{Addr: freeAddr(t), Reconnect: true})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	timeout := time.After(testTimeout)
	for {
		select {
		case _, ok := <-c.Events():
			if !ok {
				_ = c.Close()
				return
			}
		case <-timeout:
			t.Fatal("events not closed after ctx cancel")
		}
	}
}

func TestSlowConsumerDropsPositionSync(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitEvent(t, c, "playback_state", func(ev Event) bool { _, ok := ev.(PlaybackStateEvent); return ok })
	waitEvent(t, c, "auth reply", func(ev Event) bool { _, ok := ev.(AuthStateEvent); return ok })

	frames := make([]string, 0, 2*EventBufferSize+1)
	for i := range 2 * EventBufferSize {
		frames = append(frames, `{"type":"position_sync","position":{"position_ms":`+strconv.Itoa(i)+`,"timestamp_ms":1,"speed":1}}`)
	}
	frames = append(frames, `{"type":"volume_changed","volume":42}`)
	f.Broadcast(frames...) // does not block although nobody reads Events
	time.Sleep(200 * time.Millisecond)

	syncs := 0
	waitEvent(t, c, "volume after flood", func(ev Event) bool {
		switch e := ev.(type) {
		case PositionSyncEvent:
			syncs++
		case VolumeChangedEvent:
			return e.Volume == 42
		}
		return false
	})
	if syncs == 0 || syncs >= 2*EventBufferSize {
		t.Fatalf("got %d position syncs; expected some dropped", syncs)
	}
}

func TestLiveEventStream(t *testing.T) {
	f := startFake(t, true)
	c := dial(t, ClientOptions{Addr: f.Addr()})
	waitEvent(t, c, "playback_state", func(ev Event) bool { _, ok := ev.(PlaybackStateEvent); return ok })
	waitEvent(t, c, "auth reply", func(ev Event) bool { _, ok := ev.(AuthStateEvent); return ok })

	var frames []string
	var want []string
	for _, tc := range decodeCases {
		frames = append(frames, tc.in)
		want = append(want, reflect.TypeOf(tc.want).Name())
	}
	f.Broadcast(frames...)
	for i, w := range want {
		ev := waitEvent(t, c, w, func(Event) bool { return true })
		if got := reflect.TypeOf(ev).Name(); got != w {
			t.Fatalf("event %d = %s, want %s", i, got, w)
		}
	}
}
