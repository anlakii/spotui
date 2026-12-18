package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	c := Default()
	if c.Soloist.APIKeyEnv != "SOLOIST_API_KEY" {
		t.Errorf("api_key_env = %q", c.Soloist.APIKeyEnv)
	}
	if !strings.HasPrefix(c.Soloist.DeviceName, "spotui") {
		t.Errorf("device name = %q", c.Soloist.DeviceName)
	}
	if c.Spotify.RedirectPort != 8898 || c.UI.Theme != "spotify" || c.UI.Icons != "unicode" ||
		!c.UI.CoverArt || !c.UI.Mouse || c.UI.SeekStepS != 5 || c.UI.VolumeStep != 5 ||
		c.UI.StartPage != "home" || c.Soloist.Volume != -1 {
		t.Errorf("unexpected defaults: %+v", c)
	}
	if err := c.Validate(); err != nil {
		t.Errorf("defaults invalid: %v", err)
	}
	if c.SeekStep() != 5*time.Second {
		t.Errorf("seek step %v", c.SeekStep())
	}
	if got := c.RedirectURI(); got != "http://127.0.0.1:8898/callback" {
		t.Errorf("redirect uri %q", got)
	}
}

func TestLoadMissingReturnsDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.UI.Theme != "spotify" || !c.UI.CoverArt {
		t.Errorf("not defaults: %+v", c)
	}
}

func TestLoadMergesOverDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	data := `
[ui]
theme = "nord"
cover_art = false

[spotify]
client_id = "abc123"
`
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.UI.Theme != "nord" || c.UI.CoverArt {
		t.Errorf("file values not applied: %+v", c.UI)
	}
	if !c.UI.Mouse || c.UI.VolumeStep != 5 || c.Spotify.RedirectPort != 8898 {
		t.Errorf("defaults lost: %+v", c)
	}
	if c.Spotify.ClientID != "abc123" {
		t.Errorf("client id %q", c.Spotify.ClientID)
	}
}

func TestLoadUnknownKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	data := "[ui]\nthemez = \"x\"\n[bogus]\nkey = 1\n"
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(p)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"ui.themez", "bogus.key", "unknown key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestLoadSyntaxError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte("[ui\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("expected error")
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub", "spotui")
	p := filepath.Join(dir, "config.toml")
	c := Default()
	c.UI.Theme = "dracula"
	c.UI.Mouse = false
	c.Soloist.Attach = "127.0.0.1:9000"
	c.Spotify.ClientID = "cid"
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != c {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got, c)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("file mode %v", st.Mode().Perm())
		}
		dst, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if dst.Mode().Perm() != 0o700 {
			t.Errorf("dir mode %v", dst.Mode().Perm())
		}
	}
	// Saving again overwrites.
	c.UI.Theme = "nord"
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, _ = Load(p)
	if got.UI.Theme != "nord" {
		t.Errorf("overwrite failed: %q", got.UI.Theme)
	}
}

func TestAPIKey(t *testing.T) {
	c := Default()
	c.Soloist.APIKeyEnv = "SPOTUI_TEST_KEY_ENV"
	t.Setenv("SPOTUI_TEST_KEY_ENV", "")
	if _, err := c.APIKey(); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("want ErrNoAPIKey, got %v", err)
	} else if !strings.Contains(err.Error(), SoloistDashboardURL) {
		t.Errorf("error should explain where to get a key: %v", err)
	}
	if c.APIKeySource() != "" {
		t.Errorf("source %q", c.APIKeySource())
	}
	t.Setenv("SPOTUI_TEST_KEY_ENV", "from-env")
	if k, err := c.APIKey(); err != nil || k != "from-env" {
		t.Errorf("env key = %q, %v", k, err)
	}
	if !strings.Contains(c.APIKeySource(), "SPOTUI_TEST_KEY_ENV") {
		t.Errorf("source %q", c.APIKeySource())
	}
	c.Soloist.APIKey = "  from-config "
	if k, err := c.APIKey(); err != nil || k != "from-config" {
		t.Errorf("config key = %q, %v", k, err)
	}
}

func TestValidate(t *testing.T) {
	c := Default()
	c.UI.Icons = "emoji"
	c.UI.VolumeStep = 0
	c.Spotify.RedirectPort = 70000
	c.Soloist.Attach = "nonsense"
	c.Soloist.Volume = 200
	c.Soloist.CacheSize = 50
	err := c.Validate()
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"ui.icons", "ui.volume_step", "spotify.redirect_port", "soloist.attach", "initial_volume", "cache_size_mb"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
	c = Default()
	c.Soloist.Attach = "auto"
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
	c.Soloist.Attach = "[::1]:4000"
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPaths(t *testing.T) {
	p, err := Path()
	if err != nil {
		t.Skip("no user config dir:", err)
	}
	if filepath.Base(p) != "config.toml" || filepath.Base(filepath.Dir(p)) != "spotui" {
		t.Errorf("path %q", p)
	}
	tp, err := TokenPath()
	if err != nil || filepath.Base(tp) != "token.json" || filepath.Dir(tp) != filepath.Dir(p) {
		t.Errorf("token path %q %v", tp, err)
	}
	dd, err := DataDir()
	if err != nil || !strings.Contains(dd, "spotui") {
		t.Errorf("data dir %q %v", dd, err)
	}
}
