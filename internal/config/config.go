// Package config loads and saves spotui's TOML config.
//
// Owned by the "platform" agent. Exported names are a contract.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is ~/.config/spotui/config.toml (os.UserConfigDir()/spotui).
type Config struct {
	Soloist Soloist `toml:"soloist"`
	Spotify Spotify `toml:"spotify"`
	UI      UI      `toml:"ui"`
}

type Soloist struct {
	Binary     string `toml:"binary"`      // "" = auto-detect
	APIKey     string `toml:"api_key"`     // prefer APIKeyEnv / keyfile
	APIKeyEnv  string `toml:"api_key_env"` // default "SOLOIST_API_KEY"
	DeviceName string `toml:"device_name"` // default "spotui (<hostname>)"
	DataDir    string `toml:"data_dir"`
	CacheDir   string `toml:"cache_dir"`
	CacheSize  int    `toml:"cache_size_mb"`
	Volume     int    `toml:"initial_volume"` // -1 = system default
	PipeWire   string `toml:"pipewire_device"`
	// Attach: if set ("host:port" or "auto"), connect to an already running
	// Soloist instead of launching one. "auto" = discover via data dir.
	Attach string `toml:"attach"`
	// KeepRunning leaves a managed daemon running after spotui exits.
	KeepRunning bool `toml:"keep_running"`
}

type Spotify struct {
	ClientID     string `toml:"client_id"`
	RedirectPort int    `toml:"redirect_port"` // default 8898
}

type UI struct {
	Theme      string `toml:"theme"`
	Icons      string `toml:"icons"` // unicode | nerd | ascii
	CoverArt   bool   `toml:"cover_art"`
	Mouse      bool   `toml:"mouse"`
	SeekStepS  int    `toml:"seek_step_seconds"`
	VolumeStep int    `toml:"volume_step"`
	StartPage  string `toml:"start_page"`
}

// Defaults that other packages may want to refer to.
const (
	DefaultAPIKeyEnv    = "SOLOIST_API_KEY"
	DefaultRedirectPort = 8898
	DefaultTheme        = "spotify"
	DefaultIcons        = "unicode"
	DefaultSeekStepS    = 5
	DefaultVolumeStep   = 5
	DefaultStartPage    = "home"

	// SoloistDashboardURL is where Soloist API keys are created.
	SoloistDashboardURL = "https://developer.spotify.com/dashboard/soloist"
)

// IconSets lists the valid values of ui.icons.
var IconSets = []string{"unicode", "nerd", "ascii"}

// Default returns defaults.
func Default() Config {
	return Config{
		Soloist: Soloist{
			APIKeyEnv:  DefaultAPIKeyEnv,
			DeviceName: DefaultDeviceName(),
			Volume:     -1,
		},
		Spotify: Spotify{
			RedirectPort: DefaultRedirectPort,
		},
		UI: UI{
			Theme:      DefaultTheme,
			Icons:      DefaultIcons,
			CoverArt:   true,
			Mouse:      true,
			SeekStepS:  DefaultSeekStepS,
			VolumeStep: DefaultVolumeStep,
			StartPage:  DefaultStartPage,
		},
	}
}

// DefaultDeviceName is "spotui (<short hostname>)", or "spotui" when the
// hostname is unknown.
func DefaultDeviceName() string {
	h, err := os.Hostname()
	if err != nil {
		return "spotui"
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	h = strings.TrimSpace(h)
	if h == "" {
		return "spotui"
	}
	return "spotui (" + h + ")"
}

// Dir returns the spotui config dir.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: cannot determine config directory: %w", err)
	}
	return filepath.Join(base, "spotui"), nil
}

// Path returns the config file path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// TokenPath returns where the Spotify Web API token is stored
// (config dir/token.json).
func TokenPath() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "token.json"), nil
}

// DataDir returns spotui's own data directory (logs, caches). It is not
// Soloist's data dir. Linux: $XDG_DATA_HOME/spotui or ~/.local/share/spotui;
// macOS: ~/Library/Application Support/spotui; Windows: %LOCALAPPDATA%\spotui.
// The directory is not created.
func DataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "spotui"), nil
		}
		base, err := os.UserConfigDir() // %APPDATA%
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "spotui", "data"), nil
	case "darwin", "ios":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "spotui"), nil
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" && filepath.IsAbs(d) {
			return filepath.Join(d, "spotui"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "spotui"), nil
	}
}

// Load reads the config (defaults when missing). path "" = Path().
// Values in the file override the defaults; unknown keys are an error.
func Load(path string) (Config, error) {
	c := Default()
	if path == "" {
		p, err := Path()
		if err != nil {
			return c, err
		}
		path = p
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	md, err := toml.Decode(string(data), &c)
	if err != nil {
		return Default(), fmt.Errorf("config: %s: %w", path, err)
	}
	if und := md.Undecoded(); len(und) > 0 {
		keys := make([]string, 0, len(und))
		for _, k := range und {
			keys = append(keys, k.String())
		}
		sort.Strings(keys)
		return c, fmt.Errorf("config: %s: unknown key(s): %s (see config.example.toml for valid keys)",
			path, strings.Join(keys, ", "))
	}
	if c.Soloist.APIKeyEnv == "" {
		c.Soloist.APIKeyEnv = DefaultAPIKeyEnv
	}
	if c.Soloist.DeviceName == "" {
		c.Soloist.DeviceName = DefaultDeviceName()
	}
	return c, nil
}

// Save writes the config (0600). path "" = Path(). The directory is
// created with 0700 when missing.
func Save(path string, c Config) error {
	if path == "" {
		p, err := Path()
		if err != nil {
			return err
		}
		path = p
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	var buf bytes.Buffer
	buf.WriteString("# spotui configuration. See config.example.toml for documentation.\n\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	// Write to a temp file in the same dir, then rename, so a crash never
	// leaves a truncated config behind.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return os.Chmod(path, 0o600)
}

// ErrNoAPIKey is wrapped by APIKey when no key is configured.
var ErrNoAPIKey = errors.New("no Soloist API key configured")

// APIKey returns the Soloist API key: soloist.api_key if set, else the
// environment variable named by soloist.api_key_env.
func (c Config) APIKey() (string, error) {
	if k := strings.TrimSpace(c.Soloist.APIKey); k != "" {
		return k, nil
	}
	env := c.Soloist.APIKeyEnv
	if env == "" {
		env = DefaultAPIKeyEnv
	}
	if k := strings.TrimSpace(os.Getenv(env)); k != "" {
		return k, nil
	}
	return "", fmt.Errorf("%w: set the %s environment variable or soloist.api_key in the config "+
		"(run `spotui setup`). Create a key at %s", ErrNoAPIKey, env, SoloistDashboardURL)
}

// APIKeySource describes where APIKey finds the key ("config",
// "env SOLOIST_API_KEY") or "" when there is none. It never returns the key.
func (c Config) APIKeySource() string {
	if strings.TrimSpace(c.Soloist.APIKey) != "" {
		return "config file"
	}
	env := c.Soloist.APIKeyEnv
	if env == "" {
		env = DefaultAPIKeyEnv
	}
	if strings.TrimSpace(os.Getenv(env)) != "" {
		return "environment variable " + env
	}
	return ""
}

// RedirectURI is the OAuth redirect URI to register in the Spotify app,
// e.g. "http://127.0.0.1:8898/callback".
func (c Config) RedirectURI() string {
	port := c.Spotify.RedirectPort
	if port <= 0 {
		port = DefaultRedirectPort
	}
	return "http://127.0.0.1:" + strconv.Itoa(port) + "/callback"
}

// SeekStep returns ui.seek_step_seconds as a duration (default 5s).
func (c Config) SeekStep() time.Duration {
	if c.UI.SeekStepS <= 0 {
		return DefaultSeekStepS * time.Second
	}
	return time.Duration(c.UI.SeekStepS) * time.Second
}

// Validate checks value ranges. It returns one error listing every problem.
func (c Config) Validate() error {
	var probs []string
	add := func(format string, a ...any) { probs = append(probs, fmt.Sprintf(format, a...)) }

	if cs := c.Soloist.CacheSize; cs < 0 || (cs > 0 && cs < 100) {
		add("soloist.cache_size_mb must be 0 (Soloist default) or at least 100 (got %d)", cs)
	}
	if c.Soloist.Volume < -1 || c.Soloist.Volume > 100 {
		add("soloist.initial_volume must be -1 (system default) or 0..100 (got %d)", c.Soloist.Volume)
	}
	if strings.TrimSpace(c.Soloist.DeviceName) == "" {
		add("soloist.device_name must not be empty")
	}
	if a := c.Soloist.Attach; a != "" && a != "auto" {
		if _, port, err := net.SplitHostPort(a); err != nil || port == "" {
			add("soloist.attach must be \"\", \"auto\" or \"host:port\" (got %q)", a)
		}
	}
	// soloist.binary may be a bare name, "~/..." or a directory; it is
	// resolved (and reported) by soloist.FindBinary, not here.
	if p := c.Spotify.RedirectPort; p < 1 || p > 65535 {
		add("spotify.redirect_port must be 1..65535 (got %d)", p)
	}
	if strings.ContainsAny(c.Spotify.ClientID, " \t\r\n") {
		add("spotify.client_id must not contain whitespace")
	}
	validIcons := false
	for _, s := range IconSets {
		if c.UI.Icons == s {
			validIcons = true
		}
	}
	if !validIcons {
		add("ui.icons must be one of %s (got %q)", strings.Join(IconSets, ", "), c.UI.Icons)
	}
	if c.UI.SeekStepS < 1 || c.UI.SeekStepS > 600 {
		add("ui.seek_step_seconds must be 1..600 (got %d)", c.UI.SeekStepS)
	}
	if c.UI.VolumeStep < 1 || c.UI.VolumeStep > 100 {
		add("ui.volume_step must be 1..100 (got %d)", c.UI.VolumeStep)
	}
	if strings.TrimSpace(c.UI.Theme) == "" {
		add("ui.theme must not be empty")
	}
	if len(probs) == 0 {
		return nil
	}
	return errors.New("invalid config:\n  - " + strings.Join(probs, "\n  - "))
}
