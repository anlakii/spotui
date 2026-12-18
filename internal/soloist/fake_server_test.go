package soloist

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// fakeSoloist is a minimal Soloist WebSocket API server for tests (and for
// the fake daemon binary, see daemon_test.go).
type fakeSoloist struct {
	ln       net.Listener
	srv      *http.Server
	loggedIn bool

	mu    sync.Mutex
	conns map[*websocket.Conn]struct{}
	cmds  chan map[string]any
}

const fakePlaybackState = `{"type":"playback_state","status":"playing",
 "item":{"uri":"spotify:track:t1","entity_type":"track","decorations":{
   "identity":{"name":"Song One"},
   "visual_identity":{"cover":[{"url":"https://i/small","size":"small"},{"url":"https://i/large","size":"large"}]},
   "parent":{"entity":{"uri":"spotify:album:a1","entity_type":"album","decorations":{"identity":{"name":"Album One"}}}},
   "creators":[{"entity":{"uri":"spotify:artist:r1","entity_type":"artist","decorations":{"identity":{"name":"Artist One"}}}}],
   "playback":{"duration_ms":180000,"content_ratings":["explicit"]}}},
 "context":{"uri":"spotify:playlist:p1","entity_type":"playlist","decorations":{"identity":{"name":"PL"}}},
 "position":{"position_ms":1000,"timestamp_ms":1700000000000,"speed":1},
 "volume":55,"is_active":true,
 "options":{"shuffle":true,"repeat":"context","playback_speed":1,"modes":{"a":"b"}},
 "available_actions":{"pause":{},"seek":{"step_ms":15000},"skip_next":{}}}`

func fakeAuthState(loggedIn bool) string {
	b, _ := json.Marshal(map[string]any{
		"type": "auth_state", "logged_in": loggedIn, "is_active": true, "device_name": "fake-device",
	})
	return string(b)
}

const fakeQueue = `{"type":"queue_changed",
 "previous":[{"uid":"p0","source":"context","item":{"uri":"spotify:track:prev","entity_type":"track"}}],
 "upcoming":[{"uid":"u1","source":"queue","item":{"uri":"spotify:track:u1","entity_type":"track"}},
             {"uid":"u2","source":"context","item":{"uri":"spotify:track:u2","entity_type":"track"}},
             {"uid":"u3","source":"autoplay","item":{"uri":"spotify:track:u3","entity_type":"track"}}]}`

func newFakeSoloist(addr string, loggedIn bool) (*fakeSoloist, error) {
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	f := &fakeSoloist{
		ln:       ln,
		loggedIn: loggedIn,
		conns:    map[*websocket.Conn]struct{}{},
		cmds:     make(chan map[string]any, 4096),
	}
	f.srv = &http.Server{Handler: http.HandlerFunc(f.handle)}
	go func() { _ = f.srv.Serve(ln) }()
	return f, nil
}

func (f *fakeSoloist) Addr() string { return f.ln.Addr().String() }

func (f *fakeSoloist) handle(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20)
	f.mu.Lock()
	f.conns[c] = struct{}{}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.conns, c)
		f.mu.Unlock()
		_ = c.CloseNow()
	}()

	ctx := context.Background()
	write := func(s string) bool {
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, []byte(s)) == nil
	}
	if !write(fakeAuthState(f.loggedIn)) {
		return
	}
	if f.loggedIn && !write(fakePlaybackState) {
		return
	}
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			write(`{"type":"error","message":"invalid json"}`)
			continue
		}
		select {
		case f.cmds <- m:
		default:
		}
		name, _ := m["command"].(string)
		if m["type"] != "command" {
			write(`{"type":"error","message":"unknown message type"}`)
			continue
		}
		var reply string
		switch {
		case name == "get_auth_state":
			reply = fakeAuthState(f.loggedIn)
		case !f.loggedIn:
			reply = `{"type":"error","message":"command requires authentication"}`
		case name == "get_state":
			reply = fakePlaybackState
		case name == "get_queue":
			reply = fakeQueue
		case knownCommands[name]:
			b, _ := json.Marshal(map[string]any{"type": "command_result", "command": name})
			reply = string(b)
		default:
			reply = `{"type":"error","message":"unknown command"}`
		}
		if !write(reply) {
			return
		}
	}
}

var knownCommands = map[string]bool{
	"play": true, "pause": true, "skip_next": true, "skip_prev": true, "seek": true,
	"set_volume": true, "set_shuffle": true, "set_repeat_context": true,
	"set_repeat_track": true, "add_to_queue": true, "activate": true, "deactivate": true,
}

// Broadcast sends raw frames to every connected client, in order.
func (f *fakeSoloist) Broadcast(frames ...string) {
	f.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(f.conns))
	for c := range f.conns {
		conns = append(conns, c)
	}
	f.mu.Unlock()
	for _, c := range conns {
		for _, fr := range frames {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = c.Write(ctx, websocket.MessageText, []byte(fr))
			cancel()
		}
	}
}

// NumConns reports the number of open client connections.
func (f *fakeSoloist) NumConns() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.conns)
}

// Close stops listening and drops every connection.
func (f *fakeSoloist) Close() {
	_ = f.srv.Close()
	f.mu.Lock()
	for c := range f.conns {
		_ = c.CloseNow()
	}
	f.mu.Unlock()
}
