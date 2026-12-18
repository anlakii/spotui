package views

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// home sections
const (
	secQuick = iota
	secRecent
	secArtists
	secAlbums
	numSecs
)

type secLayout int

const (
	layGrid secLayout = iota
	layList
	layRow
)

type homeItem struct {
	title, sub string
	image      string
	glyph      string
	route      *msg.Route
	uri        string
	track      *spotify.Track
}

type homeSection struct {
	title   string
	layout  secLayout
	items   []homeItem
	loading bool
	err     error
	start   int // first visible item for rows
}

type homeLoadedMsg struct {
	pid       int
	sec       int // -1 = me
	me        spotify.User
	playlists []spotify.Playlist
	recent    []spotify.Track
	artists   []spotify.Artist
	albums    []spotify.Album
	err       error
}

type homeHit struct {
	y0, y1, x0, x1 int
	sec, idx       int
}

// homePage is the dashboard: greeting, quick access grid, recently
// played, top artists and saved albums. Arrows move inside / between
// sections, [ ] jump between sections, enter opens / plays.
type homePage struct {
	base
	name      string
	secs      [numSecs]homeSection
	recent    []spotify.Track
	sec, idx  int
	scroll    int
	gridCols  int
	art       map[string]string
	asked     map[string]bool
	hits      []homeHit
	lastClick time.Time
	lastHit   [2]int
	now       func() time.Time
}

func newHome(c *common.Common) *homePage {
	p := &homePage{base: newBase(c), art: map[string]string{}, asked: map[string]bool{}, now: time.Now, gridCols: 2}
	p.secs[secQuick] = homeSection{title: "Quick access", layout: layGrid}
	p.secs[secRecent] = homeSection{title: "Recently played", layout: layList}
	p.secs[secArtists] = homeSection{title: "Your top artists", layout: layRow}
	p.secs[secAlbums] = homeSection{title: "Jump back in", layout: layRow}
	return p
}

func (p *homePage) Title() string { return "Home" }

func (p *homePage) Init() tea.Cmd {
	lib := p.lib()
	if lib == nil {
		return nil
	}
	pid := p.base.id
	for i := range p.secs {
		p.secs[i].loading = true
		p.secs[i].err = nil
	}
	return tea.Batch(
		call(func(ctx context.Context) tea.Msg {
			me, err := lib.Me(ctx)
			return homeLoadedMsg{pid: pid, sec: -1, me: me, err: err}
		}),
		call(func(ctx context.Context) tea.Msg {
			pg, err := lib.MyPlaylists(ctx, 0, 20)
			return homeLoadedMsg{pid: pid, sec: secQuick, playlists: pg.Items, err: err}
		}),
		call(func(ctx context.Context) tea.Msg {
			ts, err := lib.RecentlyPlayed(ctx, 30)
			return homeLoadedMsg{pid: pid, sec: secRecent, recent: ts, err: err}
		}),
		call(func(ctx context.Context) tea.Msg {
			as, err := lib.TopArtists(ctx, spotify.ShortTerm, 12)
			return homeLoadedMsg{pid: pid, sec: secArtists, artists: as, err: err}
		}),
		call(func(ctx context.Context) tea.Msg {
			pg, err := lib.SavedAlbums(ctx, 0, 12)
			return homeLoadedMsg{pid: pid, sec: secAlbums, albums: pg.Items, err: err}
		}),
	)
}

func (p *homePage) apply(v homeLoadedMsg) {
	if v.sec == -1 {
		if v.err == nil {
			p.name = v.me.Name()
		}
		return
	}
	s := &p.secs[v.sec]
	s.loading = false
	s.err = v.err
	if v.err != nil {
		return
	}
	ic := vkit.Ic(p.c)
	s.items = nil
	switch v.sec {
	case secQuick:
		liked := msg.Route{Page: msg.PageLiked, Name: "Liked Songs"}
		s.items = append(s.items, homeItem{title: "Liked Songs", sub: "Playlist", glyph: ic.Liked, route: &liked, uri: backend.LikedSongsURI})
		for _, pl := range v.playlists {
			if pl.ID == "" {
				continue
			}
			r := msg.Route{Page: msg.PagePlaylist, ID: pl.ID, Name: pl.Name}
			sub := "Playlist"
			if pl.Owner.Name() != "" {
				sub = "by " + pl.Owner.Name()
			}
			s.items = append(s.items, homeItem{title: pl.Name, sub: sub, glyph: ic.Playlist,
				image: spotify.PickImage(pl.Images, 64), route: &r, uri: pl.URI})
			if len(s.items) >= 8 {
				break
			}
		}
	case secRecent:
		seen := map[string]bool{}
		p.recent = nil
		for _, t := range v.recent {
			if seen[t.URI] {
				continue
			}
			seen[t.URI] = true
			p.recent = append(p.recent, t)
		}
		for i := range p.recent {
			t := p.recent[i]
			if len(s.items) >= 6 {
				break
			}
			s.items = append(s.items, homeItem{title: t.Name, sub: t.ArtistNames(), glyph: ic.Music,
				image: spotify.PickImage(t.Album.Images, 64), uri: t.URI, track: &p.recent[i]})
		}
	case secArtists:
		for _, a := range v.artists {
			r := msg.Route{Page: msg.PageArtist, ID: a.ID, Name: a.Name}
			sub := "Artist"
			if len(a.Genres) > 0 {
				sub = a.Genres[0]
			}
			s.items = append(s.items, homeItem{title: a.Name, sub: sub, glyph: ic.Artist,
				image: spotify.PickImage(a.Images, 160), route: &r, uri: a.URI})
		}
	case secAlbums:
		for _, a := range v.albums {
			r := msg.Route{Page: msg.PageAlbum, ID: a.ID, Name: a.Name}
			s.items = append(s.items, homeItem{title: a.Name, sub: vkit.JoinNonEmpty(vkit.Dot, a.Year(), vkit.ArtistNames(a.Artists)),
				glyph: ic.Album, image: spotify.PickImage(a.Images, 160), route: &r, uri: a.URI})
		}
	}
	p.fixFocus()
}

// navigation -----------------------------------------------------------------

func (p *homePage) navigable() []int {
	var out []int
	for i := range p.secs {
		if len(p.secs[i].items) > 0 {
			out = append(out, i)
		}
	}
	return out
}

func (p *homePage) fixFocus() {
	nav := p.navigable()
	if len(nav) == 0 {
		p.sec, p.idx = 0, 0
		return
	}
	ok := false
	for _, s := range nav {
		if s == p.sec {
			ok = true
		}
	}
	if !ok {
		p.sec, p.idx = nav[0], 0
	}
	if n := len(p.secs[p.sec].items); p.idx >= n {
		p.idx = n - 1
	}
	if p.idx < 0 {
		p.idx = 0
	}
}

func (p *homePage) moveSection(dir int, keepCol bool) bool {
	nav := p.navigable()
	pos := -1
	for i, s := range nav {
		if s == p.sec {
			pos = i
		}
	}
	np := pos + dir
	if pos < 0 || np < 0 || np >= len(nav) {
		return false
	}
	col := 0
	if keepCol && p.secs[p.sec].layout == layGrid {
		col = p.idx % max(p.gridCols, 1)
	}
	p.sec = nav[np]
	ns := p.secs[p.sec]
	switch {
	case dir < 0 && ns.layout == layList:
		p.idx = len(ns.items) - 1
	case dir < 0 && ns.layout == layGrid:
		cols := max(p.gridCols, 1)
		lastRow := (len(ns.items) - 1) / cols
		p.idx = min(lastRow*cols+col, len(ns.items)-1)
	case ns.layout == layRow:
		p.idx = ns.start
	case ns.layout == layGrid:
		p.idx = min(col, len(ns.items)-1)
	default:
		p.idx = 0
	}
	return true
}

func (p *homePage) handleNav(k tea.KeyMsg) bool {
	km := vkit.Km(p.c)
	nav := p.navigable()
	if len(nav) == 0 {
		return false
	}
	s := p.secs[p.sec]
	n := len(s.items)
	cols := max(p.gridCols, 1)
	switch {
	case key.Matches(k, km.Up):
		switch s.layout {
		case layGrid:
			if p.idx-cols >= 0 {
				p.idx -= cols
				return true
			}
		case layList:
			if p.idx > 0 {
				p.idx--
				return true
			}
		}
		p.moveSection(-1, true)
	case key.Matches(k, km.Down):
		switch s.layout {
		case layGrid:
			if p.idx+cols < n {
				p.idx += cols
				return true
			}
			if (p.idx/cols+1)*cols < n { // partial last row
				p.idx = n - 1
				return true
			}
		case layList:
			if p.idx < n-1 {
				p.idx++
				return true
			}
		}
		p.moveSection(1, true)
	case key.Matches(k, km.Left):
		if s.layout != layList && p.idx > 0 {
			p.idx--
		}
	case key.Matches(k, km.Right):
		if s.layout != layList && p.idx < n-1 {
			p.idx++
		}
	case key.Matches(k, km.NextTab):
		p.moveSection(1, false)
	case key.Matches(k, km.PrevTab):
		p.moveSection(-1, false)
	case key.Matches(k, km.Top):
		p.sec, p.idx = nav[0], 0
	case key.Matches(k, km.Bottom):
		p.sec = nav[len(nav)-1]
		p.idx = len(p.secs[p.sec].items) - 1
	case key.Matches(k, km.PageDown), key.Matches(k, km.HalfDown):
		p.moveSection(1, false)
	case key.Matches(k, km.PageUp), key.Matches(k, km.HalfUp):
		p.moveSection(-1, false)
	default:
		return false
	}
	return true
}

func (p *homePage) selected() (homeItem, bool) {
	s := p.secs[p.sec]
	if p.idx < 0 || p.idx >= len(s.items) {
		return homeItem{}, false
	}
	return s.items[p.idx], true
}

func (p *homePage) recentURIs() []string {
	out := make([]string, 0, len(p.recent))
	for _, t := range p.recent {
		out = append(out, t.URI)
	}
	return out
}

func (p *homePage) activate(it homeItem) tea.Cmd {
	if it.track != nil {
		if !it.track.Playable() {
			return msg.Toast(msg.ToastWarning, "“"+it.track.Name+"” isn't available")
		}
		return msg.Cmd(msg.PlayTrackMsg{Track: *it.track, TrackURIs: p.recentURIs()})
	}
	if it.route != nil {
		return msg.Cmd(msg.NavigateMsg{Route: *it.route})
	}
	return nil
}

func (p *homePage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	km := vkit.Km(p.c)
	switch v := m.(type) {
	case homeLoadedMsg:
		if v.pid != p.base.id {
			return p, nil
		}
		p.apply(v)
		return p, p.fetchArt()
	case coverart.LoadedMsg:
		if v.Err == nil && v.Art != "" {
			p.art[collection.ArtKey(v.URL, v.Width, v.Height)] = v.Art
		}
		return p, nil
	case msg.TickMsg:
		p.frame++
		return p, nil
	case tea.KeyMsg:
		if key.Matches(v, km.Back) {
			return p, msg.Cmd(msg.BackMsg{})
		}
		if p.lib() == nil {
			return p, nil
		}
		if key.Matches(v, km.Refresh) {
			return p, p.Init()
		}
		if p.handleNav(v) {
			return p, p.fetchArt()
		}
		it, ok := p.selected()
		if !ok {
			return p, nil
		}
		switch {
		case key.Matches(v, km.Enter):
			return p, p.activate(it)
		case key.Matches(v, km.PlayContext):
			if it.track != nil {
				return p, p.activate(it)
			}
			if it.uri == backend.LikedSongsURI {
				return p, msg.Cmd(msg.NavigateMsg{Route: *it.route})
			}
			if it.uri != "" {
				return p, msg.Cmd(msg.PlayURIMsg{URI: it.uri, Name: it.title})
			}
		case key.Matches(v, km.CopyLink):
			if it.uri != "" {
				return p, msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(it.uri)})
			}
		default:
			if it.track != nil {
				return p, tracklist.TrackAction(p.c, km, v, *it.track)
			}
		}
	case tea.MouseMsg:
		return p, p.mouse(v)
	}
	return p, nil
}

func (p *homePage) mouse(e tea.MouseMsg) tea.Cmd {
	if e.Action != tea.MouseActionPress {
		return nil
	}
	switch e.Button {
	case tea.MouseButtonWheelUp:
		p.moveSection(-1, false)
		return p.fetchArt()
	case tea.MouseButtonWheelDown:
		p.moveSection(1, false)
		return p.fetchArt()
	case tea.MouseButtonLeft:
		for _, h := range p.hits {
			if e.Y >= h.y0 && e.Y <= h.y1 && e.X >= h.x0 && e.X < h.x1 {
				now := time.Now()
				double := p.lastHit == [2]int{h.sec, h.idx} && now.Sub(p.lastClick) < 450*time.Millisecond
				p.sec, p.idx = h.sec, h.idx
				p.lastHit, p.lastClick = [2]int{h.sec, h.idx}, now
				if double {
					p.lastClick = time.Time{}
					if it, ok := p.selected(); ok {
						return p.activate(it)
					}
				}
				return nil
			}
		}
	}
	return nil
}

// art ---------------------------------------------------------------------------

func (p *homePage) thumbSize(sec int) (int, int) {
	if p.c == nil || !p.c.CoverArt {
		return 0, 0
	}
	switch p.secs[sec].layout {
	case layGrid:
		return 4, 2
	case layRow:
		if p.h >= 34 && p.w >= 40 {
			return 12, 6
		}
	}
	return 0, 0
}

func (p *homePage) fetchArt() tea.Cmd {
	if p.lib() == nil {
		return nil
	}
	var cmds []tea.Cmd
	for si := range p.secs {
		tw, th := p.thumbSize(si)
		if tw == 0 {
			continue
		}
		for _, it := range p.secs[si].items {
			if it.image == "" {
				continue
			}
			k := collection.ArtKey(it.image, tw, th)
			if p.asked[k] {
				continue
			}
			p.asked[k] = true
			if _, ok := coverart.Cached(it.image, tw, th); ok {
				continue
			}
			cmds = append(cmds, coverart.Fetch(p.lib(), it.image, tw, th))
		}
	}
	return tea.Batch(cmds...)
}

// view ----------------------------------------------------------------------------

func (p *homePage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic := vkit.St(p.c), vkit.Ic(p.c)
	if p.lib() == nil {
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	}
	w := p.w
	p.hits = p.hits[:0]
	var lines []string
	// greeting
	greet := vkit.Greeting(p.now())
	if p.name != "" {
		greet += ", " + p.name
	}
	date := vkit.MutedStyle(st).Render(p.now().Format("Monday, January 2"))
	g := vkit.TitleStyle(st).Render(greet)
	if vkit.Width(g)+vkit.Width(date)+4 <= w {
		lines = append(lines, " "+vkit.PadRight(g, w-vkit.Width(date)-2)+date)
	} else {
		lines = append(lines, " "+g)
	}
	lines = append(lines, "")

	allDone, anyItems := true, false
	var firstErr error
	focusY0, focusY1 := 0, 0
	for si := range p.secs {
		s := &p.secs[si]
		if s.loading {
			allDone = false
		}
		if len(s.items) > 0 {
			anyItems = true
		}
		if s.err != nil && firstErr == nil {
			firstErr = s.err
		}
		if len(s.items) == 0 && !s.loading {
			continue // hide empty / unavailable sections
		}
		lines = append(lines, " "+vkit.Heading(st, s.title, p.sectionNote(si), w-2))
		if si == p.sec {
			focusY0 = len(lines) - 1
		}
		if s.loading && len(s.items) == 0 {
			lines = append(lines, "  "+vkit.AccentStyle(st).Render(vkit.Spinner(p.frame))+" "+vkit.MutedStyle(st).Render("Loading…"), "")
			continue
		}
		top := len(lines)
		var block []string
		var y0, y1 int
		switch s.layout {
		case layGrid:
			block, y0, y1 = p.gridView(si, w, top)
		case layList:
			block, y0, y1 = p.listView(si, w, top)
		default:
			block, y0, y1 = p.rowView(si, w, top)
		}
		if si == p.sec {
			focusY1 = top + y1
			if y0 > 1 {
				focusY0 = top + y0
			}
		}
		lines = append(lines, block...)
		lines = append(lines, "")
	}
	if allDone && !anyItems {
		body := p.h - 2
		var b string
		if firstErr != nil {
			b = vkit.ErrorState(st, ic, vkit.Km(p.c), "load your home page", firstErr, w, body)
		} else {
			b = vkit.State(st, ic.Home, "Your library is empty", "Like songs, follow artists and save albums — they'll show up here.", w, body)
		}
		return vkit.FitLines(append(lines[:2], vkit.Lines(b)...), w, p.h)
	}
	// scroll to keep the focused item visible
	if focusY0 < p.scroll {
		p.scroll = focusY0
	}
	if focusY1 >= p.scroll+p.h {
		p.scroll = focusY1 - p.h + 1
	}
	if p.sec == p.navFirst() {
		p.scroll = 0
	}
	p.scroll = max(min(p.scroll, len(lines)-p.h), 0)
	for i := range p.hits {
		p.hits[i].y0 -= p.scroll
		p.hits[i].y1 -= p.scroll
	}
	end := min(p.scroll+p.h, len(lines))
	return vkit.FitLines(lines[p.scroll:end], w, p.h)
}

func (p *homePage) navFirst() int {
	if nav := p.navigable(); len(nav) > 0 {
		return nav[0]
	}
	return -1
}

func (p *homePage) sectionNote(si int) string {
	if si != p.sec || !p.focused {
		return ""
	}
	km := vkit.Km(p.c)
	switch p.secs[si].layout {
	case layList:
		return km.Enter.Help().Key + " play"
	default:
		return km.Enter.Help().Key + " open · " + km.PlayContext.Help().Key + " play"
	}
}

// card styles
func (p *homePage) cardStyles(sel bool) (lipgloss.Style, lipgloss.Style, lipgloss.Style) {
	st := vkit.St(p.c)
	pal := st.Palette
	var bg lipgloss.TerminalColor = pal.Surface
	if sel && p.focused {
		if c := vkit.ColorsOnly(st.RowSelected).GetBackground(); vkit.HasColor(c) {
			bg = c
		} else {
			bg = pal.Selected
		}
	}
	base := vkit.On(lipgloss.NewStyle(), bg)
	t := base
	if vkit.HasColor(pal.Text) {
		t = t.Foreground(pal.Text)
	}
	t = t.Bold(true)
	if sel && p.focused && vkit.HasColor(pal.Accent) {
		t = t.Foreground(pal.Accent)
	}
	sub := base
	if vkit.HasColor(pal.Subtext) {
		sub = sub.Foreground(pal.Subtext)
	}
	return base, t, sub
}

func (p *homePage) thumb(it homeItem, tw, th int) string {
	return collection.Thumb(it.image, tw, th, it.glyph, p.art)
}

func (p *homePage) gridView(si, w, top int) ([]string, int, int) {
	s := p.secs[si]
	cols := 2
	switch {
	case w >= 150:
		cols = 4
	case w >= 96:
		cols = 3
	case w < 44:
		cols = 1
	}
	p.gridCols = cols
	gapW := 2
	cw := (w - 2 - (cols-1)*gapW) / cols
	tw, th := p.thumbSize(si)
	var out []string
	fy0, fy1 := 0, 0
	for r := 0; r*cols < len(s.items); r++ {
		row := make([]string, 2)
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if c > 0 {
				for l := range row {
					row[l] += strings.Repeat(" ", gapW)
				}
			}
			if i >= len(s.items) {
				for l := range row {
					row[l] += strings.Repeat(" ", cw)
				}
				continue
			}
			it := s.items[i]
			sel := si == p.sec && i == p.idx
			base, ts, ss := p.cardStyles(sel)
			var left []string
			lw := 0
			if tw > 0 {
				left = strings.Split(p.thumb(it, tw, th), "\n")
				lw = tw
			} else {
				g := vkit.AccentStyle(vkit.St(p.c)).Inherit(base).Render(vkit.Center(it.glyph, 3))
				left = []string{g, base.Render("   ")}
				lw = 3
			}
			tx := max(cw-lw-2, 1)
			l1 := ts.Render(vkit.PadRight(it.title, tx))
			l2 := ss.Render(vkit.PadRight(it.sub, tx))
			if sel && p.focused {
				l1 = vkit.Trunc(ts.Render(vkit.Trunc(it.title, tx-2)+" "), tx)
				l1 = padBg(l1, tx-1, base) + vkit.AccentStyle(vkit.St(p.c)).Inherit(base).Render("›")
			}
			x0 := 1 + c*(cw+gapW)
			p.hits = append(p.hits, homeHit{y0: top + len(out), y1: top + len(out) + 1, x0: x0, x1: x0 + cw, sec: si, idx: i})
			for l := 0; l < 2; l++ {
				txt := l1
				if l == 1 {
					txt = l2
				}
				cell := vkit.PadRight(left[min(l, len(left)-1)], lw) + base.Render(" ") + txt + base.Render(" ")
				row[l] += vkit.Trunc(cell, cw)
			}
			if sel {
				fy0, fy1 = len(out), len(out)+1
			}
		}
		for l := range row {
			out = append(out, " "+row[l])
		}
		if (r+1)*cols < len(s.items) {
			out = append(out, "")
		}
	}
	return out, fy0, fy1
}

func padBg(s string, w int, base lipgloss.Style) string {
	if n := w - vkit.Width(s); n > 0 {
		return s + base.Render(strings.Repeat(" ", n))
	}
	return vkit.Trunc(s, w)
}

func (p *homePage) listView(si, w, top int) ([]string, int, int) {
	st := vkit.St(p.c)
	s := p.secs[si]
	now := p.now()
	var out []string
	fy := 0
	for i, it := range s.items {
		sel := si == p.sec && i == p.idx
		playing := it.track != nil && p.c != nil && it.uri == p.c.PlayingURI()
		mark := " "
		if sel {
			if p.focused {
				mark = vkit.AccentStyle(st).Render("▌")
			} else {
				mark = vkit.MutedStyle(st).Render("▌")
			}
		}
		glyph := vkit.MutedStyle(st).Render(it.glyph)
		ts := vkit.TextStyle(st)
		if sel && p.focused {
			ts = ts.Bold(true)
		}
		if playing {
			ts = vkit.AccentStyle(st)
			if p.c.State.Playing() {
				glyph = vkit.AccentStyle(st).Render(tracklist.Equalizer(p.frame))
			} else {
				glyph = vkit.AccentStyle(st).Render(vkit.Ic(p.c).Play)
			}
		}
		when := ""
		if it.track != nil {
			when = vkit.Ago(it.track.PlayedAt, now)
		}
		right := vkit.MutedStyle(st).Render(when)
		if it.track != nil && w > 70 {
			right = vkit.MutedStyle(st).Render(vkit.PadRight(vkit.Trunc(it.track.Album.Name, 28), 30)) + vkit.PadLeft(right, 12)
		}
		left := mark + " " + vkit.PadLeft(glyph, 3) + "  " + ts.Render(it.title) + vkit.MutedStyle(st).Render(vkit.Dot) + vkit.SubStyle(st).Render(it.sub)
		lw := w - vkit.Width(right) - 3
		out = append(out, vkit.PadRight(left, lw)+"  "+right)
		p.hits = append(p.hits, homeHit{y0: top + i, y1: top + i, x0: 0, x1: w, sec: si, idx: i})
		if sel {
			fy = i
		}
	}
	return out, fy, fy
}

func (p *homePage) rowView(si, w, top int) ([]string, int, int) {
	s := &p.secs[si]
	tw, th := p.thumbSize(si)
	cw := 22
	if tw > 0 {
		cw = tw
	}
	gapW := 2
	n := max((w-2+gapW)/(cw+gapW), 1)
	// keep the selection visible
	if si == p.sec {
		if p.idx < s.start {
			s.start = p.idx
		}
		if p.idx >= s.start+n {
			s.start = p.idx - n + 1
		}
	}
	s.start = max(min(s.start, len(s.items)-n), 0)
	h := 2
	if tw > 0 {
		h = th + 2
	}
	rows := make([]string, h)
	for c := 0; c < n && s.start+c < len(s.items); c++ {
		i := s.start + c
		it := s.items[i]
		sel := si == p.sec && i == p.idx
		base, ts, ss := p.cardStyles(sel)
		if c > 0 {
			for l := range rows {
				rows[l] += strings.Repeat(" ", gapW)
			}
		}
		var cell []string
		if tw > 0 {
			cell = strings.Split(p.thumb(it, tw, th), "\n")
			if !sel || !p.focused {
				base, ts, ss = lipgloss.NewStyle(), vkit.TextStyle(vkit.St(p.c)).Bold(true), vkit.SubStyle(vkit.St(p.c))
			}
		}
		cell = append(cell, ts.Render(vkit.PadRight(" "+it.title, cw)), ss.Render(vkit.PadRight(" "+it.sub, cw)))
		for l := range rows {
			rows[l] += padBg(cell[l], cw, base)
		}
		x0 := 1 + c*(cw+gapW)
		p.hits = append(p.hits, homeHit{y0: top, y1: top + h - 1, x0: x0, x1: x0 + cw, sec: si, idx: i})
	}
	out := make([]string, h)
	for l := range rows {
		out[l] = " " + rows[l]
	}
	// scroll hints
	st := vkit.St(p.c)
	if s.start > 0 || s.start+n < len(s.items) {
		more := vkit.MutedStyle(st).Render(vkit.JoinNonEmpty(" ", cond(s.start > 0, "‹"), vkit.Thousands(len(s.items))+" items", cond(s.start+n < len(s.items), "›")))
		out[len(out)-1] = vkit.PadRight(out[len(out)-1], w-vkit.Width(more)-1) + more
	}
	return out, 0, h - 1
}

func cond(b bool, s string) string {
	if b {
		return s
	}
	return ""
}

func (p *homePage) SetSize(w, h int) { p.w, p.h = max(w, 0), max(h, 0) }
func (p *homePage) Capturing() bool  { return false }
func (p *homePage) Focus()           { p.focused = true }
func (p *homePage) Blur()            { p.focused = false }
