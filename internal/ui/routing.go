package ui

import (
	"reflect"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/nowplaying"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views"
)

// topLevelOrder lists sidebar (top-level) pages; navigating to one resets
// the stack, and their pages are cached so switching back is instant.
var topLevelOrder = []msg.PageKind{
	msg.PageHome, msg.PageSearch, msg.PageQueue, msg.PageNowPlaying,
	msg.PageLiked, msg.PageRecent, msg.PageTop, msg.PageAlbums,
	msg.PageArtists, msg.PagePlaylists, msg.PageDevice,
}

func isTopLevel(k msg.PageKind) bool {
	for _, t := range topLevelOrder {
		if t == k {
			return true
		}
	}
	return false
}

// pageName is a fallback title for a route.
func pageName(r msg.Route) string {
	switch r.Page {
	case msg.PageHome:
		return "Home"
	case msg.PageSearch:
		return "Search"
	case msg.PageQueue:
		return "Queue"
	case msg.PageLiked:
		return "Liked Songs"
	case msg.PageRecent:
		return "Recently Played"
	case msg.PageTop:
		return "Top"
	case msg.PageAlbums:
		return "Albums"
	case msg.PageArtists:
		return "Artists"
	case msg.PagePlaylists:
		return "Playlists"
	case msg.PageDevice:
		return "Device"
	case msg.PageNowPlaying:
		return "Now Playing"
	}
	if r.Name != "" {
		return r.Name
	}
	switch r.Page {
	case msg.PageAlbum:
		return "Album"
	case msg.PageArtist:
		return "Artist"
	case msg.PagePlaylist:
		return "Playlist"
	case msg.PageRadio:
		return "Radio"
	case msg.PageProfile:
		return "Profile"
	}
	return "Page"
}

// routedMsg carries a page's private async result back to that page, even
// if it is no longer the active one.
type routedMsg struct {
	id  int
	msg tea.Msg
}

const (
	teaPkg = "github.com/charmbracelet/bubbletea"
	msgPkg = "github.com/anlakii/spotui/internal/ui/msg"
)

// isShellMsg reports whether m must go to the program / app shell
// unwrapped: Bubble Tea's own messages, msg.* messages and
// common.LikedLoadedMsg.
func isShellMsg(m tea.Msg) bool {
	switch m.(type) {
	case common.LikedLoadedMsg:
		return true
	}
	t := reflect.TypeOf(m)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return true
	}
	switch t.PkgPath() {
	case teaPkg, msgPkg:
		return true
	}
	return false
}

// routeCmd wraps cmd so that page-private results come back as routedMsg.
func routeCmd(id int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		res := cmd()
		switch r := res.(type) {
		case nil:
			return nil
		case tea.BatchMsg:
			out := make(tea.BatchMsg, 0, len(r))
			for _, c := range r {
				if c != nil {
					out = append(out, routeCmd(id, c))
				}
			}
			return out
		}
		if isShellMsg(res) {
			return res
		}
		return routedMsg{id: id, msg: res}
	}
}

// newPage builds the page for a route.
func (m *model) newPage(r msg.Route) common.Page {
	var p common.Page
	switch r.Page {
	case msg.PageDevice:
		m.refreshInfo()
		p = newDevicePage(m.c, m.logs, func() backend.PlayerInfo { return m.info })
	case msg.PageNowPlaying:
		p = nowplaying.NewPage(m.c)
	default:
		p = views.ForRoute(m.c, r)
	}
	if isNilPage(p) {
		p = newFallbackPage(m.c, pageName(r))
	}
	return p
}

func isNilPage(p common.Page) bool {
	if p == nil {
		return true
	}
	v := reflect.ValueOf(p)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

func sameRoute(a, b msg.Route) bool { return a.Page == b.Page && a.ID == b.ID }

// navigate switches to r: top-level routes reset the stack (reusing the
// cached page), detail routes are pushed.
func (m *model) navigate(r msg.Route) tea.Cmd {
	if cur := m.active(); cur != nil && sameRoute(cur.route, r) {
		return nil
	}
	var cmds []tea.Cmd
	m.blurActive()
	m.rememberActive()
	if isTopLevel(r.Page) {
		e := m.cache[r.Page]
		if e == nil {
			e = m.newEntry(r)
			m.cache[r.Page] = e
			m.stack = []*navEntry{e}
			cmds = append(cmds, m.sizeEntry(e, true), routeCmd(e.id, e.page.Init()))
		} else {
			m.stack = []*navEntry{e}
			cmds = append(cmds, m.sizeEntry(e, false))
		}
	} else {
		e := m.newEntry(r)
		m.stack = append(m.stack, e)
		const maxDepth = 32
		if len(m.stack) > maxDepth {
			m.stack = append(m.stack[:1], m.stack[len(m.stack)-maxDepth+1:]...)
		}
		cmds = append(cmds, m.sizeEntry(e, true), routeCmd(e.id, e.page.Init()))
	}
	m.focusActive()
	m.sidebar.syncTo(m)
	return tea.Batch(cmds...)
}

// back pops the stack; at the root of a non-home page it goes home.
func (m *model) back() tea.Cmd {
	if len(m.stack) > 1 {
		m.blurActive()
		m.rememberActive()
		m.stack = m.stack[:len(m.stack)-1]
		cmd := m.sizeEntry(m.active(), false)
		m.focusActive()
		m.sidebar.syncTo(m)
		return cmd
	}
	if cur := m.active(); cur != nil && cur.route.Page != msg.PageHome {
		return m.navigate(msg.Route{Page: msg.PageHome})
	}
	return nil
}

func (m *model) newEntry(r msg.Route) *navEntry {
	m.nextID++
	return &navEntry{id: m.nextID, route: r, page: m.newPage(r)}
}

func (m *model) blurActive() {
	if p := m.activePage(); p != nil {
		p.Blur()
	}
}

func (m *model) focusActive() {
	p := m.activePage()
	if p == nil {
		return
	}
	if m.focus == focusMain && m.overlay == nil {
		p.Focus()
	} else {
		p.Blur()
	}
}

// rememberActive records the active detail page for the palette's
// "recent" section.
func (m *model) rememberActive() {
	e := m.active()
	if e == nil || isTopLevel(e.route.Page) {
		return
	}
	title := e.page.Title()
	if title == "" {
		title = pageName(e.route)
	}
	m.addRecent(e.route, title)
}

func (m *model) addRecent(r msg.Route, title string) {
	out := []recentRoute{{route: r, title: title}}
	for _, x := range m.recent {
		if !sameRoute(x.route, r) {
			out = append(out, x)
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	m.recent = out
}

// sizeEntry gives e its page size. With force it always calls SetSize.
func (m *model) sizeEntry(e *navEntry, force bool) tea.Cmd {
	if e == nil || !m.ready {
		return nil
	}
	w, h := m.pageSize(e)
	if force || w != e.w || h != e.h {
		e.w, e.h = w, h
		e.page.SetSize(max(w, 1), max(h, 1))
	}
	return nil
}

// relayout recomputes the layout and resizes the active and cached pages
// whose size changed.
func (m *model) relayout() tea.Cmd {
	if !m.ready {
		return nil
	}
	m.layout = m.computeLayout()
	for _, e := range m.liveEntries() {
		m.sizeEntry(e, false)
	}
	return nil
}

// contextRoute maps the playing context (or item) URI to a route.
func contextRoute(state soloist.PlaybackState) (msg.Route, bool) {
	uri := state.Context.URI
	name := state.Context.Name()
	if r, ok := routeForURI(uri, name); ok {
		return r, true
	}
	if p := state.Item.ParentURI(); p != "" {
		return routeForURI(p, state.Item.ParentName())
	}
	return msg.Route{}, false
}
