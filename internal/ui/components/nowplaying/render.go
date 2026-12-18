package nowplaying

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// FormatDuration renders m:ss, or h:mm:ss from one hour.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s/60)%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ProgressBar renders a width-cell progress bar at frac (0..1): a heavy
// line coloured along the palette gradient with half-cell resolution, a
// thin track for the rest, and an optional knob at the play head.
func ProgressBar(s *theme.Styles, ic icons.Set, width int, frac float64, knob bool) string {
	return progressBar(s, ic, width, frac, knob, s.Palette.Gradient, s.ProgressTrack)
}

func progressBar(s *theme.Styles, ic icons.Set, width int, frac float64, knob bool, colors []lipgloss.Color, track lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	frac = clamp01(frac)
	full, half := 0, false
	if ic.BarHalf != "" {
		units := int(frac*float64(width*2) + 0.5)
		full, half = units/2, units%2 == 1
	} else {
		full = int(frac*float64(width) + 0.5)
	}
	knobAt := -1
	if knob {
		knobAt = min(int(frac*float64(width)), width-1)
	}
	ramp := theme.Ramp(colors, width)
	var sb strings.Builder
	var emptyRun int
	flushEmpty := func() {
		if emptyRun > 0 {
			sb.WriteString(track.Render(strings.Repeat(ic.BarEmpty, emptyRun)))
			emptyRun = 0
		}
	}
	for i := 0; i < width; i++ {
		switch {
		case i == knobAt:
			flushEmpty()
			sb.WriteString(s.ProgressKnob.Render(ic.BarKnob))
		case i < full:
			flushEmpty()
			sb.WriteString(lipgloss.NewStyle().Foreground(ramp[i]).Render(ic.BarFull))
		case i == full && half && knobAt < 0:
			flushEmpty()
			sb.WriteString(lipgloss.NewStyle().Foreground(ramp[i]).Render(ic.BarHalf))
		default:
			emptyRun++
		}
	}
	flushEmpty()
	return sb.String()
}

// VolumeGauge renders "<icon> <bar> <pct>" in exactly width cells (the
// bar shrinks to fit; at very small widths only icon + percentage).
func VolumeGauge(s *theme.Styles, ic icons.Set, width, volume int) string {
	volume = max(0, min(100, volume))
	icon := ic.Volume(volume)
	iconSt := s.Subtext
	if volume == 0 {
		iconSt = s.Muted
	}
	pct := fmt.Sprintf("%3d%%", volume)
	iw := lipgloss.Width(icon)
	barW := min(width-iw-1-1-len(pct), 14)
	if barW < 3 {
		return padRight(iconSt.Render(icon)+" "+s.Muted.Render(strings.TrimSpace(pct)), width)
	}
	fill := []lipgloss.Color{s.Palette.Subtext, s.Palette.Subtext}
	if volume == 0 {
		fill = []lipgloss.Color{s.Palette.Muted}
	}
	bar := progressBar(s, ic, barW, float64(volume)/100, false, fill, s.ProgressTrack)
	return padLeft(iconSt.Render(icon)+" "+bar+" "+s.Muted.Render(pct), width)
}

// ---------------------------------------------------------------------------
// text helpers

func clamp01(f float64) float64 {
	if f < 0 || f != f {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// fit truncates s (with an ellipsis) or pads it with spaces to exactly w.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := ansi.StringWidth(s)
	if sw > w {
		s = ansi.Truncate(s, w, "…")
		sw = ansi.StringWidth(s)
	}
	if sw < w {
		s += strings.Repeat(" ", w-sw)
	}
	return s
}

func padRight(s string, w int) string { return fit(s, w) }

func padLeft(s string, w int) string {
	sw := ansi.StringWidth(s)
	if sw > w {
		return fit(s, w)
	}
	return strings.Repeat(" ", w-sw) + s
}

func center(s string, w int) string {
	sw := ansi.StringWidth(s)
	if sw >= w {
		return fit(s, w)
	}
	l := (w - sw) / 2
	return strings.Repeat(" ", l) + s + strings.Repeat(" ", w-sw-l)
}

// trunc shortens plain text to w cells with an ellipsis.
func trunc(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// spacedCaps turns "Blinding Lights" into "B L I N D I N G   L I G H T S".
func spacedCaps(s string) string {
	words := strings.Fields(strings.ToUpper(s))
	for i, w := range words {
		words[i] = strings.Join(strings.Split(w, ""), " ")
	}
	return strings.Join(words, "   ")
}

// ---------------------------------------------------------------------------
// track data

type trackInfo struct {
	title, artists, album string
	context, ctxIcon      string
	explicit, episode     bool
	liked, likedKnown     bool
	trackID               string
	duration              time.Duration
}

func info(c *common.Common) trackInfo {
	it := c.State.Item
	ti := trackInfo{
		title:    it.Name(),
		artists:  strings.Join(it.CreatorNames(), ", "),
		album:    it.ParentName(),
		explicit: it.Explicit(),
		episode:  it.EntityType == soloist.EntityEpisode,
		duration: it.Duration(),
	}
	if ti.title == "" {
		ti.title = "Unknown title"
		if it.EntityType == soloist.EntityAd {
			ti.title = "Advertisement"
		}
	}
	if spotify.KindFromURI(it.URI) == "track" {
		ti.trackID = spotify.IDFromURI(it.URI)
		if c.Liked != nil {
			ti.liked, ti.likedKnown = c.Liked.Get(ti.trackID)
		}
	}
	ctx := c.State.Context
	ti.context = ctx.Name()
	if ti.context == "" && ctx.URI == backend.LikedSongsURI {
		ti.context = "Liked Songs"
	}
	switch {
	case ctx.EntityType == soloist.EntityPlaylist || spotify.KindFromURI(ctx.URI) == "playlist":
		ti.ctxIcon = c.Icons.Playlist
	case ctx.EntityType == soloist.EntityAlbum || spotify.KindFromURI(ctx.URI) == "album":
		ti.ctxIcon = c.Icons.Album
	case ctx.EntityType == soloist.EntityArtist || spotify.KindFromURI(ctx.URI) == "artist":
		ti.ctxIcon = c.Icons.Artist
	case ctx.EntityType == soloist.EntityShow:
		ti.ctxIcon = c.Icons.Episode
	case ctx.URI == backend.LikedSongsURI:
		ti.ctxIcon = c.Icons.Liked
	default:
		ti.ctxIcon = c.Icons.Music
	}
	return ti
}

// explicitBadge renders the "E" marker: a muted box for text glyphs; the
// Nerd Font glyph is already boxed, so it is only coloured.
func explicitBadge(c *common.Common) string {
	if c.Icons.Name == "nerd" {
		return c.Styles.Muted.Render(c.Icons.Explicit)
	}
	return c.Styles.Explicit.Render(c.Icons.Explicit)
}

// idle reports that nothing is loaded in the player.
func idle(c *common.Common) bool {
	return c.State.Item.IsZero() || c.State.Status == soloist.StatusIdle && c.State.Item.Name() == ""
}

// deviceName is the Connect device name to show.
func deviceName(c *common.Common) string {
	if c.Auth.DeviceName != "" {
		return c.Auth.DeviceName
	}
	if c.Player != nil {
		if n := c.Player.Info().DeviceName; n != "" {
			return n
		}
	}
	return "spotui"
}

// connDot renders the connection dot + device name.
func connDot(c *common.Common) string {
	s, ic := c.Styles, c.Icons
	switch {
	case c.Conn != soloist.ConnConnected:
		return s.Error.Render(ic.Disconnected) + " " + s.Muted.Render(deviceName(c))
	case !c.Auth.LoggedIn:
		return s.Warning.Render(ic.Disconnected) + " " + s.Muted.Render(deviceName(c))
	case c.Auth.IsActive || c.State.IsActive:
		return s.Success.Render(ic.Connected) + " " + s.Subtext.Render(deviceName(c))
	default:
		return s.Muted.Render(ic.Connected) + " " + s.Muted.Render(deviceName(c))
	}
}

// ---------------------------------------------------------------------------
// transport

type action int

const (
	actNone action = iota
	actShuffle
	actPrev
	actPlayPause
	actNext
	actRepeat
)

type span struct {
	x0, x1 int // [x0, x1) relative to the row start
	act    action
}

// transport renders shuffle / prev / play-pause / next / repeat with gap
// spaces between them, and reports each control's cell span.
func transport(c *common.Common, gap int, frame int) (string, []span) {
	s, ic := c.Styles, c.Icons
	st := c.State
	has := !idle(c)

	dim := func(ok bool, on lipgloss.Style) lipgloss.Style {
		if !ok {
			return s.Muted
		}
		return on
	}
	shufSt := s.Muted
	if st.Options.Shuffle {
		shufSt = s.Accent.Bold(true)
	}
	repGlyph, repSt := ic.Repeat, s.Muted
	switch st.Options.Repeat {
	case soloist.RepeatContext:
		repSt = s.Accent.Bold(true)
	case soloist.RepeatTrack:
		repGlyph, repSt = ic.RepeatOne, s.Accent.Bold(true)
	}
	// keep the repeat slot a stable width
	repW := max(lipgloss.Width(ic.Repeat), lipgloss.Width(ic.RepeatOne))

	glyph := ic.Play
	if st.Playing() {
		glyph = ic.Pause
	}
	if st.Status == soloist.StatusBuffering {
		glyph = ic.Frame(frame)
	}
	pillW := max(lipgloss.Width(ic.Play), lipgloss.Width(ic.Pause)) + 2
	pillSt := lipgloss.NewStyle().Foreground(s.Palette.Base).Background(s.Palette.Accent).Bold(true)
	if !has {
		pillSt = lipgloss.NewStyle().Foreground(s.Palette.Base).Background(s.Palette.Muted)
	}
	if s.Palette.Name == "mono" {
		pillSt = lipgloss.NewStyle().Reverse(true).Bold(true)
	}
	pill := pillSt.Render(center(glyph, pillW))

	parts := []struct {
		str string
		w   int
		act action
	}{
		{dim(has, shufSt).Render(ic.Shuffle), lipgloss.Width(ic.Shuffle), actShuffle},
		{dim(has && st.Can("skip_prev"), s.Text).Render(ic.Prev), lipgloss.Width(ic.Prev), actPrev},
		{pill, pillW, actPlayPause},
		{dim(has && st.Can("skip_next"), s.Text).Render(ic.Next), lipgloss.Width(ic.Next), actNext},
		{dim(has, repSt).Render(padRight(repGlyph, repW)), repW, actRepeat},
	}
	var sb strings.Builder
	var spans []span
	x := 0
	for i, p := range parts {
		if i > 0 {
			sb.WriteString(strings.Repeat(" ", gap))
			x += gap
		}
		sb.WriteString(p.str)
		spans = append(spans, span{x, x + p.w, p.act})
		x += p.w
	}
	return sb.String(), spans
}

// runAction performs a transport action directly on the player (the
// commands only dispatch; state changes arrive as events).
func runAction(c *common.Common, a action) tea.Cmd {
	if c.Player == nil || a == actNone {
		return nil
	}
	p := c.Player
	st := c.State
	var op string
	var f func(ctx context.Context) error
	switch a {
	case actPlayPause:
		if st.Playing() {
			op, f = "pause", p.Pause
		} else {
			op, f = "play", p.Play
		}
	case actNext:
		op, f = "skip to next", p.Next
	case actPrev:
		op, f = "skip to previous", p.Prev
	case actShuffle:
		on := !st.Options.Shuffle
		op, f = "set shuffle", func(ctx context.Context) error { return p.SetShuffle(ctx, on) }
	case actRepeat:
		mode := st.Options.Repeat.Next()
		op, f = "set repeat", func(ctx context.Context) error { return p.SetRepeat(ctx, mode) }
	}
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		if err := f(ctx); err != nil {
			return msg.ErrMsg{Op: op, Err: err}
		}
		return nil
	}
}

func setVolume(c *common.Common, v int) tea.Cmd {
	if c.Player == nil {
		return nil
	}
	p := c.Player
	v = max(0, min(100, v))
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		if err := p.SetVolume(ctx, v); err != nil {
			return msg.ErrMsg{Op: "set volume", Err: err}
		}
		return nil
	}
}
