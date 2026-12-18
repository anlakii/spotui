package demo

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// DeviceName is the simulated Soloist device name.
const DeviceName = "spotui demo"

// Player simulates Soloist over the demo catalog.
type Player struct {
	s   *store
	now func() time.Time

	mu       sync.Mutex
	ctxURI   string
	ctxEnt   soloist.Entity
	list     []string // context track ids
	order    []int    // play order (indices into list)
	pos      int      // index into order
	manual   []queued // user queue
	history  []string // played ids, oldest first
	current  string   // playing track id
	fromQ    bool     // current came from the user queue
	status   soloist.Status
	posMS    int64
	anchor   time.Time
	volume   int
	shuffle  bool
	repeat   soloist.RepeatMode
	active   bool
	uidSeq   int
	rng      *rand.Rand
	nextLog  time.Time
	closed   bool
	recorded string // last track recorded in recently played

	emu     sync.Mutex
	pending []soloist.Event
	notify  chan struct{}
	out     chan soloist.Event
	done    chan struct{}
	wg      sync.WaitGroup
	once    sync.Once
}

type queued struct {
	uid string
	id  string
}

var _ backend.Player = (*Player)(nil)

// NewPlayer starts the simulated player. It begins "playing" a playlist
// so the UI has something to show immediately.
func NewPlayer() backend.Player {
	p := newPlayer(shared(), time.Now)
	p.start(true)
	return p
}

func newPlayer(s *store, now func() time.Time) *Player {
	p := &Player{
		s:      s,
		now:    now,
		status: soloist.StatusIdle,
		volume: 64,
		repeat: soloist.RepeatOff,
		rng:    rand.New(rand.NewPCG(uint64(now().UnixNano()), 99)),
		notify: make(chan struct{}, 1),
		out:    make(chan soloist.Event, 128),
		done:   make(chan struct{}),
	}
	p.wg.Add(1)
	go p.pump()
	return p
}

// start emits the connect sequence and loads an initial context. With
// background, it also runs the ticker goroutine.
func (p *Player) start(background bool) {
	now := p.now()
	p.emit(
		soloist.ConnectionEvent{State: soloist.ConnConnecting, Addr: "demo"},
		soloist.DaemonLogEvent{Line: "[demo] soloist (simulated) starting, no audio will be played", Time: now},
		soloist.DaemonLogEvent{Line: "[demo] device name: " + DeviceName, Time: now},
		soloist.DaemonLogEvent{Line: "[demo] websocket API listening on demo://local", Time: now},
		soloist.ConnectionEvent{State: soloist.ConnConnected, Addr: "demo"},
		soloist.AuthStateEvent{AuthState: soloist.AuthState{LoggedIn: true, IsActive: true, DeviceName: DeviceName}},
	)
	p.mu.Lock()
	p.active = true
	p.s.mu.RLock()
	first := ""
	if len(p.s.myPlaylists) > 0 {
		first = "spotify:playlist:" + p.s.myPlaylists[0]
	}
	p.s.mu.RUnlock()
	if first != "" {
		_ = p.loadContextLocked(first, nil, "", true)
		// Start a little way into the track so the progress bar is alive.
		p.posMS = 42_000
		p.anchor = now
	}
	evs := []soloist.Event{
		soloist.PlaybackStateEvent{PlaybackState: p.snapshotLocked()},
		soloist.QueueChangedEvent{Queue: p.queueLocked(50)},
		soloist.DaemonLogEvent{Line: "[demo] logged in as Demo Listener (premium)", Time: now},
	}
	p.nextLog = now.Add(8 * time.Second)
	p.mu.Unlock()
	p.emit(evs...)

	if background {
		p.wg.Add(1)
		go p.loop()
	}
}

// --- event delivery ---

// emit queues events for delivery without ever blocking the caller.
func (p *Player) emit(evs ...soloist.Event) {
	if len(evs) == 0 {
		return
	}
	p.emu.Lock()
	p.pending = append(p.pending, evs...)
	if len(p.pending) > 4096 { // nobody is reading: drop the oldest
		p.pending = append([]soloist.Event(nil), p.pending[len(p.pending)-1024:]...)
	}
	p.emu.Unlock()
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Player) pump() {
	defer p.wg.Done()
	for {
		select {
		case <-p.done:
			return
		case <-p.notify:
		}
		for {
			p.emu.Lock()
			if len(p.pending) == 0 {
				p.emu.Unlock()
				break
			}
			ev := p.pending[0]
			p.pending = p.pending[1:]
			p.emu.Unlock()
			select {
			case p.out <- ev:
			case <-p.done:
				return
			}
		}
	}
}

func (p *Player) loop() {
	defer p.wg.Done()
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-t.C:
			p.tick()
		}
	}
}

var logLines = []string{
	"[demo] audio: buffer health 98%%, underruns 0",
	"[demo] connect: heartbeat ok (rtt %dms)",
	"[demo] cdn: prefetched next track (%d KiB)",
	"[demo] audio: sink demo-null 44100 Hz stereo",
	"[demo] cache: %d MiB used of 1024 MiB",
	"[demo] session: access point ap-demo-%d.invalid:443",
}

// tick advances the simulation: ends tracks and writes the odd log line.
func (p *Player) tick() {
	now := p.now()
	var evs []soloist.Event
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if p.status == soloist.StatusPlaying && p.current != "" {
		if p.recorded != p.current && p.elapsedLocked(now) > 5*time.Second {
			p.recorded = p.current
			p.s.addRecent(p.current, now)
		}
		if dur := p.durationLocked(p.current); dur > 0 && p.elapsedLocked(now) >= dur {
			evs = p.advanceLocked(true)
		}
	}
	if !now.Before(p.nextLog) {
		line := logLines[p.rng.IntN(len(logLines))]
		if containsVerb(line) {
			line = fmt.Sprintf(line, 10+p.rng.IntN(900))
		} else {
			line = strings.ReplaceAll(line, "%%", "%")
		}
		evs = append(evs, soloist.DaemonLogEvent{Line: line, Time: now})
		p.nextLog = now.Add(time.Duration(12+p.rng.IntN(30)) * time.Second)
	}
	p.mu.Unlock()
	p.emit(evs...)
}

func containsVerb(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' && s[i+1] == 'd' {
			return true
		}
	}
	return false
}

// --- state helpers (p.mu held) ---

func (p *Player) elapsedLocked(now time.Time) time.Duration {
	ms := p.posMS
	if p.status == soloist.StatusPlaying && !p.anchor.IsZero() {
		ms += now.Sub(p.anchor).Milliseconds()
	}
	if ms < 0 {
		ms = 0
	}
	return time.Duration(ms) * time.Millisecond
}

func (p *Player) durationLocked(id string) time.Duration {
	p.s.mu.RLock()
	defer p.s.mu.RUnlock()
	t, ok := p.s.track(id)
	if !ok {
		return 0
	}
	return t.Duration()
}

func (p *Player) positionLocked(now time.Time) soloist.Position {
	speed := 0.0
	if p.status == soloist.StatusPlaying {
		speed = 1
	}
	return soloist.Position{PositionMS: p.elapsedLocked(now).Milliseconds(), TimestampMS: now.UnixMilli(), Speed: speed}
}

// setPosLocked re-anchors the position at ms.
func (p *Player) setPosLocked(ms int64, now time.Time) {
	p.posMS = ms
	p.anchor = now
}

func (p *Player) itemLocked() soloist.Entity {
	if p.current == "" {
		return soloist.Entity{}
	}
	p.s.mu.RLock()
	defer p.s.mu.RUnlock()
	t, _ := p.s.track(p.current)
	return trackEntity(t)
}

func (p *Player) optionsLocked() soloist.Options {
	return soloist.Options{Shuffle: p.shuffle, Repeat: p.repeat, PlaybackSpeed: 1}
}

func (p *Player) snapshotLocked() soloist.PlaybackState {
	now := p.now()
	return soloist.PlaybackState{
		Status:   p.status,
		Item:     p.itemLocked(),
		Context:  p.ctxEnt,
		Position: p.positionLocked(now),
		Volume:   p.volume,
		IsActive: p.active,
		Options:  p.optionsLocked(),
	}
}

func (p *Player) queueLocked(limit int) soloist.Queue {
	if limit <= 0 {
		limit = 1 << 30
	}
	var q soloist.Queue
	p.s.mu.RLock()
	defer p.s.mu.RUnlock()
	entry := func(uid, source, id string) soloist.QueueEntry {
		t, _ := p.s.track(id)
		return soloist.QueueEntry{UID: uid, Source: source, Item: trackEntity(t)}
	}
	for i := len(p.history) - 1; i >= 0 && len(q.Previous) < 20 && len(q.Previous) < limit; i-- {
		q.Previous = append(q.Previous, entry(fmt.Sprintf("h%d", i), "context", p.history[i]))
	}
	for _, m := range p.manual {
		if len(q.Upcoming) >= limit {
			return q
		}
		q.Upcoming = append(q.Upcoming, entry(m.uid, "queue", m.id))
	}
	if len(p.order) == 0 {
		return q
	}
	add := func(k int) bool {
		if len(q.Upcoming) >= limit {
			return false
		}
		idx := p.order[k]
		q.Upcoming = append(q.Upcoming, entry(fmt.Sprintf("c%d", idx), "context", p.list[idx]))
		return true
	}
	for k := p.pos + 1; k < len(p.order); k++ {
		if !add(k) {
			return q
		}
	}
	if p.repeat == soloist.RepeatContext {
		for k := 0; k <= p.pos && k < len(p.order); k++ {
			if !add(k) {
				return q
			}
		}
	}
	return q
}

// makeOrder rebuilds the play order with start first when shuffling.
func (p *Player) makeOrderLocked(start int) {
	p.order = make([]int, len(p.list))
	for i := range p.order {
		p.order[i] = i
	}
	p.pos = start
	if p.shuffle && len(p.order) > 1 {
		rest := make([]int, 0, len(p.order)-1)
		for i := range p.order {
			if i != start {
				rest = append(rest, i)
			}
		}
		p.rng.Shuffle(len(rest), func(a, b int) { rest[a], rest[b] = rest[b], rest[a] })
		p.order = append([]int{start}, rest...)
		p.pos = 0
	}
}

// loadContextLocked switches to a context (or a plain id list) and starts
// at startID (or the first / a random track).
func (p *Player) loadContextLocked(uri string, ids []string, startID string, play bool) error {
	p.s.mu.RLock()
	var ent soloist.Entity
	list := ids
	if uri != "" {
		resolved, ok := p.s.contextTrackIDs(uri)
		if ok {
			list = resolved
			ent = p.s.contextEntity(uri)
		} else if len(ids) == 0 {
			p.s.mu.RUnlock()
			return fmt.Errorf("demo: unknown context %q", uri)
		}
	}
	p.s.mu.RUnlock()
	if len(list) == 0 {
		return errors.New("demo: nothing to play in this context")
	}
	start := 0
	if startID != "" {
		start = -1
		for i, id := range list {
			if id == startID {
				start = i
				break
			}
		}
		if start < 0 {
			// The track is not in the resolved context: play it alone
			// followed by the given list, if any.
			list = append([]string{startID}, ids...)
			start = 0
		}
	} else if p.shuffle {
		start = p.rng.IntN(len(list))
	}
	if p.current != "" {
		p.history = append(p.history, p.current)
		if len(p.history) > 100 {
			p.history = p.history[len(p.history)-100:]
		}
	}
	p.ctxURI, p.ctxEnt = uri, ent
	p.list = list
	p.makeOrderLocked(start)
	p.current = p.list[p.order[p.pos]]
	p.fromQ = false
	p.setPosLocked(0, p.now())
	if play {
		p.status = soloist.StatusPlaying
	} else if p.status == soloist.StatusIdle {
		p.status = soloist.StatusPaused
	}
	return nil
}

// changeEventsLocked describes a track/context change.
func (p *Player) changeEventsLocked(ctxChanged bool) []soloist.Event {
	now := p.now()
	item := p.itemLocked()
	evs := []soloist.Event{soloist.TrackChangedEvent{Item: item}}
	if ctxChanged {
		evs = append(evs, soloist.ContextChangedEvent{Context: p.ctxEnt})
	}
	evs = append(evs,
		soloist.PlaybackChangedEvent{Status: p.status},
		soloist.PositionSyncEvent{Position: p.positionLocked(now)},
		soloist.QueueChangedEvent{Queue: p.queueLocked(50)},
		soloist.DaemonLogEvent{Line: fmt.Sprintf("[demo] loading track %q", item.Name()), Time: now},
	)
	return evs
}

// advanceLocked moves to the next track. auto is true when the current
// track ended by itself (repeat-track then replays it).
func (p *Player) advanceLocked(auto bool) []soloist.Event {
	now := p.now()
	if auto && p.repeat == soloist.RepeatTrack {
		p.setPosLocked(0, now)
		return []soloist.Event{soloist.PositionSyncEvent{Position: p.positionLocked(now)}}
	}
	if p.current != "" {
		p.history = append(p.history, p.current)
		if len(p.history) > 100 {
			p.history = p.history[len(p.history)-100:]
		}
	}
	switch {
	case len(p.manual) > 0:
		p.current = p.manual[0].id
		p.manual = p.manual[1:]
		p.fromQ = true
	case len(p.order) == 0:
		p.status = soloist.StatusPaused
		p.setPosLocked(0, now)
		return []soloist.Event{soloist.PlaybackChangedEvent{Status: p.status}}
	case p.pos+1 < len(p.order):
		p.pos++
		p.current = p.list[p.order[p.pos]]
		p.fromQ = false
	default: // end of context
		if p.shuffle {
			p.makeOrderLocked(p.rng.IntN(len(p.list)))
		}
		p.pos = 0
		p.current = p.list[p.order[0]]
		p.fromQ = false
		if p.repeat != soloist.RepeatContext {
			p.status = soloist.StatusPaused
		}
	}
	p.setPosLocked(0, now)
	return p.changeEventsLocked(false)
}

func (p *Player) prevLocked() []soloist.Event {
	now := p.now()
	if p.elapsedLocked(now) > 3*time.Second || (p.pos == 0 && !p.fromQ) || len(p.order) == 0 {
		p.setPosLocked(0, now)
		return []soloist.Event{soloist.PositionSyncEvent{Position: p.positionLocked(now)}}
	}
	if p.fromQ {
		p.fromQ = false
	} else {
		p.pos--
	}
	p.current = p.list[p.order[p.pos]]
	if n := len(p.history); n > 0 {
		p.history = p.history[:n-1]
	}
	p.setPosLocked(0, now)
	return p.changeEventsLocked(false)
}

// --- backend.Player ---

func (p *Player) Events() <-chan soloist.Event { return p.out }

func ctxErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

// do runs f under the lock and emits the returned events plus an ack.
func (p *Player) do(ctx context.Context, cmd string, f func() ([]soloist.Event, error)) error {
	if err := ctxErr(ctx); err != nil {
		return err
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return errors.New("demo: player closed")
	}
	evs, err := f()
	p.mu.Unlock()
	if err != nil {
		return err
	}
	p.emit(append(evs, soloist.CommandResultEvent{Command: cmd})...)
	return nil
}

func (p *Player) Play(ctx context.Context) error {
	return p.do(ctx, "play", func() ([]soloist.Event, error) {
		if p.current == "" {
			return nil, errors.New("demo: nothing to resume")
		}
		now := p.now()
		if p.status != soloist.StatusPlaying {
			p.posMS = p.elapsedLocked(now).Milliseconds()
			p.anchor = now
			p.status = soloist.StatusPlaying
		}
		return []soloist.Event{
			soloist.PlaybackChangedEvent{Status: p.status},
			soloist.PositionSyncEvent{Position: p.positionLocked(now)},
		}, nil
	})
}

func (p *Player) Pause(ctx context.Context) error {
	return p.do(ctx, "pause", func() ([]soloist.Event, error) {
		now := p.now()
		if p.status == soloist.StatusPlaying {
			p.posMS = p.elapsedLocked(now).Milliseconds()
			p.anchor = now
			p.status = soloist.StatusPaused
		}
		return []soloist.Event{
			soloist.PlaybackChangedEvent{Status: p.status},
			soloist.PositionSyncEvent{Position: p.positionLocked(now)},
		}, nil
	})
}

// PlayURI plays a track (inside its album), album, playlist, artist or
// Liked Songs.
func (p *Player) PlayURI(ctx context.Context, uri string) error {
	return p.do(ctx, "play", func() ([]soloist.Event, error) {
		var err error
		switch spotify.KindFromURI(uri) {
		case "track":
			id := spotify.IDFromURI(uri)
			p.s.mu.RLock()
			t, ok := p.s.track(id)
			p.s.mu.RUnlock()
			if !ok {
				return nil, fmt.Errorf("demo: unknown track %q", uri)
			}
			err = p.loadContextLocked(t.Album.URI, nil, id, true)
		case "album", "playlist", "artist", "collection":
			err = p.loadContextLocked(uri, nil, "", true)
		case "episode", "show":
			return nil, errors.New("demo: podcasts are not part of the demo catalog")
		default:
			return nil, fmt.Errorf("demo: cannot play %q", uri)
		}
		if err != nil {
			return nil, err
		}
		return p.changeEventsLocked(true), nil
	})
}

func (p *Player) PlayInContext(ctx context.Context, contextURI, trackURI string, trackURIs []string) error {
	return p.do(ctx, "play", func() ([]soloist.Event, error) {
		ids := make([]string, 0, len(trackURIs))
		for _, u := range trackURIs {
			if spotify.KindFromURI(u) == "track" {
				ids = append(ids, spotify.IDFromURI(u))
			}
		}
		start := ""
		if trackURI != "" {
			start = spotify.IDFromURI(trackURI)
			p.s.mu.RLock()
			_, ok := p.s.track(start)
			p.s.mu.RUnlock()
			if !ok {
				return nil, fmt.Errorf("demo: unknown track %q", trackURI)
			}
		}
		if contextURI == "" && len(ids) == 0 && start != "" {
			ids = []string{start}
		}
		if err := p.loadContextLocked(contextURI, ids, start, true); err != nil {
			return nil, err
		}
		return p.changeEventsLocked(true), nil
	})
}

func (p *Player) Next(ctx context.Context) error {
	return p.do(ctx, "skip_next", func() ([]soloist.Event, error) {
		return p.advanceLocked(false), nil
	})
}

func (p *Player) Prev(ctx context.Context) error {
	return p.do(ctx, "skip_prev", func() ([]soloist.Event, error) {
		return p.prevLocked(), nil
	})
}

func (p *Player) Seek(ctx context.Context, positionMS int64) error {
	return p.do(ctx, "seek_to", func() ([]soloist.Event, error) {
		if positionMS < 0 {
			positionMS = 0
		}
		if d := p.durationLocked(p.current); d > 0 && positionMS > d.Milliseconds() {
			positionMS = d.Milliseconds()
		}
		now := p.now()
		p.setPosLocked(positionMS, now)
		return []soloist.Event{soloist.PositionSyncEvent{Position: p.positionLocked(now)}}, nil
	})
}

func (p *Player) SetVolume(ctx context.Context, volume int) error {
	return p.do(ctx, "set_volume", func() ([]soloist.Event, error) {
		p.volume = clampInt(volume, 0, 100)
		return []soloist.Event{soloist.VolumeChangedEvent{Volume: p.volume}}, nil
	})
}

func (p *Player) SetShuffle(ctx context.Context, on bool) error {
	return p.do(ctx, "set_shuffle", func() ([]soloist.Event, error) {
		if p.shuffle != on {
			p.shuffle = on
			if len(p.order) > 0 {
				cur := p.order[p.pos]
				p.makeOrderLocked(cur)
			}
		}
		return []soloist.Event{
			soloist.OptionsChangedEvent{Options: p.optionsLocked()},
			soloist.QueueChangedEvent{Queue: p.queueLocked(50)},
		}, nil
	})
}

func (p *Player) SetRepeat(ctx context.Context, mode soloist.RepeatMode) error {
	return p.do(ctx, "set_repeat", func() ([]soloist.Event, error) {
		switch mode {
		case soloist.RepeatOff, soloist.RepeatContext, soloist.RepeatTrack:
		case "":
			mode = soloist.RepeatOff
		default:
			return nil, fmt.Errorf("demo: unknown repeat mode %q", mode)
		}
		p.repeat = mode
		return []soloist.Event{
			soloist.OptionsChangedEvent{Options: p.optionsLocked()},
			soloist.QueueChangedEvent{Queue: p.queueLocked(50)},
		}, nil
	})
}

func (p *Player) AddToQueue(ctx context.Context, uri string) error {
	return p.do(ctx, "add_to_queue", func() ([]soloist.Event, error) {
		if spotify.KindFromURI(uri) != "track" {
			return nil, errors.New("demo: only tracks can be queued")
		}
		id := spotify.IDFromURI(uri)
		p.s.mu.RLock()
		_, ok := p.s.track(id)
		p.s.mu.RUnlock()
		if !ok {
			return nil, fmt.Errorf("demo: unknown track %q", uri)
		}
		p.uidSeq++
		p.manual = append(p.manual, queued{uid: fmt.Sprintf("q%d", p.uidSeq), id: id})
		return []soloist.Event{soloist.QueueChangedEvent{Queue: p.queueLocked(50)}}, nil
	})
}

func (p *Player) Activate(ctx context.Context) error {
	return p.do(ctx, "activate", func() ([]soloist.Event, error) {
		p.active = true
		return []soloist.Event{soloist.DeviceChangedEvent{IsActive: true, DeviceName: DeviceName}}, nil
	})
}

func (p *Player) RefreshState(ctx context.Context) error {
	return p.do(ctx, "get_state", func() ([]soloist.Event, error) {
		return []soloist.Event{soloist.PlaybackStateEvent{PlaybackState: p.snapshotLocked()}}, nil
	})
}

func (p *Player) RefreshQueue(ctx context.Context, limit int) error {
	return p.do(ctx, "get_queue", func() ([]soloist.Event, error) {
		return []soloist.Event{soloist.QueueChangedEvent{Queue: p.queueLocked(limit)}}, nil
	})
}

func (p *Player) Info() backend.PlayerInfo {
	return backend.PlayerInfo{
		Backend:    "demo",
		Managed:    true,
		Binary:     "(built-in simulator)",
		Version:    "demo",
		DeviceName: DeviceName,
		WSAddr:     "demo://local",
		DataDir:    "(in memory)",
		Logs: []soloist.DaemonLogEvent{
			{Line: "[demo] this is a simulated Soloist; no audio is played", Time: p.now()},
		},
	}
}

func (p *Player) Close() error {
	p.once.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
		close(p.done)
		p.wg.Wait()
		close(p.out)
	})
	return nil
}

// --- entities ---

func coverEntity(imgs []spotify.Image) *soloist.VisualIdentity {
	if len(imgs) == 0 {
		return nil
	}
	u := imgs[0].URL
	return &soloist.VisualIdentity{Cover: []soloist.Cover{
		{URL: u, Size: "small"}, {URL: u, Size: "default"}, {URL: u, Size: "large"},
	}}
}

func trackEntity(t spotify.Track) soloist.Entity {
	if t.ID == "" {
		return soloist.Entity{}
	}
	e := soloist.Entity{
		URI:        t.URI,
		EntityType: soloist.EntityTrack,
		Decorations: soloist.Decorations{
			Identity:       &soloist.Identity{Name: t.Name},
			VisualIdentity: coverEntity(t.Album.Images),
			Parent: &soloist.EntityRef{Entity: soloist.Entity{
				URI: t.Album.URI, EntityType: soloist.EntityAlbum,
				Decorations: soloist.Decorations{
					Identity:       &soloist.Identity{Name: t.Album.Name},
					VisualIdentity: coverEntity(t.Album.Images),
				},
			}},
			Playback: &soloist.PlaybackInfo{DurationMS: t.DurationMS},
		},
	}
	if t.Explicit {
		e.Decorations.Playback.ContentRatings = []string{"explicit"}
	}
	for _, a := range t.Artists {
		e.Decorations.Creators = append(e.Decorations.Creators, soloist.EntityRef{Entity: soloist.Entity{
			URI: a.URI, EntityType: soloist.EntityArtist,
			Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: a.Name}},
		}})
	}
	return e
}

// contextEntity describes a context URI (s.mu held).
func (s *store) contextEntity(uri string) soloist.Entity {
	named := func(typ, name string, imgs []spotify.Image) soloist.Entity {
		return soloist.Entity{URI: uri, EntityType: typ, Decorations: soloist.Decorations{
			Identity: &soloist.Identity{Name: name}, VisualIdentity: coverEntity(imgs),
		}}
	}
	if uri == likedSongsURI {
		return named(soloist.EntityPlaylist, "Liked Songs", coverImages("playlist-liked"))
	}
	id := spotify.IDFromURI(uri)
	switch spotify.KindFromURI(uri) {
	case "album":
		if a, ok := s.album(id); ok {
			e := named(soloist.EntityAlbum, a.Name, a.Images)
			for _, ar := range a.Artists {
				e.Decorations.Creators = append(e.Decorations.Creators, soloist.EntityRef{Entity: soloist.Entity{
					URI: ar.URI, EntityType: soloist.EntityArtist,
					Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: ar.Name}},
				}})
			}
			return e
		}
	case "playlist":
		if p, ok := s.playlists[id]; ok {
			return named(soloist.EntityPlaylist, p.Name, p.Images)
		}
	case "artist":
		if a, ok := s.artist(id); ok {
			return named(soloist.EntityArtist, a.Name, a.Images)
		}
	}
	return soloist.Entity{URI: uri, EntityType: soloist.EntityUnknown}
}
