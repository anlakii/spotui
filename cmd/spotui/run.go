package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/config"
	"github.com/anlakii/spotui/internal/demo"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui"
)

func runTUI(args []string) error {
	fs := newFlagSet("spotui", printHelp)
	cfgFlag := fs.String("config", "", "")
	demoFlag := fs.Bool("demo", false, "")
	attach := fs.String("attach", "", "")
	themeFlag := fs.String("theme", "", "")
	iconsFlag := fs.String("icons", "", "")
	noCover := fs.Bool("no-cover", false, "")
	noMouse := fs.Bool("no-mouse", false, "")
	debugFlag := fs.Bool("debug", false, "")
	if err := parseFlags(fs, args, printHelp); err != nil {
		return helpOK(err)
	}
	if fs.NArg() > 0 {
		// "spotui --config X doctor": global --config before a command.
		for _, c := range commands {
			if c.name == fs.Arg(0) {
				rest := fs.Args()[1:]
				if *cfgFlag != "" {
					rest = append([]string{"--config", *cfgFlag}, rest...)
				}
				return c.run(rest)
			}
		}
		return usageError(fmt.Sprintf("unknown command %q", fs.Arg(0)))
	}

	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		if !*demoFlag {
			return err
		}
		fmt.Fprintln(os.Stderr, st.warn.Render("!")+" ignoring config for the demo: "+err.Error())
		cfg = config.Default()
	}
	if *attach != "" {
		cfg.Soloist.Attach = *attach
	}
	if *themeFlag != "" {
		cfg.UI.Theme = *themeFlag
	}
	if *iconsFlag != "" {
		cfg.UI.Icons = *iconsFlag
	}
	if *noCover {
		cfg.UI.CoverArt = false
	}
	if *noMouse {
		cfg.UI.Mouse = false
	}
	if err := cfg.Validate(); err != nil {
		return &friendlyError{title: "Invalid configuration", cause: err,
			hints: []string{"Edit " + st.key.Render(path) + " (" + st.key.Render("spotui config edit") + ")"}}
	}

	closeLog := setupLogging(*debugFlag)
	defer closeLog()
	slog.Info("spotui starting", "version", versionString(), "os", runtime.GOOS, "arch", runtime.GOARCH, "demo", *demoFlag)

	opts := ui.Options{
		Theme:      cfg.UI.Theme,
		Icons:      cfg.UI.Icons,
		CoverArt:   cfg.UI.CoverArt,
		Mouse:      cfg.UI.Mouse,
		SeekStep:   cfg.SeekStep(),
		VolumeStep: cfg.UI.VolumeStep,
		StartPage:  cfg.UI.StartPage,
		SaveTheme: func(name string) error {
			c, err := config.Load(path)
			if err != nil {
				return err
			}
			c.UI.Theme = name
			return config.Save(path, c)
		},
	}

	var player backend.Player
	if *demoFlag {
		player = demo.NewPlayer()
		opts.Library = demo.NewLibrary()
		opts.Demo = true
	} else {
		web, reason := buildLibrary(cfg)
		if web != nil {
			opts.Library = web
		} else {
			opts.LibraryError = reason
			slog.Info("library unavailable", "reason", reason)
		}
		apiKey := ""
		if cfg.Soloist.Attach == "" {
			if apiKey, err = preflight(cfg); err != nil {
				return err
			}
		}
		so := soloistOptions(cfg, apiKey, *debugFlag, web)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		switch cfg.Soloist.Attach {
		case "":
			fmt.Fprintln(os.Stderr, st.muted.Render("Starting Soloist as “"+cfg.Soloist.DeviceName+"”…"))
		default:
			fmt.Fprintln(os.Stderr, st.muted.Render("Connecting to Soloist ("+cfg.Soloist.Attach+")…"))
		}
		player, err = backend.NewSoloistPlayer(ctx, so)
		cancel()
		stop()
		if err != nil {
			slog.Error("soloist start failed", "err", err)
			return explainStartError(err, cfg)
		}
	}
	if *debugFlag {
		player = newLoggingPlayer(player)
	}
	opts.Player = player
	defer player.Close()

	if err := ui.Run(opts); err != nil {
		slog.Error("ui exited with error", "err", err)
		return err
	}
	return nil
}

// setupLogging sends log and slog output to the debug log file, or
// discards it so nothing corrupts the TUI.
func setupLogging(debug bool) func() {
	if !debug {
		log.SetOutput(io.Discard)
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
		return func() {}
	}
	dir, err := config.DataDir()
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	var f *os.File
	if err == nil {
		f, err = os.OpenFile(filepath.Join(dir, "spotui.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, st.warn.Render("!")+" cannot open debug log: "+err.Error())
		log.SetOutput(io.Discard)
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
		return func() {}
	}
	fmt.Fprintln(os.Stderr, st.muted.Render("Debug log: "+f.Name()))
	slog.SetDefault(slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return func() { _ = f.Close() }
}

// loggingPlayer tees noteworthy player events into the debug log. It
// never logs secrets: Soloist's API key is only ever on its command line.
type loggingPlayer struct {
	backend.Player
	out chan soloist.Event
}

func newLoggingPlayer(p backend.Player) backend.Player {
	lp := &loggingPlayer{Player: p, out: make(chan soloist.Event, 64)}
	go func() {
		defer close(lp.out)
		for ev := range p.Events() {
			logEvent(ev)
			lp.out <- ev
		}
	}()
	return lp
}

func (l *loggingPlayer) Events() <-chan soloist.Event { return l.out }

func logEvent(ev soloist.Event) {
	switch e := ev.(type) {
	case soloist.DaemonLogEvent:
		slog.Debug("soloist", "line", e.Line, "stderr", e.Stderr)
	case soloist.DaemonExitEvent:
		slog.Warn("soloist exited", "code", e.Code, "err", e.Err)
	case soloist.ConnectionEvent:
		slog.Info("connection", "state", e.State.String(), "addr", e.Addr, "err", e.Err)
	case soloist.ErrorEvent:
		slog.Warn("soloist error", "message", e.Message)
	case soloist.AuthStateEvent:
		slog.Info("auth state", "logged_in", e.LoggedIn, "active", e.IsActive, "device", e.DeviceName)
	case soloist.TrackChangedEvent:
		slog.Debug("track changed", "uri", e.Item.URI)
	case soloist.UnknownEvent:
		slog.Debug("unknown event", "type", e.Type)
	}
}
