package nowplaying

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/components/logo"
	"github.com/anlakii/spotui/internal/ui/components/overlay"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// NewPage returns the full-screen Now Playing page (big cover art,
// title, artists, album, context, big progress bar, controls legend, and
// the next few queue entries from c.Queue).
func NewPage(c *common.Common) common.Page { return &Page{c: c, now: time.Now} }

// Page is the full-screen Now Playing page.
type Page struct {
	c       *common.Common
	w, h    int
	frame   int
	focused bool
	now     func() time.Time

	itemURI  string
	coverURL string
	cover    string
	coverW   int
	coverH   int
	pending  bool // a Fetch for (coverURL, wantW, wantH) is in flight

	// hit areas from the last View (page-relative), for mouse clicks.
	hit pageHit
}

type pageHit struct {
	progX, progY, progW int
	transX, transY      int
	spans               []span
}

// pageMaxUpNext caps the "Up next" list.
const pageMaxUpNext = 6

func (p *Page) Init() tea.Cmd {
	cmds := []tea.Cmd{p.sync()}
	if p.c.Player != nil {
		pl := p.c.Player
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := p.c.Ctx()
			defer cancel()
			_ = pl.RefreshQueue(ctx, 50)
			return nil
		})
	}
	return tea.Batch(cmds...)
}

func (p *Page) Update(m tea.Msg) (common.Page, tea.Cmd) {
	switch t := m.(type) {
	case tea.KeyMsg:
		if key.Matches(t, p.c.Keys.Back) {
			return p, msg.Cmd(msg.BackMsg{})
		}
	case msg.TickMsg:
		p.frame++
	case coverart.LoadedMsg:
		if t.URL == p.coverURL {
			w, h := p.wantCover()
			if t.Err == nil && t.Width == w && t.Height == h {
				p.cover, p.coverW, p.coverH = t.Art, w, h
			}
			if t.Width == w && t.Height == h {
				p.pending = false
			}
		}
	case tea.MouseMsg:
		if t.Action == tea.MouseActionPress && t.Button == tea.MouseButtonLeft {
			return p, tea.Batch(p.click(t.X, t.Y), p.sync())
		}
	}
	return p, p.sync()
}

func (p *Page) View() string {
	c := p.c
	if c == nil || c.Styles == nil || p.w <= 0 || p.h <= 0 {
		return ""
	}
	p.hit = pageHit{}
	switch {
	case c.Conn != soloist.ConnConnected:
		return p.viewConnecting()
	case !c.Auth.LoggedIn:
		return p.viewPairing()
	}
	return p.viewPlayer()
}

func (p *Page) SetSize(width, height int) {
	p.w, p.h = width, height
}

func (p *Page) Title() string   { return "Now Playing" }
func (p *Page) Capturing() bool { return false }
func (p *Page) Focus()          { p.focused = true }
func (p *Page) Blur()           { p.focused = false }

// ---------------------------------------------------------------------------
// cover handling

type pageLayout struct {
	wide           bool
	coverW, coverH int
	coverX, coverY int
	infoX, infoW   int
}

func (p *Page) layout() pageLayout {
	w, h := p.w, p.h
	var l pageLayout
	if w >= 72 && w >= 2*h+24 {
		l.wide = true
		l.coverH = min(h-2, (w*45/100)/2)
		if l.coverH < 6 {
			l.coverH = 0
		}
		l.coverW = l.coverH * 2
		gap := 4
		if l.coverW == 0 {
			gap = 0
		}
		l.infoW = min(w-l.coverW-gap-4, 90)
		total := l.coverW + gap + l.infoW
		left := max(2, (w-total)/2)
		l.coverX = left
		l.coverY = max(0, (h-l.coverH)/2)
		l.infoX = left + l.coverW + gap
		return l
	}
	// tall: cover above the info (state label, title block, progress,
	// transport and status need ~16 rows)
	infoRows := 16
	l.coverH = min(h-infoRows-1, (w-4)/2, 30)
	if l.coverH < 5 {
		l.coverH = 0
	}
	l.coverW = l.coverH * 2
	l.coverX = (w - l.coverW) / 2
	l.coverY = 1
	l.infoW = min(w-4, 72)
	l.infoX = (w - l.infoW) / 2
	return l
}

func (p *Page) wantCover() (int, int) {
	if p.w <= 0 || p.h <= 0 {
		return 0, 0
	}
	l := p.layout()
	return l.coverW, l.coverH
}

// sync keeps the cover in step with the playing item and the page size.
func (p *Page) sync() tea.Cmd {
	c := p.c
	var cmds []tea.Cmd
	if uri := c.State.Item.URI; uri != p.itemURI {
		p.itemURI = uri
		if ti := info(c); ti.trackID != "" {
			cmds = append(cmds, c.FetchLiked([]string{ti.trackID}))
		}
	}
	url := ""
	if c.CoverArt {
		url = c.State.Item.CoverURL("large")
	}
	if url != p.coverURL {
		p.coverURL, p.cover, p.coverW, p.coverH, p.pending = url, "", 0, 0, false
	}
	if url == "" {
		return tea.Batch(cmds...)
	}
	w, h := p.wantCover()
	if w == 0 || h == 0 {
		if p.w == 0 && !p.pending {
			// Not sized yet: warm the image cache so the first View can
			// render synchronously.
			p.pending = true
			cmds = append(cmds, coverart.Fetch(c.Library, url, 16, 8))
		}
		return tea.Batch(cmds...)
	}
	if p.coverW == w && p.coverH == h && p.cover != "" {
		return tea.Batch(cmds...)
	}
	if art, ok := coverart.Rerender(url, w, h); ok {
		p.cover, p.coverW, p.coverH, p.pending = art, w, h, false
		return tea.Batch(cmds...)
	}
	if !p.pending {
		p.pending = true
		cmds = append(cmds, coverart.Fetch(c.Library, url, w, h))
	}
	return tea.Batch(cmds...)
}

// coverArt returns the art (or a placeholder) at exactly w x h.
func (p *Page) coverArt(w, h int) string {
	if p.cover != "" && p.coverW == w && p.coverH == h {
		return p.cover
	}
	if p.coverURL != "" {
		if art, ok := coverart.Rerender(p.coverURL, w, h); ok {
			p.cover, p.coverW, p.coverH = art, w, h
			return art
		}
	}
	pal := p.c.Styles.Palette
	return coverart.PlaceholderWith(w, h, p.c.Icons.Music, pal.Overlay, pal.Surface, pal.Muted)
}

// ---------------------------------------------------------------------------
// views

func (p *Page) canvas() string {
	line := strings.Repeat(" ", p.w)
	lines := make([]string, p.h)
	for i := range lines {
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func (p *Page) viewConnecting() string {
	c, s := p.c, p.c.Styles
	status := s.Spinner.Render(c.Icons.Frame(p.frame)) + " " + s.Subtext.Render("Connecting to Soloist…")
	switch c.Conn {
	case soloist.ConnDisconnected:
		status = s.Spinner.Render(c.Icons.Frame(p.frame)) + " " + s.Subtext.Render("Connection lost — reconnecting…")
	case soloist.ConnClosed:
		status = s.Error.Render(c.Icons.Disconnected) + " " + s.Subtext.Render("Disconnected from Soloist")
	}
	return logo.Splash(s, p.w, p.h, status)
}

func (p *Page) viewPairing() string {
	c, s, ic := p.c, p.c.Styles, p.c.Icons
	name := deviceName(c)
	steps := []string{
		s.Accent.Bold(true).Render("1") + "  " + s.Text.Render("Open Spotify on your phone or computer"),
		s.Accent.Bold(true).Render("2") + "  " + s.Text.Render("Tap the devices icon ("+ic.Device+")"),
		s.Accent.Bold(true).Render("3") + "  " + s.Text.Render("Choose ") + s.Accent.Bold(true).Render("“"+name+"”"),
	}
	stepW := 0
	for _, st := range steps {
		stepW = max(stepW, ansi.StringWidth(st))
	}
	block := []string{
		s.Accent.Render(ic.Device),
		"",
		s.GradientBold(spacedCaps("ready to pair")),
		s.Muted.Render("spotui plays through Spotify Connect"),
		"",
	}
	for _, st := range steps {
		block = append(block, padRight(st, stepW))
	}
	block = append(block, "", s.Muted.Render(ic.Frame(p.frame)+" waiting for Spotify…"))
	return p.centerBlock(block)
}

func (p *Page) centerBlock(block []string) string {
	lines := make([]string, 0, p.h)
	top := max(0, (p.h-len(block))/2)
	for i := 0; i < top; i++ {
		lines = append(lines, strings.Repeat(" ", p.w))
	}
	for _, b := range block {
		if len(lines) == p.h {
			break
		}
		lines = append(lines, center(b, p.w))
	}
	for len(lines) < p.h {
		lines = append(lines, strings.Repeat(" ", p.w))
	}
	return strings.Join(lines, "\n")
}

func (p *Page) viewPlayer() string {
	c := p.c
	l := p.layout()
	out := p.canvas()

	if l.coverW > 0 && l.coverH > 0 {
		out = overlay.Overlay(out, p.coverArt(l.coverW, l.coverH), l.coverX, l.coverY)
	}

	var infoLines []string
	var progLine, transLine int
	var transSpans []span
	var transPad int
	maxRows := p.h
	if !l.wide {
		maxRows = p.h - (l.coverY + l.coverH + 1)
		if l.coverH == 0 {
			maxRows = p.h
		}
	}
	infoLines, progLine, transLine, transSpans, transPad = p.infoBlock(l, maxRows)

	var y int
	switch {
	case l.wide:
		y = max(0, (p.h-len(infoLines))/2)
	case l.coverH > 0:
		y = l.coverY + l.coverH + 1
	default:
		y = max(0, (p.h-len(infoLines))/2)
	}
	out = overlay.Overlay(out, strings.Join(infoLines, "\n"), l.infoX, y)

	if progLine >= 0 && !idle(c) {
		p.hit.progX, p.hit.progY, p.hit.progW = l.infoX, y+progLine, l.infoW
	}
	if transLine >= 0 {
		p.hit.transX, p.hit.transY, p.hit.spans = l.infoX+transPad, y+transLine, transSpans
	}
	return out
}

// infoBlock renders the text column (every line exactly l.infoW wide) and
// reports the line indexes of the progress bar and the transport row.
func (p *Page) infoBlock(l pageLayout, maxRows int) (lines []string, progLine, transLine int, spans []span, transPad int) {
	c, s, ic := p.c, p.c.Styles, p.c.Icons
	w := l.infoW
	align := padRight
	if !l.wide {
		align = center
	}
	isIdle := idle(c)
	ti := info(c)
	progLine, transLine = -1, -1

	add := func(str string) { lines = append(lines, align(str, w)) }

	// state label
	label := "now playing"
	switch {
	case isIdle:
		label = "nothing playing"
	case c.State.Status == soloist.StatusPaused:
		label = "paused"
	case c.State.Status == soloist.StatusBuffering:
		label = "buffering"
	}
	add(s.Muted.Bold(true).Render(spacedCaps(label)))
	add("")

	if isIdle {
		add(s.Bold.Foreground(s.Palette.Subtext).Render("Pick something to play"))
		hint := "Browse your library, or search"
		if k := c.Keys.Search.Help().Key; k != "" {
			hint += " with " + s.HelpKey.Render(k)
		}
		add(s.Muted.Render(hint))
		if !c.Auth.IsActive && !c.State.IsActive {
			add(s.Muted.Render("or select “" + deviceName(c) + "” in the Spotify app"))
		}
		add("")
		add(connDot(c))
		return lines, -1, -1, nil, 0
	}

	// title: spaced caps when it fits, else plain bold; gradient either way
	var badges string
	if ti.explicit {
		badges += " " + explicitBadge(c)
	}
	if ti.liked {
		badges += " " + s.Liked.Render(ic.Heart)
	} else if ti.likedKnown {
		badges += " " + s.Muted.Render(ic.HeartEmpty)
	}
	bw := ansi.StringWidth(badges)
	title := spacedCaps(ti.title)
	if ansi.StringWidth(title)+bw > w || ansi.StringWidth(ti.title) > 28 {
		title = trunc(ti.title, max(w-bw, 1))
	}
	add(s.GradientBold(title) + badges)
	if ti.artists != "" {
		add(s.Subtext.Bold(true).Render(trunc(ti.artists, w)))
	}
	if ti.album != "" {
		lbl := ti.album
		if ti.episode {
			lbl = ic.Episode + " " + lbl
		}
		add(s.Muted.Render(trunc(lbl, w)))
	}
	if ti.context != "" {
		add(contextLine(c, ti, w))
	}
	add("")

	// progress
	dur := c.State.Item.Duration()
	now := time.Now
	if p.now != nil {
		now = p.now
	}
	el := c.State.Elapsed(now())
	frac := 0.0
	if dur > 0 {
		frac = float64(el) / float64(dur)
	}
	progLine = len(lines)
	lines = append(lines, ProgressBar(s, ic, w, frac, true))
	elapsed := FormatDuration(el)
	total := "-:--"
	if dur > 0 {
		total = FormatDuration(dur)
		if rem := dur - el; rem > 0 && w >= 40 {
			total = "-" + FormatDuration(rem) + s.Muted.Render(" / ") + s.Muted.Render(FormatDuration(dur))
		}
	}
	times := s.Subtext.Render(elapsed)
	tot := s.Muted.Render(total)
	lines = append(lines, times+strings.Repeat(" ", max(1, w-ansi.StringWidth(times)-ansi.StringWidth(tot)))+tot)
	add("")

	// transport
	gap := 5
	if w < 40 {
		gap = 3
	}
	trans, sp := transport(c, gap, p.frame)
	tw := ansi.StringWidth(trans)
	transPad = max(0, (w-tw)/2)
	transLine = len(lines)
	lines = append(lines, center(trans, w))
	spans = sp
	add("")

	// shuffle / repeat / volume / device
	for _, r := range p.statusRows(w, !l.wide) {
		lines = append(lines, r)
	}

	// up next
	fixed := len(lines)
	room := maxRows - fixed - 2
	if room >= 1 && len(c.Queue.Upcoming) > 0 {
		n := min(room, pageMaxUpNext, len(c.Queue.Upcoming))
		lines = append(lines, padRight("", w))
		hdr := s.SectionTitle.Render("Up next")
		if more := len(c.Queue.Upcoming); more > n {
			hdr += s.Muted.Render(fmt.Sprintf("  %d more", more-n))
		}
		lines = append(lines, padRight(hdr, w))
		for i := 0; i < n; i++ {
			lines = append(lines, p.queueRow(i, c.Queue.Upcoming[i], w))
		}
	}
	return lines, progLine, transLine, spans, transPad
}

// statusRows renders shuffle / repeat state, the volume gauge and the
// device indicator on one row, or two when they do not fit.
func (p *Page) statusRows(w int, centered bool) []string {
	c, s, ic := p.c, p.c.Styles, p.c.Icons
	o := c.State.Options
	shuf := s.Muted.Render(ic.Shuffle + " Shuffle off")
	if o.Shuffle {
		shuf = s.Accent.Render(ic.Shuffle) + " " + s.Text.Render("Shuffle on")
	}
	rep := s.Muted.Render(ic.Repeat + " Repeat off")
	switch o.Repeat {
	case soloist.RepeatContext:
		rep = s.Accent.Render(ic.Repeat) + " " + s.Text.Render("Repeat all")
	case soloist.RepeatTrack:
		rep = s.Accent.Render(ic.RepeatOne) + " " + s.Text.Render("Repeat one")
	}
	vol := strings.TrimLeft(VolumeGauge(s, ic, 20, c.State.Volume), " ")
	dev := connDot(c)
	const sep = "   "
	align := padRight
	if centered {
		align = center
	}
	one := shuf + sep + rep + sep + vol + sep + dev
	if ansi.StringWidth(one) <= w {
		return []string{align(one, w)}
	}
	return []string{align(shuf+sep+rep, w), align(vol+sep+dev, w)}
}

func (p *Page) queueRow(i int, e soloist.QueueEntry, w int) string {
	s, ic := p.c.Styles, p.c.Icons
	num := s.Muted.Render(fmt.Sprintf("%2d", i+1))
	var tag string
	switch e.Source {
	case "queue":
		tag = s.Tag.Render("queued")
	case "autoplay":
		tag = s.Muted.Render("autoplay")
	}
	dur := ""
	if d := e.Item.Duration(); d > 0 {
		dur = s.Muted.Render(FormatDuration(d))
	}
	right := strings.TrimSpace(tag + "  " + dur)
	rw := ansi.StringWidth(right)
	name := e.Item.Name()
	if name == "" {
		name = "Unknown"
	}
	artists := strings.Join(e.Item.CreatorNames(), ", ")
	avail := w - 4 - rw - 2
	text := s.Text.Render(trunc(name, max(avail, 1)))
	if artists != "" {
		if rest := avail - ansi.StringWidth(name) - 3; rest >= 6 {
			text += s.Muted.Render(" " + ic.Sep + " " + trunc(artists, rest))
		}
	}
	left := num + "  " + text
	gap := max(1, w-ansi.StringWidth(left)-rw)
	return fit(left+strings.Repeat(" ", gap)+right, w)
}

// click handles a left click at page-relative coordinates.
func (p *Page) click(x, y int) tea.Cmd {
	c := p.c
	if c.Conn != soloist.ConnConnected || !c.Auth.LoggedIn {
		return nil
	}
	h := p.hit
	if h.progW > 0 && y == h.progY && x >= h.progX && x < h.progX+h.progW && c.Player != nil {
		dur := c.State.Item.Duration()
		if dur <= 0 {
			return nil
		}
		frac := clamp01((float64(x-h.progX) + 0.5) / float64(h.progW))
		pos := time.Duration(float64(dur) * frac)
		pl := c.Player
		return func() tea.Msg {
			ctx, cancel := c.Ctx()
			defer cancel()
			if err := pl.Seek(ctx, pos.Milliseconds()); err != nil {
				return msg.ErrMsg{Op: "seek", Err: err}
			}
			return nil
		}
	}
	if y == h.transY {
		for _, sp := range h.spans {
			if x >= h.transX+sp.x0 && x < h.transX+sp.x1 {
				return runAction(c, sp.act)
			}
		}
	}
	return nil
}
