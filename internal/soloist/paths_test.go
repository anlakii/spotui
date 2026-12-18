package soloist

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	if _, err := Discover(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing files: err = %v, want ErrNotExist", err)
	}
	cases := []struct{ addr, port, want string }{
		{"127.0.0.1\n", "4567\n", "127.0.0.1:4567"},
		{"0.0.0.0", "1", "127.0.0.1:1"},
		{"", "80", "127.0.0.1:80"},
		{"::", "9000", "[::1]:9000"},
		{"::1", "9000", "[::1]:9000"},
		{"[fe80::1]", "9000", "[fe80::1]:9000"},
		{"192.168.1.2:777", "777", "192.168.1.2:777"},
		{"ws://127.0.0.1:5555/", "", "127.0.0.1:5555"},
		{"localhost", "8080", "127.0.0.1:8080"},
	}
	for _, tc := range cases {
		os.WriteFile(filepath.Join(dir, wsAddrFile), []byte(tc.addr), 0o600)
		os.WriteFile(filepath.Join(dir, wsPortFile), []byte(tc.port), 0o600)
		got, err := Discover(dir)
		if err != nil || got != tc.want {
			t.Errorf("Discover(%q,%q) = %q, %v; want %q", tc.addr, tc.port, got, err, tc.want)
		}
	}
	for _, bad := range []string{"0", "abc", "70000", ""} {
		os.WriteFile(filepath.Join(dir, wsAddrFile), []byte("127.0.0.1"), 0o600)
		os.WriteFile(filepath.Join(dir, wsPortFile), []byte(bad), 0o600)
		if _, err := Discover(dir); err == nil {
			t.Errorf("Discover(port %q) succeeded", bad)
		}
	}
}

func TestDefaultDirs(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	home := filepath.FromSlash("/home/u")
	j := filepath.Join
	cases := []struct {
		goos       string
		env        map[string]string
		data, cach string
	}{
		{"linux", nil, j(home, ".local", "share", "soloist"), j(home, ".cache", "soloist")},
		{"linux", map[string]string{"XDG_DATA_HOME": "/x/data", "XDG_CACHE_HOME": "/x/cache"},
			j("/x/data", "soloist"), j("/x/cache", "soloist")},
		{"linux", map[string]string{"XDG_DATA_HOME": "rel", "XDG_CACHE_HOME": "rel"},
			j(home, ".local", "share", "soloist"), j(home, ".cache", "soloist")},
		{"linux", map[string]string{"STATE_DIRECTORY": "/var/lib/soloist:/other", "CACHE_DIRECTORY": "/var/cache/soloist", "XDG_DATA_HOME": "/x"},
			"/var/lib/soloist", "/var/cache/soloist"},
		{"darwin", map[string]string{"XDG_DATA_HOME": "/x"},
			j(home, "Library", "Application Support", "soloist"), j(home, "Library", "Caches", "soloist")},
		{"windows", map[string]string{"LOCALAPPDATA": `C:\Users\u\AppData\Local`},
			j(`C:\Users\u\AppData\Local`, "soloist", "data"), j(`C:\Users\u\AppData\Local`, "soloist", "cache")},
		{"windows", nil, j(home, "AppData", "Local", "soloist", "data"), j(home, "AppData", "Local", "soloist", "cache")},
	}
	for _, tc := range cases {
		if runtime.GOOS == "windows" && tc.goos != "windows" {
			continue // Unix absolute paths are not absolute on Windows
		}
		if got := defaultDataDir(tc.goos, env(tc.env), home); got != tc.data {
			t.Errorf("%s %v data = %q, want %q", tc.goos, tc.env, got, tc.data)
		}
		if got := defaultCacheDir(tc.goos, env(tc.env), home); got != tc.cach {
			t.Errorf("%s %v cache = %q, want %q", tc.goos, tc.env, got, tc.cach)
		}
	}
	if DefaultDataDir() == "" || DefaultCacheDir() == "" {
		t.Error("default dirs empty on this machine")
	}
}

func TestSupported(t *testing.T) {
	for _, p := range []string{"linux/amd64", "linux/arm64", "linux/arm", "darwin/arm64", "windows/amd64"} {
		goos, goarch, _ := strings.Cut(p, "/")
		if !supportedPlatform(goos, goarch) {
			t.Errorf("%s should be supported", p)
		}
	}
	for _, p := range []string{"darwin/amd64", "windows/arm64", "linux/386", "freebsd/amd64"} {
		goos, goarch, _ := strings.Cut(p, "/")
		if supportedPlatform(goos, goarch) {
			t.Errorf("%s should not be supported", p)
		}
	}
	ok, url := Supported()
	if url != DownloadURL || ok != supportedPlatform(runtime.GOOS, runtime.GOARCH) {
		t.Errorf("Supported() = %v, %q", ok, url)
	}
}

func TestFindBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, binaryName())
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindBinary(bin)
	if err != nil || got != bin {
		t.Fatalf("FindBinary(file) = %q, %v", got, err)
	}
	got, err = FindBinary(dir)
	if err != nil || got != bin {
		t.Fatalf("FindBinary(dir) = %q, %v", got, err)
	}
	if _, err := FindBinary(filepath.Join(dir, "nope")); !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("missing: err = %v", err)
	}
	if runtime.GOOS != "windows" {
		noexec := filepath.Join(dir, "noexec")
		os.WriteFile(noexec, nil, 0o644)
		if _, err := FindBinary(noexec); !errors.Is(err, ErrBinaryNotFound) {
			t.Fatalf("non-executable: err = %v", err)
		}
	}

	// PATH lookup.
	t.Setenv("PATH", dir)
	got, err = FindBinary("")
	if err != nil || got != bin {
		t.Fatalf("FindBinary(\"\") via PATH = %q, %v", got, err)
	}
}

func TestBuildArgs(t *testing.T) {
	opts := DaemonOptions{DeviceName: "dev", APIKey: "k", InitialVolume: -1}
	args, err := buildArgs(opts, "/data")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--device-name", "dev", "--api-key", "k", "--data-dir", "/data", "--ws", "127.0.0.1:0"}
	if !slices.Equal(args, want) {
		t.Fatalf("args = %q, want %q", args, want)
	}

	opts = DaemonOptions{DeviceName: "dev", APIKey: "k", CacheSizeMB: 200, InitialVolume: 150,
		PipeWireDev: "pw", WSAddr: "0.0.0.0:9000", Verbose: true}
	args, _ = buildArgs(opts, "/data")
	s := strings.Join(args, " ")
	for _, part := range []string{"--cache-size 200", "--initial-volume 100", "--ws 0.0.0.0:9000", "--verbose"} {
		if !strings.Contains(s, part) {
			t.Errorf("args %q missing %q", s, part)
		}
	}
	if got := strings.Contains(s, "--pipewire-device pw"); got != (runtime.GOOS == "linux") {
		t.Errorf("pipewire flag presence = %v on %s", got, runtime.GOOS)
	}
	if _, err := buildArgs(DaemonOptions{DeviceName: "d", APIKey: "k", CacheSizeMB: 50}, "/d"); err == nil {
		t.Error("cache size 50 accepted")
	}
}

func TestRedact(t *testing.T) {
	if got := redact("key=abc123 again abc123", "abc123"); strings.Contains(got, "abc123") {
		t.Fatalf("redact = %q", got)
	}
	if got := redact("x", ""); got != "x" {
		t.Fatalf("redact with empty secret = %q", got)
	}
}

func TestProcessAlive(t *testing.T) {
	if runtime.GOOS != "windows" && !isUnix() {
		t.Skip("no liveness check on this platform")
	}
	if !processAlive(os.Getpid()) {
		t.Fatal("own process not alive")
	}
	if processAlive(0) || processAlive(-1) {
		t.Fatal("pid <= 0 alive")
	}
	if processAlive(1 << 30) {
		t.Fatal("absurd pid alive")
	}
}

func isUnix() bool {
	switch runtime.GOOS {
	case "windows", "js", "wasip1", "plan9":
		return false
	}
	return true
}

func TestExitError(t *testing.T) {
	err := error(&ExitError{Code: ExitBuildExpired, LastLines: []string{"expired"}})
	if !errors.Is(err, ErrBuildExpired) || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("exit 10: %v", err)
	}
	err = &ExitError{Code: 1}
	if errors.Is(err, ErrBuildExpired) {
		t.Fatal("exit 1 matches ErrBuildExpired")
	}
}
