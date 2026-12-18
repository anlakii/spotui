package soloist

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

var decodeCases = []struct {
	name string
	in   string
	want Event
}{
	{"auth_state", `{"type":"auth_state","logged_in":true,"is_active":false,"device_name":"dev"}`,
		AuthStateEvent{AuthState{LoggedIn: true, DeviceName: "dev"}}},
	{"track_changed", `{"type":"track_changed","item":{"uri":"spotify:track:x","entity_type":"track","decorations":{"identity":{"name":"X"}}}}`,
		TrackChangedEvent{Item: Entity{URI: "spotify:track:x", EntityType: "track", Decorations: Decorations{Identity: &Identity{Name: "X"}}}}},
	{"playback_changed", `{"type":"playback_changed","status":"paused"}`,
		PlaybackChangedEvent{Status: StatusPaused}},
	{"volume_changed", `{"type":"volume_changed","volume":17}`,
		VolumeChangedEvent{Volume: 17}},
	{"device_changed", `{"type":"device_changed","is_active":true,"device_name":"box"}`,
		DeviceChangedEvent{IsActive: true, DeviceName: "box"}},
	{"context_changed", `{"type":"context_changed","context":{"uri":"spotify:album:a","entity_type":"album"}}`,
		ContextChangedEvent{Context: Entity{URI: "spotify:album:a", EntityType: "album"}}},
	{"options_changed", `{"type":"options_changed","options":{"shuffle":true,"repeat":"track","playback_speed":1.5,"modes":{"x":"y"}}}`,
		OptionsChangedEvent{Options: Options{Shuffle: true, Repeat: RepeatTrack, PlaybackSpeed: 1.5, Modes: map[string]string{"x": "y"}}}},
	{"position_sync", `{"type":"position_sync","position":{"position_ms":5,"timestamp_ms":6,"speed":1}}`,
		PositionSyncEvent{Position: Position{PositionMS: 5, TimestampMS: 6, Speed: 1}}},
	{"queue_changed", `{"type":"queue_changed","previous":[],"upcoming":[{"uid":"u","source":"queue","item":{"uri":"spotify:track:q"}}]}`,
		QueueChangedEvent{Queue{Previous: []QueueEntry{}, Upcoming: []QueueEntry{{UID: "u", Source: "queue", Item: Entity{URI: "spotify:track:q"}}}}}},
	{"command_result", `{"type":"command_result","command":"pause"}`,
		CommandResultEvent{Command: "pause"}},
	{"error", `{"type":"error","message":"command requires authentication"}`,
		ErrorEvent{Message: "command requires authentication"}},
	{"unknown", `{"type":"brand_new","x":1}`,
		UnknownEvent{Type: "brand_new", Raw: json.RawMessage(`{"type":"brand_new","x":1}`)}},
	{"playback_state minimal", `{"type":"playback_state","status":"idle"}`,
		PlaybackStateEvent{PlaybackState{Status: StatusIdle}}},
	{"empty fields", `{"type":"track_changed"}`, TrackChangedEvent{}},
	{"null fields", `{"type":"context_changed","context":null}`, ContextChangedEvent{}},
}

func TestDecodeEvents(t *testing.T) {
	for _, tc := range decodeCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeEvent([]byte(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestDecodePlaybackStateFull(t *testing.T) {
	ev, err := decodeEvent([]byte(fakePlaybackState))
	if err != nil {
		t.Fatal(err)
	}
	ps, ok := ev.(PlaybackStateEvent)
	if !ok {
		t.Fatalf("got %T", ev)
	}
	s := ps.PlaybackState
	if s.Status != StatusPlaying || s.Volume != 55 || !s.IsActive {
		t.Fatalf("state = %+v", s)
	}
	if s.Item.Name() != "Song One" || s.Item.ParentName() != "Album One" ||
		!reflect.DeepEqual(s.Item.CreatorNames(), []string{"Artist One"}) ||
		s.Item.Duration() != 3*time.Minute || !s.Item.Explicit() ||
		s.Item.CoverURL("large") != "https://i/large" {
		t.Fatalf("item = %+v", s.Item)
	}
	if s.Context.URI != "spotify:playlist:p1" || !s.Options.Shuffle || s.Options.Repeat != RepeatContext {
		t.Fatalf("context/options = %+v %+v", s.Context, s.Options)
	}
	if !s.Can("seek") || s.Can("skip_prev") || s.AvailableActions["seek"].StepMS != 15000 {
		t.Fatalf("actions = %+v", s.AvailableActions)
	}
	if s.Position.PositionMS != 1000 || s.Position.Speed != 1 {
		t.Fatalf("position = %+v", s.Position)
	}
}

func TestDecodeLenient(t *testing.T) {
	// A mistyped field must not lose the rest of the event.
	ev, err := decodeEvent([]byte(`{"type":"playback_state","status":"paused","volume":"loud","is_active":true}`))
	if err != nil {
		t.Fatal(err)
	}
	ps := ev.(PlaybackStateEvent)
	if ps.Status != StatusPaused || !ps.IsActive || ps.Volume != 0 {
		t.Fatalf("lenient decode = %+v", ps.PlaybackState)
	}
	ev, _ = decodeEvent([]byte(`{"type":"volume_changed","volume":50.5}`))
	if _, ok := ev.(VolumeChangedEvent); !ok {
		t.Fatalf("got %T", ev)
	}
	if _, err := decodeEvent([]byte(`not json`)); err == nil {
		t.Fatal("want error for non-JSON frame")
	}
}

func TestApplyFoldsEvents(t *testing.T) {
	var s PlaybackState
	for _, tc := range decodeCases {
		ev, _ := decodeEvent([]byte(tc.in))
		if _, full := ev.(PlaybackStateEvent); full {
			continue // a snapshot would reset everything folded so far
		}
		s.Apply(ev)
	}
	if s.Volume != 17 || !s.IsActive || s.Options.Repeat != RepeatTrack {
		t.Fatalf("folded state = %+v", s)
	}
}
