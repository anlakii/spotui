package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// overlay is a modal drawn centred over the UI. It receives every key
// while open. Update returns nil to close.
type overlay interface {
	Init(m *model) tea.Cmd
	Update(m *model, msg tea.Msg) (overlay, tea.Cmd)
	// View renders the modal box (not the whole screen) for a w x h screen.
	View(m *model, w, h int) string
	Hints(m *model) []hint
}

// modalStyle returns Styles.Modal, or a sensible bordered fallback when
// the theme leaves it unset.
func (m *model) modalStyle() lipgloss.Style {
	st := m.c.Styles.Modal
	if st.GetBorderStyle() == (lipgloss.Border{}) {
		st = st.Border(lipgloss.RoundedBorder()).BorderForeground(m.c.Styles.Palette.Accent)
	}
	if st.GetHorizontalPadding() == 0 {
		st = st.Padding(0, 1)
	}
	return st
}

// modalBox renders content in the modal style at outer size w x h with an
// optional title in the border.
func (m *model) modalBox(title, content string, w, h int) string {
	t := ""
	if title != "" {
		t = m.c.Styles.Accent.Bold(true).Render(title)
	}
	return titledBox(m.modalStyle(), t, content, w, h)
}

// ---------------------------------------------------------------------------
// help overlay

type helpOverlay struct {
	offset int
	maxOff int
}

func newHelp(*model) *helpOverlay { return &helpOverlay{} }

func (h *helpOverlay) Init(*model) tea.Cmd { return nil }

func (h *helpOverlay) Hints(m *model) []hint {
	return []hint{{"↑↓", "scroll"}, {"any key", "close"}}
}

func (h *helpOverlay) Update(m *model, tm tea.Msg) (overlay, tea.Cmd) {
	km := m.c.Keys
	switch t := tm.(type) {
	case tea.KeyMsg:
		switch {
		case keyMatches(t, km.Up):
			h.offset--
		case keyMatches(t, km.Down):
			h.offset++
		case keyMatches(t, km.PageUp, km.HalfUp):
			h.offset -= 10
		case keyMatches(t, km.PageDown, km.HalfDown):
			h.offset += 10
		case keyMatches(t, km.Top):
			h.offset = 0
		case keyMatches(t, km.Bottom):
			h.offset = h.maxOff
		default:
			return nil, nil
		}
		h.offset = max(0, min(h.offset, h.maxOff))
	case tea.MouseMsg:
		if t.Action != tea.MouseActionPress {
			break
		}
		switch t.Button {
		case tea.MouseButtonWheelUp:
			h.offset = max(0, h.offset-3)
		case tea.MouseButtonWheelDown:
			h.offset = min(h.maxOff, h.offset+3)
		default:
			return nil, nil
		}
	}
	return h, nil
}

type helpGroup struct {
	title string
	binds []key.Binding
}

func (m *model) helpGroups() []helpGroup {
	k := m.c.Keys
	jump := key.NewBinding(key.WithKeys("1"), key.WithHelp("1-9", "jump to sidebar entry"))
	return []helpGroup{
		{"Playback", k.PlaybackHelp()},
		{"Navigation", []key.Binding{k.Up, k.Down, k.Left, k.Right, k.PageUp, k.PageDown, k.HalfUp, k.HalfDown,
			k.Top, k.Bottom, k.Enter, k.Back, k.PrevTab, k.NextTab, k.Filter, k.FocusNext, k.FocusPrev, jump}},
		{"Actions", []key.Binding{k.PlaySelected, k.PlayContext, k.Queue, k.Like, k.AddToPlaylist,
			k.GoAlbum, k.GoArtist, k.CopyLink, k.Refresh}},
		{"App", append(k.AppHelp(), toggleSidebarKey)},
	}
}

// renderGroup renders one column of bindings.
func (m *model) renderGroup(g helpGroup) []string {
	s := m.c.Styles
	keyW, descW := 0, 0
	seen := map[string]bool{}
	var binds []key.Binding
	for _, b := range g.binds {
		hk := b.Help().Key
		if hk == "" || seen[hk+b.Help().Desc] {
			continue
		}
		seen[hk+b.Help().Desc] = true
		binds = append(binds, b)
		keyW = max(keyW, lipgloss.Width(hk))
		descW = max(descW, lipgloss.Width(b.Help().Desc))
	}
	keySt := s.HelpKey
	if !hasColor(keySt.GetForeground()) {
		keySt = s.Accent
	}
	descSt := s.HelpDesc
	if !hasColor(descSt.GetForeground()) {
		descSt = lipgloss.NewStyle().Foreground(s.Palette.Subtext)
	}
	title := s.Accent2.Bold(true)
	if !hasColor(title.GetForeground()) {
		title = s.Accent.Bold(true)
	}
	out := []string{title.Render(g.title), s.Muted.Render(strings.Repeat("─", keyW+2+descW))}
	for _, b := range binds {
		hk := b.Help().Key
		out = append(out, keySt.Render(hk)+strings.Repeat(" ", keyW-lipgloss.Width(hk)+2)+descSt.Render(b.Help().Desc))
	}
	return out
}

// joinColumns lays out blocks side by side with gap spaces.
func joinColumns(cols [][]string, gap int) []string {
	widths := make([]int, len(cols))
	rows := 0
	for i, c := range cols {
		for _, l := range c {
			widths[i] = max(widths[i], lipgloss.Width(l))
		}
		rows = max(rows, len(c))
	}
	out := make([]string, rows)
	for r := 0; r < rows; r++ {
		var b strings.Builder
		for i, c := range cols {
			l := ""
			if r < len(c) {
				l = c[r]
			}
			b.WriteString(l)
			if i < len(cols)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-lipgloss.Width(l)+gap))
			}
		}
		out[r] = b.String()
	}
	return out
}

func blockWidth(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l))
	}
	return w
}

func (h *helpOverlay) View(m *model, w, ht int) string {
	var cols [][]string
	for _, g := range m.helpGroups() {
		cols = append(cols, m.renderGroup(g))
	}
	st := m.modalStyle()
	frameW, frameH := st.GetHorizontalFrameSize(), st.GetVerticalFrameSize()
	maxInner := w - 4 - frameW

	var lines []string
	if all := joinColumns(cols, 4); blockWidth(all) <= maxInner {
		lines = all
	} else if len(cols) == 4 {
		top := joinColumns([][]string{cols[0], cols[1]}, 4)
		bot := joinColumns([][]string{cols[2], cols[3]}, 4)
		if blockWidth(top) <= maxInner && blockWidth(bot) <= maxInner {
			lines = append(append(top, ""), bot...)
		}
	}
	if lines == nil {
		for i, c := range cols {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, c...)
		}
	}
	footer := m.c.Styles.Muted.Render("↑↓ scroll · any other key closes")
	innerW := min(maxInner, max(blockWidth(lines), lipgloss.Width(footer)))
	maxBody := max(1, ht-4-frameH-2)
	h.maxOff = max(0, len(lines)-maxBody)
	h.offset = max(0, min(h.offset, h.maxOff))
	body := lines[h.offset:]
	if len(body) > maxBody {
		body = body[:maxBody]
	}
	content := strings.Join(body, "\n") + "\n\n" + footer
	if h.maxOff > 0 {
		content = strings.Join(body, "\n") + "\n\n" + footer + m.c.Styles.Muted.Render("  "+itoa(h.offset+1)+"/"+itoa(h.maxOff+1))
	}
	bh := len(body) + 2 + frameH
	return m.modalBox("Keyboard shortcuts", content, innerW+frameW, bh)
}
