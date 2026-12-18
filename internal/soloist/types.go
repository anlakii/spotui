// Package soloist talks to Spotify Soloist, the headless Spotify Connect
// playback daemon, through its local WebSocket API, and manages the daemon
// process itself.
//
// CONTRACT FILE: owned by the integrator. Do not change exported names or
// field types without coordinating; other packages build against them.
package soloist

import (
	"encoding/json"
	"time"
)

// Status is the player status reported by Soloist.
type Status string

const (
	StatusIdle      Status = "idle"
	StatusPlaying   Status = "playing"
	StatusPaused    Status = "paused"
	StatusBuffering Status = "buffering"
)

// RepeatMode is the repeat option. Soloist has no single set_repeat
// command; the client translates a mode into set_repeat_track and
// set_repeat_context commands.
type RepeatMode string

const (
	RepeatOff     RepeatMode = "off"
	RepeatContext RepeatMode = "context"
	RepeatTrack   RepeatMode = "track"
)

// Next cycles off -> context -> track -> off.
func (r RepeatMode) Next() RepeatMode {
	switch r {
	case RepeatOff, "":
		return RepeatContext
	case RepeatContext:
		return RepeatTrack
	default:
		return RepeatOff
	}
}

// Entity types reported in Entity.EntityType.
const (
	EntityTrack    = "track"
	EntityEpisode  = "episode"
	EntityArtist   = "artist"
	EntityAlbum    = "album"
	EntityPlaylist = "playlist"
	EntityShow     = "show"
	EntityAd       = "ad"
	EntityUnknown  = "unknown"
)

// Entity is Soloist's description of a playable or context.
type Entity struct {
	URI         string      `json:"uri,omitempty"`
	EntityType  string      `json:"entity_type,omitempty"`
	Decorations Decorations `json:"decorations"`
}

type Decorations struct {
	Identity       *Identity       `json:"identity,omitempty"`
	VisualIdentity *VisualIdentity `json:"visual_identity,omitempty"`
	Parent         *EntityRef      `json:"parent,omitempty"`
	Creators       []EntityRef     `json:"creators,omitempty"`
	Playback       *PlaybackInfo   `json:"playback,omitempty"`
}

type Identity struct {
	Name string `json:"name"`
}

type VisualIdentity struct {
	Cover []Cover `json:"cover,omitempty"`
}

// Cover is an image; Size is one of small, default, large, xlarge.
type Cover struct {
	URL  string `json:"url"`
	Size string `json:"size"`
}

type EntityRef struct {
	Entity Entity `json:"entity"`
}

type PlaybackInfo struct {
	DurationMS     int64    `json:"duration_ms"`
	ContentRatings []string `json:"content_ratings,omitempty"`
}

// IsZero reports whether there is no entity.
func (e Entity) IsZero() bool { return e.URI == "" && e.EntityType == "" }

// Name returns the display name, or "".
func (e Entity) Name() string {
	if e.Decorations.Identity == nil {
		return ""
	}
	return e.Decorations.Identity.Name
}

// ParentName returns the parent (album for a track, show for an episode).
func (e Entity) ParentName() string {
	if e.Decorations.Parent == nil {
		return ""
	}
	return e.Decorations.Parent.Entity.Name()
}

// ParentURI returns the parent URI, if known.
func (e Entity) ParentURI() string {
	if e.Decorations.Parent == nil {
		return ""
	}
	return e.Decorations.Parent.Entity.URI
}

// CreatorNames returns artist / publisher names.
func (e Entity) CreatorNames() []string {
	var out []string
	for _, c := range e.Decorations.Creators {
		if n := c.Entity.Name(); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// Creators returns the creator entities (artists).
func (e Entity) Creators() []Entity {
	out := make([]Entity, 0, len(e.Decorations.Creators))
	for _, c := range e.Decorations.Creators {
		out = append(out, c.Entity)
	}
	return out
}

// Duration returns the playable's duration, or 0 when unknown.
func (e Entity) Duration() time.Duration {
	if e.Decorations.Playback == nil {
		return 0
	}
	return time.Duration(e.Decorations.Playback.DurationMS) * time.Millisecond
}

// Explicit reports whether content_ratings contains "explicit".
func (e Entity) Explicit() bool {
	if e.Decorations.Playback == nil {
		return false
	}
	for _, r := range e.Decorations.Playback.ContentRatings {
		if r == "explicit" {
			return true
		}
	}
	return false
}

// CoverURL picks the cover closest to the preferred size
// ("small", "default", "large", "xlarge"); falls back to any cover, then
// to the parent's cover.
func (e Entity) CoverURL(prefer string) string {
	if vi := e.Decorations.VisualIdentity; vi != nil && len(vi.Cover) > 0 {
		for _, c := range vi.Cover {
			if c.Size == prefer {
				return c.URL
			}
		}
		order := []string{"large", "default", "xlarge", "small"}
		for _, s := range order {
			for _, c := range vi.Cover {
				if c.Size == s {
					return c.URL
				}
			}
		}
		return vi.Cover[0].URL
	}
	if p := e.Decorations.Parent; p != nil {
		return p.Entity.CoverURL(prefer)
	}
	return ""
}

// Position is a playback position anchor. Interpolate with Estimate.
type Position struct {
	PositionMS  int64   `json:"position_ms"`
	TimestampMS int64   `json:"timestamp_ms"`
	Speed       float64 `json:"speed"`
}

// Estimate returns the interpolated position at now, clamped to
// [0, duration] when duration > 0.
func (p Position) Estimate(now time.Time, duration time.Duration) time.Duration {
	pos := p.PositionMS
	if p.TimestampMS > 0 && p.Speed != 0 {
		elapsed := now.UnixMilli() - p.TimestampMS
		if elapsed > 0 {
			pos += int64(float64(elapsed) * p.Speed)
		}
	}
	if pos < 0 {
		pos = 0
	}
	d := time.Duration(pos) * time.Millisecond
	if duration > 0 && d > duration {
		d = duration
	}
	return d
}

type Options struct {
	Shuffle       bool              `json:"shuffle"`
	Repeat        RepeatMode        `json:"repeat"`
	PlaybackSpeed float64           `json:"playback_speed"`
	Modes         map[string]string `json:"modes,omitempty"`
}

// ActionParams holds optional parameters of an available action.
type ActionParams struct {
	StepMS int64 `json:"step_ms,omitempty"`
}

// PlaybackState is the full snapshot (event type "playback_state").
type PlaybackState struct {
	Status           Status                  `json:"status"`
	Item             Entity                  `json:"item"`
	Context          Entity                  `json:"context"`
	Position         Position                `json:"position"`
	Volume           int                     `json:"volume"`
	IsActive         bool                    `json:"is_active"`
	Options          Options                 `json:"options"`
	AvailableActions map[string]ActionParams `json:"available_actions,omitempty"`
}

// Can reports whether an action (e.g. "pause", "seek", "skip_next") is
// currently available. A nil map means unknown, which reports true.
func (s PlaybackState) Can(action string) bool {
	if s.AvailableActions == nil {
		return true
	}
	_, ok := s.AvailableActions[action]
	return ok
}

// Playing reports whether playback is advancing.
func (s PlaybackState) Playing() bool {
	return s.Status == StatusPlaying || s.Status == StatusBuffering
}

// Elapsed returns the interpolated position of the current item.
func (s PlaybackState) Elapsed(now time.Time) time.Duration {
	return s.Position.Estimate(now, s.Item.Duration())
}

// AuthState is event type "auth_state".
type AuthState struct {
	LoggedIn   bool   `json:"logged_in"`
	IsActive   bool   `json:"is_active"`
	DeviceName string `json:"device_name"`
}

// QueueEntry is one entry of the queue. Source is context, queue or autoplay.
type QueueEntry struct {
	UID    string `json:"uid"`
	Source string `json:"source"`
	Item   Entity `json:"item"`
}

// Queue is event type "queue_changed". Previous is most recent first.
type Queue struct {
	Previous []QueueEntry `json:"previous"`
	Upcoming []QueueEntry `json:"upcoming"`
}

// ----------------------------------------------------------------------------
// Events. Every value received from Client.Events() is one of these.

// Event is any event from Soloist or from the client/daemon layer.
type Event interface{ isEvent() }

type AuthStateEvent struct{ AuthState }
type PlaybackStateEvent struct{ PlaybackState }
type TrackChangedEvent struct{ Item Entity }
type PlaybackChangedEvent struct{ Status Status }
type VolumeChangedEvent struct{ Volume int }
type DeviceChangedEvent struct {
	IsActive   bool
	DeviceName string
}
type ContextChangedEvent struct{ Context Entity }
type OptionsChangedEvent struct{ Options Options }
type PositionSyncEvent struct{ Position Position }
type QueueChangedEvent struct{ Queue }

// CommandResultEvent acknowledges that a control command was dispatched.
type CommandResultEvent struct{ Command string }

// ErrorEvent is a server error reply, e.g. "command requires authentication".
type ErrorEvent struct{ Message string }

// UnknownEvent carries any event type this client does not know.
type UnknownEvent struct {
	Type string
	Raw  json.RawMessage
}

// ConnState describes the client's WebSocket connection.
type ConnState int

const (
	ConnConnecting ConnState = iota
	ConnConnected
	ConnDisconnected // will retry
	ConnClosed       // closed for good (Close called)
)

func (c ConnState) String() string {
	switch c {
	case ConnConnecting:
		return "connecting"
	case ConnConnected:
		return "connected"
	case ConnDisconnected:
		return "disconnected"
	default:
		return "closed"
	}
}

// ConnectionEvent is emitted by the client when its connection changes.
type ConnectionEvent struct {
	State ConnState
	Addr  string
	Err   error
}

// DaemonLogEvent is one line of the managed daemon's stdout/stderr.
type DaemonLogEvent struct {
	Line   string
	Stderr bool
	Time   time.Time
}

// DaemonExitEvent is emitted when a managed daemon process exits.
type DaemonExitEvent struct {
	Code int
	Err  error
}

func (AuthStateEvent) isEvent()       {}
func (PlaybackStateEvent) isEvent()   {}
func (TrackChangedEvent) isEvent()    {}
func (PlaybackChangedEvent) isEvent() {}
func (VolumeChangedEvent) isEvent()   {}
func (DeviceChangedEvent) isEvent()   {}
func (ContextChangedEvent) isEvent()  {}
func (OptionsChangedEvent) isEvent()  {}
func (PositionSyncEvent) isEvent()    {}
func (QueueChangedEvent) isEvent()    {}
func (CommandResultEvent) isEvent()   {}
func (ErrorEvent) isEvent()           {}
func (UnknownEvent) isEvent()         {}
func (ConnectionEvent) isEvent()      {}
func (DaemonLogEvent) isEvent()       {}
func (DaemonExitEvent) isEvent()      {}

// Apply folds a granular event into the snapshot. It returns true when
// the event changed playback state (callers can use it to redraw).
func (s *PlaybackState) Apply(ev Event) bool {
	switch e := ev.(type) {
	case PlaybackStateEvent:
		*s = e.PlaybackState
	case TrackChangedEvent:
		s.Item = e.Item
	case PlaybackChangedEvent:
		s.Status = e.Status
	case VolumeChangedEvent:
		s.Volume = e.Volume
	case DeviceChangedEvent:
		s.IsActive = e.IsActive
	case ContextChangedEvent:
		s.Context = e.Context
	case OptionsChangedEvent:
		s.Options = e.Options
	case PositionSyncEvent:
		s.Position = e.Position
	default:
		return false
	}
	return true
}
