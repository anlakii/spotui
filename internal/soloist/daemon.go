package soloist

// STUB: owned by the "soloist" agent. Exported signatures are a contract.

import (
	"context"
	"time"
)

// DaemonOptions configures a managed Soloist process.
type DaemonOptions struct {
	Binary        string // path to soloist / soloist.exe; "" = FindBinary("")
	DeviceName    string // --device-name (required)
	APIKey        string // --api-key (required, secret: never log it)
	DataDir       string // --data-dir; "" = DefaultDataDir()
	CacheDir      string // --cache-dir; "" = Soloist default
	CacheSizeMB   int    // --cache-size; 0 = omit
	InitialVolume int    // --initial-volume; <0 = omit
	PipeWireDev   string // --pipewire-device (Linux only); "" = omit
	WSAddr        string // --ws value; "" = "127.0.0.1:0"
	Verbose       bool   // --verbose
	// StartTimeout bounds waiting for ws.port to appear. 0 = 15s.
	StartTimeout time.Duration
}

// Daemon is a Soloist process started by spotui.
type Daemon struct{}

// StartDaemon launches Soloist with --ws and waits until it has written
// ws.addr/ws.port (fresh files, newer than launch) in the data dir, then
// returns. If another Soloist is already running on the same data dir
// (soloist.pid points at a live process and ws files exist) it returns
// ErrAlreadyRunning; callers then attach with Discover.
// stdout/stderr lines are delivered via Logs() as DaemonLogEvent, and
// process exit as DaemonExitEvent (exit code 10 = build expired).
func StartDaemon(ctx context.Context, opts DaemonOptions) (*Daemon, error) {
	return nil, errNotImplemented
}

// ErrAlreadyRunning is returned when the data dir is in use.
var ErrAlreadyRunning = errAlreadyRunning{}

type errAlreadyRunning struct{}

func (errAlreadyRunning) Error() string { return "soloist: already running on this data dir" }

// ErrBuildExpired describes exit code 10.
const ExitBuildExpired = 10

// Addr returns the WebSocket "host:port".
func (d *Daemon) Addr() string { return "" }

// PID returns the process id.
func (d *Daemon) PID() int { return 0 }

// Logs streams DaemonLogEvent and a final DaemonExitEvent; closed on exit.
func (d *Daemon) Logs() <-chan Event { return nil }

// RecentLogs returns up to the last 500 log lines.
func (d *Daemon) RecentLogs() []DaemonLogEvent { return nil }

// Running reports whether the process is alive.
func (d *Daemon) Running() bool { return false }

// Stop asks the process to exit (interrupt / CTRL_BREAK on Windows,
// SIGTERM elsewhere), waits up to 5s, then kills it.
func (d *Daemon) Stop() error { return nil }

// Discover reads ws.addr and ws.port from dataDir ("" = DefaultDataDir())
// and returns "host:port".
func Discover(dataDir string) (string, error) { return "", errNotImplemented }

// DefaultDataDir mirrors Soloist's default data dir per OS:
// Linux $STATE_DIRECTORY, $XDG_DATA_HOME/soloist, ~/.local/share/soloist;
// macOS ~/Library/Application Support/soloist; Windows %LOCALAPPDATA%\soloist\data.
func DefaultDataDir() string { return "" }

// DefaultCacheDir mirrors Soloist's default cache dir per OS.
func DefaultCacheDir() string { return "" }

// FindBinary resolves the soloist binary: explicit path if non-empty,
// else PATH lookup of "soloist"/"soloist.exe", else common locations
// (next to the spotui executable, ~/.local/bin, /usr/local/bin,
// /opt/homebrew/bin, %LOCALAPPDATA%\soloist, the spotui data dir's bin/).
func FindBinary(explicit string) (string, error) { return "", errNotImplemented }

// Version runs `soloist --version` and returns its trimmed output.
func Version(ctx context.Context, binary string) (string, error) { return "", errNotImplemented }

// Supported reports whether Soloist ships a build for this GOOS/GOARCH
// (linux arm64/arm/amd64, darwin arm64, windows amd64) and a download
// URL for it.
func Supported() (ok bool, downloadURL string) { return false, "" }
