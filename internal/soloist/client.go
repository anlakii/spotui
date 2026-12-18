package soloist

// STUB: owned by the "soloist" agent. Exported signatures are a contract;
// implement the bodies, add unexported helpers freely.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// ErrNotConnected is returned by control methods while the WebSocket is
// not open (connecting, disconnected and waiting to retry, or closed).
var ErrNotConnected = errors.New("soloist: not connected")

// ErrClosed is returned by control methods after Close.
// errors.Is(ErrClosed, ErrNotConnected) is true.
var ErrClosed = fmt.Errorf("%w (client closed)", ErrNotConnected)

const (
	// EventBufferSize is the capacity of the Events channel.
	EventBufferSize = 256

	minBackoff     = 250 * time.Millisecond
	maxBackoff     = 5 * time.Second
	dialTimeout    = 5 * time.Second
	writeTimeout   = 5 * time.Second
	maxMessageSize = 32 << 20 // queue_changed with "all" entries can be big
)

// ClientOptions configures Dial.
type ClientOptions struct {
	// Addr is "host:port" of the WebSocket API. If empty, the client
	// discovers it from ws.addr/ws.port in DataDir before every (re)connect.
	Addr string
	// DataDir is used for discovery when Addr is empty. Empty means
	// DefaultDataDir().
	DataDir string
	// Reconnect makes the client retry with backoff after the connection
	// drops, emitting ConnectionEvent{State: ConnDisconnected} meanwhile.
	Reconnect bool
}

// Client is a WebSocket API client. It is safe for concurrent use.
// Control methods send a command and return once it is written to the
// socket; results arrive as events on Events().
//
// Event delivery: Events() is buffered (EventBufferSize). When the buffer
// is full, PositionSyncEvent values are dropped (they are superseded by
// the next sync anyway); every other event blocks the reader until the
// consumer catches up or Close is called. Consumers must therefore keep
// draining Events().
//
// Lifetime: the Events channel is closed exactly once, when the client
// stops for good: after Close, or — with Reconnect false — after the
// first connection attempt fails or the connection drops. The last event
// before the channel closes is ConnectionEvent{State: ConnClosed} (it is
// dropped only if the buffer is full at that moment).
type Client struct {
	opts   ClientOptions
	events chan Event

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{} // closed when the run loop has exited

	mu   sync.Mutex // guards conn and addr
	conn *websocket.Conn
	addr string

	connected atomic.Bool
	closed    atomic.Bool
	writeMu   sync.Mutex // serializes writes (and multi-command sequences)
	closeOnce sync.Once
}

// Dial starts the client. It returns immediately; the connection is made
// in the background and reported through ConnectionEvent values. After a
// successful (re)connect the client sends get_auth_state; the server also
// pushes auth_state and playback_state on connect.
//
// ctx bounds the client's whole lifetime: cancelling it has the same
// effect as Close (except that Close also waits for the loop to exit).
func Dial(ctx context.Context, opts ClientOptions) (*Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.Addr == "" && opts.DataDir == "" {
		opts.DataDir = DefaultDataDir()
		if opts.DataDir == "" {
			return nil, errors.New("soloist: no address given and no default data dir for discovery")
		}
	}
	cctx, cancel := context.WithCancel(ctx)
	c := &Client{
		opts:   opts,
		events: make(chan Event, EventBufferSize),
		ctx:    cctx,
		cancel: cancel,
		done:   make(chan struct{}),
		addr:   opts.Addr,
	}
	go c.run()
	return c, nil
}

// Events returns the event stream. It is closed after Close.
func (c *Client) Events() <-chan Event { return c.events }

// Addr returns the current endpoint, or "" when unknown.
func (c *Client) Addr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addr
}

// Connected reports whether the socket is currently open.
func (c *Client) Connected() bool { return c.connected.Load() }

// Close closes the connection and the Events channel. It is idempotent
// and waits for the background loop to finish.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.cancel()
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn != nil {
			// No close handshake: it can wait up to 5s on a wedged peer,
			// and Close must be fast (it runs on quit).
			_ = conn.CloseNow()
		}
	})
	<-c.done
	return nil
}

// ---------------------------------------------------------------------------
// Background loop

func (c *Client) run() {
	defer close(c.done)
	defer close(c.events)
	defer c.connected.Store(false)

	backoff := minBackoff
	var lastErr error
	for c.ctx.Err() == nil {
		c.emit(ConnectionEvent{State: ConnConnecting, Addr: c.Addr()})

		conn, addr, err := c.connect()
		if err != nil {
			lastErr = err
			if c.ctx.Err() != nil {
				break
			}
			if !c.opts.Reconnect {
				break
			}
			c.emit(ConnectionEvent{State: ConnDisconnected, Addr: addr, Err: err})
			if !c.sleep(backoff) {
				break
			}
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = minBackoff

		c.mu.Lock()
		c.conn = conn
		c.addr = addr
		c.mu.Unlock()
		c.connected.Store(true)
		c.emit(ConnectionEvent{State: ConnConnected, Addr: addr})

		// The server pushes auth_state on accept anyway; asking again makes
		// sure we get it even from servers that don't.
		_ = c.GetAuthState(c.ctx)

		err = c.readLoop(conn)

		c.connected.Store(false)
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
		_ = conn.CloseNow()

		lastErr = err
		if c.ctx.Err() != nil || !c.opts.Reconnect {
			break
		}
		c.emit(ConnectionEvent{State: ConnDisconnected, Addr: addr, Err: err})
		if !c.sleep(backoff) {
			break
		}
		backoff = min(backoff*2, maxBackoff)
	}

	final := ConnectionEvent{State: ConnClosed, Addr: c.Addr()}
	if !c.closed.Load() && c.ctx.Err() == nil {
		final.Err = lastErr
	}
	select {
	case c.events <- final:
	default:
	}
}

// connect resolves the address (re-discovering it when Addr is empty)
// and opens the WebSocket.
func (c *Client) connect() (*websocket.Conn, string, error) {
	addr := c.opts.Addr
	if addr == "" {
		a, err := Discover(c.opts.DataDir)
		if err != nil {
			return nil, "", fmt.Errorf("soloist: discover endpoint in %s: %w", c.opts.DataDir, err)
		}
		addr = a
		c.mu.Lock()
		c.addr = addr
		c.mu.Unlock()
	}
	dctx, cancel := context.WithTimeout(c.ctx, dialTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, "ws://"+addr, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, addr, fmt.Errorf("soloist: connect ws://%s: %w", addr, err)
	}
	conn.SetReadLimit(maxMessageSize)
	return conn, addr, nil
}

func (c *Client) readLoop(conn *websocket.Conn) error {
	for {
		typ, data, err := conn.Read(c.ctx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			continue
		}
		ev, err := decodeEvent(data)
		if err != nil {
			// Not JSON at all; surface it rather than dying.
			ev = UnknownEvent{Type: "", Raw: json.RawMessage(append([]byte(nil), data...))}
		}
		if !c.emit(ev) {
			return c.ctx.Err()
		}
	}
}

// emit delivers ev. PositionSyncEvent is dropped when the buffer is full;
// anything else waits for room or for shutdown. Returns false on shutdown.
func (c *Client) emit(ev Event) bool {
	select {
	case c.events <- ev:
		return true
	default:
	}
	if _, ok := ev.(PositionSyncEvent); ok {
		return true
	}
	select {
	case c.events <- ev:
		return true
	case <-c.ctx.Done():
		return false
	}
}

func (c *Client) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-c.ctx.Done():
		return false
	}
}

// ---------------------------------------------------------------------------
// Event decoding

type wireEvent struct {
	Type       string   `json:"type"`
	Command    string   `json:"command"`
	Message    string   `json:"message"`
	Item       Entity   `json:"item"`
	Status     Status   `json:"status"`
	Volume     int      `json:"volume"`
	IsActive   bool     `json:"is_active"`
	DeviceName string   `json:"device_name"`
	Context    Entity   `json:"context"`
	Options    Options  `json:"options"`
	Position   Position `json:"position"`
}

// decodeEvent turns one text frame into an Event. Every nested field is
// optional; type mismatches in individual fields are tolerated (the field
// keeps its zero value). Only frames that are not JSON objects fail.
func decodeEvent(data []byte) (Event, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	// encoding/json keeps decoding past a field whose JSON type does not
	// match (reporting only the first such error), so the partial result
	// is usable and the error is deliberately ignored.
	unmarshal := func(v any) { _ = json.Unmarshal(data, v) }
	switch head.Type {
	case "auth_state":
		var a AuthState
		unmarshal(&a)
		return AuthStateEvent{a}, nil
	case "playback_state":
		var s PlaybackState
		unmarshal(&s)
		return PlaybackStateEvent{s}, nil
	case "queue_changed":
		var q Queue
		unmarshal(&q)
		return QueueChangedEvent{q}, nil
	}

	var w wireEvent
	unmarshal(&w)
	switch head.Type {
	case "track_changed":
		return TrackChangedEvent{Item: w.Item}, nil
	case "playback_changed":
		return PlaybackChangedEvent{Status: w.Status}, nil
	case "volume_changed":
		return VolumeChangedEvent{Volume: w.Volume}, nil
	case "device_changed":
		return DeviceChangedEvent{IsActive: w.IsActive, DeviceName: w.DeviceName}, nil
	case "context_changed":
		return ContextChangedEvent{Context: w.Context}, nil
	case "options_changed":
		return OptionsChangedEvent{Options: w.Options}, nil
	case "position_sync":
		return PositionSyncEvent{Position: w.Position}, nil
	case "command_result":
		return CommandResultEvent{Command: w.Command}, nil
	case "error":
		return ErrorEvent{Message: w.Message}, nil
	default:
		return UnknownEvent{Type: head.Type, Raw: json.RawMessage(append([]byte(nil), data...))}, nil
	}
}

// ---------------------------------------------------------------------------
// Commands

type command map[string]any

func cmd(name string, kv ...any) command {
	m := command{"type": "command", "command": name}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// send writes the commands in order, holding the write lock for the whole
// sequence so multi-command operations (SetRepeat) are never interleaved.
// Each write has its own timeout. Note that a write that times out or is
// cancelled mid-frame closes the connection (coder/websocket semantics);
// the client then reconnects if Reconnect is set.
func (c *Client) send(ctx context.Context, cmds ...command) error {
	if ctx == nil {
		ctx = context.Background()
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	for _, m := range cmds {
		if c.closed.Load() {
			return ErrClosed
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()
		if conn == nil {
			return ErrNotConnected
		}
		data, err := json.Marshal(m)
		if err != nil {
			return fmt.Errorf("soloist: encode %v: %w", m["command"], err)
		}
		wctx, cancel := context.WithTimeout(ctx, writeTimeout)
		err = conn.Write(wctx, websocket.MessageText, data)
		cancel()
		if err != nil {
			return fmt.Errorf("soloist: send %v: %w", m["command"], err)
		}
	}
	return nil
}

func (c *Client) Play(ctx context.Context) error { return c.send(ctx, cmd("play")) }

func (c *Client) PlayURI(ctx context.Context, uri string) error {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return errors.New("soloist: play: empty uri")
	}
	return c.send(ctx, cmd("play", "uri", uri))
}

func (c *Client) Pause(ctx context.Context) error { return c.send(ctx, cmd("pause")) }
func (c *Client) Next(ctx context.Context) error  { return c.send(ctx, cmd("skip_next")) }
func (c *Client) Prev(ctx context.Context) error  { return c.send(ctx, cmd("skip_prev")) }

func (c *Client) Seek(ctx context.Context, positionMS int64) error {
	return c.send(ctx, cmd("seek", "position_ms", max(positionMS, 0)))
}

// SetVolume clamps volume to 0..100.
func (c *Client) SetVolume(ctx context.Context, volume int) error {
	return c.send(ctx, cmd("set_volume", "volume", min(max(volume, 0), 100)))
}

func (c *Client) SetShuffle(ctx context.Context, on bool) error {
	return c.send(ctx, cmd("set_shuffle", "enabled", on))
}

// SetRepeat sends the two-command sequence documented by Soloist:
// off: track=false, context=false; context: track=false, context=true;
// track: context=false, track=true.
func (c *Client) SetRepeat(ctx context.Context, mode RepeatMode) error {
	return c.send(ctx, repeatCommands(mode)...)
}

func repeatCommands(mode RepeatMode) []command {
	switch mode {
	case RepeatContext:
		return []command{
			cmd("set_repeat_track", "enabled", false),
			cmd("set_repeat_context", "enabled", true),
		}
	case RepeatTrack:
		return []command{
			cmd("set_repeat_context", "enabled", false),
			cmd("set_repeat_track", "enabled", true),
		}
	default: // RepeatOff, "" and anything unknown
		return []command{
			cmd("set_repeat_track", "enabled", false),
			cmd("set_repeat_context", "enabled", false),
		}
	}
}

// AddToQueue queues a track URI (track URIs only).
func (c *Client) AddToQueue(ctx context.Context, uri string) error {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return errors.New("soloist: add_to_queue: empty uri")
	}
	if p := strings.Split(uri, ":"); len(p) >= 2 {
		switch p[1] {
		case "album", "artist", "playlist", "show", "collection", "user":
			return fmt.Errorf("soloist: add_to_queue: only track URIs can be queued, got %q", uri)
		}
	}
	return c.send(ctx, cmd("add_to_queue", "uri", uri))
}

func (c *Client) Activate(ctx context.Context) error   { return c.send(ctx, cmd("activate")) }
func (c *Client) Deactivate(ctx context.Context) error { return c.send(ctx, cmd("deactivate")) }

// GetState requests a playback_state event.
func (c *Client) GetState(ctx context.Context) error { return c.send(ctx, cmd("get_state")) }

// GetQueue requests a queue_changed event; limit 0 means all.
func (c *Client) GetQueue(ctx context.Context, limit int) error {
	if limit > 0 {
		return c.send(ctx, cmd("get_queue", "limit", limit))
	}
	return c.send(ctx, cmd("get_queue"))
}

// GetAuthState requests an auth_state event.
func (c *Client) GetAuthState(ctx context.Context) error {
	return c.send(ctx, cmd("get_auth_state"))
}
