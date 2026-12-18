package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/anlakii/spotui/internal/soloist"
)

func ctlUsage(w io.Writer) {
	fmt.Fprintln(w, st.heading.Render("USAGE"))
	fmt.Fprintln(w, "  spotui ctl "+st.muted.Render("[--attach ADDR|auto] [--config PATH] [--json]")+" <command> [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Controls a running Soloist (handy for scripts and global hotkeys).")
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("COMMANDS"))
	rows := [][2]string{
		{"play | pause | toggle", "resume, pause or toggle playback"},
		{"next | prev", "skip tracks"},
		{"vol N | +N | -N", "set or change the volume (0–100)"},
		{"seek S | +S | -S", "seek to / by seconds"},
		{"shuffle on|off|toggle", "set shuffle"},
		{"repeat off|context|track|cycle", "set repeat mode"},
		{"open URI", "play a spotify: URI (track, album, playlist, artist)"},
		{"queue URI", "add a track to the queue"},
		{"status", "print what is playing (--json for machine output)"},
	}
	for _, r := range rows {
		fmt.Fprintf(w, "  %s %s\n", st.key.Render(pad(r[0], 32)), r[1])
	}
}

func runCtl(args []string) error {
	fs := newFlagSet("ctl", ctlUsage)
	cfgFlag := fs.String("config", "", "")
	attach := fs.String("attach", "", "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args, ctlUsage); err != nil {
		return helpOK(err)
	}
	rest := fs.Args()
	if len(rest) == 0 {
		ctlUsage(os.Stderr)
		return errSilent
	}
	cmd, cargs := strings.ToLower(rest[0]), rest[1:]
	// Allow flags after the command too (spotui ctl status --json).
	var filtered []string
	for _, a := range cargs {
		if a == "--json" || a == "-json" {
			*asJSON = true
			continue
		}
		filtered = append(filtered, a)
	}
	cargs = filtered

	path, err := configPath(*cfgFlag)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	addr := *attach
	if addr == "" {
		addr = cfg.Soloist.Attach
	}
	if addr == "" || addr == "auto" {
		dir := soloistDataDir(cfg)
		a, err := soloist.Discover(dir)
		if err != nil {
			return &friendlyError{title: "No running Soloist found", cause: err, hints: []string{
				"Start " + st.key.Render("spotui") + " (with keep_running = true to leave Soloist running), or pass " +
					st.key.Render("--attach host:port"),
			}}
		}
		addr = a
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := soloist.Dial(ctx, soloist.ClientOptions{Addr: addr})
	if err != nil {
		return err
	}
	defer client.Close()

	var state *soloist.PlaybackState
	var auth *soloist.AuthState
	// Wait for the connection, then for the initial state push.
	if err := waitConnected(ctx, client); err != nil {
		return &friendlyError{title: "Could not connect to Soloist at " + addr, cause: err}
	}
	needState := cmd == "toggle" || cmd == "status" || strings.HasPrefix(firstArg(cargs), "+") ||
		strings.HasPrefix(firstArg(cargs), "-") || firstArg(cargs) == "toggle" || firstArg(cargs) == "cycle"
	if needState {
		_ = client.GetState(ctx)
		state, auth = waitState(ctx, client, 3*time.Second)
		if state == nil {
			return &friendlyError{title: "Soloist did not report its playback state"}
		}
	}

	switch cmd {
	case "status":
		return printStatus(*state, auth, *asJSON)
	case "play", "resume":
		err = client.Play(ctx)
	case "pause":
		err = client.Pause(ctx)
	case "toggle", "playpause", "play-pause":
		if state.Playing() {
			err = client.Pause(ctx)
		} else {
			err = client.Play(ctx)
		}
	case "next", "skip":
		err = client.Next(ctx)
	case "prev", "previous", "back":
		err = client.Prev(ctx)
	case "vol", "volume":
		var v int
		if v, err = relInt(cargs, state, func(s *soloist.PlaybackState) int { return s.Volume }); err == nil {
			err = client.SetVolume(ctx, max(0, min(100, v)))
		}
	case "seek":
		var s int
		if s, err = relInt(cargs, state, func(s *soloist.PlaybackState) int {
			return int(s.Elapsed(time.Now()).Seconds())
		}); err == nil {
			err = client.Seek(ctx, int64(max(0, s))*1000)
		}
	case "shuffle":
		switch firstArg(cargs) {
		case "on", "true", "1":
			err = client.SetShuffle(ctx, true)
		case "off", "false", "0":
			err = client.SetShuffle(ctx, false)
		case "toggle":
			err = client.SetShuffle(ctx, !state.Options.Shuffle)
		default:
			return usageError("shuffle needs on, off or toggle")
		}
	case "repeat":
		switch m := firstArg(cargs); m {
		case "off", "context", "track":
			err = client.SetRepeat(ctx, soloist.RepeatMode(m))
		case "cycle":
			err = client.SetRepeat(ctx, state.Options.Repeat.Next())
		default:
			return usageError("repeat needs off, context, track or cycle")
		}
	case "open", "play-uri":
		if len(cargs) != 1 {
			return usageError("open needs a spotify: URI")
		}
		err = client.PlayURI(ctx, cargs[0])
	case "queue", "add":
		if len(cargs) != 1 {
			return usageError("queue needs a spotify:track: URI")
		}
		err = client.AddToQueue(ctx, cargs[0])
	default:
		return usageError(fmt.Sprintf("unknown ctl command %q", cmd))
	}
	if err != nil {
		return err
	}
	return waitAck(ctx, client, 1500*time.Millisecond)
}

func firstArg(a []string) string {
	if len(a) == 0 {
		return ""
	}
	return strings.ToLower(a[0])
}

// relInt parses "N", "+N" or "-N" relative to cur(state).
func relInt(args []string, state *soloist.PlaybackState, cur func(*soloist.PlaybackState) int) (int, error) {
	if len(args) != 1 {
		return 0, usageError("expected a number, +N or -N")
	}
	a := args[0]
	n, err := strconv.Atoi(strings.TrimPrefix(a, "+"))
	if err != nil {
		return 0, usageError(fmt.Sprintf("not a number: %q", a))
	}
	if strings.HasPrefix(a, "+") || strings.HasPrefix(a, "-") {
		if state == nil {
			return 0, errors.New("current state unknown")
		}
		return cur(state) + n, nil
	}
	return n, nil
}

func waitConnected(ctx context.Context, c *soloist.Client) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-c.Events():
			if !ok {
				return errors.New("connection closed")
			}
			if ce, ok := ev.(soloist.ConnectionEvent); ok {
				switch ce.State {
				case soloist.ConnConnected:
					return nil
				case soloist.ConnDisconnected, soloist.ConnClosed:
					if ce.Err != nil {
						return ce.Err
					}
					return errors.New("connection failed")
				}
			}
		}
	}
}

func waitState(ctx context.Context, c *soloist.Client, d time.Duration) (*soloist.PlaybackState, *soloist.AuthState) {
	t := time.NewTimer(d)
	defer t.Stop()
	var auth *soloist.AuthState
	for {
		select {
		case <-ctx.Done():
			return nil, auth
		case <-t.C:
			return nil, auth
		case ev, ok := <-c.Events():
			if !ok {
				return nil, auth
			}
			switch e := ev.(type) {
			case soloist.AuthStateEvent:
				a := e.AuthState
				auth = &a
			case soloist.PlaybackStateEvent:
				s := e.PlaybackState
				// Give auth_state a brief chance if it has not arrived yet.
				if auth == nil {
					drain := time.NewTimer(150 * time.Millisecond)
				loop:
					for {
						select {
						case ev2, ok := <-c.Events():
							if !ok {
								break loop
							}
							if a, ok := ev2.(soloist.AuthStateEvent); ok {
								as := a.AuthState
								auth = &as
								break loop
							}
						case <-drain.C:
							break loop
						}
					}
					drain.Stop()
				}
				return &s, auth
			}
		}
	}
}

// waitAck waits briefly for the command result or an error reply.
func waitAck(ctx context.Context, c *soloist.Client, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			return nil
		case ev, ok := <-c.Events():
			if !ok {
				return nil
			}
			switch e := ev.(type) {
			case soloist.CommandResultEvent:
				return nil
			case soloist.ErrorEvent:
				return &friendlyError{title: "Soloist: " + e.Message}
			}
		}
	}
}

func fmtDur(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func printStatus(s soloist.PlaybackState, auth *soloist.AuthState, asJSON bool) error {
	if asJSON {
		type out struct {
			soloist.PlaybackState
			ElapsedMS int64  `json:"elapsed_ms"`
			Title     string `json:"title"`
			Artists   string `json:"artists"`
			Album     string `json:"album"`
			Device    string `json:"device,omitempty"`
			LoggedIn  *bool  `json:"logged_in,omitempty"`
		}
		o := out{PlaybackState: s, ElapsedMS: s.Elapsed(time.Now()).Milliseconds(),
			Title: s.Item.Name(), Artists: strings.Join(s.Item.CreatorNames(), ", "), Album: s.Item.ParentName()}
		if auth != nil {
			o.Device = auth.DeviceName
			o.LoggedIn = &auth.LoggedIn
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(o)
	}
	icon := map[soloist.Status]string{
		soloist.StatusPlaying: "▶", soloist.StatusPaused: "⏸", soloist.StatusBuffering: "…", soloist.StatusIdle: "■",
	}[s.Status]
	if icon == "" {
		icon = "■"
	}
	if s.Item.IsZero() {
		fmt.Println(icon + " nothing playing")
	} else {
		fmt.Printf("%s %s %s %s\n", st.title.Render(icon), st.title.Render(s.Item.Name()),
			st.muted.Render("—"), strings.Join(s.Item.CreatorNames(), ", "))
		if p := s.Item.ParentName(); p != "" {
			fmt.Println("  " + st.muted.Render(p))
		}
		fmt.Printf("  %s / %s\n", fmtDur(s.Elapsed(time.Now())), fmtDur(s.Item.Duration()))
	}
	onOff := map[bool]string{true: "on", false: "off"}
	rep := string(s.Options.Repeat)
	if rep == "" {
		rep = "off"
	}
	line := fmt.Sprintf("  vol %d%%  shuffle %s  repeat %s", s.Volume, onOff[s.Options.Shuffle], rep)
	if auth != nil && auth.DeviceName != "" {
		line += "  device " + auth.DeviceName
	}
	fmt.Println(st.muted.Render(line))
	if auth != nil && !auth.LoggedIn {
		lineWarn(os.Stdout, "not paired", "open Spotify on the same network and select this device once")
	}
	return nil
}
