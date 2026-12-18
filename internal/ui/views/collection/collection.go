// Package collection is a list of albums, artists or playlists with cover
// thumbnails, fuzzy filtering, paging and navigation to the detail pages.
package collection

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sahilm/fuzzy"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/coverart"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// Item kinds.
const (
	KindAlbum    = "album"
	KindArtist   = "artist"
	KindPlaylist = "playlist"
)

// Item is one row.
type Item struct {
	Kind     string
	ID, URI  string
	Title    string
	Subtitle string
	// Meta is shown right-aligned (year, track count…).
	Meta string
	// Badges are small tags ("Collaborative", "Public").
	Badges   []string
	ImageURL string

	Album    *spotify.Album
	Artist   *spotify.Artist
	Playlist *spotify.Playlist
}

// Route returns the detail route for the item.
func (it Item) Route() msg.Route {
	switch it.Kind {
	case KindArtist:
		return msg.Route{Page: msg.PageArtist, ID: it.ID, Name: it.Title}
	case KindPlaylist:
		return msg.Route{Page: msg.PagePlaylist, ID: it.ID, Name: it.Title}
	}
	return msg.Route{Page: msg.PageAlbum, ID: it.ID, Name: it.Title}
}

// FromAlbum builds an album item; withArtist puts the artists in the
// subtitle.
func FromAlbum(a spotify.Album, withArtist bool) Item {
	al := a
	al.Tracks = spotify.Page[spotify.Track]{}
	sub := vkit.AlbumKind(a)
	if withArtist {
		sub = vkit.JoinNonEmpty(vkit.Dot, vkit.ArtistNames(a.Artists), a.Year(), sub)
	} else {
		sub = vkit.JoinNonEmpty(vkit.Dot, a.Year(), sub, songs(a.TotalTracks))
	}
	return Item{Kind: KindAlbum, ID: a.ID, URI: a.URI, Title: a.Name, Subtitle: sub,
		Meta: a.Year(), ImageURL: spotify.PickImage(a.Images, 64), Album: &al}
}

// FromArtist builds an artist item.
func FromArtist(a spotify.Artist) Item {
	ar := a
	var fol string
	if a.Followers.Total > 0 {
		fol = vkit.Compact(a.Followers.Total) + " followers"
	}
	genres := a.Genres
	if len(genres) > 3 {
		genres = genres[:3]
	}
	sub := vkit.JoinNonEmpty(vkit.Dot, "Artist", fol, strings.Join(genres, ", "))
	return Item{Kind: KindArtist, ID: a.ID, URI: a.URI, Title: a.Name, Subtitle: sub,
		ImageURL: spotify.PickImage(a.Images, 64), Artist: &ar}
}

// FromPlaylist builds a playlist item. meID marks playlists owned by the
// user ("by you").
func FromPlaylist(p spotify.Playlist, meID string) Item {
	pl := p
	owner := p.Owner.Name()
	if meID != "" && p.Owner.ID == meID {
		owner = "you"
	}
	var count string
	if p.TrackCount > 0 || p.SnapshotID != "" {
		count = songs(p.TrackCount)
	}
	sub := vkit.JoinNonEmpty(vkit.Dot, "Playlist", by(owner), count)
	var badges []string
	if p.Collaborative {
		badges = append(badges, "Collaborative")
	} else if p.Public {
		badges = append(badges, "Public")
	}
	return Item{Kind: KindPlaylist, ID: p.ID, URI: p.URI, Title: p.Name, Subtitle: sub,
		Badges: badges, ImageURL: spotify.PickImage(p.Images, 64), Playlist: &pl}
}

func by(o string) string {
	if o == "" {
		return ""
	}
	return "by " + o
}

func songs(n int) string {
	if n <= 0 {
		return ""
	}
	return vkit.Plural(n, "song", "songs")
}

// Page is one page returned by a Loader.
type Page struct {
	Items []Item
	// Next is the cursor for cursor-paged lists ("" when none).
	Next string
	// More reports whether another page exists.
	More bool
	// Total is the known total (0 if unknown).
	Total int
	// NextOffset is the offset of the next page for offset-paged lists
	// (Offset+Limit); 0 means offset+len(Items).
	NextOffset int
}

// PageFrom converts an offset page.
func PageFrom[T any](p spotify.Page[T], conv func(T) Item) Page {
	out := Page{More: p.HasNext, Total: p.Total}
	for _, it := range p.Items {
		out.Items = append(out.Items, conv(it))
	}
	if p.Limit > 0 {
		out.NextOffset = p.Offset + p.Limit
	}
	return out
}

// Loader fetches the next page: cursor is the previous page's Next
// ("" first), offset the previous page's NextOffset (0 first).
type Loader func(ctx context.Context, cursor string, offset, limit int) (Page, error)

// LoadedMsg is a page for the list with the matching ID.
type LoadedMsg struct {
	ID, Gen int
	Offset  int
	Page    Page
	Err     error
}

// Options configure the list.
type Options struct {
	EmptyText string
	Op        string
	PageSize  int
	// Compact disables thumbnails.
	Compact bool
}

const (
	thumbW, thumbH = 6, 3
)

// Model is the collection list.
type Model struct {
	c    *common.Common
	id   int
	gen  int
	opts Options

	items   []Item
	loader  Loader
	next    string
	nextOff int
	more    bool
	total   int
	loading bool
	loaded  bool
	err     error

	view    []int // indices into items (filtered)
	matches map[int][]int
	cursor  int
	offset  int // in items (not lines)

	width, height int
	focused       bool

	input     textinput.Model
	filtering bool
	query     string

	frame     int
	art       map[string]string
	requested map[string]bool
	lastClick time.Time
	lastIdx   int
}

// New creates an empty list.
func New(c *common.Common, opts Options) *Model {
	if opts.PageSize <= 0 {
		opts.PageSize = 50
	}
	return &Model{c: c, id: vkit.NextID(), opts: opts, focused: true,
		art: map[string]string{}, requested: map[string]bool{},
		input: vkit.NewInput(vkit.St(c), "/ ", "filter…")}
}

// SetLoader sets the paging loader.
func (m *Model) SetLoader(l Loader) { m.loader = l }

// Load (re)loads from the first page.
func (m *Model) Load() tea.Cmd {
	if m.loader == nil {
		return nil
	}
	m.gen++
	m.loading, m.err, m.next = true, nil, ""
	return m.fetch("", 0)
}

func (m *Model) fetch(cursor string, offset int) tea.Cmd {
	l, id, gen, size := m.loader, m.id, m.gen, m.opts.PageSize
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		pg, err := l(ctx, cursor, offset, size)
		return LoadedMsg{ID: id, Gen: gen, Offset: offset, Page: pg, Err: err}
	}
}

// SetItems replaces the items.
func (m *Model) SetItems(items []Item, more bool, total int) {
	m.items = append([]Item(nil), items...)
	m.more, m.total = more, total
	m.nextOff = len(items)
	m.loading, m.loaded, m.err = false, true, nil
	m.rebuild()
}

// SetLoading / SetError for pages that load the first page themselves.
func (m *Model) SetLoading()        { m.loading, m.err = true, nil }
func (m *Model) SetError(err error) { m.loading, m.err = false, err }

// Items returns the loaded items.
func (m *Model) Items() []Item { return m.items }

// Total returns the known total.
func (m *Model) Total() int { return max(m.total, len(m.items)) }

// Loaded reports whether the first page arrived.
func (m *Model) Loaded() bool { return m.loaded }

// Selected returns the selected item.
func (m *Model) Selected() (Item, bool) {
	if m.cursor < 0 || m.cursor >= len(m.view) {
		return Item{}, false
	}
	return m.items[m.view[m.cursor]], true
}

// AtTop reports whether the cursor is on the first row.
func (m *Model) AtTop() bool { return m.cursor == 0 }

// SetSize sets the outer size.
func (m *Model) SetSize(w, h int) {
	m.width, m.height = max(w, 0), max(h, 0)
	m.input.Width = max(m.width-16, 1)
	m.clamp()
}

func (m *Model) Focus()          { m.focused = true }
func (m *Model) Blur()           { m.focused = false; m.stopFilter(false) }
func (m *Model) Capturing() bool { return m.filtering }
func (m *Model) Filtered() bool  { return m.query != "" }

// SetFilter applies a filter query.
func (m *Model) SetFilter(q string) { m.input.SetValue(q); m.applyFilter(q) }

func (m *Model) thumbs() bool {
	return m.c != nil && m.c.CoverArt && !m.opts.Compact && m.width >= 40 && m.height >= 3*thumbH+2
}

func (m *Model) rowH() int {
	if m.thumbs() {
		return thumbH + 1
	}
	return 1
}

func (m *Model) topLines() int {
	if m.filtering || m.query != "" {
		return 1
	}
	return 0
}

// TopLines is the number of lines above the first row.
func (m *Model) TopLines() int { return m.topLines() }

func (m *Model) visibleItems() int {
	return max((m.height-m.topLines()+1)/m.rowH(), 1)
}

func (m *Model) clamp() {
	if m.cursor >= len(m.view) {
		m.cursor = len(m.view) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleItems(), len(m.view))
}

func (m *Model) rebuild() {
	m.view = m.view[:0]
	if m.query != "" {
		hay := make([]string, len(m.items))
		for i, it := range m.items {
			hay[i] = it.Title + "  " + it.Subtitle
		}
		m.matches = map[int][]int{}
		for _, r := range fuzzy.Find(m.query, hay) {
			m.view = append(m.view, r.Index)
			m.matches[r.Index] = r.MatchedIndexes
		}
	} else {
		m.matches = nil
		for i := range m.items {
			m.view = append(m.view, i)
		}
	}
	m.clamp()
}

func (m *Model) applyFilter(q string) {
	q = strings.TrimSpace(q)
	if q == m.query {
		return
	}
	m.query = q
	m.cursor, m.offset = 0, 0
	m.rebuild()
}

func (m *Model) stopFilter(clear bool) {
	m.filtering = false
	m.input.Blur()
	if clear {
		m.input.SetValue("")
		m.applyFilter("")
	}
}

// Update handles messages.
func (m *Model) Update(message tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	switch v := message.(type) {
	case LoadedMsg:
		if v.ID != m.id || v.Gen != m.gen {
			return nil
		}
		m.loading = false
		if v.Err != nil {
			if !errors.Is(v.Err, context.Canceled) {
				if !m.loaded {
					m.err = v.Err
				}
				op := m.opts.Op
				if op == "" {
					op = "load list"
				}
				cmds = append(cmds, msg.Cmd(msg.ErrMsg{Op: op, Err: v.Err}))
			}
			break
		}
		if v.Offset == 0 {
			m.items = nil
		} else if v.Offset != m.nextOff {
			break
		}
		pg := v.Page
		m.items = append(m.items, pg.Items...)
		m.next, m.more, m.total = pg.Next, pg.More, pg.Total
		if pg.NextOffset > 0 {
			m.nextOff = pg.NextOffset
		} else {
			m.nextOff = v.Offset + len(pg.Items)
		}
		m.loaded, m.err = true, nil
		var sel string
		if it, ok := m.Selected(); ok {
			sel = it.URI
		}
		m.rebuild()
		if sel != "" {
			for i, ix := range m.view {
				if m.items[ix].URI == sel {
					m.cursor = i
				}
			}
			m.clamp()
		}
		cmds = append(cmds, m.maybeLoadMore())
	case coverart.LoadedMsg:
		if v.Err == nil && v.Art != "" {
			m.art[artKey(v.URL, v.Width, v.Height)] = v.Art
		}
	case msg.TickMsg:
		m.frame++
	case tea.KeyMsg:
		cmds = append(cmds, m.handleKey(v))
	case tea.MouseMsg:
		cmds = append(cmds, m.handleMouse(v))
	}
	cmds = append(cmds, m.fetchArt())
	return tea.Batch(cmds...)
}

func artKey(url string, w, h int) string { return url + "@" + strconv.Itoa(w) + "x" + strconv.Itoa(h) }

func (m *Model) fetchArt() tea.Cmd {
	if !m.thumbs() || m.c.Library == nil {
		return nil
	}
	var cmds []tea.Cmd
	end := min(m.offset+m.visibleItems()+2, len(m.view))
	for i := m.offset; i < end; i++ {
		u := m.items[m.view[i]].ImageURL
		k := artKey(u, thumbW, thumbH)
		if u == "" || m.requested[k] {
			continue
		}
		m.requested[k] = true
		if _, ok := coverart.Cached(u, thumbW, thumbH); ok {
			continue
		}
		cmds = append(cmds, coverart.Fetch(m.c.Library, u, thumbW, thumbH))
	}
	return tea.Batch(cmds...)
}

func (m *Model) maybeLoadMore() tea.Cmd {
	if m.loader == nil || !m.more || m.loading || m.query != "" {
		return nil
	}
	if m.cursor >= len(m.view)-max(m.visibleItems(), 8) {
		m.loading = true
		return m.fetch(m.next, m.nextOff)
	}
	return nil
}

func (m *Model) handleKey(k tea.KeyMsg) tea.Cmd {
	km := vkit.Km(m.c)
	if m.filtering {
		switch k.Type {
		case tea.KeyEsc:
			m.stopFilter(true)
			return nil
		case tea.KeyEnter:
			m.stopFilter(false)
			return nil
		case tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown:
			m.cursor, _ = vkit.Move(km, k, m.cursor, len(m.view), m.visibleItems())
			m.clamp()
			return nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		m.applyFilter(m.input.Value())
		return cmd
	}
	if c, ok := vkit.Move(km, k, m.cursor, len(m.view), m.visibleItems()); ok {
		m.cursor = c
		m.clamp()
		return m.maybeLoadMore()
	}
	switch {
	case key.Matches(k, km.Filter):
		m.filtering = true
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		return m.input.Focus()
	case key.Matches(k, km.Back) && m.query != "":
		m.stopFilter(true)
		return nil
	case key.Matches(k, km.Back):
		return msg.Cmd(msg.BackMsg{})
	}
	it, ok := m.Selected()
	if !ok {
		return nil
	}
	return ItemAction(km, k, it)
}

// ItemAction handles Enter / PlayContext / CopyLink / GoArtist for it.
func ItemAction(km keys.KeyMap, k tea.KeyMsg, it Item) tea.Cmd {
	switch {
	case key.Matches(k, km.Enter):
		return msg.Cmd(msg.NavigateMsg{Route: it.Route()})
	case key.Matches(k, km.PlayContext):
		if it.URI == "" {
			return nil
		}
		return msg.Cmd(msg.PlayURIMsg{URI: it.URI, Name: it.Title})
	case key.Matches(k, km.CopyLink):
		if it.URI == "" {
			return nil
		}
		return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(it.URI)})
	case key.Matches(k, km.GoArtist):
		if it.Kind == KindArtist {
			return msg.Cmd(msg.NavigateMsg{Route: it.Route()})
		}
		if it.Album != nil && len(it.Album.Artists) > 0 && it.Album.Artists[0].ID != "" {
			a := it.Album.Artists[0]
			return msg.Cmd(msg.NavigateMsg{Route: msg.Route{Page: msg.PageArtist, ID: a.ID, Name: a.Name}})
		}
	case key.Matches(k, km.GoAlbum):
		if it.Kind == KindAlbum {
			return msg.Cmd(msg.NavigateMsg{Route: it.Route()})
		}
	}
	return nil
}

func (m *Model) handleMouse(e tea.MouseMsg) tea.Cmd {
	if e.Action != tea.MouseActionPress {
		return nil
	}
	switch e.Button {
	case tea.MouseButtonWheelUp:
		m.offset = max(m.offset-1, 0)
		if m.cursor >= m.offset+m.visibleItems() {
			m.cursor = m.offset + m.visibleItems() - 1
		}
		if m.cursor < m.offset {
			m.cursor = m.offset
		}
	case tea.MouseButtonWheelDown:
		m.offset = max(min(m.offset+1, len(m.view)-m.visibleItems()), 0)
		if m.cursor < m.offset {
			m.cursor = m.offset
		}
		m.clamp()
		return m.maybeLoadMore()
	case tea.MouseButtonLeft:
		y := e.Y - m.topLines()
		if y < 0 || e.X < 0 || e.X >= m.width {
			return nil
		}
		i := m.offset + y/m.rowH()
		if i >= len(m.view) {
			return nil
		}
		now := time.Now()
		double := i == m.lastIdx && now.Sub(m.lastClick) < 450*time.Millisecond
		m.cursor = i
		m.lastClick, m.lastIdx = now, i
		if double {
			m.lastClick = time.Time{}
			return msg.Cmd(msg.NavigateMsg{Route: m.items[m.view[i]].Route()})
		}
	}
	return nil
}

// View renders exactly width x height.
func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 || h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(m.c), vkit.Ic(m.c), vkit.Km(m.c)
	var lines []string
	if m.topLines() > 0 {
		lines = append(lines, m.filterView(w))
	}
	body := h - len(lines)
	op := m.opts.Op
	if op == "" {
		op = "load list"
	}
	switch {
	case !m.loaded && m.err != nil:
		return vkit.FitLines(append(lines, vkit.Lines(vkit.ErrorState(st, ic, km, op, m.err, w, body))...), w, h)
	case !m.loaded && (m.loading || m.loader != nil):
		return vkit.FitLines(append(lines, vkit.Lines(vkit.Loading(st, m.frame, "", w, body))...), w, h)
	case len(m.items) == 0:
		t := m.opts.EmptyText
		if t == "" {
			t = "Nothing here yet"
		}
		return vkit.FitLines(append(lines, vkit.Lines(vkit.State(st, ic.Library, t, "", w, body))...), w, h)
	case len(m.view) == 0:
		return vkit.FitLines(append(lines, vkit.Lines(vkit.State(st, ic.Search, "No matches for “"+m.query+"”", "esc clears the filter", w, body))...), w, h)
	}
	vis := m.visibleItems()
	var rowsOut []string
	for i := m.offset; i < len(m.view) && i < m.offset+vis; i++ {
		rowsOut = append(rowsOut, m.itemView(i, w-1)...)
	}
	if m.loading && len(rowsOut) < body {
		rowsOut = append(rowsOut, "  "+vkit.AccentStyle(st).Render(vkit.Spinner(m.frame))+" "+vkit.MutedStyle(st).Render("Loading more…"))
	}
	bar := vkit.Scrollbar(st, len(m.view), vis, m.offset, body, m.focused)
	for i := 0; i < body; i++ {
		l := ""
		if i < len(rowsOut) {
			l = rowsOut[i]
		}
		lines = append(lines, vkit.PadRight(l, w-1)+bar[i])
	}
	return vkit.FitLines(lines, w, h)
}

func (m *Model) filterView(w int) string {
	st := vkit.St(m.c)
	count := vkit.MutedStyle(st).Render(strconv.Itoa(len(m.view)) + "/" + strconv.Itoa(len(m.items)))
	var left string
	if m.filtering {
		left = m.input.View()
	} else {
		left = vkit.AccentStyle(st).Render("/ ") + vkit.TextStyle(st).Render(m.query) + vkit.MutedStyle(st).Render("  (esc to clear)")
	}
	return vkit.PadRight(vkit.PadRight(left, w-vkit.Width(count)-2)+" "+count, w)
}

// Glyph returns the icon for an item kind.
func Glyph(c *common.Common, kind string) string {
	ic := vkit.Ic(c)
	switch kind {
	case KindArtist:
		return ic.Artist
	case KindPlaylist:
		return ic.Playlist
	}
	return ic.Album
}

// Thumb returns the rendered cover for url at w x h cells: cached art,
// art from a LoadedMsg stored in cache, or a placeholder; always exactly
// w x h.
func Thumb(url string, w, h int, glyph string, local map[string]string) string {
	if url != "" {
		if a, ok := local[artKey(url, w, h)]; ok && a != "" {
			return vkit.Fit(a, w, h)
		}
		if a, ok := coverart.Cached(url, w, h); ok && a != "" {
			return vkit.Fit(a, w, h)
		}
	}
	p := coverart.Placeholder(w, h, glyph)
	if p == "" {
		lines := make([]string, h)
		for i := range lines {
			lines[i] = strings.Repeat("░", w)
		}
		if h > 0 && w > 0 {
			mid := h / 2
			lines[mid] = vkit.Center(glyph, w)
		}
		return vkit.FitLines(lines, w, h)
	}
	return vkit.Fit(p, w, h)
}

// ArtKey exposes the cache key used by Thumb's local map.
func ArtKey(url string, w, h int) string { return artKey(url, w, h) }

func (m *Model) itemView(i, w int) []string {
	st := vkit.St(m.c)
	pal := st.Palette
	idx := m.view[i]
	it := m.items[idx]
	selected := i == m.cursor

	var rs lipgloss.Style
	if selected && m.focused {
		rs = vkit.ColorsOnly(st.RowSelected)
	} else {
		rs = vkit.ColorsOnly(st.Row)
	}
	playing := m.c != nil && it.URI != "" && it.URI == m.c.PlayingContextURI()
	if playing && !(selected && m.focused) {
		rs = vkit.ColorsOnly(st.RowPlaying)
	}
	bg := rs.GetBackground()
	base := vkit.On(lipgloss.NewStyle(), bg)
	fg := func(c lipgloss.Color) lipgloss.Style {
		if vkit.HasColor(c) {
			return base.Foreground(c)
		}
		return base
	}
	titleFg := pal.Text
	if playing {
		titleFg = pal.Accent
	}
	ts := fg(titleFg)
	if selected && m.focused {
		ts = ts.Bold(true)
	}
	ss, ms := fg(pal.Subtext), fg(pal.Muted)
	hl := fg(pal.Accent).Bold(true).Underline(true)
	var mt [][]int
	if m.matches != nil {
		mt = vkit.SplitMatches(m.matches[idx], []string{it.Title, it.Subtitle}, "  ")
	} else {
		mt = make([][]int, 2)
	}
	marker := base.Render(" ")
	if selected {
		mc := pal.Muted
		if m.focused {
			mc = pal.Accent
		}
		marker = fg(mc).Render("▌")
	}
	title := vkit.Highlight(it.Title, mt[0], ts, hl)
	if playing {
		title = fg(pal.Accent).Render(vkit.Ic(m.c).Play+" ") + title
	}
	sub := vkit.Highlight(it.Subtitle, mt[1], ss, hl)
	var badges string
	for _, b := range it.Badges {
		badges += base.Render(" ") + ms.Render("["+b+"]")
	}
	pad := func(s string, n int) string {
		s = vkit.Trunc(s, n)
		if d := n - vkit.Width(s); d > 0 {
			s += base.Render(strings.Repeat(" ", d))
		}
		return s
	}
	if !m.thumbs() {
		glyph := ms.Render(Glyph(m.c, it.Kind))
		meta := ""
		if it.Meta != "" && w > 50 {
			meta = ms.Render(it.Meta)
		}
		left := marker + glyph + base.Render(" ")
		avail := w - vkit.Width(left) - vkit.Width(meta) - 2
		tw := max(avail*50/100, min(avail, 16))
		body := pad(title+badges, tw) + base.Render("  ") + pad(sub, max(avail-tw-2, 0))
		return []string{pad(left+body+base.Render("  ")+meta, w)}
	}
	art := strings.Split(Thumb(it.ImageURL, thumbW, thumbH, Glyph(m.c, it.Kind), m.art), "\n")
	tx := w - 1 - thumbW - 2
	textLines := []string{
		pad(title+badges, tx),
		pad(sub, tx),
		pad("", tx),
	}
	if it.Meta != "" && it.Kind != KindAlbum {
		textLines[2] = pad(ms.Render(it.Meta), tx)
	}
	out := make([]string, 0, thumbH+1)
	for l := 0; l < thumbH; l++ {
		mk := marker
		if !selected {
			mk = base.Render(" ")
		}
		out = append(out, pad(mk+art[l]+base.Render("  ")+textLines[l], w))
	}
	return append(out, "")
}
