package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	gettingStartedURL = "https://developer.spotify.com/documentation/soloist/tutorials/getting-started"
	spotifyDashboard  = "https://developer.spotify.com/dashboard"
)

var st = struct {
	title, heading, key, muted, ok, fail, warn, info, url lipgloss.Style
}{
	title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1DB954")),
	heading: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1ED760")),
	key:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#117A3A", Dark: "#9BE9B6"}),
	muted:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6B6B6B", Dark: "#8A8A8A"}),
	ok:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1DB954")),
	fail:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#E91429")),
	warn:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F59B23")),
	info:    lipgloss.NewStyle().Foreground(lipgloss.Color("#509BF5")),
	url:     lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("#509BF5")),
}

func banner() string {
	return st.title.Render("♪ spotui") + " " + st.muted.Render(versionString())
}

// friendlyError is an error with a title and actionable hints.
type friendlyError struct {
	title string
	hints []string
	cause error
}

func (e *friendlyError) Error() string {
	s := e.title
	if e.cause != nil {
		s += ": " + e.cause.Error()
	}
	return s
}

func (e *friendlyError) Unwrap() error { return e.cause }

func printError(w io.Writer, err error) {
	var fe *friendlyError
	if errors.As(err, &fe) {
		fmt.Fprintln(w, st.fail.Render("✗ "+fe.title))
		if fe.cause != nil {
			for _, l := range strings.Split(strings.TrimSpace(fe.cause.Error()), "\n") {
				fmt.Fprintln(w, "  "+st.muted.Render(l))
			}
		}
		if len(fe.hints) > 0 {
			fmt.Fprintln(w)
			for _, h := range fe.hints {
				fmt.Fprintln(w, "  "+st.key.Render("›")+" "+h)
			}
		}
		return
	}
	fmt.Fprintln(w, st.fail.Render("✗ ")+err.Error())
}

// check line printers used by doctor and others.
func lineOK(w io.Writer, label, detail string) {
	fmt.Fprintf(w, "%s %s %s\n", st.ok.Render("✓"), pad(label, 20), st.muted.Render(detail))
}

func lineFail(w io.Writer, label, detail string) {
	fmt.Fprintf(w, "%s %s %s\n", st.fail.Render("✗"), pad(label, 20), detail)
}

func lineWarn(w io.Writer, label, detail string) {
	fmt.Fprintf(w, "%s %s %s\n", st.warn.Render("!"), pad(label, 20), detail)
}

func lineInfo(w io.Writer, label, detail string) {
	fmt.Fprintf(w, "%s %s %s\n", st.info.Render("·"), pad(label, 20), st.muted.Render(detail))
}

func hint(w io.Writer, s string) {
	fmt.Fprintf(w, "  %s %s\n", st.muted.Render("↳"), s)
}
