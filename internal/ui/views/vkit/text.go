// Package vkit holds small rendering and formatting helpers shared by the
// views package and its components (track list, collection list).
//
// Everything here is pure and safe with zero-value styles.
package vkit

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
)

// Ellipsis is appended to truncated text.
const Ellipsis = "…"

var idSeq atomic.Int64

// NextID returns a process-unique id, used to route async results back to
// the component instance that requested them.
func NextID() int { return int(idSeq.Add(1)) }

// Width returns the display width of s (ANSI aware).
func Width(s string) int { return ansi.StringWidth(s) }

// Trunc truncates s (ANSI aware) to at most w cells, adding "…".
func Trunc(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, Ellipsis)
}

// PadRight truncates or pads s with spaces to exactly w cells.
func PadRight(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = Trunc(s, w)
	if n := w - ansi.StringWidth(s); n > 0 {
		s += strings.Repeat(" ", n)
	}
	return s
}

// PadLeft truncates s or left-pads it to exactly w cells.
func PadLeft(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = Trunc(s, w)
	if n := w - ansi.StringWidth(s); n > 0 {
		s = strings.Repeat(" ", n) + s
	}
	return s
}

// Center centres s in w cells.
func Center(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = Trunc(s, w)
	n := w - ansi.StringWidth(s)
	if n <= 0 {
		return s
	}
	return strings.Repeat(" ", n/2) + s + strings.Repeat(" ", n-n/2)
}

// Fit clips and pads s so it is exactly w cells wide and h lines tall.
func Fit(s string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	return FitLines(strings.Split(s, "\n"), w, h)
}

// FitLines is Fit over pre-split lines.
func FitLines(lines []string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	out := make([]string, h)
	for i := 0; i < h; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out[i] = PadRight(l, w)
	}
	return strings.Join(out, "\n")
}

// Blank returns a w x h block of spaces.
func Blank(w, h int) string { return FitLines(nil, w, h) }

// Lines splits s into lines ("" gives no lines).
func Lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// SideBySide joins two blocks horizontally: left is fitted to lw cells,
// separated by gap spaces, and the result has h lines.
func SideBySide(left string, lw int, right string, rw, gap, h int) []string {
	l := strings.Split(Fit(left, lw, h), "\n")
	r := strings.Split(Fit(right, rw, h), "\n")
	sp := strings.Repeat(" ", max(gap, 0))
	out := make([]string, h)
	for i := range out {
		out[i] = l[i] + sp + r[i]
	}
	return out
}

// Wrap word-wraps plain text to w cells and returns at most maxLines lines
// (the last one ellipsised when text remains).
func Wrap(s string, w, maxLines int) []string {
	if w <= 0 || maxLines <= 0 {
		return nil
	}
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, wd := range words {
		switch {
		case cur == "":
			cur = wd
		case ansi.StringWidth(cur)+1+ansi.StringWidth(wd) <= w:
			cur += " " + wd
		default:
			lines = append(lines, cur)
			cur = wd
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > maxLines {
		last := lines[maxLines-1] + " " + Ellipsis
		lines = lines[:maxLines]
		lines[maxLines-1] = Trunc(last, w)
		if !strings.HasSuffix(lines[maxLines-1], Ellipsis) {
			lines[maxLines-1] = Trunc(lines[maxLines-1]+Ellipsis, w)
		}
	}
	for i := range lines {
		lines[i] = Trunc(lines[i], w)
	}
	return lines
}

// FmtDuration formats d as m:ss or h:mm:ss.
func FmtDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	h, m, sec := s/3600, (s%3600)/60, s%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// FmtLongDuration formats d like Spotify headers: "1 hr 23 min" or
// "45 min 12 sec".
func FmtLongDuration(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	s := int(d.Round(time.Second) / time.Second)
	h, m, sec := s/3600, (s%3600)/60, s%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d hr %d min", h, m)
	case m > 0:
		return fmt.Sprintf("%d min %d sec", m, sec)
	default:
		return fmt.Sprintf("%d sec", sec)
	}
}

// Ago formats t relative to now ("3 min ago", "yesterday", "Jan 2, 2006").
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d hr ago", int(d/time.Hour))
	case d < 48*time.Hour:
		return "yesterday"
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
	case d < 30*24*time.Hour:
		n := int(d / (7 * 24 * time.Hour))
		return Plural(n, "week", "weeks") + " ago"
	}
	return t.Local().Format("Jan 2, 2006")
}

// Plural returns "1 song" / "3 songs".
func Plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return Thousands(n) + " " + many
}

// Thousands formats n with thousands separators.
func Thousands(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Compact formats large numbers as 1.2K / 3.4M.
func Compact(n int) string {
	switch {
	case n >= 1_000_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e9)) + "B"
	case n >= 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e6)) + "M"
	case n >= 10_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e3)) + "K"
	}
	return Thousands(n)
}

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

var tagRE = regexp.MustCompile(`<[^>]*>`)

// StripHTML removes tags and entities (playlist descriptions).
func StripHTML(s string) string {
	s = tagRE.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

// SpotifyURL converts "spotify:<kind>:<id>" into an open.spotify.com link.
func SpotifyURL(uri string) string {
	if uri == "spotify:collection:tracks" {
		return "https://open.spotify.com/collection/tracks"
	}
	kind, id := spotify.KindFromURI(uri), spotify.IDFromURI(uri)
	if kind == "" || id == "" {
		return uri
	}
	return "https://open.spotify.com/" + kind + "/" + id
}

// Greeting returns "Good morning/afternoon/evening" for t's local hour.
func Greeting(t time.Time) string {
	h := t.Hour()
	switch {
	case h >= 5 && h < 12:
		return "Good morning"
	case h >= 12 && h < 18:
		return "Good afternoon"
	}
	return "Good evening"
}

// TitleCase upper-cases the first letter.
func TitleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// TrackFromEntity converts a Soloist entity (queue item) into a track.
func TrackFromEntity(e soloist.Entity) spotify.Track {
	t := spotify.Track{
		ID:         spotify.IDFromURI(e.URI),
		URI:        e.URI,
		Name:       e.Name(),
		DurationMS: e.Duration().Milliseconds(),
		Explicit:   e.Explicit(),
		Type:       e.EntityType,
	}
	if t.Name == "" {
		t.Name = e.URI
	}
	for _, cr := range e.Creators() {
		t.Artists = append(t.Artists, spotify.Artist{ID: spotify.IDFromURI(cr.URI), URI: cr.URI, Name: cr.Name()})
	}
	if pu := e.ParentURI(); pu != "" || e.ParentName() != "" {
		t.Album = spotify.Album{ID: spotify.IDFromURI(pu), URI: pu, Name: e.ParentName()}
	}
	if u := e.CoverURL("small"); u != "" {
		t.Album.Images = []spotify.Image{{URL: u, Width: 64, Height: 64}}
	}
	return t
}

// AlbumKind returns "Album", "Single", "EP" or "Compilation".
func AlbumKind(a spotify.Album) string {
	switch strings.ToLower(a.AlbumType) {
	case "single":
		if a.TotalTracks >= 4 {
			return "EP"
		}
		return "Single"
	case "compilation":
		return "Compilation"
	case "":
		return "Album"
	}
	return TitleCase(strings.ToLower(a.AlbumType))
}

// ArtistNames joins artist names.
func ArtistNames(as []spotify.Artist) string {
	names := make([]string, 0, len(as))
	for _, a := range as {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// JoinNonEmpty joins the non-empty parts with sep.
func JoinNonEmpty(sep string, parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// Dot is the middle-dot separator used in subtitles.
const Dot = " · "

// Style helpers ------------------------------------------------------------

// Inline strips layout properties (width, padding, margins, borders) from a
// theme style so it can be used for inline text without breaking layout.
func Inline(s lipgloss.Style) lipgloss.Style {
	return s.Inline(true).UnsetWidth().UnsetHeight().UnsetMaxWidth().UnsetMaxHeight().
		UnsetPadding().UnsetMargins().UnsetBorderStyle().UnsetAlign()
}

// ColorsOnly keeps only colours and text attributes of s.
func ColorsOnly(s lipgloss.Style) lipgloss.Style {
	n := lipgloss.NewStyle().
		Foreground(s.GetForeground()).
		Background(s.GetBackground())
	if s.GetBold() {
		n = n.Bold(true)
	}
	if s.GetItalic() {
		n = n.Italic(true)
	}
	if s.GetFaint() {
		n = n.Faint(true)
	}
	if s.GetReverse() {
		n = n.Reverse(true)
	}
	if s.GetUnderline() {
		n = n.Underline(true)
	}
	return n
}

// HasColor reports whether c is a set colour.
func HasColor(c lipgloss.TerminalColor) bool {
	if c == nil {
		return false
	}
	switch v := c.(type) {
	case lipgloss.NoColor:
		return false
	case lipgloss.Color:
		return v != ""
	}
	return true
}

// IsPlain reports whether s carries no colours or emphasis.
func IsPlain(s lipgloss.Style) bool {
	return !HasColor(s.GetForeground()) && !HasColor(s.GetBackground()) &&
		!s.GetBold() && !s.GetReverse() && !s.GetUnderline() && !s.GetItalic() && !s.GetFaint()
}

// Or returns s unless it is plain, in which case fallback.
func Or(s, fallback lipgloss.Style) lipgloss.Style {
	if IsPlain(s) {
		return fallback
	}
	return s
}

// Fg is a foreground-only style.
func Fg(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// On returns s with background bg when bg is set.
func On(s lipgloss.Style, bg lipgloss.TerminalColor) lipgloss.Style {
	if HasColor(bg) {
		return s.Background(bg)
	}
	return s
}
