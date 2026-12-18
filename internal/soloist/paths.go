package soloist

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DownloadURL is the official Soloist downloads page.
const DownloadURL = "https://developer.spotify.com/documentation/soloist/reference/downloads-and-updates"

// Files Soloist writes into its data dir.
const (
	wsAddrFile = "ws.addr"
	wsPortFile = "ws.port"
	pidFile    = "soloist.pid"
)

// ErrBinaryNotFound is returned (wrapped) by FindBinary when no Soloist
// executable could be located.
var ErrBinaryNotFound = errors.New("soloist: binary not found")

// Discover reads ws.addr and ws.port from dataDir ("" = DefaultDataDir())
// and returns "host:port". Wildcard listen addresses (0.0.0.0, ::, empty)
// are mapped to the matching loopback address. Missing files yield an
// error matching fs.ErrNotExist.
func Discover(dataDir string) (string, error) {
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	if dataDir == "" {
		return "", errors.New("soloist: no data dir to discover from")
	}
	rawPort, err := os.ReadFile(filepath.Join(dataDir, wsPortFile))
	if err != nil {
		return "", fmt.Errorf("soloist: read %s: %w", wsPortFile, err)
	}
	rawAddr, err := os.ReadFile(filepath.Join(dataDir, wsAddrFile))
	if err != nil {
		return "", fmt.Errorf("soloist: read %s: %w", wsAddrFile, err)
	}
	return parseEndpoint(string(rawAddr), string(rawPort))
}

func parseEndpoint(rawAddr, rawPort string) (string, error) {
	host := strings.TrimSpace(rawAddr)
	portStr := strings.TrimSpace(rawPort)

	// Tolerate ws.addr holding "host:port" or a ws:// URL.
	host = strings.TrimPrefix(host, "ws://")
	host = strings.TrimSuffix(host, "/")
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		if portStr == "" {
			portStr = p
		}
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", fmt.Errorf("soloist: invalid port %q in %s", portStr, wsPortFile)
	}
	switch host {
	case "", "0.0.0.0", "*", "localhost":
		host = "127.0.0.1"
	case "::", "::0":
		host = "::1"
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// DefaultDataDir mirrors Soloist's default data dir per OS:
// Linux $STATE_DIRECTORY, $XDG_DATA_HOME/soloist, ~/.local/share/soloist;
// macOS ~/Library/Application Support/soloist; Windows %LOCALAPPDATA%\soloist\data.
func DefaultDataDir() string { return defaultDataDir(runtime.GOOS, os.Getenv, homeDir()) }

// DefaultCacheDir mirrors Soloist's default cache dir per OS:
// Linux $CACHE_DIRECTORY, $XDG_CACHE_HOME/soloist, ~/.cache/soloist;
// macOS ~/Library/Caches/soloist; Windows %LOCALAPPDATA%\soloist\cache.
func DefaultCacheDir() string { return defaultCacheDir(runtime.GOOS, os.Getenv, homeDir()) }

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// firstDir returns the first entry of a systemd-style colon-separated
// directory list.
func firstDir(v string) string {
	if i := strings.IndexByte(v, ':'); i >= 0 {
		v = v[:i]
	}
	return v
}

func joinIf(base string, elem ...string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, elem...)...)
}

func defaultDataDir(goos string, getenv func(string) string, home string) string {
	switch goos {
	case "darwin":
		return joinIf(home, "Library", "Application Support", "soloist")
	case "windows":
		return joinIf(localAppData(getenv, home), "soloist", "data")
	default:
		if d := firstDir(getenv("STATE_DIRECTORY")); d != "" {
			return d
		}
		if d := getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
			return filepath.Join(d, "soloist")
		}
		return joinIf(home, ".local", "share", "soloist")
	}
}

func defaultCacheDir(goos string, getenv func(string) string, home string) string {
	switch goos {
	case "darwin":
		return joinIf(home, "Library", "Caches", "soloist")
	case "windows":
		return joinIf(localAppData(getenv, home), "soloist", "cache")
	default:
		if d := firstDir(getenv("CACHE_DIRECTORY")); d != "" {
			return d
		}
		if d := getenv("XDG_CACHE_HOME"); filepath.IsAbs(d) {
			return filepath.Join(d, "soloist")
		}
		return joinIf(home, ".cache", "soloist")
	}
}

func localAppData(getenv func(string) string, home string) string {
	if d := getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	return joinIf(home, "AppData", "Local")
}

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "soloist.exe"
	}
	return "soloist"
}

// binaryCandidates lists the fallback locations searched by FindBinary
// after PATH.
func binaryCandidates() []string {
	name := binaryName()
	home := homeDir()
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	// spotui's own dirs: <config dir>/spotui/bin and <data dir>/spotui/bin.
	if d, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(d, "spotui", "bin"))
	}
	switch runtime.GOOS {
	case "windows":
		la := localAppData(os.Getenv, home)
		dirs = append(dirs,
			joinIf(la, "soloist"),
			joinIf(la, "soloist", "bin"),
			joinIf(la, "spotui", "bin"),
			joinIf(la, "Programs", "soloist"),
		)
	case "darwin":
		dirs = append(dirs,
			joinIf(home, ".local", "bin"),
			"/opt/homebrew/bin",
			"/usr/local/bin",
		)
	default:
		if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
			dirs = append(dirs, filepath.Join(d, "spotui", "bin"))
		}
		dirs = append(dirs,
			joinIf(home, ".local", "share", "spotui", "bin"),
			joinIf(home, ".local", "bin"),
			"/usr/local/bin",
			"/usr/bin",
			"/opt/soloist",
			"/opt/homebrew/bin",
		)
	}
	seen := map[string]bool{}
	var out []string
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, filepath.Join(d, name))
	}
	return out
}

// FindBinary resolves the soloist binary: explicit path if non-empty,
// else PATH lookup of "soloist"/"soloist.exe", else common locations
// (next to the spotui executable, ~/.local/bin, /usr/local/bin,
// /opt/homebrew/bin, %LOCALAPPDATA%\soloist, the spotui data dir's bin/).
// An explicit path may name a directory containing the binary and may
// start with "~/". Errors wrap ErrBinaryNotFound.
func FindBinary(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		p := expandHome(explicit)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			p = filepath.Join(p, binaryName())
		}
		if !filepath.IsAbs(p) && !strings.ContainsAny(p, `/\`) {
			// A bare name: resolve through PATH.
			if lp, err := exec.LookPath(p); err == nil {
				return absPath(lp), nil
			}
			return "", fmt.Errorf("%w: %q is not in PATH", ErrBinaryNotFound, explicit)
		}
		if err := checkExecutable(p); err != nil {
			return "", fmt.Errorf("%w: %s: %v", ErrBinaryNotFound, p, err)
		}
		return absPath(p), nil
	}
	if lp, err := exec.LookPath(binaryName()); err == nil {
		return absPath(lp), nil
	}
	cands := binaryCandidates()
	for _, p := range cands {
		if checkExecutable(p) == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w in PATH or %s; download it from %s",
		ErrBinaryNotFound, strings.Join(cands, ", "), DownloadURL)
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if h := homeDir(); h != "" {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func checkExecutable(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return errors.New("is a directory")
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		return fs.ErrPermission
	}
	return nil
}

// Version runs `soloist --version` and returns its trimmed output.
// binary "" = FindBinary(""). Without a ctx deadline it times out after 10s.
func Version(ctx context.Context, binary string) (string, error) {
	bin, err := FindBinary(binary)
	if err != nil {
		return "", err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, "--version")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == ExitBuildExpired {
			return text, &ExitError{Code: ExitBuildExpired, LastLines: splitLines(text)}
		}
		if text != "" {
			return "", fmt.Errorf("soloist --version: %w: %s", err, text)
		}
		return "", fmt.Errorf("soloist --version: %w", err)
	}
	return text, nil
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// Supported reports whether Soloist ships a build for this GOOS/GOARCH
// (linux arm64/arm/amd64, darwin arm64, windows amd64) and a download
// URL for it. The URL is the official downloads page and is returned
// even when ok is false.
func Supported() (ok bool, downloadURL string) {
	return supportedPlatform(runtime.GOOS, runtime.GOARCH), DownloadURL
}

func supportedPlatform(goos, goarch string) bool {
	switch goos + "/" + goarch {
	case "linux/amd64", "linux/arm64", "linux/arm",
		"darwin/arm64",
		"windows/amd64":
		return true
	}
	return false
}
