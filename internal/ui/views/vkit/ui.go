package vkit

import (
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// NotLoggedInText is shown by pages that need the Web API.
const NotLoggedInText = "Not logged in to Spotify — run `spotui login`"

var zeroStyles = &theme.Styles{}

// St returns c.Styles, or empty styles when unset.
func St(c *common.Common) *theme.Styles {
	if c == nil || c.Styles == nil {
		return zeroStyles
	}
	return c.Styles
}

// Ic returns the icon set, falling back to Unicode when empty.
func Ic(c *common.Common) icons.Set {
	if c == nil || c.Icons.Heart == "" {
		return icons.Unicode()
	}
	return c.Icons
}

// Km returns the keymap, falling back to the default.
func Km(c *common.Common) keys.KeyMap {
	if c == nil || len(c.Keys.Up.Keys()) == 0 {
		return keys.Default()
	}
	return c.Keys
}

// Palette shortcuts --------------------------------------------------------

// MutedStyle is secondary/hint text.
func MutedStyle(st *theme.Styles) lipgloss.Style {
	return Inline(Or(st.Muted, Fg(st.Palette.Muted)))
}

// SubStyle is secondary text (artists, albums).
func SubStyle(st *theme.Styles) lipgloss.Style {
	if HasColor(st.Palette.Subtext) {
		return Fg(st.Palette.Subtext)
	}
	return Inline(Or(st.Subtitle, st.Muted))
}

// TextStyle is primary text.
func TextStyle(st *theme.Styles) lipgloss.Style {
	if HasColor(st.Palette.Text) {
		return Fg(st.Palette.Text)
	}
	return Inline(st.Text)
}

// AccentStyle is the brand accent.
func AccentStyle(st *theme.Styles) lipgloss.Style {
	return Inline(Or(st.Accent, Fg(st.Palette.Accent)))
}

// TitleStyle is a bold page/section title.
func TitleStyle(st *theme.Styles) lipgloss.Style {
	return Inline(Or(st.Title, lipgloss.NewStyle().Bold(true).Foreground(st.Palette.Text)))
}

// BadgeStyle renders small uppercase badges ("ALBUM").
func BadgeStyle(st *theme.Styles) lipgloss.Style {
	return Inline(Or(st.Badge, lipgloss.NewStyle().Bold(true).Foreground(st.Palette.Accent2)))
}

// Badge renders a badge label.
func Badge(st *theme.Styles, s string) string { return BadgeStyle(st).Render(s) }

// Rule renders a horizontal rule of w cells.
func Rule(st *theme.Styles, w int) string {
	if w <= 0 {
		return ""
	}
	c := st.Palette.Border
	if !HasColor(c) {
		c = st.Palette.Muted
	}
	return Fg(c).Render(strings.Repeat("─", w))
}

// Heading renders "Title ────────" filling w cells; right is an optional
// muted note shown at the end of the rule.
func Heading(st *theme.Styles, title, right string, w int) string {
	if w <= 0 {
		return ""
	}
	t := TitleStyle(st).Render(Trunc(title, w))
	tw := Width(t)
	if tw >= w-2 {
		return PadRight(t, w)
	}
	rest := w - tw - 1
	r := ""
	if right != "" {
		r = MutedStyle(st).Render(Trunc(right, max(rest-4, 0)))
	}
	ruleW := rest - Width(r)
	if r != "" {
		ruleW--
	}
	out := t + " " + Rule(st, max(ruleW, 0))
	if r != "" {
		out += " " + r
	}
	return PadRight(out, w)
}

// Tabs renders a row of tab chips with the active one highlighted.
func Tabs(st *theme.Styles, labels []string, active int, w int) string {
	act := Inline(Or(st.TabActive, lipgloss.NewStyle().Bold(true).
		Foreground(st.Palette.Base).Background(st.Palette.Accent)))
	ina := Inline(Or(st.Tab, lipgloss.NewStyle().Foreground(st.Palette.Subtext).Background(st.Palette.Surface)))
	parts := make([]string, len(labels))
	for i, l := range labels {
		if i == active {
			parts[i] = act.Render(" " + l + " ")
		} else {
			parts[i] = ina.Render(" " + l + " ")
		}
	}
	return Trunc(strings.Join(parts, " "), w)
}

// HelpLine renders "key desc · key desc" hints for bindings.
func HelpLine(st *theme.Styles, w int, items ...HelpItem) string {
	ks := Inline(Or(st.HelpKey, lipgloss.NewStyle().Foreground(st.Palette.Subtext).Bold(true)))
	ds := Inline(Or(st.HelpDesc, Fg(st.Palette.Muted)))
	sep := MutedStyle(st).Render(" · ")
	var parts []string
	used := 0
	for _, it := range items {
		if it.Key == "" {
			continue
		}
		p := ks.Render(it.Key) + " " + ds.Render(it.Desc)
		pw := Width(p)
		if used > 0 {
			pw += 3
		}
		if used+pw > w {
			break
		}
		used += pw
		parts = append(parts, p)
	}
	return strings.Join(parts, sep)
}

// HelpItem is one key hint.
type HelpItem struct{ Key, Desc string }

// H builds a hint from a binding, with an optional description override.
func H(b key.Binding, desc string) HelpItem {
	k := b.Help().Key
	if k == "" && len(b.Keys()) > 0 {
		k = b.Keys()[0]
	}
	if desc == "" {
		desc = b.Help().Desc
	}
	return HelpItem{Key: k, Desc: desc}
}

// Spinner frames, advanced on msg.TickMsg.
var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Spinner returns the spinner glyph for frame.
func Spinner(frame int) string {
	if frame < 0 {
		frame = -frame
	}
	return spinFrames[frame%len(spinFrames)]
}

// State renders a centred empty/info state in a w x h block.
func State(st *theme.Styles, glyph, title, hint string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	var lines []string
	if glyph != "" {
		lines = append(lines, Center(AccentStyle(st).Render(glyph), w), "")
	}
	if title != "" {
		for _, l := range Wrap(title, max(w-4, 1), 2) {
			lines = append(lines, Center(TitleStyle(st).Render(l), w))
		}
	}
	if hint != "" {
		for _, l := range Wrap(hint, max(w-6, 1), 3) {
			lines = append(lines, Center(MutedStyle(st).Render(l), w))
		}
	}
	top := 0
	if h > len(lines) {
		top = (h - len(lines)) / 3
	}
	out := make([]string, 0, h)
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	out = append(out, lines...)
	return FitLines(out, w, h)
}

// Loading renders a centred "⠋ Loading…" state.
func Loading(st *theme.Styles, frame int, label string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if label == "" {
		label = "Loading…"
	}
	line := AccentStyle(st).Render(Spinner(frame)) + " " + MutedStyle(st).Render(label)
	out := make([]string, 0, h)
	for i := 0; i < max(h/3, 0); i++ {
		out = append(out, "")
	}
	out = append(out, Center(line, w))
	return FitLines(out, w, h)
}

// ErrorState renders a load error with a retry hint.
func ErrorState(st *theme.Styles, ic icons.Set, km keys.KeyMap, what string, err error, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	hint := msg
	if k := km.Refresh.Help().Key; k != "" {
		hint = JoinNonEmpty(" — ", msg, "press "+k+" to retry")
	}
	errStyle := Inline(Or(st.Error, Fg(st.Palette.Error)))
	glyph := errStyle.Render(ic.Error)
	var lines []string
	lines = append(lines, Center(glyph, w), "")
	lines = append(lines, Center(TitleStyle(st).Render(Trunc("Couldn't "+what, max(w-4, 1))), w))
	for _, l := range Wrap(hint, max(w-6, 1), 3) {
		lines = append(lines, Center(MutedStyle(st).Render(l), w))
	}
	out := make([]string, 0, h)
	for i := 0; i < max((h-len(lines))/3, 0); i++ {
		out = append(out, "")
	}
	out = append(out, lines...)
	return FitLines(out, w, h)
}

// NotLoggedIn renders the "not logged in" state.
func NotLoggedIn(st *theme.Styles, ic icons.Set, w, h int) string {
	return State(st, ic.Disconnected, "Not logged in to Spotify", "Run `spotui login` to browse your library, search and see your playlists.", w, h)
}

// Scrollbar returns height one-cell strings for a scrollbar.
func Scrollbar(st *theme.Styles, total, visible, offset, height int, focused bool) []string {
	out := make([]string, max(height, 0))
	if height <= 0 {
		return out
	}
	if total <= visible || visible <= 0 {
		for i := range out {
			out[i] = " "
		}
		return out
	}
	size := max(1, height*visible/total)
	if size > height {
		size = height
	}
	maxOff := total - visible
	pos := 0
	if maxOff > 0 {
		pos = (height - size) * min(offset, maxOff) / maxOff
	}
	tc := st.Palette.Border
	if !HasColor(tc) {
		tc = st.Palette.Muted
	}
	thumbC := st.Palette.Muted
	if focused && HasColor(st.Palette.Accent) {
		thumbC = st.Palette.Accent
	}
	track, thumb := Fg(tc).Render("│"), Fg(thumbC).Render("┃")
	for i := range out {
		if i >= pos && i < pos+size {
			out[i] = thumb
		} else {
			out[i] = track
		}
	}
	return out
}

// ClampOffset returns the scroll offset that keeps cursor visible.
func ClampOffset(cursor, offset, visible, total int) int {
	if visible <= 0 {
		return 0
	}
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+visible {
		offset = cursor - visible + 1
	}
	if offset > total-visible {
		offset = total - visible
	}
	if offset < 0 {
		offset = 0
	}
	return offset
}

// Move applies a navigation key to cursor over n items with the given page
// size. ok is false when k is not a navigation key.
func Move(km keys.KeyMap, k tea.KeyMsg, cursor, n, page int) (int, bool) {
	if page < 1 {
		page = 1
	}
	switch {
	case key.Matches(k, km.Up):
		cursor--
	case key.Matches(k, km.Down):
		cursor++
	case key.Matches(k, km.PageUp):
		cursor -= page
	case key.Matches(k, km.PageDown):
		cursor += page
	case key.Matches(k, km.HalfUp):
		cursor -= max(page/2, 1)
	case key.Matches(k, km.HalfDown):
		cursor += max(page/2, 1)
	case key.Matches(k, km.Top):
		cursor = 0
	case key.Matches(k, km.Bottom):
		cursor = n - 1
	default:
		return cursor, false
	}
	if cursor >= n {
		cursor = n - 1
	}
	if cursor < 0 {
		cursor = 0
	}
	return cursor, true
}

// NewInput builds a themed single-line text input with a static cursor.
func NewInput(st *theme.Styles, prompt, placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = prompt
	ti.Placeholder = placeholder
	ti.PromptStyle = AccentStyle(st)
	ti.TextStyle = TextStyle(st)
	ti.PlaceholderStyle = MutedStyle(st)
	ti.Cursor.Style = AccentStyle(st)
	ti.Cursor.SetMode(cursor.CursorStatic)
	ti.CharLimit = 200
	return ti
}

// Highlight renders s with the runes at byte offsets idx styled hl and
// the rest styled base.
func Highlight(s string, idx []int, base, hl lipgloss.Style) string {
	if len(idx) == 0 {
		return base.Render(s)
	}
	set := make(map[int]bool, len(idx))
	for _, i := range idx {
		set[i] = true
	}
	var b strings.Builder
	var run strings.Builder
	runHL := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		if runHL {
			b.WriteString(hl.Render(run.String()))
		} else {
			b.WriteString(base.Render(run.String()))
		}
		run.Reset()
	}
	for i, r := range s {
		h := set[i]
		if h != runHL {
			flush()
			runHL = h
		}
		run.WriteRune(r)
	}
	flush()
	return b.String()
}

// SplitMatches splits byte offsets matched over a haystack made of fields
// joined by sep into per-field offsets.
func SplitMatches(idx []int, fields []string, sep string) [][]int {
	out := make([][]int, len(fields))
	if len(idx) == 0 {
		return out
	}
	sorted := append([]int(nil), idx...)
	sort.Ints(sorted)
	start := 0
	for fi, f := range fields {
		end := start + len(f)
		for _, i := range sorted {
			if i >= start && i < end {
				out[fi] = append(out[fi], i-start)
			}
		}
		start = end + len(sep)
	}
	return out
}

// ShiftMouse translates a mouse message vertically by -dy rows.
func ShiftMouse(m tea.MouseMsg, dx, dy int) tea.MouseMsg {
	m.X -= dx
	m.Y -= dy
	return m
}
