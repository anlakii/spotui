package ui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sahilm/fuzzy"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// paletteItem is one command of the command palette.
type paletteItem struct {
	title string
	kind  string // category shown on the right
	hint  string // key hint shown on the right
	run   func(m *model) tea.Cmd
}

// filterList is a fuzzy-filtered, scrollable list used by the palette and
// the playlist picker.
type filterList struct {
	input   textinput.Model
	titles  []string
	matches []fuzzy.Match // when query is non-empty
	all     bool          // query empty: show everything
	cursor  int
	offset  int
	lastQ   string
	// pinFirst keeps item 0 visible whatever the query.
	pinFirst bool
}

func newFilterList(m *model, placeholder string) filterList {
	ti := textinput.New()
	ti.Prompt = m.c.Icons.Search + " "
	ti.Placeholder = placeholder
	ti.CharLimit = 200
	s := m.c.Styles
	ti.PromptStyle = s.Accent
	ti.PlaceholderStyle = s.Muted
	ti.TextStyle = s.Text
	ti.Cursor.Style = s.Accent
	return filterList{input: ti, all: true}
}

func (f *filterList) setTitles(titles []string) {
	f.titles = titles
	f.refilter(true)
}

func (f *filterList) refilter(force bool) {
	q := strings.TrimSpace(f.input.Value())
	if q == f.lastQ && !force {
		return
	}
	f.lastQ = q
	if q == "" {
		f.all = true
		f.matches = nil
	} else {
		f.all = false
		f.matches = fuzzy.Find(q, f.titles)
		if f.pinFirst && len(f.titles) > 0 {
			// matches first, then the pinned entry (so enter picks the
			// best match)
			var out fuzzy.Matches
			for _, mt := range f.matches {
				if mt.Index != 0 {
					out = append(out, mt)
				}
			}
			f.matches = append(out, fuzzy.Match{Str: f.titles[0], Index: 0})
		}
	}
	if !force || f.cursor >= f.len() {
		f.cursor, f.offset = 0, 0
	}
}

func (f *filterList) len() int {
	if f.all {
		return len(f.titles)
	}
	return len(f.matches)
}

// at returns the item index and matched rune indexes of visible row i.
func (f *filterList) at(i int) (int, []int) {
	if f.all {
		return i, nil
	}
	return f.matches[i].Index, f.matches[i].MatchedIndexes
}

func (f *filterList) selected() (int, bool) {
	if f.cursor < 0 || f.cursor >= f.len() {
		return 0, false
	}
	idx, _ := f.at(f.cursor)
	return idx, true
}

// handleKey moves the cursor or edits the query. It returns true when the
// key was consumed as navigation.
func (f *filterList) handleKey(k tea.KeyMsg, page int) (tea.Cmd, bool) {
	switch k.String() {
	case "up", "ctrl+k", "shift+tab":
		f.cursor--
	case "down", "ctrl+j", "ctrl+n", "tab":
		f.cursor++
	case "pgup":
		f.cursor -= max(1, page)
	case "pgdown":
		f.cursor += max(1, page)
	case "home":
		f.cursor = 0
	case "end":
		f.cursor = f.len() - 1
	default:
		var cmd tea.Cmd
		f.input, cmd = f.input.Update(k)
		f.refilter(false)
		return cmd, false
	}
	n := f.len()
	if n == 0 {
		f.cursor = 0
	} else {
		f.cursor = (f.cursor%n + n) % n
	}
	return nil, true
}

func (f *filterList) scroll(delta int) {
	f.cursor = max(0, min(f.len()-1, f.cursor+delta))
}

// view renders up to rows list rows of width w. row renders item idx.
func (f *filterList) view(rows int, row func(idx int, matched []int, selected bool) string) []string {
	n := f.len()
	if f.cursor < f.offset {
		f.offset = f.cursor
	}
	if f.cursor >= f.offset+rows {
		f.offset = f.cursor - rows + 1
	}
	f.offset = max(0, min(f.offset, max(0, n-rows)))
	var out []string
	for i := f.offset; i < n && i < f.offset+rows; i++ {
		idx, matched := f.at(i)
		out = append(out, row(idx, matched, i == f.cursor))
	}
	return out
}

// renderMatchRow renders a list row: marker, title with highlighted
// matched runes, and a right-aligned muted label.
func (m *model) renderMatchRow(title string, matched []int, right string, selected bool, w int) string {
	s := m.c.Styles
	rw := lipgloss.Width(right)
	tw := max(1, w-3-rw-1)
	runes := []rune(title)
	if lipgloss.Width(title) > tw {
		title = truncate(title, tw)
		runes = []rune(title)
	}
	gap := max(1, w-2-lipgloss.Width(title)-rw-1)
	if selected {
		var b strings.Builder
		hl := s.RowSelected.Foreground(s.Palette.Accent).Bold(true)
		base := s.RowSelected.Foreground(s.Palette.Text)
		b.WriteString(hl.Render("› "))
		writeHighlighted(&b, runes, matched, base, hl)
		b.WriteString(base.Render(strings.Repeat(" ", gap)))
		b.WriteString(s.RowSelected.Foreground(s.Palette.Subtext).Render(right + " "))
		return fitLine(b.String(), w)
	}
	var b strings.Builder
	b.WriteString("  ")
	writeHighlighted(&b, runes, matched, s.Text, s.Accent.Bold(true))
	b.WriteString(strings.Repeat(" ", gap))
	b.WriteString(s.Muted.Render(right) + " ")
	return fitLine(b.String(), w)
}

func writeHighlighted(b *strings.Builder, runes []rune, matched []int, base, hl lipgloss.Style) {
	set := map[int]bool{}
	for _, i := range matched {
		set[i] = true
	}
	// group runs of equal highlighting to keep escape output small
	start := 0
	for i := 1; i <= len(runes); i++ {
		if i == len(runes) || set[i] != set[start] {
			seg := string(runes[start:i])
			if set[start] {
				b.WriteString(hl.Render(seg))
			} else {
				b.WriteString(base.Render(seg))
			}
			start = i
		}
	}
}

// ---------------------------------------------------------------------------
// command palette

type palette struct {
	list  filterList
	items []paletteItem
}

func newPalette(m *model) *palette {
	p := &palette{list: newFilterList(m, "Type a command, page, playlist or theme…")}
	p.items = m.paletteItems()
	titles := make([]string, len(p.items))
	for i, it := range p.items {
		titles[i] = it.title
	}
	p.list.setTitles(titles)
	return p
}

func (p *palette) Init(*model) tea.Cmd { return p.list.input.Focus() }

func (p *palette) Hints(*model) []hint {
	return []hint{{"↑↓", "select"}, {"enter", "run"}, {"esc", "close"}}
}

func (p *palette) Update(m *model, tm tea.Msg) (overlay, tea.Cmd) {
	switch t := tm.(type) {
	case tea.KeyMsg:
		switch t.String() {
		case "esc", "ctrl+c":
			return nil, nil
		case "enter":
			idx, ok := p.list.selected()
			if !ok {
				return p, nil
			}
			m.overlay = nil
			cmd := p.items[idx].run(m)
			// run may have opened another overlay
			return m.overlay, cmd
		}
		cmd, _ := p.list.handleKey(t, 8)
		return p, cmd
	case tea.MouseMsg:
		if t.Action == tea.MouseActionPress {
			switch t.Button {
			case tea.MouseButtonWheelUp:
				p.list.scroll(-1)
			case tea.MouseButtonWheelDown:
				p.list.scroll(1)
			}
		}
		return p, nil
	}
	var cmd tea.Cmd
	p.list.input, cmd = p.list.input.Update(tm)
	return p, cmd
}

func (p *palette) View(m *model, w, h int) string {
	st := m.modalStyle()
	frameW, frameH := st.GetHorizontalFrameSize(), st.GetVerticalFrameSize()
	bw := min(w-4, 72)
	iw := bw - frameW
	rows := max(3, min(14, h-6-frameH-3))
	p.list.input.Width = max(4, iw-4)
	lines := []string{fitLine(p.list.input.View(), iw), m.c.Styles.Muted.Render(strings.Repeat("─", iw))}
	body := p.list.view(rows, func(idx int, matched []int, selected bool) string {
		it := p.items[idx]
		right := it.kind
		if it.hint != "" {
			right = it.hint + "  " + it.kind
		}
		return m.renderMatchRow(it.title, matched, right, selected, iw)
	})
	if len(body) == 0 {
		body = []string{m.c.Styles.Muted.Render("  No matching commands")}
	}
	for len(body) < rows {
		body = append(body, "")
	}
	lines = append(lines, body...)
	count := m.c.Styles.Muted.Render(itoa(p.list.len()) + " of " + itoa(len(p.items)))
	lines = append(lines, "", count)
	return m.modalBox("Command palette", strings.Join(lines, "\n"), bw, len(lines)+frameH)
}

func bk(b key.Binding) string { return b.Help().Key }

// paletteItems builds every command.
func (m *model) paletteItems() []paletteItem {
	k := m.c.Keys
	var items []paletteItem
	for _, r := range m.recent {
		route := r.route
		items = append(items, paletteItem{title: r.title, kind: "recent", run: func(m *model) tea.Cmd {
			m.setFocus(focusMain)
			return m.navigate(route)
		}})
	}
	jr := jumpRoutes()
	for _, route := range topLevelOrder {
		route := msg.Route{Page: route}
		hintKey := ""
		for i, j := range jr {
			if j.Page == route.Page {
				hintKey = itoa(i + 1)
			}
		}
		switch route.Page {
		case msg.PageSearch:
			hintKey = bk(k.Search)
		case msg.PageQueue:
			hintKey = bk(k.QueueView)
		case msg.PageNowPlaying:
			hintKey = bk(k.NowPlaying)
		case msg.PageDevice:
			hintKey = bk(k.DeviceView)
		}
		items = append(items, paletteItem{title: "Go to " + pageName(route), kind: "page", hint: hintKey,
			run: func(m *model) tea.Cmd { m.setFocus(focusMain); return m.navigate(route) }})
	}
	items = append(items, m.songPaletteItems()...)
	act := func(title string, b key.Binding, run func(m *model) tea.Cmd) {
		items = append(items, paletteItem{title: title, kind: "action", hint: bk(b), run: run})
	}
	act("Play / Pause", k.PlayPause, func(m *model) tea.Cmd { return m.playPause() })
	act("Next track", k.Next, func(m *model) tea.Cmd {
		return m.playerCmd("skip to next track", func(ctx context.Context, p backend.Player) error { return p.Next(ctx) })
	})
	act("Previous track", k.Prev, func(m *model) tea.Cmd {
		return m.playerCmd("skip to previous track", func(ctx context.Context, p backend.Player) error { return p.Prev(ctx) })
	})
	act("Seek forward", k.SeekFwd, func(m *model) tea.Cmd { return m.seekBy(m.c.SeekStep) })
	act("Seek backward", k.SeekBack, func(m *model) tea.Cmd { return m.seekBy(-m.c.SeekStep) })
	act("Volume up", k.VolUp, func(m *model) tea.Cmd { return m.setVolume(m.c.State.Volume + m.c.VolumeStep) })
	act("Volume down", k.VolDown, func(m *model) tea.Cmd { return m.setVolume(m.c.State.Volume - m.c.VolumeStep) })
	act("Mute / unmute", k.Mute, func(m *model) tea.Cmd { return m.toggleMute() })
	act("Toggle shuffle", k.Shuffle, func(m *model) tea.Cmd { return m.toggleShuffle() })
	act("Cycle repeat mode", k.Repeat, func(m *model) tea.Cmd { return m.cycleRepeat() })
	act("Like / unlike playing track", k.LikeCurrent, func(m *model) tea.Cmd { return m.likeCurrent() })
	act("Go to playing album / playlist", k.GoCurrentContext, func(m *model) tea.Cmd { return m.goCurrentContext() })
	act("Activate this device", key.Binding{}, func(m *model) tea.Cmd { return m.activateDevice() })
	act("Refresh playback state", key.Binding{}, func(m *model) tea.Cmd {
		return m.playerCmd("refresh playback state", func(ctx context.Context, p backend.Player) error {
			if err := p.RefreshState(ctx); err != nil {
				return err
			}
			return p.RefreshQueue(ctx, 50)
		})
	})
	act("Refresh playlists", key.Binding{}, func(m *model) tea.Cmd {
		m.plLoading = false
		return tea.Batch(m.loadPlaylists(), m.loadMe())
	})
	act("Toggle sidebar", toggleSidebarKey, func(m *model) tea.Cmd {
		m.sidebarOff = !m.sidebarOff
		if !m.sidebarVisible() {
			m.setFocus(focusMain)
		}
		return nil
	})
	act("Toggle cover art", key.Binding{}, func(m *model) tea.Cmd {
		m.c.CoverArt = !m.c.CoverArt
		state := "off"
		if m.c.CoverArt {
			state = "on"
		}
		return msg.Toast(msg.ToastInfo, "Cover art "+state)
	})
	act("Next theme", k.Theme, func(m *model) tea.Cmd { return m.cycleTheme() })
	act("Keyboard shortcuts", k.Help, func(m *model) tea.Cmd { return m.openOverlay(newHelp(m)) })
	act("Quit spotui", k.Quit, func(m *model) tea.Cmd { return tea.Quit })

	for _, name := range theme.Names() {
		name := name
		h := ""
		if name == m.themeName {
			h = m.c.Icons.Check
		}
		items = append(items, paletteItem{title: "Theme: " + name, kind: "theme", hint: h,
			run: func(m *model) tea.Cmd { return m.setTheme(name) }})
	}
	for _, name := range []string{"unicode", "nerd", "ascii"} {
		name := name
		h := ""
		if name == m.iconsName {
			h = m.c.Icons.Check
		}
		items = append(items, paletteItem{title: "Icons: " + name, kind: "icons", hint: h,
			run: func(m *model) tea.Cmd { return m.setIcons(name) }})
	}
	for _, pl := range m.playlists {
		route := msg.Route{Page: msg.PagePlaylist, ID: pl.ID, Name: pl.Name}
		items = append(items, paletteItem{title: "Playlist: " + pl.Name, kind: "playlist", run: func(m *model) tea.Cmd {
			m.setFocus(focusMain)
			c1 := m.navigate(msg.Route{Page: msg.PagePlaylists})
			return tea.Batch(c1, m.navigate(route))
		}})
	}
	return items
}

// activateDevice transfers playback to this Soloist device.
func (m *model) activateDevice() tea.Cmd {
	name := m.c.Auth.DeviceName
	if name == "" && m.c.Player != nil {
		name = m.info.DeviceName
	}
	return tea.Batch(
		m.playerCmd("activate this device", func(ctx context.Context, p backend.Player) error { return p.Activate(ctx) }),
		msg.Toast(msg.ToastInfo, "Activating "+nameOr(name, "this device")+"…"),
	)
}
