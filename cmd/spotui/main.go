// Command spotui is a Spotify terminal client that uses Spotify Soloist
// for playback and the Spotify Web API for your library.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/anlakii/spotui/internal/spotify"
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

type command struct {
	name    string
	args    string
	summary string
	run     func(args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"setup", "", "interactive first-run wizard (Soloist, API key, Spotify app)", runSetup},
		{"login", "[--no-browser]", "log in to the Spotify Web API (PKCE)", runLogin},
		{"logout", "", "forget the stored Spotify token", runLogout},
		{"doctor", "", "check your installation and configuration", runDoctor},
		{"ctl", "<command> [args]", "control a running Soloist (play, pause, next, vol, status…)", runCtl},
		{"config", "path|edit|show", "show or edit the config file", runConfig},
		{"version", "", "print version information", runVersion},
		{"help", "[command]", "show help", runHelp},
	}
}

func main() {
	spotify.UserAgent = "spotui/" + versionString()
	if err := dispatch(os.Args[1:]); err != nil {
		if errors.Is(err, errSilent) {
			os.Exit(1)
		}
		printError(os.Stderr, err)
		os.Exit(1)
	}
}

// errSilent signals failure after the command already printed its output.
var errSilent = errors.New("failed")

func dispatch(args []string) error {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name := args[0]
		for _, c := range commands {
			if c.name == name {
				return c.run(args[1:])
			}
		}
		switch name {
		case "-v", "--version":
			return runVersion(nil)
		}
		return usageError(fmt.Sprintf("unknown command %q", name))
	}
	for _, a := range args {
		if a == "--version" || a == "-version" {
			return runVersion(nil)
		}
	}
	return runTUI(args)
}

// usageError is a command-line mistake; it is printed with a help hint.
type usageError string

func (e usageError) Error() string { return string(e) + " (see `spotui help`)" }

// newFlagSet returns a quiet FlagSet; parseFlags prints usage for -h.
func newFlagSet(name string, _ func(io.Writer)) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return fs
}

// parseFlags parses args; -h/--help prints usage and returns errHelp.
func parseFlags(fs *flag.FlagSet, args []string, usage func(io.Writer)) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage(os.Stdout)
			return errHelp
		}
		return usageError(err.Error())
	}
	return nil
}

var errHelp = errors.New("help shown")

func helpOK(err error) error {
	if errors.Is(err, errHelp) {
		return nil
	}
	return err
}

func versionString() string {
	v := version
	if v == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			v = bi.Main.Version
		}
	}
	return v
}

func runVersion(args []string) error {
	fmt.Printf("%s %s\n", st.title.Render("spotui"), versionString())
	fmt.Printf("  commit  %s\n  built   %s\n  go      %s %s/%s\n", commit, date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return nil
}

func runHelp(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "ctl":
			ctlUsage(os.Stdout)
			return nil
		case "login":
			loginUsage(os.Stdout)
			return nil
		case "config":
			configUsage(os.Stdout)
			return nil
		}
	}
	printHelp(os.Stdout)
	return nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, banner())
	fmt.Fprintln(w, st.muted.Render("A Spotify client for your terminal, powered by Spotify Soloist."))
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("USAGE"))
	fmt.Fprintln(w, "  spotui "+st.muted.Render("[flags]")+"            start the player")
	fmt.Fprintln(w, "  spotui "+st.muted.Render("<command> [args]"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("COMMANDS"))
	for _, c := range commands {
		left := c.name
		if c.args != "" {
			left += " " + c.args
		}
		fmt.Fprintf(w, "  %s %s\n", st.key.Render(pad(left, 28)), c.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("FLAGS"))
	flags := [][2]string{
		{"--config PATH", "use another config file"},
		{"--demo", "offline demo with a fake catalog (no account needed)"},
		{"--attach ADDR|auto", "use a running Soloist instead of launching one"},
		{"--theme NAME", "colour theme (press T in the app to cycle)"},
		{"--icons SET", "unicode, nerd or ascii"},
		{"--no-cover", "disable cover art"},
		{"--no-mouse", "disable mouse support"},
		{"--debug", "write a debug log to spotui's data dir"},
		{"--version", "print the version"},
	}
	for _, f := range flags {
		fmt.Fprintf(w, "  %s %s\n", st.key.Render(pad(f[0], 28)), f[1])
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, st.heading.Render("GETTING STARTED"))
	fmt.Fprintln(w, "  1. "+st.key.Render("spotui setup")+"   configure Soloist and your Spotify app")
	fmt.Fprintln(w, "  2. "+st.key.Render("spotui login")+"   connect your Spotify account")
	fmt.Fprintln(w, "  3. "+st.key.Render("spotui")+"         press ? inside for keys")
	fmt.Fprintln(w, "  Trouble? "+st.key.Render("spotui doctor")+st.muted.Render("  ·  just looking? ")+st.key.Render("spotui --demo"))
}

func pad(s string, n int) string {
	if l := len([]rune(s)); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s + " "
}
