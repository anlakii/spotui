package soloist

// STUB: owned by the "soloist" agent. Exported signatures are a contract.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	logRingSize       = 500
	logChanSize       = 512
	maxLogLineBytes   = 8 << 10
	defaultStartWait  = 15 * time.Second
	stopGrace         = 5 * time.Second
	pollInterval      = 100 * time.Millisecond
	pipeDrainTimeout  = 2 * time.Second
	errorTailLines    = 20
	defaultWSListen   = "127.0.0.1:0"
	probeDialDeadline = 500 * time.Millisecond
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
type Daemon struct {
	proc    *os.Process
	binary  string
	dataDir string
	addr    string
	apiKey  string

	logs chan Event

	ringMu   sync.Mutex
	ring     [logRingSize]DaemonLogEvent
	ringHead int // index of the oldest entry
	ringLen  int

	exited   chan struct{} // closed once the process has exited and pipes are drained
	exitCode int           // valid after exited is closed
	exitErr  error         // valid after exited is closed

	stopMu   sync.Mutex
	stopping atomic.Bool
}

// ErrAlreadyRunning is returned when the data dir is in use.
var ErrAlreadyRunning = errAlreadyRunning{}

type errAlreadyRunning struct{}

func (errAlreadyRunning) Error() string { return "soloist: already running on this data dir" }

// ExitBuildExpired is the exit code of an expired Soloist build; errors for
// it match ErrBuildExpired.
const ExitBuildExpired = 10

// ErrBuildExpired describes exit code 10.
var ErrBuildExpired = errors.New("soloist: build expired — download a newer build from " + DownloadURL)

// ExitError reports that Soloist exited with a non-zero code. LastLines
// holds the last lines of its output (API key redacted). For Code 10,
// errors.Is(err, ErrBuildExpired) is true.
type ExitError struct {
	Code      int
	LastLines []string
}

func (e *ExitError) Error() string {
	var b strings.Builder
	if e.Code == ExitBuildExpired {
		fmt.Fprintf(&b, "%s (exit code %d)", ErrBuildExpired.Error(), e.Code)
	} else {
		fmt.Fprintf(&b, "soloist exited with code %d", e.Code)
	}
	if len(e.LastLines) > 0 {
		b.WriteString("; last output:")
		for _, l := range e.LastLines {
			b.WriteString("\n  ")
			b.WriteString(l)
		}
	}
	return b.String()
}

func (e *ExitError) Unwrap() error {
	if e.Code == ExitBuildExpired {
		return ErrBuildExpired
	}
	return nil
}

// StartDaemon launches Soloist with --ws and waits until it has written
// ws.addr/ws.port (fresh files, newer than launch) in the data dir, then
// returns. If another Soloist is already running on the same data dir
// (soloist.pid points at a live process and ws files exist) it returns
// ErrAlreadyRunning; callers then attach with Discover.
// stdout/stderr lines are delivered via Logs() as DaemonLogEvent, and
// process exit as DaemonExitEvent (exit code 10 = build expired).
//
// ctx bounds only the startup wait: cancelling it during startup kills
// the process, but cancelling it after StartDaemon returned has no
// effect — use Stop. Startup failures caused by the process exiting are
// *ExitError values carrying the last output lines.
func StartDaemon(ctx context.Context, opts DaemonOptions) (*Daemon, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.DeviceName) == "" {
		return nil, errors.New("soloist: device name is required")
	}
	if strings.TrimSpace(opts.APIKey) == "" {
		return nil, errors.New("soloist: API key is required")
	}
	bin, err := FindBinary(opts.Binary)
	if err != nil {
		return nil, err
	}
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	if dataDir == "" {
		return nil, errors.New("soloist: cannot determine a data dir; set one explicitly")
	}
	dataDir = absPath(expandHome(dataDir))
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("soloist: create data dir: %w", err)
	}

	pidAlive, running := probeRunning(dataDir)
	if running {
		return nil, ErrAlreadyRunning
	}
	if !pidAlive {
		// Leftovers from a crashed instance; removing them makes the
		// freshness check below unambiguous.
		_ = os.Remove(filepath.Join(dataDir, wsAddrFile))
		_ = os.Remove(filepath.Join(dataDir, wsPortFile))
	}

	args, err := buildArgs(opts, dataDir)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	before := statFile(filepath.Join(dataDir, wsPortFile))

	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("soloist: create pipe: %w", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return nil, fmt.Errorf("soloist: create pipe: %w", err)
	}

	cmd := exec.Command(bin, args...)
	cmd.Stdin = nil // /dev/null (NUL on Windows)
	cmd.Stdout = outW
	cmd.Stderr = errW
	setProcAttr(cmd)

	launch := time.Now()
	startErr := cmd.Start()
	// The child has its own copies now (or failed to start).
	outW.Close()
	errW.Close()
	if startErr != nil {
		outR.Close()
		errR.Close()
		return nil, fmt.Errorf("soloist: start %s: %s", bin, redact(startErr.Error(), opts.APIKey))
	}

	d := &Daemon{
		proc:    cmd.Process,
		binary:  bin,
		dataDir: dataDir,
		apiKey:  opts.APIKey,
		logs:    make(chan Event, logChanSize),
		exited:  make(chan struct{}),
	}
	var pumps sync.WaitGroup
	pumps.Add(2)
	go d.pump(outR, false, &pumps)
	go d.pump(errR, true, &pumps)
	go d.wait(cmd, &pumps, outR, errR)

	timeout := opts.StartTimeout
	if timeout <= 0 {
		timeout = defaultStartWait
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		if addr, ok := readyEndpoint(dataDir, before, launch); ok {
			d.addr = addr
			return d, nil
		}
		select {
		case <-ctx.Done():
			d.kill()
			return nil, fmt.Errorf("soloist: startup cancelled: %w", ctx.Err())
		case <-timer.C:
			_ = d.Stop()
			return nil, fmt.Errorf("soloist: timed out after %s waiting for %s in %s%s",
				timeout, wsPortFile, dataDir, formatTail(d.tail(errorTailLines)))
		case <-d.exited:
			// Lost a race with another instance on the same data dir?
			if d.exitCode == 1 {
				if _, running := probeRunning(dataDir); running {
					return nil, ErrAlreadyRunning
				}
			}
			if d.exitCode == 0 {
				return nil, fmt.Errorf("soloist: exited during startup without opening the WebSocket API%s",
					formatTail(d.tail(errorTailLines)))
			}
			return nil, &ExitError{Code: d.exitCode, LastLines: d.tail(errorTailLines)}
		case <-ticker.C:
		}
	}
}

// buildArgs assembles the command line. The API key is in it, so the
// result must never be logged.
func buildArgs(opts DaemonOptions, dataDir string) ([]string, error) {
	args := []string{
		"--device-name", opts.DeviceName,
		"--api-key", opts.APIKey,
		"--data-dir", dataDir,
	}
	if opts.CacheDir != "" {
		args = append(args, "--cache-dir", absPath(expandHome(opts.CacheDir)))
	}
	if opts.CacheSizeMB != 0 {
		if opts.CacheSizeMB < 100 {
			return nil, fmt.Errorf("soloist: cache size must be 0 or at least 100 MB, got %d", opts.CacheSizeMB)
		}
		args = append(args, "--cache-size", strconv.Itoa(opts.CacheSizeMB))
	}
	if opts.InitialVolume >= 0 {
		args = append(args, "--initial-volume", strconv.Itoa(min(opts.InitialVolume, 100)))
	}
	if opts.PipeWireDev != "" && runtime.GOOS == "linux" {
		args = append(args, "--pipewire-device", opts.PipeWireDev)
	}
	ws := strings.TrimSpace(opts.WSAddr)
	if ws == "" {
		ws = defaultWSListen
	}
	args = append(args, "--ws", ws)
	if opts.Verbose {
		args = append(args, "--verbose")
	}
	return args, nil
}

func redact(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[REDACTED]")
}

type fileSnap struct {
	exists bool
	mod    time.Time
	size   int64
}

func statFile(p string) fileSnap {
	fi, err := os.Stat(p)
	if err != nil {
		return fileSnap{}
	}
	return fileSnap{exists: true, mod: fi.ModTime(), size: fi.Size()}
}

// readyEndpoint reports the endpoint once ws.port is fresh (did not exist
// before launch, or changed since, or is newer than launch), both files
// parse, and the port accepts TCP connections.
func readyEndpoint(dataDir string, before fileSnap, launch time.Time) (string, bool) {
	now := statFile(filepath.Join(dataDir, wsPortFile))
	if !now.exists {
		return "", false
	}
	fresh := !before.exists || !now.mod.Equal(before.mod) || now.size != before.size || now.mod.After(launch)
	if !fresh {
		return "", false
	}
	addr, err := Discover(dataDir)
	if err != nil {
		return "", false
	}
	if !canDial(addr) {
		return "", false
	}
	return addr, true
}

func canDial(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, probeDialDeadline)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func readPID(dataDir string) int {
	b, err := os.ReadFile(filepath.Join(dataDir, pidFile))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// probeRunning checks for another Soloist on dataDir. pidAlive: the pid
// file names a live process. running: additionally the ws files exist and
// the endpoint accepts connections (guards against stale files and PID
// reuse).
func probeRunning(dataDir string) (pidAlive, running bool) {
	pid := readPID(dataDir)
	if pid == 0 || pid == os.Getpid() || !processAlive(pid) {
		return false, false
	}
	addr, err := Discover(dataDir)
	if err != nil {
		return true, false
	}
	return true, canDial(addr)
}

// pump forwards one output stream line by line.
func (d *Daemon) pump(r io.Reader, stderr bool, wg *sync.WaitGroup) {
	defer wg.Done()
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			if len(line) > maxLogLineBytes {
				line = line[:maxLogLineBytes] + "…"
			}
			if strings.TrimSpace(line) != "" {
				d.addLog(DaemonLogEvent{Line: redact(line, d.apiKey), Stderr: stderr, Time: time.Now()})
			}
		}
		if err != nil {
			return
		}
	}
}

func (d *Daemon) addLog(ev DaemonLogEvent) {
	d.ringMu.Lock()
	if d.ringLen < logRingSize {
		d.ring[(d.ringHead+d.ringLen)%logRingSize] = ev
		d.ringLen++
	} else {
		d.ring[d.ringHead] = ev
		d.ringHead = (d.ringHead + 1) % logRingSize
	}
	d.ringMu.Unlock()
	// Never block the pipe reader (a blocked reader would stall Soloist);
	// lines that do not fit are still in RecentLogs.
	select {
	case d.logs <- ev:
	default:
	}
}

func (d *Daemon) wait(cmd *exec.Cmd, pumps *sync.WaitGroup, readers ...*os.File) {
	waitErr := cmd.Wait()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}

	// Drain remaining output. A grandchild may keep the pipe open; don't
	// wait for it forever.
	drained := make(chan struct{})
	go func() { pumps.Wait(); close(drained) }()
	select {
	case <-drained:
	case <-time.After(pipeDrainTimeout):
		for _, r := range readers {
			_ = r.Close()
		}
		<-drained
	}
	for _, r := range readers {
		_ = r.Close()
	}

	var exitErr error
	switch {
	case code == 0:
	case d.stopping.Load() && code != ExitBuildExpired:
		// Expected: we asked it to stop.
	case code > 0:
		exitErr = &ExitError{Code: code, LastLines: d.tail(errorTailLines)}
	case waitErr != nil:
		exitErr = errors.New(redact(waitErr.Error(), d.apiKey))
	}
	d.exitCode = code
	d.exitErr = exitErr
	close(d.exited)

	// The exit event is always delivered: make room by dropping the
	// oldest buffered line if needed. We are the only sender now.
	ev := DaemonExitEvent{Code: code, Err: exitErr}
	for sent := false; !sent; {
		select {
		case d.logs <- ev:
			sent = true
		default:
			select {
			case <-d.logs:
			default:
			}
		}
	}
	close(d.logs)
}

func (d *Daemon) tail(n int) []string {
	logs := d.RecentLogs()
	if len(logs) > n {
		logs = logs[len(logs)-n:]
	}
	out := make([]string, len(logs))
	for i, l := range logs {
		out[i] = l.Line
	}
	return out
}

func formatTail(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return "; last output:\n  " + strings.Join(lines, "\n  ")
}

// Addr returns the WebSocket "host:port".
func (d *Daemon) Addr() string { return d.addr }

// PID returns the process id.
func (d *Daemon) PID() int {
	if d.proc == nil {
		return 0
	}
	return d.proc.Pid
}

// Binary returns the resolved path of the executable that was started.
func (d *Daemon) Binary() string { return d.binary }

// DataDir returns the absolute data dir passed to --data-dir.
func (d *Daemon) DataDir() string { return d.dataDir }

// Logs streams DaemonLogEvent and a final DaemonExitEvent; closed on exit.
// Lines are dropped (but kept in RecentLogs) when the consumer lags; the
// DaemonExitEvent is always delivered.
func (d *Daemon) Logs() <-chan Event { return d.logs }

// RecentLogs returns up to the last 500 log lines.
func (d *Daemon) RecentLogs() []DaemonLogEvent {
	d.ringMu.Lock()
	defer d.ringMu.Unlock()
	out := make([]DaemonLogEvent, d.ringLen)
	for i := range d.ringLen {
		out[i] = d.ring[(d.ringHead+i)%logRingSize]
	}
	return out
}

// Running reports whether the process is alive.
func (d *Daemon) Running() bool {
	select {
	case <-d.exited:
		return false
	default:
		return true
	}
}

// Exited is closed when the process has exited.
func (d *Daemon) Exited() <-chan struct{} { return d.exited }

// ExitCode returns the exit code (-1 if killed by a signal) once the
// process has exited, and ok=false while it is still running.
func (d *Daemon) ExitCode() (code int, ok bool) {
	select {
	case <-d.exited:
		return d.exitCode, true
	default:
		return 0, false
	}
}

// Stop asks the process to exit (interrupt / CTRL_BREAK on Windows,
// SIGTERM elsewhere), waits up to 5s, then kills it. It is safe to call
// more than once and after the process has exited.
func (d *Daemon) Stop() error {
	d.stopMu.Lock()
	defer d.stopMu.Unlock()
	if !d.Running() {
		return nil
	}
	d.stopping.Store(true)
	if err := interruptProcess(d.proc); err != nil {
		_ = d.proc.Kill()
	}
	select {
	case <-d.exited:
		return nil
	case <-time.After(stopGrace):
	}
	if err := d.proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("soloist: kill pid %d: %w", d.proc.Pid, err)
	}
	select {
	case <-d.exited:
		return nil
	case <-time.After(stopGrace):
		return fmt.Errorf("soloist: pid %d did not exit after kill", d.proc.Pid)
	}
}

// kill terminates immediately (startup cancelled).
func (d *Daemon) kill() {
	d.stopping.Store(true)
	_ = d.proc.Kill()
	select {
	case <-d.exited:
	case <-time.After(stopGrace):
	}
}
