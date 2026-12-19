// Package ui is the Bubble Tea application shell: layout, sidebar,
// routing, global keys, player event pump, overlays.
package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/nowplaying"
	"github.com/anlakii/spotui/internal/ui/components/toast"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// Options configures the app.
type Options struct {
	Player  backend.Player
	Library backend.Library // nil when not logged in to the Web API

	Theme      string // theme.Names() entry
	Icons      string // "unicode", "nerd", "ascii"
	CoverArt   bool
	Mouse      bool
	SeekStep   time.Duration
	VolumeStep int
	StartPage  string // "home", "liked", "playlists", ...

	// Demo marks the offline demo backend (shown in the status line).
	Demo bool
	// LibraryError explains why Library is nil (shown on the home page).
	LibraryError string
	// SaveTheme persists a theme change made with the Theme key (may be nil).
	SaveTheme func(name string) error

	// SaveIcons persists an icon-set change made from the command palette
	// (may be nil).
	SaveIcons func(name string) error
	// HideSidebar starts with the sidebar collapsed (toggle with ctrl+b).
	HideSidebar bool
}

// New builds the root model.
func New(opts Options) tea.Model { return newModel(opts) }

// Run starts the program (alt screen, optional mouse) and blocks.
func Run(opts Options) error {
	popts := []tea.ProgramOption{tea.WithAltScreen()}
	if opts.Mouse {
		popts = append(popts, tea.WithMouseCellMotion())
	}
	_, err := tea.NewProgram(New(opts), popts...).Run()
	return err
}

// focus areas
type focusArea int

const (
	focusMain focusArea = iota
	focusSidebar
)

// navEntry is one page on the navigation stack (or in the top-level
// cache). id identifies the page for routing async results back to it.
type navEntry struct {
	id    int
	route msg.Route
	page  common.Page
	w, h  int // last size given to SetSize
}

// recentRoute is a page the user opened, for the command palette.
type recentRoute struct {
	route msg.Route
	title string
}

type model struct {
	c    *common.Common
	opts Options

	themeName string
	iconsName string

	bar    nowplaying.Bar
	toasts toast.Model

	// navigation
	stack  []*navEntry
	cache  map[msg.PageKind]*navEntry
	nextID int
	recent []recentRoute

	focus       focusArea
	sidebarOff  bool // user collapsed the sidebar
	sidebar     sidebar
	overlay     overlay
	logs        *logRing
	events      <-chan soloist.Event
	eventsDone  bool
	ticking     bool
	frame       int
	connSince   time.Time
	wasConn     bool
	prevVolume  int
	statusText  string
	statusLevel msg.ToastLevel
	titleURI    string

	me          spotify.User
	meLoaded    bool
	playlists   []spotify.Playlist
	plLoaded    bool
	plLoading   bool
	pendingPick []spotify.Track // picker waiting for playlists

	layout layout
	info   backend.PlayerInfo // cached Player.Info()
	ready  bool
	now    func() time.Time
}

func newModel(opts Options) *model {
	if opts.SeekStep <= 0 {
		opts.SeekStep = 5 * time.Second
	}
	if opts.VolumeStep <= 0 {
		opts.VolumeStep = 5
	}
	pal := theme.Get(opts.Theme)
	iconsName := opts.Icons
	if iconsName == "" {
		iconsName = "unicode"
	}
	c := &common.Common{
		Styles:     theme.NewStyles(pal),
		Icons:      icons.ByName(iconsName),
		Keys:       keys.Default(),
		Player:     opts.Player,
		Library:    opts.Library,
		Liked:      common.NewLikedCache(),
		CoverArt:   opts.CoverArt,
		SeekStep:   opts.SeekStep,
		VolumeStep: opts.VolumeStep,
		Conn:       soloist.ConnConnecting,
	}
	m := &model{
		c:          c,
		opts:       opts,
		themeName:  pal.Name,
		iconsName:  iconsName,
		bar:        nowplaying.NewBar(c),
		toasts:     toast.New(c),
		cache:      map[msg.PageKind]*navEntry{},
		logs:       newLogRing(500),
		sidebarOff: opts.HideSidebar,
		now:        time.Now,
		prevVolume: 50,
	}
	m.connSince = m.now()
	m.sidebar = newSidebar()
	if opts.Player != nil {
		info := opts.Player.Info()
		m.info = info
		for _, l := range info.Logs {
			m.logs.push(l)
		}
		if info.Backend == "demo" {
			c.Conn = soloist.ConnConnected
		}
	}
	return m
}

// refreshInfo re-reads Player.Info() (it may copy logs, so it is not
// called on every frame).
func (m *model) refreshInfo() {
	if m.c.Player != nil {
		m.info = m.c.Player.Info()
	}
}

func (m *model) Init() tea.Cmd {
	var cmds []tea.Cmd
	cmds = append(cmds, tea.SetWindowTitle("spotui"))
	if m.c.Player != nil {
		m.events = m.c.Player.Events()
		cmds = append(cmds, waitEvent(m.events))
	}
	start := routeFromName(m.opts.StartPage)
	cmds = append(cmds, m.navigate(start))
	cmds = append(cmds, m.loadMe(), m.loadPlaylists())
	if m.c.Library == nil {
		text := "Spotify library unavailable"
		if m.opts.LibraryError != "" {
			text += ": " + m.opts.LibraryError
		}
		cmds = append(cmds, msg.Toast(msg.ToastWarning, text))
	}
	cmds = append(cmds, m.ensureTick())
	return tea.Batch(cmds...)
}

// routeFromName maps Options.StartPage to a route.
func routeFromName(name string) msg.Route {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "search":
		return msg.Route{Page: msg.PageSearch}
	case "queue":
		return msg.Route{Page: msg.PageQueue}
	case "liked", "liked-songs", "likes":
		return msg.Route{Page: msg.PageLiked}
	case "recent", "recently-played", "history":
		return msg.Route{Page: msg.PageRecent}
	case "top":
		return msg.Route{Page: msg.PageTop}
	case "albums":
		return msg.Route{Page: msg.PageAlbums}
	case "artists":
		return msg.Route{Page: msg.PageArtists}
	case "playlists":
		return msg.Route{Page: msg.PagePlaylists}
	case "device":
		return msg.Route{Page: msg.PageDevice}
	case "nowplaying", "now-playing", "playing":
		return msg.Route{Page: msg.PageNowPlaying}
	}
	return msg.Route{Page: msg.PageHome}
}

// active returns the top of the navigation stack.
func (m *model) active() *navEntry {
	if len(m.stack) == 0 {
		return nil
	}
	return m.stack[len(m.stack)-1]
}

func (m *model) activePage() common.Page {
	if e := m.active(); e != nil {
		return e.page
	}
	return nil
}

// capturing reports whether the focused page is consuming text input.
func (m *model) capturing() bool {
	if m.focus != focusMain {
		return false
	}
	p := m.activePage()
	return p != nil && p.Capturing()
}

func (m *model) Update(tm tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(tm)
	if c2 := m.relayout(); c2 != nil {
		cmd = tea.Batch(cmd, c2)
	}
	return m, cmd
}

func (m *model) update(tm tea.Msg) tea.Cmd {
	switch t := tm.(type) {
	case tea.WindowSizeMsg:
		m.c.Width, m.c.Height = t.Width, t.Height
		m.ready = true
		m.bar = m.bar.SetWidth(t.Width)
		var cmd tea.Cmd
		m.bar, cmd = m.bar.Update(t)
		return cmd

	case tea.KeyMsg:
		// Bubble Tea merges runes that arrive in one read (fast key repeat,
		// tmux send-keys, scripted input) into a single KeyMsg such as "jj",
		// which matches no binding. Unless text is being typed, replay them
		// as individual keys.
		if t.Type == tea.KeyRunes && !t.Paste && len(t.Runes) > 1 && m.overlay == nil && !m.capturing() {
			var cmds []tea.Cmd
			for _, r := range t.Runes {
				cmds = append(cmds, m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: t.Alt}))
			}
			return tea.Batch(cmds...)
		}
		return m.handleKey(t)

	case tea.MouseMsg:
		return m.handleMouse(t)

	case routedMsg:
		return m.handleRouted(t)

	case tickMsg:
		return m.handleTick()

	case msg.PlayerEventMsg:
		return m.handleEvent(t)

	case eventsClosedMsg:
		m.eventsDone = true
		return nil
	}

	if cmd, ok := m.handleAppMsg(tm); ok {
		return cmd
	}
	return m.broadcastActive(tm)
}

// broadcastActive forwards a message to the bar, toasts, the active page
// and the now-playing page (when it is not the active page).
func (m *model) broadcastActive(tm tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	m.bar, cmd = m.bar.Update(tm)
	cmds = append(cmds, cmd)
	m.toasts, cmd = m.toasts.Update(tm)
	cmds = append(cmds, cmd)
	if o := m.overlay; o != nil {
		var oc tea.Cmd
		m.overlay, oc = o.Update(m, tm)
		cmds = append(cmds, oc)
	}
	act := m.active()
	if act != nil {
		cmds = append(cmds, m.updateEntry(act, tm))
	}
	if np := m.cache[msg.PageNowPlaying]; np != nil && np != act {
		cmds = append(cmds, m.updateEntry(np, tm))
	}
	return tea.Batch(cmds...)
}

// broadcastAll forwards a message to the bar and every live page.
func (m *model) broadcastAll(tm tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	m.bar, cmd = m.bar.Update(tm)
	cmds = append(cmds, cmd)
	for _, e := range m.liveEntries() {
		cmds = append(cmds, m.updateEntry(e, tm))
	}
	return tea.Batch(cmds...)
}

// liveEntries lists every page on the stack plus cached top-level pages,
// without duplicates.
func (m *model) liveEntries() []*navEntry {
	seen := map[int]bool{}
	var out []*navEntry
	for _, e := range m.stack {
		if !seen[e.id] {
			seen[e.id] = true
			out = append(out, e)
		}
	}
	for _, k := range topLevelOrder {
		if e := m.cache[k]; e != nil && !seen[e.id] {
			seen[e.id] = true
			out = append(out, e)
		}
	}
	return out
}

// updateEntry sends tm to the entry's page and routes the page's
// resulting commands back to it.
func (m *model) updateEntry(e *navEntry, tm tea.Msg) tea.Cmd {
	if e == nil || e.page == nil {
		return nil
	}
	p, cmd := e.page.Update(tm)
	if p != nil {
		e.page = p
	}
	return routeCmd(e.id, cmd)
}

// entryByID finds a live entry.
func (m *model) entryByID(id int) *navEntry {
	for _, e := range m.stack {
		if e.id == id {
			return e
		}
	}
	for _, e := range m.cache {
		if e.id == id {
			return e
		}
	}
	return nil
}

func (m *model) handleRouted(r routedMsg) tea.Cmd {
	if e := m.entryByID(r.id); e != nil {
		return m.updateEntry(e, r.msg)
	}
	// The page is gone; drop its private result.
	return nil
}

// keyMatches reports whether k matches any of the bindings.
func keyMatches(k tea.KeyMsg, b ...key.Binding) bool { return key.Matches(k, b...) }
