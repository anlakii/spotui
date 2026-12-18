// Package config loads and saves spotui's TOML config.
//
// STUB: owned by the "platform" agent. Exported names are a contract.
package config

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

// Default returns defaults.
func Default() Config { return Config{} }

// Dir returns the spotui config dir.
func Dir() (string, error) { return "", nil }

// Path returns the config file path.
func Path() (string, error) { return "", nil }

// Load reads the config (defaults when missing). path "" = Path().
func Load(path string) (Config, error) { return Default(), nil }

// Save writes the config (0600). path "" = Path().
func Save(path string, c Config) error { return nil }
