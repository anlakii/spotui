// Package tracklist is a reusable, table-like list of tracks: responsive
// columns, playing indicator, liked hearts, fuzzy filter, infinite scroll,
// mouse support and the standard track actions (play, queue, like, add to
// playlist, go to album/artist, copy link).
package tracklist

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

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// DefaultPageSize is the page size used for infinite scroll.
const DefaultPageSize = 50

// Loader fetches one page of tracks.
type Loader func(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error)

// Section inserts a heading row before the item at index Start.
type Section struct {
	Title string
	Start int
}

// Options configure the columns and behaviour.
type Options struct {
	// ContextURI is sent with PlayTrackMsg ("" for none).
	ContextURI string
	// ContextName is used for PlayURIMsg on keys.PlayContext.
	ContextName string
	// HideAlbum hides the album column (album pages).
	HideAlbum bool
	// ShowAdded shows the "Added" column (Track.AddedAt).
	ShowAdded bool
	// ShowPlayed shows a "Played" column (Track.PlayedAt, "x ago").
	ShowPlayed bool
	// TrackNumbers numbers rows by Track.TrackNumber.
	TrackNumbers bool
	// DiscSeparators inserts "Disc N" rows when the tracks span discs.
	DiscSeparators bool
	// NoHeader hides the column header row.
	NoHeader bool
	// EmptyText is shown when the list loaded empty.
	EmptyText string
	// Op names the load operation for errors ("load liked songs").
	Op string
	// PageSize for Loader (default DefaultPageSize).
	PageSize int
}

// LoadedMsg carries one page for the list with the matching ID.
type LoadedMsg struct {
	ID     int
	Gen    int
	Offset int
	Page   spotify.Page[spotify.Track]
	Err    error
}

type row struct {
	track int // index in items, -1 for section heading
	title string
}

// Model is the track list. Use it through a pointer.
type Model struct {
	c    *common.Common
	id   int
	gen  int
	opts Options

	items    []spotify.Track
	sections []Section
	loader   Loader
	total    int
	hasNext  bool
	nextOff  int
	loading  bool
	loaded   bool
	err      error

	rows   []row
	cursor int
	offset int

	width, height int
	focused       bool

	input     textinput.Model
	filtering bool
	query     string
	matches   map[int][]int

	frame        int
	likedReq     map[string]bool
	lastClick    time.Time
	lastClickRow int
}

// New creates an empty list.
func New(c *common.Common, opts Options) *Model {
	if opts.PageSize <= 0 {
		opts.PageSize = DefaultPageSize
	}
	m := &Model{
		c:        c,
		id:       vkit.NextID(),
		opts:     opts,
		focused:  true,
		likedReq: map[string]bool{},
		input:    vkit.NewInput(vkit.St(c), "/ ", "filter…"),
	}
	return m
}

// SetLoader sets the paging loader (nil for static lists).
func (m *Model) SetLoader(l Loader) { m.loader = l }

// Load (re)loads the first page through the loader.
func (m *Model) Load() tea.Cmd {
	if m.loader == nil {
		return nil
	}
	m.gen++
	m.loading = true
	m.err = nil
	return m.fetch(0)
}

func (m *Model) fetch(offset int) tea.Cmd {
	l, id, gen, size := m.loader, m.id, m.gen, m.opts.PageSize
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p, err := l(ctx, offset, size)
		return LoadedMsg{ID: id, Gen: gen, Offset: offset, Page: p, Err: err}
	}
}

// SetLoading marks the list as loading (pages that load the first page
// themselves).
func (m *Model) SetLoading() {
	m.loading = true
	m.err = nil
}

// SetError shows err in place of the list.
func (m *Model) SetError(err error) {
	m.loading = false
	m.err = err
}

// SetTracks replaces the items. hasNext enables infinite scroll through
// the loader; total is the known total (0 = len(items)).
func (m *Model) SetTracks(items []spotify.Track, hasNext bool, total int) {
	sel, ok := m.Selected()
	m.items = append([]spotify.Track(nil), items...)
	m.hasNext = hasNext
	m.nextOff = len(items)
	m.total = total
	m.loading = false
	m.loaded = true
	m.err = nil
	m.rebuild()
	if ok {
		m.selectURI(sel.URI)
	}
}

// AppendTracks appends a page.
func (m *Model) AppendTracks(items []spotify.Track, hasNext bool, total int) {
	m.items = append(m.items, items...)
	m.nextOff += len(items)
	m.hasNext = hasNext
	if total > 0 {
		m.total = total
	}
	m.loading = false
	m.loaded = true
	sel, ok := m.Selected()
	m.rebuild()
	if ok {
		m.selectURI(sel.URI)
	}
}

// SetNextOffset sets the offset of the next page (pages advance by
// Offset+Limit, which may exceed the number of items returned).
func (m *Model) SetNextOffset(n int) { m.nextOff = n }

// nextOffset computes the offset after page p.
func nextOffset(p spotify.Page[spotify.Track], requested int) int {
	if p.Limit > 0 {
		return p.Offset + p.Limit
	}
	if len(p.Items) > 0 {
		return p.Offset + len(p.Items)
	}
	return p.Offset + requested
}

// SetSections sets heading rows (Start is an item index).
func (m *Model) SetSections(s []Section) {
	m.sections = s
	sel, ok := m.Selected()
	m.rebuild()
	if ok {
		m.selectURI(sel.URI)
	}
}

// SetContext changes the context sent with PlayTrackMsg.
func (m *Model) SetContext(uri, name string) {
	m.opts.ContextURI, m.opts.ContextName = uri, name
}

// RemoveIDs drops tracks with the given IDs (e.g. unliked in Liked Songs).
func (m *Model) RemoveIDs(ids []string) {
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	out := m.items[:0]
	removed := 0
	for _, t := range m.items {
		if drop[t.ID] {
			removed++
			continue
		}
		out = append(out, t)
	}
	if removed == 0 {
		return
	}
	m.items = out
	if m.total > 0 {
		m.total = max(m.total-removed, len(m.items))
	}
	m.rebuild()
}

// Tracks returns the loaded tracks.
func (m *Model) Tracks() []spotify.Track { return m.items }

// URIs returns the loaded track URIs in order.
func (m *Model) URIs() []string {
	out := make([]string, 0, len(m.items))
	for _, t := range m.items {
		if t.URI != "" {
			out = append(out, t.URI)
		}
	}
	return out
}

// Total returns the known total number of tracks.
func (m *Model) Total() int { return max(m.total, len(m.items)) }

// Loading reports whether a page is being fetched.
func (m *Model) Loading() bool { return m.loading }

// Loaded reports whether the first page arrived.
func (m *Model) Loaded() bool { return m.loaded }

// Err returns the last load error.
func (m *Model) Err() error { return m.err }

// TotalDuration sums loaded track durations.
func (m *Model) TotalDuration() time.Duration {
	var d time.Duration
	for _, t := range m.items {
		d += t.Duration()
	}
	return d
}

// HasMore reports whether more pages exist.
func (m *Model) HasMore() bool { return m.hasNext }

// Selected returns the selected track.
func (m *Model) Selected() (spotify.Track, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return spotify.Track{}, false
	}
	i := m.rows[m.cursor].track
	if i < 0 || i >= len(m.items) {
		return spotify.Track{}, false
	}
	return m.items[i], true
}

// Cursor returns the selected row index.
func (m *Model) Cursor() int { return m.cursor }

// AtTop reports whether no selectable row is above the cursor.
func (m *Model) AtTop() bool {
	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].track >= 0 {
			return false
		}
	}
	return true
}

// Select moves the cursor to the first row showing item index i.
func (m *Model) Select(i int) {
	for r, rw := range m.rows {
		if rw.track == i {
			m.cursor = r
			m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleRows(), len(m.rows))
			return
		}
	}
}

func (m *Model) selectURI(uri string) {
	if uri == "" {
		return
	}
	for r, rw := range m.rows {
		if rw.track >= 0 && m.items[rw.track].URI == uri {
			m.cursor = r
			m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleRows(), len(m.rows))
			return
		}
	}
}

// SetSize sets the outer size.
func (m *Model) SetSize(w, h int) {
	m.width, m.height = max(w, 0), max(h, 0)
	m.input.Width = max(m.width-vkit.Width(m.input.Prompt)-14, 1)
	m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleRows(), len(m.rows))
}

// Focus / Blur toggle the selection highlight.
func (m *Model) Focus()        { m.focused = true }
func (m *Model) Blur()         { m.focused = false; m.stopFilter(false) }
func (m *Model) Focused() bool { return m.focused }

// Capturing reports whether the filter input has focus.
func (m *Model) Capturing() bool { return m.filtering }

// Filtered reports whether a filter query is applied.
func (m *Model) Filtered() bool { return m.query != "" }

// Query returns the filter query.
func (m *Model) Query() string { return m.query }

// SetFilter applies a filter query (tests / programmatic).
func (m *Model) SetFilter(q string) {
	m.input.SetValue(q)
	m.applyFilter(q)
}

// ClearFilter removes the filter.
func (m *Model) ClearFilter() { m.stopFilter(true) }

// rows ----------------------------------------------------------------------

func (m *Model) rebuild() {
	m.rows = m.rows[:0]
	if m.query != "" {
		hay := make([]string, len(m.items))
		for i, t := range m.items {
			hay[i] = haystack(t)
		}
		res := fuzzy.Find(m.query, hay)
		m.matches = make(map[int][]int, len(res))
		for _, r := range res {
			m.matches[r.Index] = r.MatchedIndexes
			m.rows = append(m.rows, row{track: r.Index})
		}
	} else {
		m.matches = nil
		secs := m.allSections()
		si := 0
		for i := range m.items {
			for si < len(secs) && secs[si].Start <= i {
				if secs[si].Start == i {
					m.rows = append(m.rows, row{track: -1, title: secs[si].Title})
				}
				si++
			}
			m.rows = append(m.rows, row{track: i})
		}
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.cursor = m.normalize(m.cursor, 1)
	m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleRows(), len(m.rows))
}

func (m *Model) allSections() []Section {
	secs := m.sections
	if m.opts.DiscSeparators && len(secs) == 0 {
		multi := false
		for _, t := range m.items {
			if t.DiscNumber > 1 {
				multi = true
				break
			}
		}
		if multi {
			last := -1
			for i, t := range m.items {
				if t.DiscNumber != last {
					secs = append(secs, Section{Title: "Disc " + strconv.Itoa(max(t.DiscNumber, 1)), Start: i})
					last = t.DiscNumber
				}
			}
		}
	}
	return secs
}

func haystack(t spotify.Track) string {
	return t.Name + "  " + t.ArtistNames() + "  " + t.Album.Name
}

// normalize moves r off heading rows in direction dir.
func (m *Model) normalize(r, dir int) int {
	if len(m.rows) == 0 {
		return 0
	}
	if r < 0 {
		r = 0
	}
	if r >= len(m.rows) {
		r = len(m.rows) - 1
	}
	for i := r; i >= 0 && i < len(m.rows); i += dir {
		if m.rows[i].track >= 0 {
			return i
		}
	}
	for i := r; i >= 0 && i < len(m.rows); i -= dir {
		if m.rows[i].track >= 0 {
			return i
		}
	}
	return r
}

// layout ----------------------------------------------------------------------

func (m *Model) filterLines() int {
	if m.filtering || m.query != "" {
		return 1
	}
	return 0
}

func (m *Model) headerLines() int {
	if m.opts.NoHeader || m.height < 6 {
		return 0
	}
	return 2
}

// TopLines returns the number of lines above the first row (filter input
// and column header); useful for mouse hit testing.
func (m *Model) TopLines() int { return m.filterLines() + m.headerLines() }

func (m *Model) visibleRows() int { return max(m.height-m.TopLines(), 1) }

// Update handles messages; it returns commands for actions.
func (m *Model) Update(message tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	switch v := message.(type) {
	case LoadedMsg:
		if v.ID != m.id || v.Gen != m.gen {
			return nil
		}
		if v.Err != nil {
			m.loading = false
			if !errors.Is(v.Err, context.Canceled) {
				if !m.loaded {
					m.err = v.Err
				}
				op := m.opts.Op
				if op == "" {
					op = "load tracks"
				}
				cmds = append(cmds, msg.Cmd(msg.ErrMsg{Op: op, Err: v.Err}))
			}
			break
		}
		pg := v.Page
		if pg.Offset == 0 && v.Offset != 0 {
			pg.Offset = v.Offset
		}
		if v.Offset == 0 {
			m.SetTracks(pg.Items, pg.HasNext, pg.Total)
			m.nextOff = nextOffset(pg, m.opts.PageSize)
		} else if v.Offset == m.nextOff {
			m.AppendTracks(pg.Items, pg.HasNext, pg.Total)
			m.nextOff = nextOffset(pg, m.opts.PageSize)
		} else {
			m.loading = false
		}
		cmds = append(cmds, m.maybeLoadMore())
	case msg.TickMsg:
		m.frame++
	case tea.KeyMsg:
		cmds = append(cmds, m.handleKey(v))
	case tea.MouseMsg:
		cmds = append(cmds, m.handleMouse(v))
	}
	cmds = append(cmds, m.fetchLiked())
	return tea.Batch(cmds...)
}

func (m *Model) maybeLoadMore() tea.Cmd {
	if m.loader == nil || !m.hasNext || m.loading || m.query != "" {
		return nil
	}
	sel := 0
	if m.cursor < len(m.rows) {
		sel = m.rows[m.cursor].track
	}
	if sel >= len(m.items)-max(m.visibleRows(), 10) {
		m.loading = true
		return m.fetch(m.nextOff)
	}
	return nil
}

func (m *Model) fetchLiked() tea.Cmd {
	if m.c == nil || m.c.Liked == nil || m.c.Library == nil {
		return nil
	}
	var ids []string
	end := min(m.offset+m.visibleRows()+10, len(m.rows))
	for r := m.offset; r < end; r++ {
		if i := m.rows[r].track; i >= 0 {
			t := m.items[i]
			if t.ID != "" && !t.IsLocal && !m.likedReq[t.ID] && (t.Type == "" || t.Type == "track") {
				m.likedReq[t.ID] = true
				ids = append(ids, t.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return m.c.FetchLiked(ids)
}

func (m *Model) stopFilter(clear bool) {
	m.filtering = false
	m.input.Blur()
	if clear {
		m.input.SetValue("")
		if m.query != "" {
			m.applyFilter("")
		}
	}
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

func (m *Model) handleKey(k tea.KeyMsg) tea.Cmd {
	km := vkit.Km(m.c)
	if m.filtering {
		switch k.Type {
		case tea.KeyEsc:
			m.stopFilter(true)
			return nil
		case tea.KeyEnter:
			m.stopFilter(false)
			if m.query == "" {
				m.input.SetValue("")
			}
			return nil
		case tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown:
			m.move(k)
			return nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		m.applyFilter(m.input.Value())
		return cmd
	}
	if _, ok := vkit.Move(km, k, 0, 1, 1); ok {
		m.move(k)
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
	case key.Matches(k, km.Enter), key.Matches(k, km.PlaySelected):
		return m.playSelected()
	case key.Matches(k, km.PlayContext):
		return m.PlayAll()
	}
	t, ok := m.Selected()
	if !ok {
		return nil
	}
	return TrackAction(m.c, km, k, t)
}

// TrackAction handles the per-track action keys (queue, like, add to
// playlist, go to album/artist, copy link) for t.
func TrackAction(c *common.Common, km keys.KeyMap, k tea.KeyMsg, t spotify.Track) tea.Cmd {
	switch {
	case key.Matches(k, km.Queue):
		return msg.Cmd(msg.QueueTrackMsg{Tracks: []spotify.Track{t}})
	case key.Matches(k, km.Like):
		if t.ID == "" || t.IsLocal {
			return nil
		}
		return msg.Cmd(msg.ToggleLikeMsg{Track: t})
	case key.Matches(k, km.AddToPlaylist):
		return msg.Cmd(msg.AddToPlaylistMsg{Tracks: []spotify.Track{t}})
	case key.Matches(k, km.Radio):
		if t.ID == "" || t.IsLocal {
			return nil
		}
		seed := t
		return msg.Cmd(msg.NavigateMsg{Route: msg.Route{Page: msg.PageRadio, ID: t.ID, Name: t.Name + " Radio", Seed: &seed}})
	case key.Matches(k, km.GoAlbum):
		if t.Album.ID == "" {
			return nil
		}
		return msg.Cmd(msg.NavigateMsg{Route: msg.Route{Page: msg.PageAlbum, ID: t.Album.ID, Name: t.Album.Name}})
	case key.Matches(k, km.GoArtist):
		if len(t.Artists) == 0 || t.Artists[0].ID == "" {
			return nil
		}
		a := t.Artists[0]
		return msg.Cmd(msg.NavigateMsg{Route: msg.Route{Page: msg.PageArtist, ID: a.ID, Name: a.Name}})
	case key.Matches(k, km.CopyLink):
		switch {
		case t.URI != "" && !t.IsLocal:
			return msg.Cmd(msg.CopyMsg{Text: vkit.SpotifyURL(t.URI)})
		case t.ID != "":
			return msg.Cmd(msg.CopyMsg{Text: "https://open.spotify.com/track/" + t.ID})
		}
		return nil
	}
	return nil
}

func (m *Model) move(k tea.KeyMsg) {
	if len(m.rows) == 0 {
		return
	}
	km := vkit.Km(m.c)
	prev := m.cursor
	cur, _ := vkit.Move(km, k, m.cursor, len(m.rows), m.visibleRows())
	dir := 1
	if cur < prev {
		dir = -1
	}
	m.cursor = m.normalize(cur, dir)
	m.offset = vkit.ClampOffset(m.cursor, m.offset, m.visibleRows(), len(m.rows))
	// keep the heading above the first item of a section visible
	if m.cursor > 0 && m.cursor-1 < m.offset && m.rows[m.cursor-1].track < 0 {
		m.offset = m.cursor - 1
	}
}

func (m *Model) playSelected() tea.Cmd {
	t, ok := m.Selected()
	if !ok {
		return nil
	}
	if !t.Playable() {
		return msg.Toast(msg.ToastWarning, "“"+t.Name+"” isn't available")
	}
	return msg.Cmd(msg.PlayTrackMsg{Track: t, ContextURI: m.opts.ContextURI, TrackURIs: m.URIs()})
}

// PlayAll plays the list's context (PlayURIMsg) or, without a playable
// context, the first track with the whole list.
func (m *Model) PlayAll() tea.Cmd {
	ctx := m.opts.ContextURI
	if ctx != "" && ctx != backend.LikedSongsURI {
		return msg.Cmd(msg.PlayURIMsg{URI: ctx, Name: m.opts.ContextName})
	}
	for _, t := range m.items {
		if t.Playable() {
			return msg.Cmd(msg.PlayTrackMsg{Track: t, ContextURI: ctx, TrackURIs: m.URIs()})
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
		m.scroll(-3)
	case tea.MouseButtonWheelDown:
		m.scroll(3)
		return m.maybeLoadMore()
	case tea.MouseButtonLeft:
		y := e.Y - m.TopLines()
		if y < 0 || y >= m.visibleRows() || e.X < 0 || e.X >= m.width {
			return nil
		}
		r := m.offset + y
		if r >= len(m.rows) || m.rows[r].track < 0 {
			return nil
		}
		now := time.Now()
		double := r == m.lastClickRow && now.Sub(m.lastClick) < 450*time.Millisecond
		m.cursor = r
		m.lastClick, m.lastClickRow = now, r
		if double {
			m.lastClick = time.Time{}
			return m.playSelected()
		}
	}
	return nil
}

func (m *Model) scroll(n int) {
	if len(m.rows) == 0 {
		return
	}
	vis := m.visibleRows()
	m.offset = max(min(m.offset+n, len(m.rows)-vis), 0)
	if m.cursor < m.offset {
		m.cursor = m.normalize(m.offset, 1)
	}
	if m.cursor >= m.offset+vis {
		m.cursor = m.normalize(m.offset+vis-1, -1)
	}
}

// View --------------------------------------------------------------------------

// View renders exactly width x height cells.
func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 || h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(m.c), vkit.Ic(m.c), vkit.Km(m.c)
	var lines []string
	if fl := m.filterLines(); fl > 0 {
		lines = append(lines, m.filterView(w))
	}
	body := h - len(lines)
	switch {
	case !m.loaded && m.err != nil:
		lines = append(lines, vkit.Lines(vkit.ErrorState(st, ic, km, opName(m.opts.Op), m.err, w, body))...)
		return vkit.FitLines(lines, w, h)
	case !m.loaded && (m.loading || m.loader != nil):
		lines = append(lines, vkit.Lines(vkit.Loading(st, m.frame, "Loading tracks…", w, body))...)
		return vkit.FitLines(lines, w, h)
	case len(m.items) == 0:
		t := m.opts.EmptyText
		if t == "" {
			t = "Nothing here yet"
		}
		lines = append(lines, vkit.Lines(vkit.State(st, ic.Music, t, "", w, body))...)
		return vkit.FitLines(lines, w, h)
	case len(m.rows) == 0:
		lines = append(lines, vkit.Lines(vkit.State(st, ic.Search, "No matches for “"+m.query+"”", "esc clears the filter", w, body))...)
		return vkit.FitLines(lines, w, h)
	}

	cols := m.layout(w - 1)
	if m.headerLines() > 0 {
		lines = append(lines, m.headerView(cols)+" ", vkit.Rule(st, w-1)+" ")
	}
	vis := m.visibleRows()
	bar := vkit.Scrollbar(st, len(m.rows), vis, m.offset, vis, m.focused)
	now := time.Now()
	for i := 0; i < vis; i++ {
		r := m.offset + i
		var l string
		if r < len(m.rows) {
			if m.rows[r].track < 0 {
				l = vkit.PadRight(" "+vkit.Heading(st, m.rows[r].title, "", w-3), w-1)
			} else {
				l = m.rowView(cols, r, now)
			}
		} else if r == len(m.rows) && m.loading {
			l = vkit.PadRight("  "+vkit.AccentStyle(st).Render(vkit.Spinner(m.frame))+" "+vkit.MutedStyle(st).Render("Loading more…"), w-1)
		} else {
			l = strings.Repeat(" ", w-1)
		}
		lines = append(lines, l+bar[i])
	}
	return vkit.FitLines(lines, w, h)
}

func opName(op string) string {
	if op == "" {
		return "load tracks"
	}
	return op
}

func (m *Model) filterView(w int) string {
	st := vkit.St(m.c)
	count := vkit.MutedStyle(st).Render(strconv.Itoa(len(m.rows)) + "/" + strconv.Itoa(len(m.items)))
	var left string
	if m.filtering {
		left = m.input.View()
	} else {
		left = vkit.AccentStyle(st).Render("/ ") + vkit.TextStyle(st).Render(m.query) +
			vkit.MutedStyle(st).Render("  (esc to clear)")
	}
	lw := w - vkit.Width(count) - 2
	return vkit.PadRight(vkit.PadRight(left, lw)+" "+count, w)
}

type colLayout struct {
	num, title, artist, album, extra, heart, dur int
	extraName                                    string
}

const gap = 2

func (m *Model) layout(w int) colLayout {
	maxNum := len(m.items)
	if m.opts.TrackNumbers {
		for _, t := range m.items {
			maxNum = max(maxNum, t.TrackNumber)
		}
	}
	c := colLayout{num: max(len(strconv.Itoa(maxNum)), 3), heart: 1, dur: 5}
	for _, t := range m.items {
		c.dur = max(c.dur, len(vkit.FmtDuration(t.Duration())))
	}
	if m.opts.ShowAdded {
		c.extra, c.extraName = 12, "Added"
	} else if m.opts.ShowPlayed {
		c.extra, c.extraName = 12, "Played"
	}
	album := !m.opts.HideAlbum
	artist := true
	for {
		fixed := 1 + c.num + gap + gap + c.heart + gap + c.dur + 1
		n := 1
		if artist {
			n++
		}
		if album {
			n++
		}
		if c.extra > 0 {
			fixed += c.extra + gap
		}
		fixed += (n - 1) * gap
		flex := w - fixed
		switch {
		case album && flex < 16+12+12+4:
			album = false
			continue
		case c.extra > 0 && flex < 16+12+6:
			c.extra = 0
			continue
		case artist && flex < 26:
			artist = false
			continue
		}
		flex = max(flex, 1)
		switch {
		case album:
			c.title = flex * 40 / 100
			c.artist = flex * 28 / 100
			c.album = flex - c.title - c.artist
		case artist:
			c.title = flex * 56 / 100
			c.artist = flex - c.title
		default:
			c.title = flex
		}
		return c
	}
}

func (m *Model) headerView(c colLayout) string {
	st := vkit.St(m.c)
	hs := vkit.Inline(vkit.Or(st.TableHeader, vkit.Fg(st.Palette.Muted)))
	g := strings.Repeat(" ", gap)
	s := " " + vkit.PadLeft("#", c.num) + g + vkit.PadRight("Title", c.title)
	if c.artist > 0 {
		s += g + vkit.PadRight("Artist", c.artist)
	}
	if c.album > 0 {
		s += g + vkit.PadRight("Album", c.album)
	}
	if c.extra > 0 {
		s += g + vkit.PadRight(c.extraName, c.extra)
	}
	s += g + " " + g + vkit.PadLeft("Time", c.dur) + " "
	return hs.Render(s)
}

var eqPattern = []string{"▁", "▃", "▅", "▇", "▆", "▄", "▂", "▃", "▆", "▅"}

// Equalizer returns a 3-cell animated equalizer glyph for frame.
func Equalizer(frame int) string {
	n := len(eqPattern)
	return eqPattern[frame%n] + eqPattern[(frame+3)%n] + eqPattern[(frame+6)%n]
}

func (m *Model) rowView(c colLayout, r int, now time.Time) string {
	st, ic := vkit.St(m.c), vkit.Ic(m.c)
	idx := m.rows[r].track
	t := m.items[idx]
	selected := r == m.cursor
	playing := m.c != nil && t.URI != "" && t.URI == m.c.PlayingURI()
	pal := st.Palette

	var rs lipgloss.Style
	switch {
	case selected && playing && m.focused:
		rs = vkit.ColorsOnly(vkit.Or(st.RowSelectedPlaying, st.RowSelected))
	case selected && m.focused:
		rs = vkit.ColorsOnly(st.RowSelected)
	case playing:
		rs = vkit.ColorsOnly(st.RowPlaying)
	default:
		rs = vkit.ColorsOnly(st.Row)
	}
	bg := rs.GetBackground()
	base := vkit.On(lipgloss.NewStyle(), bg)
	cell := func(fg lipgloss.Color) lipgloss.Style {
		s := base
		if vkit.HasColor(fg) {
			s = s.Foreground(fg)
		}
		return s
	}
	titleFg, subFg, mutedFg := pal.Text, pal.Subtext, pal.Muted
	if c := rs.GetForeground(); vkit.HasColor(c) {
		if lc, ok := c.(lipgloss.Color); ok {
			titleFg = lc
		}
	}
	if playing && vkit.HasColor(pal.Accent) {
		titleFg = pal.Accent
	}
	dim := !t.Playable()
	if dim {
		titleFg, subFg = mutedFg, mutedFg
	}
	titleStyle := cell(titleFg)
	if rs.GetBold() || (selected && m.focused) {
		titleStyle = titleStyle.Bold(true)
	}
	if dim {
		titleStyle = titleStyle.Faint(true)
	}
	subStyle, mutedStyle := cell(subFg), cell(mutedFg)
	hl := cell(pal.Accent).Bold(true).Underline(true)
	g := base.Render(strings.Repeat(" ", gap))

	// selection marker
	marker := base.Render(" ")
	if selected {
		mc := pal.Muted
		if m.focused {
			mc = pal.Accent
		}
		marker = cell(mc).Render("▌")
	}

	// number / playing glyph
	var num string
	switch {
	case playing && m.c.State.Playing():
		num = cell(pal.Accent).Render(vkit.PadLeft(Equalizer(m.frame), c.num))
	case playing:
		num = cell(pal.Accent).Render(vkit.PadLeft(ic.Play, c.num))
	default:
		n := idx + 1
		if m.opts.TrackNumbers && t.TrackNumber > 0 {
			n = t.TrackNumber
		} else if len(m.sections) > 0 && m.query == "" {
			for _, s := range m.sections {
				if s.Start <= idx {
					n = idx - s.Start + 1
				}
			}
		}
		num = mutedStyle.Render(vkit.PadLeft(strconv.Itoa(n), c.num))
	}

	var mt [][]int
	if m.matches != nil {
		mt = vkit.SplitMatches(m.matches[idx], []string{t.Name, t.ArtistNames(), t.Album.Name}, "  ")
	} else {
		mt = make([][]int, 3)
	}

	// title (+ explicit badge, + artist when the artist column is hidden)
	badge, bw := "", 0
	if t.Explicit {
		bs := lipgloss.NewStyle().Foreground(pal.Base).Background(pal.Muted)
		if !vkit.HasColor(pal.Muted) {
			bs = lipgloss.NewStyle().Reverse(true)
		}
		badge = base.Render(" ") + bs.Render(ic.Explicit)
		bw = vkit.Width(badge)
	}
	title := vkit.Highlight(t.Name, mt[0], titleStyle, hl)
	tw := c.title
	if c.artist == 0 && t.ArtistNames() != "" {
		title += subStyle.Render(vkit.Dot) + vkit.Highlight(t.ArtistNames(), mt[1], subStyle, hl)
	}
	title = vkit.Trunc(title, max(tw-bw, 1)) + badge
	title = padStyled(title, tw, base)

	line := marker + num + g + title
	if c.artist > 0 {
		line += g + padStyled(vkit.Trunc(vkit.Highlight(t.ArtistNames(), mt[1], subStyle, hl), c.artist), c.artist, base)
	}
	if c.album > 0 {
		line += g + padStyled(vkit.Trunc(vkit.Highlight(t.Album.Name, mt[2], subStyle, hl), c.album), c.album, base)
	}
	if c.extra > 0 {
		var s string
		if m.opts.ShowAdded {
			s = vkit.Ago(t.AddedAt, now)
		} else {
			s = vkit.Ago(t.PlayedAt, now)
		}
		line += g + mutedStyle.Render(vkit.PadRight(s, c.extra))
	}
	heart := base.Render(" ")
	if liked, known := m.likedState(t); known && liked {
		heart = cell(pal.Accent).Render(ic.Heart)
	} else if selected && m.focused && known {
		heart = mutedStyle.Render(ic.HeartEmpty)
	}
	heart = padStyled(vkit.Trunc(heart, c.heart), c.heart, base)
	line += g + heart + g + mutedStyle.Render(vkit.PadLeft(vkit.FmtDuration(t.Duration()), c.dur)) + base.Render(" ")
	return padStyled(vkit.Trunc(line, m.width-1), m.width-1, base)
}

func (m *Model) likedState(t spotify.Track) (bool, bool) {
	if m.c == nil || m.c.Liked == nil || t.ID == "" {
		return false, false
	}
	return m.c.Liked.Get(t.ID)
}

func padStyled(s string, w int, base lipgloss.Style) string {
	if n := w - vkit.Width(s); n > 0 {
		return s + base.Render(strings.Repeat(" ", n))
	}
	return s
}
