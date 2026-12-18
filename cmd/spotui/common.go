package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/config"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// configPath resolves --config ("" = default path).
func configPath(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	return config.Path()
}

// loadConfig loads and validates the config.
func loadConfig(path string) (config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return cfg, &friendlyError{title: "Could not load the config", cause: err,
			hints: []string{"Fix the file with " + st.key.Render("spotui config edit") + ", or recreate it with " + st.key.Render("spotui setup")}}
	}
	return cfg, nil
}

func soloistDataDir(cfg config.Config) string {
	if cfg.Soloist.DataDir != "" {
		return cfg.Soloist.DataDir
	}
	return soloist.DefaultDataDir()
}

func newAuthenticator(cfg config.Config) (*spotify.Authenticator, error) {
	tp, err := config.TokenPath()
	if err != nil {
		return nil, err
	}
	return spotify.NewAuthenticator(spotify.AuthConfig{
		ClientID:    cfg.Spotify.ClientID,
		RedirectURI: cfg.RedirectURI(),
		TokenPath:   tp,
	}), nil
}

// buildLibrary returns a Web API client, or nil and a reason shown on the
// home page.
func buildLibrary(cfg config.Config) (*spotify.Client, string) {
	if cfg.Spotify.ClientID == "" {
		return nil, "The Spotify Web API is not set up, so your library and search are unavailable. " +
			"Add a Spotify app client ID with `spotui setup`, then run `spotui login`."
	}
	auth, err := newAuthenticator(cfg)
	if err != nil {
		return nil, "Cannot locate the Spotify token: " + err.Error()
	}
	if err := auth.Load(); err != nil {
		return nil, "Could not read the stored Spotify token (" + err.Error() + "). Run `spotui login` again."
	}
	if !auth.LoggedIn() {
		return nil, "Not logged in to Spotify, so your library and search are unavailable. Run `spotui login` in another terminal, then restart spotui."
	}
	return spotify.NewClient(auth, nil), ""
}

// soloistOptions maps the config onto backend options.
func soloistOptions(cfg config.Config, apiKey string, verbose bool, web *spotify.Client) backend.SoloistOptions {
	return backend.SoloistOptions{
		Daemon: soloist.DaemonOptions{
			Binary:        cfg.Soloist.Binary,
			DeviceName:    cfg.Soloist.DeviceName,
			APIKey:        apiKey,
			DataDir:       cfg.Soloist.DataDir,
			CacheDir:      cfg.Soloist.CacheDir,
			CacheSizeMB:   cfg.Soloist.CacheSize,
			InitialVolume: cfg.Soloist.Volume, // -1 = omit (0 would start muted)
			PipeWireDev:   cfg.Soloist.PipeWire,
			Verbose:       verbose,
		},
		Attach:      cfg.Soloist.Attach,
		KeepRunning: cfg.Soloist.KeepRunning,
		Web:         web,
		DeviceName:  cfg.Soloist.DeviceName,
	}
}

// preflight checks what a managed daemon needs and returns the API key.
func preflight(cfg config.Config) (string, error) {
	if ok, url := soloist.Supported(); !ok {
		hints := []string{
			"Run Soloist on a supported machine (Linux x86-64/ARM, Apple Silicon Mac, Windows x86-64) and connect with " +
				st.key.Render("spotui --attach host:port"),
			"Or explore the interface offline: " + st.key.Render("spotui --demo"),
			"Downloads: " + st.url.Render(url),
		}
		if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" {
			hints = append([]string{"Soloist ships for Apple Silicon only on macOS; Intel Macs cannot run it locally."}, hints...)
		}
		return "", &friendlyError{
			title: fmt.Sprintf("Soloist has no build for %s/%s", runtime.GOOS, runtime.GOARCH),
			hints: hints,
		}
	}
	if _, err := soloist.FindBinary(cfg.Soloist.Binary); err != nil {
		return "", binaryNotFound(err)
	}
	key, err := cfg.APIKey()
	if err != nil {
		return "", &friendlyError{
			title: "No Soloist API key",
			hints: []string{
				"Create a key at " + st.url.Render(config.SoloistDashboardURL),
				"Then " + envHint(cfg.Soloist.APIKeyEnv) + ", or store it with " + st.key.Render("spotui setup"),
				"Already running Soloist yourself? Use " + st.key.Render("spotui --attach auto"),
			},
		}
	}
	return key, nil
}

func envHint(name string) string {
	if name == "" {
		name = config.DefaultAPIKeyEnv
	}
	if runtime.GOOS == "windows" {
		return "set it in PowerShell: " + st.key.Render(`$env:`+name+` = "<key>"`)
	}
	return "export it: " + st.key.Render("export "+name+"=<key>")
}

func binaryNotFound(err error) error {
	ok, url := soloist.Supported()
	hints := []string{
		"Getting started: " + st.url.Render(gettingStartedURL),
		"Download Soloist for your platform: " + st.url.Render(url),
		"Put the binary in your PATH, or set its location with " + st.key.Render("spotui setup") +
			" (soloist.binary in the config)",
	}
	if !ok {
		hints = append(hints, "This platform has no Soloist build; use "+st.key.Render("--attach host:port")+" or "+st.key.Render("--demo"))
	}
	return &friendlyError{title: "Soloist binary not found", cause: err, hints: hints}
}

// explainStartError turns a NewSoloistPlayer error into actionable advice.
func explainStartError(err error, cfg config.Config) error {
	var fe *friendlyError
	switch {
	case errors.As(err, &fe):
		return err
	case errors.Is(err, context.Canceled):
		return &friendlyError{title: "Cancelled"}
	case errors.Is(err, soloist.ErrBinaryNotFound):
		return binaryNotFound(err)
	case errors.Is(err, soloist.ErrBuildExpired):
		return &friendlyError{
			title: "This Soloist build has expired",
			cause: err,
			hints: []string{"Download the latest build from " + st.url.Render(soloist.DownloadURL)},
		}
	case errors.Is(err, context.DeadlineExceeded):
		return &friendlyError{
			title: "Soloist did not start in time",
			cause: err,
			hints: []string{
				"Run " + st.key.Render("spotui --debug") + " and check the log in " + dataDirDisplay(),
				"Run " + st.key.Render("spotui doctor") + " to check your setup",
			},
		}
	}
	hints := []string{"Run " + st.key.Render("spotui doctor") + " to check your setup"}
	var ee *soloist.ExitError
	if errors.As(err, &ee) {
		low := strings.ToLower(strings.Join(ee.LastLines, "\n"))
		if strings.Contains(low, "api key") || strings.Contains(low, "api-key") || strings.Contains(low, "unauthorized") {
			hints = append([]string{"Soloist rejected the API key; check it at " + st.url.Render(config.SoloistDashboardURL)}, hints...)
		}
	}
	if cfg.Soloist.Attach != "" {
		hints = append([]string{"spotui was asked to attach to " + st.key.Render(cfg.Soloist.Attach) +
			"; is Soloist running there with --ws?"}, hints...)
	}
	return &friendlyError{title: "Could not start Soloist", cause: err, hints: hints}
}

func dataDirDisplay() string {
	d, err := config.DataDir()
	if err != nil {
		return "spotui's data dir"
	}
	return d
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
