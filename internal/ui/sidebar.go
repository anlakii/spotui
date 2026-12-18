package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/ui/msg"
)

type sbKind int

const (
	sbBlank sbKind = iota
	sbHeader
	sbNote // non-selectable muted text
	sbEntry
	sbPlaylist
)

type sbRow struct {
	kind  sbKind
	label string
	route msg.Route
	jump  int // 1-based jump digit, 0 for none
	pl    int // playlist index for sbPlaylist
}

func (r sbRow) selectable() bool { return r.kind == sbEntry || r.kind == sbPlaylist }

// sidebarEntry is a fixed navigation entry.
type sidebarEntry struct {
	route msg.Route
	label string
}

// sidebarSections defines the fixed entries; the first nine get the
// keys.Jump shortcuts in this order.
var sidebarSections = []struct {
	title   string
	entries []sidebarEntry
}{
	{"", []sidebarEntry{
		{msg.Route{Page: msg.PageHome}, "Home"},
		{msg.Route{Page: msg.PageSearch}, "Search"},
		{msg.Route{Page: msg.PageQueue}, "Queue"},
		{msg.Route{Page: msg.PageNowPlaying}, "Now Playing"},
	}},
	{"Your Library", []sidebarEntry{
		{msg.Route{Page: msg.PageLiked}, "Liked Songs"},
		{msg.Route{Page: msg.PageRecent}, "Recently Played"},
		{msg.Route{Page: msg.PageTop}, "Top"},
		{msg.Route{Page: msg.PageAlbums}, "Albums"},
		{msg.Route{Page: msg.PageArtists}, "Artists"},
		{msg.Route{Page: msg.PagePlaylists}, "Playlists"},
	}},
	{"System", []sidebarEntry{
		{msg.Route{Page: msg.PageDevice}, "Device"},
	}},
}

// jumpRoutes returns the routes for keys.Jump[0..8].
func jumpRoutes() []msg.Route {
	var out []msg.Route
	for _, sec := range sidebarSections {
		for _, e := range sec.entries {
			if len(out) < 9 {
				out = append(out, e.route)
			}
		}
	}
	return out
}

const logoHeight = 2

type sidebar struct {
	cursor int // row index
	offset int // first visible row
	follow bool
}

func newSidebar() sidebar { return sidebar{follow: true} }

// rows builds the sidebar rows from the current state.
func (s *sidebar) rows(m *model) []sbRow {
	var out []sbRow
	jump := 0
	for i, sec := range sidebarSections {
		if i > 0 {
			out = append(out, sbRow{kind: sbBlank})
		}
		if sec.title != "" {
			out = append(out, sbRow{kind: sbHeader, label: sec.title})
		}
		for _, e := range sec.entries {
			jump++
			j := 0
			if jump <= 9 {
				j = jump
			}
			out = append(out, sbRow{kind: sbEntry, label: e.label, route: e.route, jump: j})
		}
	}
	out = append(out, sbRow{kind: sbBlank})
	out = append(out, sbRow{kind: sbHeader, label: "Playlists"})
	switch {
	case m.c.Library == nil:
		out = append(out, sbRow{kind: sbNote, label: "library unavailable"})
	case !m.plLoaded:
		out = append(out, sbRow{kind: sbNote, label: "loading…"})
	case len(m.playlists) == 0:
		out = append(out, sbRow{kind: sbNote, label: "no playlists yet"})
	}
	for i, p := range m.playlists {
		out = append(out, sbRow{kind: sbPlaylist, label: p.Name, pl: i,
			route: msg.Route{Page: msg.PagePlaylist, ID: p.ID, Name: p.Name}})
	}
	return out
}

// syncTo moves the cursor to the row of the active page.
func (s *sidebar) syncTo(m *model) {
	if len(m.stack) == 0 {
		return
	}
	rows := s.rows(m)
	top := m.active().route
	root := m.stack[0].route
	for i, r := range rows {
		if r.kind == sbPlaylist && top.Page == msg.PagePlaylist && r.route.ID == top.ID {
			s.cursor, s.follow = i, true
			return
		}
	}
	for i, r := range rows {
		if r.kind == sbEntry && r.route.Page == root.Page {
			s.cursor, s.follow = i, true
			return
		}
	}
}

func (s *sidebar) move(m *model, delta int) {
	rows := s.rows(m)
	if len(rows) == 0 {
		return
	}
	i := s.cursor
	for step := 0; step < abs(delta); step++ {
		j := i
		for {
			if delta > 0 {
				j++
			} else {
				j--
			}
			if j < 0 || j >= len(rows) {
				j = i
				break
			}
			if rows[j].selectable() {
				break
			}
		}
		i = j
	}
	s.cursor = i
	s.follow = true
}

func (s *sidebar) moveTo(m *model, first bool) {
	rows := s.rows(m)
	if first {
		for i, r := range rows {
			if r.selectable() {
				s.cursor = i
				break
			}
		}
	} else {
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].selectable() {
				s.cursor = i
				break
			}
		}
	}
	s.follow = true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// selected returns the row under the cursor.
func (s *sidebar) selected(m *model) (sbRow, bool) {
	rows := s.rows(m)
	if s.cursor >= 0 && s.cursor < len(rows) && rows[s.cursor].selectable() {
		return rows[s.cursor], true
	}
	return sbRow{}, false
}

// listHeight is the number of visible rows below the logo.
func (m *model) sidebarListHeight() int {
	st := m.c.Styles.Panel
	return max(0, m.layout.sidebar.h-st.GetVerticalFrameSize()-logoHeight)
}

func (s *sidebar) clampOffset(m *model, n int) {
	vis := m.sidebarListHeight()
	if s.follow && vis > 0 {
		if s.cursor < s.offset {
			s.offset = s.cursor
		}
		if s.cursor >= s.offset+vis {
			s.offset = s.cursor - vis + 1
		}
		// keep a section header visible above the first entry
		if s.offset <= 2 && s.cursor < vis {
			s.offset = 0
		}
	}
	s.offset = min(s.offset, max(0, n-vis))
	s.offset = max(0, s.offset)
}

// scroll moves the viewport by delta rows (mouse wheel).
func (s *sidebar) scroll(m *model, delta int) {
	s.follow = false
	s.offset += delta
	s.clampOffset(m, len(s.rows(m)))
}

// rowAt maps an absolute screen y to a row index.
func (s *sidebar) rowAt(m *model, y int) (int, bool) {
	st := m.c.Styles.Panel
	top := m.layout.sidebar.y + st.GetMarginTop() + st.GetBorderTopSize() + st.GetPaddingTop() + logoHeight
	i := y - top
	if i < 0 || i >= m.sidebarListHeight() {
		return 0, false
	}
	i += s.offset
	rows := s.rows(m)
	if i >= len(rows) || !rows[i].selectable() {
		return 0, false
	}
	return i, true
}

// handleKey handles navigation keys while the sidebar has focus.
func (s *sidebar) handleKey(m *model, k tea.KeyMsg) (tea.Cmd, bool) {
	km := m.c.Keys
	vis := max(1, m.sidebarListHeight())
	switch {
	case keyMatches(k, km.Up):
		s.move(m, -1)
	case keyMatches(k, km.Down):
		s.move(m, 1)
	case keyMatches(k, km.PageUp, km.HalfUp):
		s.move(m, -vis/2)
	case keyMatches(k, km.PageDown, km.HalfDown):
		s.move(m, vis/2)
	case keyMatches(k, km.Top):
		s.moveTo(m, true)
	case keyMatches(k, km.Bottom):
		s.moveTo(m, false)
	case keyMatches(k, km.Enter, km.Right):
		return s.open(m), true
	default:
		return nil, false
	}
	return nil, true
}

// open navigates to the selected row and focuses the page.
func (s *sidebar) open(m *model) tea.Cmd {
	r, ok := s.selected(m)
	if !ok {
		return nil
	}
	m.setFocus(focusMain)
	if cur := m.active(); cur != nil && sameRoute(cur.route, r.route) {
		return nil
	}
	if r.kind == sbPlaylist {
		// a sidebar playlist starts a fresh stack at Playlists so Back
		// returns there
		c1 := m.navigate(msg.Route{Page: msg.PagePlaylists})
		return tea.Batch(c1, m.navigate(r.route))
	}
	return m.navigate(r.route)
}

// view renders the sidebar as a w x h panel.
func (s *sidebar) view(m *model, w, h int) string {
	st := m.c.Styles.Panel
	if m.focus == focusSidebar {
		st = m.c.Styles.PanelFocused
	}
	iw := max(0, w-st.GetHorizontalFrameSize())
	rows := s.rows(m)
	s.clampOffset(m, len(rows))
	vis := m.sidebarListHeight()

	var lines []string
	lines = append(lines, m.logo(iw), "")
	for i := s.offset; i < len(rows) && i < s.offset+vis; i++ {
		lines = append(lines, s.renderRow(m, rows[i], i, iw))
	}
	// scroll indicator on the last line when more rows are hidden
	if s.offset+vis < len(rows) && vis > 0 && len(lines) > logoHeight {
		more := m.c.Styles.Muted.Render(truncate("  ↓ more", iw))
		lines[len(lines)-1] = more
	}
	return box(st, strings.Join(lines, "\n"), w, h)
}

// logo renders the gradient wordmark.
func (m *model) logo(w int) string {
	p := m.c.Styles.Palette
	stops := p.Gradient
	if len(stops) == 0 {
		stops = []lipgloss.Color{p.Accent, p.Accent2}
	}
	word := "spotui"
	if w >= 16 {
		word = "s p o t u i"
	}
	mark := lipgloss.NewStyle().Foreground(gradientAt(stops, 0)).Bold(true).Render(m.c.Icons.Music)
	return fitLine(" "+mark+" "+gradientText(word, stops, true), w)
}

func (s *sidebar) renderRow(m *model, r sbRow, idx, w int) string {
	st := m.c.Styles
	ic := m.c.Icons
	switch r.kind {
	case sbBlank:
		return ""
	case sbHeader:
		label := strings.ToUpper(r.label)
		if r.label == "Playlists" && len(m.playlists) > 0 {
			label += " " + itoa(len(m.playlists))
		}
		return " " + st.Muted.Bold(true).Render(truncate(label, w-1))
	case sbNote:
		return "   " + st.Muted.Italic(true).Render(truncate(r.label, w-3))
	}

	selected := idx == s.cursor && m.focus == focusSidebar
	active := false
	playing := false
	icon := ic.Playlist
	right := ""
	if r.kind == sbEntry {
		icon = m.routeIcon(r.route.Page)
		if len(m.stack) > 0 && m.stack[0].route.Page == r.route.Page && !(r.route.Page == msg.PagePlaylists && m.active().route.Page == msg.PagePlaylist && m.sidebarHasPlaylist(m.active().route.ID)) {
			active = true
		}
		if r.route.Page == msg.PageNowPlaying && m.c.State.Playing() {
			playing = true
		}
		if r.jump > 0 {
			right = itoa(r.jump)
		}
	} else {
		p := m.playlists[r.pl]
		if e := m.active(); e != nil && e.route.Page == msg.PagePlaylist && e.route.ID == p.ID {
			active = true
		}
		if p.URI != "" && m.c.State.Context.URI == p.URI {
			playing = true
			if m.c.State.Playing() {
				right = ic.Play
			} else {
				right = ic.Pause
			}
		}
	}
	label := r.label
	if r.kind == sbEntry && r.route.Page == msg.PageQueue {
		if n := len(m.c.Queue.Upcoming); n > 0 {
			label += " (" + itoa(n) + ")"
		}
	}

	marker := " "
	if active {
		marker = "▌"
	}
	rw := lipgloss.Width(right)
	textW := w - 4 - rw - 1
	if rw == 0 {
		textW = w - 4
	}
	label = truncate(label, max(1, textW))
	gap := max(0, w-3-lipgloss.Width(icon)-lipgloss.Width(label)-rw-1)

	if selected {
		plain := marker + " " + icon + " " + label + strings.Repeat(" ", gap) + right + " "
		sel := st.RowSelected
		if active || playing {
			sel = sel.Foreground(st.Palette.Accent)
		}
		return sel.Bold(active).Render(fitLine(plain, w))
	}
	labelSt := st.Text
	iconSt := st.Muted
	if r.kind == sbEntry {
		labelSt = st.Subtitle
		if !hasColor(labelSt.GetForeground()) {
			labelSt = lipgloss.NewStyle().Foreground(st.Palette.Subtext)
		}
	}
	if playing {
		labelSt = st.Accent
		iconSt = st.Accent
	}
	if active {
		labelSt = st.Accent.Bold(true)
		iconSt = st.Accent
	}
	rightSt := st.Muted.Faint(true)
	if playing && r.kind == sbPlaylist {
		rightSt = st.Accent
	}
	return st.Accent.Render(marker) + " " + iconSt.Render(icon) + " " + labelSt.Render(label) +
		strings.Repeat(" ", gap) + rightSt.Render(right)
}

// sidebarHasPlaylist reports whether id is one of the sidebar playlists.
func (m *model) sidebarHasPlaylist(id string) bool {
	for _, p := range m.playlists {
		if p.ID == id {
			return true
		}
	}
	return false
}
