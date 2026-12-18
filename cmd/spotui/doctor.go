package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/anlakii/spotui/internal/config"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

func runDoctor(args []string) error {
	fs := newFlagSet("doctor", printHelp)
	cfgFlag := fs.String("config", "", "")
	if err := parseFlags(fs, args, printHelp); err != nil {
		return helpOK(err)
	}
	w := os.Stdout
	failures := 0
	fail := func(label, detail string, hints ...string) {
		failures++
		lineFail(w, label, detail)
		for _, h := range hints {
			hint(w, h)
		}
	}

	fmt.Fprintln(w, banner()+st.muted.Render("  doctor"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("Configuration"))
	path, err := configPath(*cfgFlag)
	if err != nil {
		fail("config path", err.Error())
		return errSilent
	}
	cfg, err := config.Load(path)
	switch {
	case err != nil:
		fail("config file", err.Error(), "run "+st.key.Render("spotui config edit"))
		cfg = config.Default()
	case !fileExists(path):
		lineWarn(w, "config file", path+" does not exist (using defaults)")
		hint(w, "run "+st.key.Render("spotui setup"))
	default:
		lineOK(w, "config file", path)
	}
	if err := cfg.Validate(); err != nil {
		fail("config values", err.Error())
	} else {
		lineOK(w, "config values", "valid")
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("Soloist"))
	ok, dl := soloist.Supported()
	if ok {
		lineOK(w, "platform", runtime.GOOS+"/"+runtime.GOARCH+" is supported")
	} else if cfg.Soloist.Attach != "" {
		lineWarn(w, "platform", runtime.GOOS+"/"+runtime.GOARCH+" has no Soloist build (attach mode is configured)")
	} else {
		fail("platform", runtime.GOOS+"/"+runtime.GOARCH+" has no Soloist build",
			"use "+st.key.Render("--attach host:port")+" to a Soloist on another machine, or "+st.key.Render("--demo"))
	}

	bin, err := soloist.FindBinary(cfg.Soloist.Binary)
	if err != nil {
		if cfg.Soloist.Attach != "" {
			lineWarn(w, "binary", "not found (not needed in attach mode)")
		} else {
			fail("binary", "not found",
				"download: "+st.url.Render(dl),
				"getting started: "+st.url.Render(gettingStartedURL),
				"put it in PATH or set soloist.binary")
		}
	} else {
		lineOK(w, "binary", bin)
		vctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		v, verr := soloist.Version(vctx, bin)
		cancel()
		switch {
		case errors.Is(verr, soloist.ErrBuildExpired):
			fail("version", "this build has expired", "download a newer one: "+st.url.Render(soloist.DownloadURL))
		case verr != nil:
			fail("version", verr.Error())
		default:
			lineOK(w, "version", v)
		}
	}

	if src := cfg.APIKeySource(); src != "" {
		lineOK(w, "API key", "found in "+src)
	} else if cfg.Soloist.Attach != "" {
		lineWarn(w, "API key", "not set (not needed in attach mode)")
	} else {
		fail("API key", "not set",
			"create one at "+st.url.Render(config.SoloistDashboardURL),
			envHint(cfg.Soloist.APIKeyEnv))
	}
	lineInfo(w, "device name", cfg.Soloist.DeviceName)

	dataDir := soloistDataDir(cfg)
	if err := checkWritable(dataDir); err != nil {
		fail("Soloist data dir", err.Error())
	} else {
		lineOK(w, "Soloist data dir", dataDir+" (writable)")
	}
	if sd, err := config.DataDir(); err == nil {
		if err := checkWritable(sd); err != nil {
			fail("spotui data dir", err.Error())
		} else {
			lineOK(w, "spotui data dir", sd+" (writable)")
		}
	}

	addr := cfg.Soloist.Attach
	if addr == "" || addr == "auto" {
		if a, err := soloist.Discover(dataDir); err == nil {
			addr = a
		} else {
			addr = ""
		}
	}
	if addr == "" {
		lineInfo(w, "running daemon", "none found (spotui starts one when needed)")
	} else if c, err := net.DialTimeout("tcp", addr, 2*time.Second); err != nil {
		if cfg.Soloist.Attach != "" && cfg.Soloist.Attach != "auto" {
			fail("running daemon", "cannot reach "+addr+": "+err.Error())
		} else {
			lineWarn(w, "running daemon", "stale address "+addr+" (not reachable)")
		}
	} else {
		c.Close()
		lineOK(w, "running daemon", "WebSocket API reachable at "+addr)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("Spotify Web API"))
	if cfg.Spotify.ClientID == "" {
		lineWarn(w, "client ID", "not configured: library and search are disabled")
		hint(w, "create an app at "+st.url.Render(spotifyDashboard)+", redirect URI "+st.key.Render(cfg.RedirectURI()))
	} else {
		lineOK(w, "client ID", cfg.Spotify.ClientID)
		lineInfo(w, "redirect URI", cfg.RedirectURI()+" (must be registered in the app)")
		auth, err := newAuthenticator(cfg)
		if err == nil {
			err = auth.Load()
		}
		switch {
		case err != nil:
			fail("token", err.Error(), "run "+st.key.Render("spotui login"))
		case !auth.LoggedIn():
			fail("token", "not logged in", "run "+st.key.Render("spotui login"))
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			me, err := spotify.NewClient(auth, nil).Me(ctx)
			cancel()
			switch {
			case errors.Is(err, spotify.ErrNotLoggedIn):
				fail("token", "expired or revoked", "run "+st.key.Render("spotui login"))
			case err != nil:
				fail("token", err.Error())
			default:
				lineOK(w, "account", me.Name()+" ("+me.Product+")")
				if me.Product != "" && me.Product != "premium" {
					fail("Spotify plan", "Soloist playback requires Spotify Premium")
				}
			}
		}
	}

	fmt.Fprintln(w)
	if failures > 0 {
		fmt.Fprintln(w, st.fail.Render(fmt.Sprintf("%d problem(s) found.", failures)))
		return errSilent
	}
	fmt.Fprintln(w, st.ok.Render("All good!")+" Start the player with "+st.key.Render("spotui"))
	return nil
}

// checkWritable creates dir if needed and writes a probe file in it.
func checkWritable(dir string) error {
	if dir == "" {
		return errors.New("unknown directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".spotui-probe-*")
	if err != nil {
		return fmt.Errorf("%s is not writable: %w", dir, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(filepath.Clean(name))
}
