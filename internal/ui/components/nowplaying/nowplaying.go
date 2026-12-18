// Package nowplaying renders the bottom playback bar and the full-screen
// "Now Playing" page.
//
// STUB: owned by the "ui-chrome" agent. Exported signatures are a contract.
package nowplaying

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

const (
	barHeight = 6 // rounded border + 4 content rows
	barRows   = barHeight - 2
	barCoverW = 8 // 8x4 cells = 8x8 pixels
	barCoverH = barRows
	colGap    = 3
)

// Bar is the bottom bar: small cover, title/artists/album, transport
// state, progress bar with elapsed/total, shuffle/repeat/volume, device
// + connection indicator. Reads everything from c.State / c.Auth / c.Conn.
type Bar struct {
	c     *common.Common
	width int
	frame int

	itemURI  string
	coverURL string
	cover    string

	// now is the clock used for progress interpolation (tests).
	now func() time.Time
}

func NewBar(c *common.Common) Bar { return Bar{c: c, width: c.Width, now: time.Now} }

// Height is the bar's fixed height in rows (including borders).
func (b Bar) Height() int { return barHeight }

func (b Bar) SetWidth(w int) Bar {
	b.width = w
	return b
}

// NeedsTick reports whether the bar animates (progress while playing, a
// spinner while connecting or buffering); the app shell can use it to
// decide whether to keep sending msg.TickMsg.
func (b Bar) NeedsTick() bool {
	c := b.c
	return c.State.Playing() || c.Conn == soloist.ConnConnecting || c.Conn == soloist.ConnDisconnected
}

// Update handles msg.TickMsg, msg.PlayerEventMsg (track change -> fetch
// cover via coverart.Fetch) and coverart.LoadedMsg. Left clicks (with
// bar-relative coordinates) on the transport controls and the volume
// gauge act on the player directly.
func (b Bar) Update(m tea.Msg) (Bar, tea.Cmd) {
	switch t := m.(type) {
	case tea.WindowSizeMsg:
		b.width = t.Width
		return b, b.sync()
	case msg.TickMsg:
		b.frame++
		return b, b.sync()
	case msg.PlayerEventMsg:
		return b, b.sync()
	case coverart.LoadedMsg:
		if t.Err == nil && t.URL == b.coverURL && t.Width == barCoverW && t.Height == barCoverH {
			b.cover = t.Art
		}
	case tea.MouseMsg:
		if t.Action == tea.MouseActionPress && t.Button == tea.MouseButtonLeft {
			return b, b.click(t.X, t.Y)
		}
	}
	return b, nil
}

// sync starts a cover fetch / liked lookup when the item changed.
func (b *Bar) sync() tea.Cmd {
	c := b.c
	var cmds []tea.Cmd
	if uri := c.State.Item.URI; uri != b.itemURI {
		b.itemURI = uri
		if ti := info(c); ti.trackID != "" {
			cmds = append(cmds, c.FetchLiked([]string{ti.trackID}))
		}
	}
	url := ""
	if c.CoverArt {
		url = c.State.Item.CoverURL("small")
	}
	if url != b.coverURL {
		b.coverURL, b.cover = url, ""
		if url != "" {
			if art, ok := coverart.Cached(url, barCoverW, barCoverH); ok {
				b.cover = art
			} else {
				cmds = append(cmds, coverart.Fetch(c.Library, url, barCoverW, barCoverH))
			}
		}
	}
	return tea.Batch(cmds...)
}

// ---------------------------------------------------------------------------
// layout

type barMode int

const (
	modeFull    barMode = iota // cover | info | controls | volume+device
	modeNoCover                // info | controls | volume+device
	modeNoRight                // info | controls (volume+device in the border)
	modeStacked                // single column
)

type barLayout struct {
	mode                   barMode
	inner                  int // content width
	coverX                 int
	leftX, leftW           int
	centerX, centerW       int
	rightX, rightW         int
	timeW                  int
	progX, progW, progY    int
	transX, transY         int
	volX, volW, volY       int
	transportGap           int
	borderLabels           bool
	showContext, showAlbum bool
}

func (b Bar) layout() barLayout {
	w := b.width
	if w <= 0 {
		w = 80
	}
	l := barLayout{inner: max(w-4, 1)}
	const x0 = 2 // border + padding
	switch {
	case l.inner >= 90:
		l.mode = modeFull
	case l.inner >= 70:
		l.mode = modeNoCover
	case l.inner >= 48:
		l.mode = modeNoRight
	default:
		l.mode = modeStacked
	}
	if b.c.State.Item.Duration() >= time.Hour {
		l.timeW = 7
	} else {
		l.timeW = 5
	}
	l.showContext, l.showAlbum = true, true
	l.transportGap = 3
	switch l.mode {
	case modeFull, modeNoCover:
		avail := l.inner
		x := x0
		if l.mode == modeFull {
			l.coverX = x
			avail -= barCoverW + colGap
			x += barCoverW + colGap
		}
		l.rightW = max(18, min(30, avail*22/100))
		l.leftW = max(18, min(42, avail*30/100))
		l.centerW = avail - l.leftW - l.rightW - 2*colGap
		l.leftX = x
		l.centerX = l.leftX + l.leftW + colGap
		l.rightX = l.centerX + l.centerW + colGap
	case modeNoRight:
		l.leftW = max(18, min(40, l.inner*36/100))
		l.centerW = l.inner - l.leftW - colGap
		l.leftX = x0
		l.centerX = l.leftX + l.leftW + colGap
		l.borderLabels = true
		l.transportGap = 2
	case modeStacked:
		l.leftX, l.leftW = x0, l.inner
		l.centerX, l.centerW = x0, l.inner
		l.borderLabels = true
		l.showContext = false
		l.transportGap = 2
	}
	// progress row
	if l.mode == modeStacked {
		l.progY = 1 + 3
		l.transY = 1 + 2
	} else {
		l.progY = 1 + 2
		l.transY = 1 + 1
	}
	l.progX = l.centerX + l.timeW + 1
	l.progW = max(l.centerW-2*(l.timeW+1), 0)
	if l.rightW > 0 {
		l.volY = 1 + 1
		l.volW = l.rightW
		l.volX = l.rightX
	}
	return l
}

// ClickSeek maps a mouse x (relative to the bar's left edge) on the
// progress bar row to a seek position fraction 0..1; ok=false if x/y is
// not on the progress bar. y is relative to the bar's top.
func (b Bar) ClickSeek(x, y int) (frac float64, ok bool) {
	if b.c == nil || !b.connectedAndPaired() || idle(b.c) || b.c.State.Item.Duration() <= 0 {
		return 0, false
	}
	l := b.layout()
	if y != l.progY || l.progW <= 0 || x < l.progX-1 || x > l.progX+l.progW {
		return 0, false
	}
	return clamp01((float64(x-l.progX) + 0.5) / float64(l.progW)), true
}

func (b Bar) click(x, y int) tea.Cmd {
	if !b.connectedAndPaired() {
		return nil
	}
	l := b.layout()
	if y == l.transY {
		row, spans := transport(b.c, l.transportGap, b.frame)
		start := l.centerX + (l.centerW-ansi.StringWidth(row))/2
		for _, sp := range spans {
			if x >= start+sp.x0 && x < start+sp.x1 {
				if idle(b.c) && sp.act != actPlayPause {
					return nil
				}
				return runAction(b.c, sp.act)
			}
		}
	}
	if l.volW > 0 && y == l.volY && x >= l.volX && x < l.volX+l.volW {
		// The gauge is right-aligned: "<icon> <bar> nnn%".
		ic := b.c.Icons
		pctW := 4
		barW := min(l.volW-lipgloss.Width(ic.Volume(b.c.State.Volume))-2-pctW, 14)
		if barW >= 3 {
			barEnd := l.volX + l.volW - pctW - 1
			barStart := barEnd - barW
			if x >= barStart-1 && x <= barEnd {
				frac := clamp01((float64(x-barStart) + 0.5) / float64(barW))
				return setVolume(b.c, int(frac*100+0.5))
			}
		}
	}
	return nil
}

func (b Bar) connectedAndPaired() bool {
	return b.c.Conn == soloist.ConnConnected && b.c.Auth.LoggedIn
}

// ---------------------------------------------------------------------------
// view

func (b Bar) View() string {
	c := b.c
	if c == nil || c.Styles == nil {
		return ""
	}
	l := b.layout()
	s := c.Styles
	var rows [barRows]string
	var leftLabel, rightLabel string

	switch {
	case c.Conn != soloist.ConnConnected:
		rows = b.viewConnecting(l)
	case !c.Auth.LoggedIn:
		rows = b.viewPairing(l)
		rightLabel = connDot(c)
	default:
		rows = b.viewPlayer(l)
		if l.borderLabels {
			rightLabel = VolumeGauge(s, c.Icons, min(22, l.inner/3), c.State.Volume)
			rightLabel = strings.TrimLeft(rightLabel, " ") + "  " + connDot(c)
		}
	}

	borderCol := s.Palette.Border
	if c.State.Playing() && c.Conn == soloist.ConnConnected {
		borderCol = theme.Blend(s.Palette.Border, s.Palette.Accent, 0.35)
	}
	return box(rows[:], b.width, borderCol, leftLabel, rightLabel)
}

// box draws a rounded border around rows (each fitted to width-4 cells),
// with optional labels embedded in the top border.
func box(rows []string, width int, col lipgloss.Color, leftLabel, rightLabel string) string {
	width = max(width, 6)
	inner := width - 2
	bs := lipgloss.NewStyle().Foreground(col)
	avail := inner - 2 // a "─" stays at both ends of the top border
	var l, r string
	if leftLabel != "" {
		l = " " + leftLabel + " "
	}
	if rightLabel != "" {
		r = " " + rightLabel + " "
	}
	if ansi.StringWidth(l)+ansi.StringWidth(r) > avail {
		l = ""
	}
	if ansi.StringWidth(r) > avail {
		r = ""
	}
	fill := avail - ansi.StringWidth(l) - ansi.StringWidth(r)

	var sb strings.Builder
	sb.WriteString(bs.Render("╭─") + l + bs.Render(strings.Repeat("─", fill)) + r + bs.Render("─╮"))
	sb.WriteByte('\n')
	side := bs.Render("│")
	for _, row := range rows {
		sb.WriteString(side + " " + fit(row, inner-2) + " " + side + "\n")
	}
	sb.WriteString(bs.Render("╰" + strings.Repeat("─", inner) + "╯"))
	return sb.String()
}

func (b Bar) spinner() string {
	return b.c.Styles.Spinner.Render(b.c.Icons.Frame(b.frame))
}

func (b Bar) viewConnecting(l barLayout) [barRows]string {
	c, s := b.c, b.c.Styles
	var rows [barRows]string
	var title, sub string
	switch c.Conn {
	case soloist.ConnClosed:
		title = s.Error.Render(c.Icons.Disconnected) + " " + s.Bold.Render("Disconnected from Soloist")
		sub = s.Muted.Render("The playback engine is not running.")
	case soloist.ConnDisconnected:
		title = b.spinner() + " " + s.Bold.Render("Reconnecting to Soloist…")
		sub = s.Muted.Render("Connection lost — retrying in the background")
	default:
		title = b.spinner() + " " + s.Bold.Render("Connecting to Soloist…")
		sub = s.Muted.Render("Starting the playback engine")
	}
	rows[1] = center(title, l.inner)
	rows[2] = center(sub, l.inner)
	return rows
}

func (b Bar) viewPairing(l barLayout) [barRows]string {
	c, s := b.c, b.c.Styles
	var rows [barRows]string
	name := deviceName(c)
	title := s.Accent.Render(c.Icons.Device) + "  " + s.Bold.Render("Ready to pair")
	sub := s.Subtext.Render("Open Spotify on your phone/desktop and select device ") +
		s.Accent.Bold(true).Render("“"+name+"”") + s.Subtext.Render(" to pair")
	if ansi.StringWidth(sub) > l.inner {
		sub = s.Subtext.Render("In Spotify, pick device ") + s.Accent.Bold(true).Render("“"+name+"”")
	}
	rows[1] = center(title, l.inner)
	rows[2] = center(sub, l.inner)
	return rows
}

func (b Bar) viewPlayer(l barLayout) [barRows]string {
	c, s, ic := b.c, b.c.Styles, b.c.Icons
	var rows [barRows]string
	isIdle := idle(c)
	ti := info(c)

	// ---- left: title / artists / album / context
	var left [barRows]string
	lw := l.leftW
	if isIdle {
		left[0] = s.Bold.Foreground(s.Palette.Subtext).Render(trunc("Nothing playing", lw))
		hint := "Pick something to play"
		if k := c.Keys.Search.Help().Key; k != "" {
			hint = "Press " + k + " to search"
		}
		left[1] = s.Muted.Render(trunc(hint, lw))
		if !c.Auth.IsActive && !c.State.IsActive && l.mode != modeStacked {
			left[2] = s.Muted.Render(trunc("or select “"+deviceName(c)+"” in Spotify", lw))
		}
	} else {
		left[0] = titleLine(c, ti, lw)
		meta := ti.artists
		if l.mode == modeStacked && ti.album != "" {
			if meta != "" {
				meta += " " + ic.Sep + " "
			}
			meta += ti.album
		}
		left[1] = s.Subtext.Render(trunc(meta, lw))
		if l.mode != modeStacked {
			left[2] = s.Muted.Render(trunc(ti.album, lw))
			if l.showContext && ti.context != "" {
				left[3] = contextLine(c, ti, lw)
			}
		}
	}

	// ---- center: transport + progress
	trans, _ := transport(c, l.transportGap, b.frame)
	transRow := center(trans, l.centerW)
	progRow := b.progressRow(l, isIdle)

	if l.mode == modeStacked {
		rows[0] = fit(left[0], l.inner)
		rows[1] = fit(left[1], l.inner)
		rows[2] = transRow
		rows[3] = progRow
		return rows
	}

	// ---- right: volume + device
	var right [barRows]string
	if l.rightW > 0 {
		right[1] = VolumeGauge(s, ic, l.rightW, c.State.Volume)
		right[2] = padLeft(connDot(c), l.rightW)
	}

	// ---- cover
	var cover []string
	if l.mode == modeFull {
		art := b.cover
		if art == "" {
			p := s.Palette
			art = coverart.PlaceholderWith(barCoverW, barCoverH, ic.Music, p.Overlay, p.Surface, p.Muted)
		}
		cover = strings.Split(art, "\n")
	}

	gap := strings.Repeat(" ", colGap)
	for i := 0; i < barRows; i++ {
		var sb strings.Builder
		if cover != nil {
			if i < len(cover) {
				sb.WriteString(fit(cover[i], barCoverW))
			} else {
				sb.WriteString(strings.Repeat(" ", barCoverW))
			}
			sb.WriteString(gap)
		}
		sb.WriteString(fit(left[i], l.leftW))
		sb.WriteString(gap)
		switch i {
		case l.transY - 1:
			sb.WriteString(transRow)
		case l.progY - 1:
			sb.WriteString(progRow)
		default:
			sb.WriteString(strings.Repeat(" ", l.centerW))
		}
		if l.rightW > 0 {
			sb.WriteString(gap)
			sb.WriteString(fit(right[i], l.rightW))
		}
		rows[i] = sb.String()
	}
	return rows
}

func (b Bar) progressRow(l barLayout, isIdle bool) string {
	c, s := b.c, b.c.Styles
	dur := c.State.Item.Duration()
	var el time.Duration
	if !isIdle {
		now := time.Now
		if b.now != nil {
			now = b.now
		}
		el = c.State.Elapsed(now())
	}
	elapsed, total := "-:--", "-:--"
	frac := 0.0
	if !isIdle && dur > 0 {
		elapsed, total = FormatDuration(el), FormatDuration(dur)
		frac = float64(el) / float64(dur)
	} else if !isIdle {
		elapsed = FormatDuration(el)
	}
	bar := ProgressBar(s, c.Icons, l.progW, frac, !isIdle && c.State.Playing())
	if isIdle || l.progW <= 0 {
		bar = s.ProgressTrack.Render(strings.Repeat(c.Icons.BarEmpty, max(l.progW, 0)))
	}
	row := s.Muted.Render(padLeft(elapsed, l.timeW)) + " " + bar + " " + s.Muted.Render(padRight(total, l.timeW))
	return fit(row, l.centerW)
}

// titleLine renders the bold title plus explicit badge and heart.
func titleLine(c *common.Common, ti trackInfo, w int) string {
	s, ic := c.Styles, c.Icons
	var badges string
	if ti.explicit {
		badges += " " + explicitBadge(c)
	}
	switch {
	case ti.liked:
		badges += " " + s.Liked.Render(ic.Heart)
	case ti.likedKnown:
		badges += " " + s.Muted.Render(ic.HeartEmpty)
	}
	bw := ansi.StringWidth(badges)
	title := trunc(ti.title, max(w-bw, 1))
	return s.Bold.Render(title) + badges
}

// contextLine renders "<icon> Playing from <name>".
func contextLine(c *common.Common, ti trackInfo, w int) string {
	s := c.Styles
	prefix := ti.ctxIcon + " "
	label := "Playing from "
	if ansi.StringWidth(prefix+label+ti.context) > w {
		label = ""
	}
	name := trunc(ti.context, max(w-ansi.StringWidth(prefix+label), 1))
	return s.Accent2.Render(prefix) + s.Muted.Render(label) + s.Subtext.Render(name)
}
