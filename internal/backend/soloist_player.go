package backend

// Soloist-backed Player. Owned by the "platform" agent.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// SoloistOptions configures NewSoloistPlayer.
type SoloistOptions struct {
	// Daemon configures a managed Soloist process (used when Attach is "").
	// Daemon.DataDir is also used for discovery when Attach is "auto".
	Daemon soloist.DaemonOptions
	// Attach selects how to reach Soloist: "" launches a managed daemon,
	// "auto" discovers a running one through the data dir, "host:port"
	// connects directly.
	Attach string
	// KeepRunning leaves a managed daemon running after Close.
	KeepRunning bool
	// Web, when non-nil, is used by PlayInContext to start context playback
	// on this Soloist device through the Web API.
	Web *spotify.Client
	// DeviceName overrides the device name used to find this Soloist in
	// the Web API device list. Default: the name reported by Soloist's
	// auth_state, else Daemon.DeviceName.
	DeviceName string
}

// ErrDegraded is matched (errors.Is) by the warning PlayInContext returns
// when it could not start the context through the Web API and fell back
// to playing the single track and queueing what follows. Playback did
// start; the UI should show a toast such as "played without context".
var ErrDegraded = errors.New("played without context")

// DegradedError is the concrete warning type behind ErrDegraded.
type DegradedError struct {
	// Cause is why the Web API path failed (nil when no Web client).
	Cause error
	// Queued is how many following tracks were added to the queue.
	Queued int
}

func (e *DegradedError) Error() string {
	if e.Cause == nil {
		return ErrDegraded.Error()
	}
	return ErrDegraded.Error() + ": " + e.Cause.Error()
}

func (e *DegradedError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrDegraded}
	}
	return []error{ErrDegraded, e.Cause}
}

// ErrDeviceNotFound is returned (wrapped) when the Web API does not list
// this Soloist device.
var ErrDeviceNotFound = errors.New("Soloist device not visible to the Spotify Web API")

const (
	// maxPlaybackURIs bounds the uris list sent to StartPlayback.
	maxPlaybackURIs = 100
	// maxFallbackQueue bounds how many tracks are queued in degraded mode.
	maxFallbackQueue = 20
)

// soloistClient is the subset of *soloist.Client the player uses.
type soloistClient interface {
	Events() <-chan soloist.Event
	Addr() string
	Close() error
	Play(ctx context.Context) error
	PlayURI(ctx context.Context, uri string) error
	Pause(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMS int64) error
	SetVolume(ctx context.Context, volume int) error
	SetShuffle(ctx context.Context, on bool) error
	SetRepeat(ctx context.Context, mode soloist.RepeatMode) error
	AddToQueue(ctx context.Context, uri string) error
	Activate(ctx context.Context) error
	GetState(ctx context.Context) error
	GetQueue(ctx context.Context, limit int) error
	GetAuthState(ctx context.Context) error
}

// webPlayback is the subset of *spotify.Client used for context playback.
type webPlayback interface {
	Devices(ctx context.Context) ([]spotify.Device, error)
	StartPlayback(ctx context.Context, deviceID, contextURI, offsetURI string, uris []string) error
}

// daemonHandle is the subset of *soloist.Daemon the player uses.
type daemonHandle interface {
	Addr() string
	PID() int
	Logs() <-chan soloist.Event
	RecentLogs() []soloist.DaemonLogEvent
	Stop() error
}

var (
	_ soloistClient = (*soloist.Client)(nil)
	_ webPlayback   = (*spotify.Client)(nil)
	_ daemonHandle  = (*soloist.Daemon)(nil)
)

type soloistPlayer struct {
	client      soloistClient
	web         webPlayback
	daemon      daemonHandle // nil when attached
	keepRunning bool
	cancel      context.CancelFunc

	binary  string
	dataDir string

	out  chan soloist.Event
	done chan struct{}
	wg   sync.WaitGroup

	closeOnce sync.Once
	closeErr  error

	mu           sync.Mutex
	version      string
	optDevice    string // from options (fallback)
	authDevice   string // reported by Soloist
	deviceID     string // cached Web API device id
	deviceIDName string // name deviceID was resolved for
}

// NewSoloistPlayer starts (or attaches to) Soloist and returns a Player.
// ctx bounds startup only; the player lives until Close.
func NewSoloistPlayer(ctx context.Context, opts SoloistOptions) (Player, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// The daemon process and the client live until Close, so they get
	// their own context; ctx only cancels the startup phase.
	life, cancel := context.WithCancel(context.Background())
	stop := context.AfterFunc(ctx, cancel)
	started := false
	defer func() {
		stop()
		if !started {
			cancel()
		}
	}()

	dataDir := opts.Daemon.DataDir
	if dataDir == "" {
		dataDir = soloist.DefaultDataDir()
	}
	binary := opts.Daemon.Binary
	if b, err := soloist.FindBinary(binary); err == nil {
		binary = b
	}

	var (
		daemon *soloist.Daemon
		copts  = soloist.ClientOptions{DataDir: dataDir, Reconnect: true}
	)
	switch attach := strings.TrimSpace(opts.Attach); attach {
	case "":
		dopts := opts.Daemon
		dopts.DataDir = dataDir
		if binary != "" {
			dopts.Binary = binary
		}
		d, err := soloist.StartDaemon(life, dopts)
		switch {
		case errors.Is(err, soloist.ErrAlreadyRunning):
			// Another Soloist owns the data dir: attach to it instead.
			if _, derr := soloist.Discover(dataDir); derr != nil {
				return nil, fmt.Errorf("soloist is already running on %s but its address could not be discovered: %w", dataDir, derr)
			}
		case err != nil:
			return nil, err
		default:
			daemon = d
			copts.Addr = d.Addr()
		}
	case "auto":
		if _, err := soloist.Discover(dataDir); err != nil {
			return nil, fmt.Errorf("no running Soloist found in %s (start one, or drop --attach to let spotui launch it): %w", dataDir, err)
		}
		// Leave Addr empty so reconnects rediscover a restarted daemon.
	default:
		copts.Addr = attach
	}
	if err := ctx.Err(); err != nil {
		if daemon != nil && !opts.KeepRunning {
			_ = daemon.Stop()
		}
		return nil, err
	}

	client, err := soloist.Dial(life, copts)
	if err != nil {
		if daemon != nil && !opts.KeepRunning {
			_ = daemon.Stop()
		}
		return nil, err
	}

	var dh daemonHandle
	if daemon != nil {
		dh = daemon
	}
	var web webPlayback
	if opts.Web != nil {
		web = opts.Web
	}
	devName := opts.DeviceName
	if devName == "" {
		devName = opts.Daemon.DeviceName
	}
	p := newSoloistPlayer(client, web, dh, devName)
	p.keepRunning = opts.KeepRunning
	p.cancel = cancel
	p.binary = binary
	p.dataDir = dataDir
	started = true

	if binary != "" {
		go func() {
			vctx, vcancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer vcancel()
			if v, err := soloist.Version(vctx, binary); err == nil {
				p.mu.Lock()
				p.version = v
				p.mu.Unlock()
			}
		}()
	}
	return p, nil
}

// newSoloistPlayer wires the event pumps. daemon and web may be nil.
func newSoloistPlayer(client soloistClient, web webPlayback, daemon daemonHandle, deviceName string) *soloistPlayer {
	p := &soloistPlayer{
		client:    client,
		web:       web,
		daemon:    daemon,
		optDevice: deviceName,
		out:       make(chan soloist.Event, 256),
		done:      make(chan struct{}),
	}
	p.wg.Add(1)
	go p.pump(client.Events())
	if daemon != nil {
		if logs := daemon.Logs(); logs != nil {
			p.wg.Add(1)
			go p.pump(logs)
		}
	}
	go func() {
		p.wg.Wait()
		close(p.out)
	}()
	return p
}

// pump forwards events from in to the merged stream until in closes or
// the player is closed.
func (p *soloistPlayer) pump(in <-chan soloist.Event) {
	defer p.wg.Done()
	if in == nil {
		return
	}
	for {
		select {
		case <-p.done:
			return
		case ev, ok := <-in:
			if !ok {
				return
			}
			p.observe(ev)
			select {
			case p.out <- ev:
			case <-p.done:
				return
			}
		}
	}
}

// observe records the device name reported by Soloist.
func (p *soloistPlayer) observe(ev soloist.Event) {
	var name string
	switch e := ev.(type) {
	case soloist.AuthStateEvent:
		name = e.DeviceName
	case soloist.DeviceChangedEvent:
		name = e.DeviceName
	default:
		return
	}
	if name == "" {
		return
	}
	p.mu.Lock()
	p.authDevice = name
	p.mu.Unlock()
}

func (p *soloistPlayer) Events() <-chan soloist.Event { return p.out }

func (p *soloistPlayer) Play(ctx context.Context) error  { return p.client.Play(ctx) }
func (p *soloistPlayer) Pause(ctx context.Context) error { return p.client.Pause(ctx) }
func (p *soloistPlayer) PlayURI(ctx context.Context, uri string) error {
	return p.client.PlayURI(ctx, uri)
}
func (p *soloistPlayer) Next(ctx context.Context) error { return p.client.Next(ctx) }
func (p *soloistPlayer) Prev(ctx context.Context) error { return p.client.Prev(ctx) }
func (p *soloistPlayer) Seek(ctx context.Context, positionMS int64) error {
	return p.client.Seek(ctx, positionMS)
}
func (p *soloistPlayer) SetVolume(ctx context.Context, volume int) error {
	return p.client.SetVolume(ctx, clamp(volume, 0, 100))
}
func (p *soloistPlayer) SetShuffle(ctx context.Context, on bool) error {
	return p.client.SetShuffle(ctx, on)
}
func (p *soloistPlayer) SetRepeat(ctx context.Context, mode soloist.RepeatMode) error {
	return p.client.SetRepeat(ctx, mode)
}
func (p *soloistPlayer) AddToQueue(ctx context.Context, uri string) error {
	return p.client.AddToQueue(ctx, uri)
}
func (p *soloistPlayer) Activate(ctx context.Context) error     { return p.client.Activate(ctx) }
func (p *soloistPlayer) RefreshState(ctx context.Context) error { return p.client.GetState(ctx) }
func (p *soloistPlayer) RefreshQueue(ctx context.Context, limit int) error {
	return p.client.GetQueue(ctx, limit)
}

// PlayInContext implements Player.
func (p *soloistPlayer) PlayInContext(ctx context.Context, contextURI, trackURI string, trackURIs []string) error {
	direct := isDirectContext(contextURI)
	if trackURI == "" {
		if direct {
			if p.web != nil {
				if err := p.startOnDevice(ctx, contextURI, "", nil); err == nil {
					return nil
				}
			}
			return p.client.PlayURI(ctx, contextURI)
		}
		if len(trackURIs) == 0 {
			return errors.New("nothing to play")
		}
		trackURI = trackURIs[0]
	}

	var webErr error
	if p.web != nil {
		var err error
		switch {
		case direct && spotify.KindFromURI(contextURI) == "artist" && len(trackURIs) > 0:
			// The Web API cannot offset into an artist context; play the
			// list the track came from instead.
			err = p.startOnDevice(ctx, "", "", uriWindow(trackURIs, trackURI, maxPlaybackURIs))
		case direct:
			offset := trackURI
			if spotify.KindFromURI(contextURI) == "artist" {
				offset = ""
			}
			err = p.startOnDevice(ctx, contextURI, offset, nil)
		default:
			err = p.startOnDevice(ctx, "", "", uriWindow(trackURIs, trackURI, maxPlaybackURIs))
		}
		if err == nil {
			return nil
		}
		webErr = err
	}

	// Degraded: play the track alone, then queue what follows it.
	if err := p.client.PlayURI(ctx, trackURI); err != nil {
		if webErr != nil {
			return fmt.Errorf("%w (Web API: %v)", err, webErr)
		}
		return err
	}
	queued := 0
	for _, u := range followingTracks(trackURIs, trackURI, maxFallbackQueue) {
		if err := p.client.AddToQueue(ctx, u); err != nil {
			break
		}
		queued++
	}
	return &DegradedError{Cause: webErr, Queued: queued}
}

// startOnDevice calls StartPlayback on this Soloist's Web API device,
// re-resolving the device id once when a cached id fails.
func (p *soloistPlayer) startOnDevice(ctx context.Context, contextURI, offsetURI string, uris []string) error {
	id, cached, err := p.resolveDevice(ctx, false)
	if err != nil {
		return err
	}
	err = p.web.StartPlayback(ctx, id, contextURI, offsetURI, uris)
	if err == nil || !cached {
		if err != nil {
			p.forgetDevice()
		}
		return err
	}
	p.forgetDevice()
	id2, _, rerr := p.resolveDevice(ctx, true)
	if rerr != nil {
		return err
	}
	if err = p.web.StartPlayback(ctx, id2, contextURI, offsetURI, uris); err != nil {
		p.forgetDevice()
	}
	return err
}

func (p *soloistPlayer) deviceName() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.authDevice != "" {
		return p.authDevice
	}
	return p.optDevice
}

func (p *soloistPlayer) forgetDevice() {
	p.mu.Lock()
	p.deviceID = ""
	p.deviceIDName = ""
	p.mu.Unlock()
}

// resolveDevice returns the Web API device id of this Soloist and whether
// it came from the cache.
func (p *soloistPlayer) resolveDevice(ctx context.Context, force bool) (id string, cached bool, err error) {
	name := p.deviceName()
	if name == "" {
		return "", false, fmt.Errorf("%w: device name unknown", ErrDeviceNotFound)
	}
	p.mu.Lock()
	if !force && p.deviceID != "" && strings.EqualFold(p.deviceIDName, name) {
		id := p.deviceID
		p.mu.Unlock()
		return id, true, nil
	}
	p.mu.Unlock()

	devs, err := p.web.Devices(ctx)
	if err != nil {
		return "", false, err
	}
	for _, d := range devs {
		if d.ID != "" && strings.EqualFold(strings.TrimSpace(d.Name), strings.TrimSpace(name)) {
			if d.IsRestricted {
				return "", false, fmt.Errorf("device %q does not accept Web API commands", d.Name)
			}
			p.mu.Lock()
			p.deviceID, p.deviceIDName = d.ID, name
			p.mu.Unlock()
			return d.ID, false, nil
		}
	}
	return "", false, fmt.Errorf("%w: %q is not in the device list (open a Spotify app on the same network and select it once)", ErrDeviceNotFound, name)
}

// isDirectContext reports whether Spotify can start contextURI itself.
func isDirectContext(uri string) bool {
	if !strings.HasPrefix(uri, "spotify:") || uri == LikedSongsURI {
		return false
	}
	switch spotify.KindFromURI(uri) {
	case "album", "playlist", "artist", "show":
		return true
	}
	return false
}

// uriWindow returns up to max URIs from list starting at start. When start
// is not in list, it returns just start.
func uriWindow(list []string, start string, max int) []string {
	i := indexOf(list, start)
	if i < 0 {
		return []string{start}
	}
	end := i + max
	if end > len(list) {
		end = len(list)
	}
	out := make([]string, end-i)
	copy(out, list[i:end])
	return out
}

// followingTracks returns up to max track URIs that follow start in list.
func followingTracks(list []string, start string, max int) []string {
	i := indexOf(list, start)
	if i < 0 {
		return nil
	}
	var out []string
	for _, u := range list[i+1:] {
		if len(out) >= max {
			break
		}
		if spotify.KindFromURI(u) == "track" {
			out = append(out, u)
		}
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Info implements Player.
func (p *soloistPlayer) Info() PlayerInfo {
	p.mu.Lock()
	version := p.version
	p.mu.Unlock()
	info := PlayerInfo{
		Backend:    "soloist",
		Managed:    p.daemon != nil,
		Binary:     p.binary,
		Version:    version,
		DeviceName: p.deviceName(),
		WSAddr:     p.client.Addr(),
		DataDir:    p.dataDir,
	}
	if p.daemon != nil {
		info.PID = p.daemon.PID()
		info.Logs = p.daemon.RecentLogs()
		if info.WSAddr == "" {
			info.WSAddr = p.daemon.Addr()
		}
	} else if p.dataDir != "" {
		info.PID = readPID(filepath.Join(p.dataDir, "soloist.pid"))
	}
	return info
}

func readPID(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return n
}

// Close implements Player: closes the client and stops a managed daemon
// unless KeepRunning.
func (p *soloistPlayer) Close() error {
	p.closeOnce.Do(func() {
		close(p.done)
		p.closeErr = p.client.Close()
		if p.daemon != nil && !p.keepRunning {
			if err := p.daemon.Stop(); err != nil && p.closeErr == nil {
				p.closeErr = err
			}
		}
		// With KeepRunning the daemon must outlive the life context, so
		// it is not cancelled then (exec.CommandContext would kill it).
		if p.cancel != nil && (p.daemon == nil || !p.keepRunning) {
			p.cancel()
		}
		p.wg.Wait()
	})
	return p.closeErr
}
