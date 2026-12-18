package soloist

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as a fake "soloist" executable: when
// SPOTUI_FAKE_SOLOIST=1 is set, TestMain runs fakeSoloistMain instead of
// the tests. SPOTUI_FAKE_SOLOIST_MODE selects a behaviour:
// "" (normal), "expired" (exit 10), "fail" (exit 1), "hang" (never
// opens the WebSocket).
const (
	fakeEnv     = "SPOTUI_FAKE_SOLOIST"
	fakeModeEnv = "SPOTUI_FAKE_SOLOIST_MODE"
	fakeAPIKey  = "sk-test-SECRET-123"
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		os.Exit(fakeSoloistMain(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeSoloistMain(args []string) int {
	flags := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--version", "-V":
			fmt.Println("soloist 1.2.3 (fake)")
			return 0
		case "--verbose", "-v", "--pair", "-p":
			flags[a] = "1"
		default:
			if strings.HasPrefix(a, "-") && i+1 < len(args) {
				flags[a] = args[i+1]
				i++
			}
		}
	}
	key := flags["--api-key"]
	dataDir := flags["--data-dir"]
	if key == "" || dataDir == "" || flags["--device-name"] == "" {
		fmt.Fprintln(os.Stderr, "fake soloist: missing required flags")
		return 2
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	switch os.Getenv(fakeModeEnv) {
	case "expired":
		fmt.Fprintln(os.Stderr, "this build of soloist has expired")
		return ExitBuildExpired
	case "fail":
		fmt.Println("starting with key", key)
		fmt.Fprintln(os.Stderr, "fatal: something broke")
		return 1
	case "hang":
		fmt.Println("starting, but never listening")
		<-sigs
		return 0
	}

	_ = os.WriteFile(filepath.Join(dataDir, pidFile), []byte(strconv.Itoa(os.Getpid())), 0o600)
	f, err := newFakeSoloist(flags["--ws"], true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "listen:", err)
		return 1
	}
	host, port, _ := net.SplitHostPort(f.Addr())
	_ = os.WriteFile(filepath.Join(dataDir, wsAddrFile), []byte(host), 0o600)
	_ = os.WriteFile(filepath.Join(dataDir, wsPortFile), []byte(port), 0o600)
	fmt.Printf("listening on %s (api key %s)\n", f.Addr(), key)
	fmt.Fprintln(os.Stderr, "stderr line")

	<-sigs
	f.Close()
	_ = os.Remove(filepath.Join(dataDir, wsAddrFile))
	_ = os.Remove(filepath.Join(dataDir, wsPortFile))
	fmt.Println("bye")
	return 0
}

func fakeDaemonOpts(t *testing.T, mode string) DaemonOptions {
	t.Helper()
	switch runtime.GOOS {
	case "windows", "js", "wasip1", "plan9":
		t.Skip("fake daemon test not supported on " + runtime.GOOS)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Skip("no test executable:", err)
	}
	t.Setenv(fakeEnv, "1")
	t.Setenv(fakeModeEnv, mode)
	return DaemonOptions{
		Binary:        exe,
		DeviceName:    "spotui-test",
		APIKey:        fakeAPIKey,
		DataDir:       t.TempDir(),
		InitialVolume: -1,
		StartTimeout:  10 * time.Second,
	}
}

func TestDaemonLifecycle(t *testing.T) {
	opts := fakeDaemonOpts(t, "")
	ctx := context.Background()
	d, err := StartDaemon(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Stop() })

	if !d.Running() || d.PID() <= 0 {
		t.Fatalf("running=%v pid=%d", d.Running(), d.PID())
	}
	addr, err := Discover(opts.DataDir)
	if err != nil || addr != d.Addr() {
		t.Fatalf("Discover = %q, %v; daemon addr %q", addr, err, d.Addr())
	}
	if d.Binary() != opts.Binary || d.DataDir() != opts.DataDir {
		t.Fatalf("binary/datadir = %q %q", d.Binary(), d.DataDir())
	}

	// A client can talk to it.
	c := dial(t, ClientOptions{DataDir: opts.DataDir})
	waitEvent(t, c, "auth_state", func(ev Event) bool {
		a, ok := ev.(AuthStateEvent)
		return ok && a.LoggedIn
	})

	// Logs arrive, with the API key redacted.
	deadline := time.Now().Add(testTimeout)
	for {
		var sawKeyLine, sawStderr bool
		for _, l := range d.RecentLogs() {
			if strings.Contains(l.Line, fakeAPIKey) {
				t.Fatalf("API key leaked into logs: %q", l.Line)
			}
			if strings.Contains(l.Line, "[REDACTED]") && !l.Stderr {
				sawKeyLine = true
			}
			if l.Stderr && l.Line == "stderr line" {
				sawStderr = true
			}
		}
		if sawKeyLine && sawStderr {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("logs = %+v", d.RecentLogs())
		}
		time.Sleep(20 * time.Millisecond)
	}

	// A second start on the same data dir detects the running instance.
	if _, err := StartDaemon(ctx, opts); err != ErrAlreadyRunning {
		t.Fatalf("second StartDaemon = %v, want ErrAlreadyRunning", err)
	}

	if err := d.Stop(); err != nil {
		t.Fatal(err)
	}
	if d.Running() {
		t.Fatal("still running after Stop")
	}
	if err := d.Stop(); err != nil {
		t.Fatalf("second Stop = %v", err)
	}
	if _, err := os.Stat(filepath.Join(opts.DataDir, wsPortFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ws.port still present: %v", err)
	}
	if code, ok := d.ExitCode(); !ok || code != 0 {
		t.Fatalf("exit code = %d, %v", code, ok)
	}

	var exit *DaemonExitEvent
	for ev := range d.Logs() {
		if e, ok := ev.(DaemonExitEvent); ok {
			exit = &e
		}
	}
	if exit == nil || exit.Err != nil || exit.Code != 0 {
		t.Fatalf("exit event = %+v", exit)
	}
	var sawBye bool
	for _, l := range d.RecentLogs() {
		sawBye = sawBye || l.Line == "bye"
	}
	if !sawBye {
		t.Fatal("final output line was not captured")
	}

	// After a clean shutdown the data dir can be reused.
	d2, err := StartDaemon(ctx, opts)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if err := d2.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonStaleFiles(t *testing.T) {
	opts := fakeDaemonOpts(t, "")
	// Leftovers from a crashed instance: dead pid, stale ws files.
	os.WriteFile(filepath.Join(opts.DataDir, pidFile), []byte("1073741824"), 0o600)
	writeDiscovery(t, opts.DataDir, freeAddr(t))
	d, err := StartDaemon(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Stop()
	c := dial(t, ClientOptions{Addr: d.Addr()})
	waitConnected(t, c)
}

func TestDaemonBuildExpired(t *testing.T) {
	opts := fakeDaemonOpts(t, "expired")
	_, err := StartDaemon(context.Background(), opts)
	if !errors.Is(err, ErrBuildExpired) {
		t.Fatalf("err = %v, want ErrBuildExpired", err)
	}
	var ee *ExitError
	if !errors.As(err, &ee) || ee.Code != ExitBuildExpired {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(err.Error(), "has expired") {
		t.Fatalf("error lacks output: %v", err)
	}
}

func TestDaemonEarlyExit(t *testing.T) {
	opts := fakeDaemonOpts(t, "fail")
	_, err := StartDaemon(context.Background(), opts)
	var ee *ExitError
	if !errors.As(err, &ee) || ee.Code != 1 {
		t.Fatalf("err = %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "something broke") || !strings.Contains(msg, "code 1") {
		t.Fatalf("error lacks details: %v", msg)
	}
	if strings.Contains(msg, fakeAPIKey) {
		t.Fatalf("API key leaked: %v", msg)
	}
}

func TestDaemonStartTimeout(t *testing.T) {
	opts := fakeDaemonOpts(t, "hang")
	opts.StartTimeout = 300 * time.Millisecond
	start := time.Now()
	_, err := StartDaemon(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "never listening") {
		t.Fatalf("error lacks output: %v", err)
	}
	if time.Since(start) > 4*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
}

func TestDaemonContextCancel(t *testing.T) {
	opts := fakeDaemonOpts(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := StartDaemon(ctx, opts)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestDaemonValidation(t *testing.T) {
	if _, err := StartDaemon(context.Background(), DaemonOptions{APIKey: "k"}); err == nil {
		t.Fatal("missing device name accepted")
	}
	if _, err := StartDaemon(context.Background(), DaemonOptions{DeviceName: "d"}); err == nil {
		t.Fatal("missing API key accepted")
	}
	_, err := StartDaemon(context.Background(), DaemonOptions{DeviceName: "d", APIKey: "k", Binary: filepath.Join(t.TempDir(), "none")})
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestVersion(t *testing.T) {
	opts := fakeDaemonOpts(t, "")
	v, err := Version(context.Background(), opts.Binary)
	if err != nil || v != "soloist 1.2.3 (fake)" {
		t.Fatalf("Version = %q, %v", v, err)
	}
}
