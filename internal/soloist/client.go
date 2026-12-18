package soloist

// STUB: owned by the "soloist" agent. Exported signatures are a contract;
// implement the bodies, add unexported helpers freely.

import (
	"context"
	"errors"
)

var errNotImplemented = errors.New("soloist: not implemented")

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
type Client struct{}

// Dial starts the client. It returns immediately; the connection is made
// in the background and reported through ConnectionEvent values. After a
// successful (re)connect the client sends get_auth_state; the server also
// pushes auth_state and playback_state on connect.
func Dial(ctx context.Context, opts ClientOptions) (*Client, error) {
	return nil, errNotImplemented
}

// Events returns the event stream. It is closed after Close.
func (c *Client) Events() <-chan Event { return nil }

// Addr returns the current endpoint, or "" when unknown.
func (c *Client) Addr() string { return "" }

// Connected reports whether the socket is currently open.
func (c *Client) Connected() bool { return false }

// Close closes the connection and the Events channel.
func (c *Client) Close() error { return nil }

func (c *Client) Play(ctx context.Context) error                   { return errNotImplemented }
func (c *Client) PlayURI(ctx context.Context, uri string) error    { return errNotImplemented }
func (c *Client) Pause(ctx context.Context) error                  { return errNotImplemented }
func (c *Client) Next(ctx context.Context) error                   { return errNotImplemented }
func (c *Client) Prev(ctx context.Context) error                   { return errNotImplemented }
func (c *Client) Seek(ctx context.Context, positionMS int64) error { return errNotImplemented }
func (c *Client) SetVolume(ctx context.Context, volume int) error  { return errNotImplemented }
func (c *Client) SetShuffle(ctx context.Context, on bool) error    { return errNotImplemented }

// SetRepeat sends the two-command sequence documented by Soloist:
// off: track=false, context=false; context: track=false, context=true;
// track: context=false, track=true.
func (c *Client) SetRepeat(ctx context.Context, mode RepeatMode) error { return errNotImplemented }

// AddToQueue queues a track URI (track URIs only).
func (c *Client) AddToQueue(ctx context.Context, uri string) error { return errNotImplemented }
func (c *Client) Activate(ctx context.Context) error               { return errNotImplemented }
func (c *Client) Deactivate(ctx context.Context) error             { return errNotImplemented }

// GetState requests a playback_state event.
func (c *Client) GetState(ctx context.Context) error { return errNotImplemented }

// GetQueue requests a queue_changed event; limit 0 means all.
func (c *Client) GetQueue(ctx context.Context, limit int) error { return errNotImplemented }

// GetAuthState requests an auth_state event.
func (c *Client) GetAuthState(ctx context.Context) error { return errNotImplemented }
