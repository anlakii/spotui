package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// Minimum usable terminal size.
const (
	minWidth  = 40
	minHeight = 12
	// sidebarAutoHide hides the sidebar below this width.
	sidebarAutoHide = 80
)

type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool {
	return r.w > 0 && r.h > 0 && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// layout is the screen split, in absolute cells.
type layout struct {
	tooSmall bool
	sidebar  rect // w == 0 when hidden
	header   rect // breadcrumb line above the main panel
	main     rect // bordered main panel
	inner    rect // inside the main panel (banner + page)
	page     rect // page area (absolute)
	bar      rect // h == 0 when hidden
	footer   rect
}

func (m *model) sidebarVisible() bool {
	return !m.sidebarOff && m.c.Width >= sidebarAutoHide
}

func (m *model) sidebarWidth() int {
	switch {
	case m.c.Width >= 140:
		return 32
	case m.c.Width >= 110:
		return 28
	}
	return 26
}

func (m *model) computeLayout() layout {
	W, H := m.c.Width, m.c.Height
	var l layout
	if W < minWidth || H < minHeight {
		l.tooSmall = true
		return l
	}
	barH := m.bar.Height()
	if barH < 0 {
		barH = 0
	}
	// Keep at least 6 rows for the body; drop the bar otherwise (the
	// footer then shows a compact now-playing line).
	if H-barH-1 < 6 {
		barH = 0
	}
	bodyH := H - barH - 1
	l.footer = rect{0, H - 1, W, 1}
	l.bar = rect{0, bodyH, W, barH}

	x := 0
	if m.sidebarVisible() {
		sw := m.sidebarWidth()
		l.sidebar = rect{0, 0, sw, bodyH}
		x = sw
	}
	mw := W - x
	l.header = rect{x, 0, mw, 1}
	l.main = rect{x, 1, mw, bodyH - 1}
	st := m.mainPanelStyle(false)
	fl, ft := st.GetMarginLeft()+st.GetBorderLeftSize()+st.GetPaddingLeft(), st.GetMarginTop()+st.GetBorderTopSize()+st.GetPaddingTop()
	l.inner = rect{
		x: l.main.x + fl, y: l.main.y + ft,
		w: max(0, l.main.w-st.GetHorizontalFrameSize()),
		h: max(0, l.main.h-st.GetVerticalFrameSize()),
	}
	l.page = l.inner
	return l
}

// pageSize returns the size a page gets, taking its banner into account.
func (m *model) pageSize(e *navEntry) (int, int) {
	l := m.layout
	if !m.ready {
		return 0, 0
	}
	if l.inner.w == 0 && !l.tooSmall {
		l = m.computeLayout()
	}
	h := l.inner.h - m.bannerHeight(e.route, l.inner.w)
	return max(1, l.inner.w), max(1, h)
}

// pageRect is the absolute rect of the active page.
func (m *model) pageRect() rect {
	l := m.layout
	r := l.inner
	if e := m.active(); e != nil {
		bh := m.bannerHeight(e.route, r.w)
		r.y += bh
		r.h -= bh
	}
	return r
}

// banners returns notice lines shown above the page (library missing on
// Home, slow Soloist connection).
func (m *model) banners(r msg.Route, w int) []string {
	var out []string
	s := m.c.Styles
	ic := m.c.Icons
	if m.c.Library == nil && r.Page == msg.PageHome {
		text := "Spotify library unavailable"
		if m.opts.LibraryError != "" {
			text += ": " + m.opts.LibraryError
		}
		out = append(out, s.Warning.Render(truncate(ic.Warning+" "+text, w)))
		out = append(out, s.Muted.Render(truncate("  Playback controls still work. Browsing and search need a Web API login.", w)))
	}
	if m.connectingTooLong() {
		addr := ""
		if m.c.Player != nil {
			addr = m.info.WSAddr
		}
		text := m.spinner() + " Connecting to Soloist"
		if addr != "" {
			text += " at " + addr
		}
		text += "…"
		if m.c.Conn == soloist.ConnDisconnected {
			text = m.spinner() + " Lost connection to Soloist, retrying…"
		}
		hint := "  Press " + m.c.Keys.DeviceView.Help().Key + " for device status and daemon logs."
		out = append(out, s.Warning.Render(truncate(text, w)), s.Muted.Render(truncate(hint, w)))
	}
	return out
}

func (m *model) bannerHeight(r msg.Route, w int) int {
	n := 0
	if m.c.Library == nil && r.Page == msg.PageHome {
		n += 2
	}
	if m.connectingTooLong() {
		n += 2
	}
	if n == 0 {
		return 0
	}
	return n + 1 // blank separator
}

// View renders exactly Width x Height cells.
func (m *model) View() string {
	W, H := m.c.Width, m.c.Height
	if !m.ready || W <= 0 || H <= 0 {
		return ""
	}
	l := m.layout
	if l.tooSmall || (l.main.w == 0 && l.footer.w == 0) {
		return m.paint(m.viewTooSmall(W, H))
	}

	var rows []string
	bodyH := l.main.y + l.main.h

	var side []string
	if l.sidebar.w > 0 {
		side = strings.Split(m.sidebar.view(m, l.sidebar.w, l.sidebar.h), "\n")
	}
	mainCol := strings.Split(m.viewHeader(l.header.w)+"\n"+m.viewMain(l), "\n")
	for i := 0; i < bodyH; i++ {
		line := ""
		if i < len(side) {
			line = side[i]
		}
		if i < len(mainCol) {
			line += mainCol[i]
		}
		rows = append(rows, line)
	}
	if l.bar.h > 0 {
		rows = append(rows, strings.Split(fit(m.bar.View(), W, l.bar.h), "\n")...)
	}
	rows = append(rows, m.viewFooter(W))
	out := fit(strings.Join(rows, "\n"), W, H)

	// toasts: top-right of the main area
	if !m.toasts.Empty() {
		tw := min(48, max(20, l.main.w-4))
		if tv := m.toasts.View(tw); tv != "" {
			vw := lipgloss.Width(tv)
			x := l.main.x + l.main.w - vw - 2
			if x < 0 {
				x = 0
			}
			out = place(out, tv, x, l.main.y+1)
		}
	}
	// modal overlay
	if m.overlay != nil {
		ov := m.overlay.View(m, W, H)
		if ov != "" {
			out = dim(out, m.c.Styles.Muted)
			out = placeCenter(out, ov, W, H)
			out = fit(out, W, H)
		}
	}
	return m.paint(out)
}

// paint fills the palette's background behind the whole frame for light
// themes, so they stay readable on a dark terminal (and vice versa).
func (m *model) paint(frame string) string {
	if p := m.c.Styles.Palette; p.Light {
		return theme.FillBackground(frame, p.Base)
	}
	return frame
}

func (m *model) viewTooSmall(W, H int) string {
	s := m.c.Styles
	lines := []string{
		s.Accent.Bold(true).Render("Terminal too small"),
		s.Muted.Render(itoa(W) + "×" + itoa(H) + " — need " + itoa(minWidth) + "×" + itoa(minHeight)),
	}
	var b strings.Builder
	top := max(0, (H-len(lines))/2)
	for i := 0; i < top; i++ {
		b.WriteByte('\n')
	}
	for i, ln := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		pad := max(0, (W-lipgloss.Width(ln))/2)
		b.WriteString(strings.Repeat(" ", pad) + ln)
	}
	return fit(b.String(), W, H)
}

// viewMain renders the bordered main panel with banner and page.
func (m *model) viewMain(l layout) string {
	st := m.mainPanelStyle(m.focus == focusMain)
	var content string
	if e := m.active(); e != nil {
		bl := m.banners(e.route, l.inner.w)
		var parts []string
		if len(bl) > 0 {
			parts = append(parts, bl...)
			parts = append(parts, "")
		}
		pw, ph := m.pageSize(e)
		parts = append(parts, fit(e.page.View(), pw, ph))
		content = strings.Join(parts, "\n")
	}
	return box(st, content, l.main.w, l.main.h)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// mainPanelStyle is the main panel's style; when the theme gives panels
// no horizontal padding, one column is added on each side.
func (m *model) mainPanelStyle(focused bool) lipgloss.Style {
	st := m.c.Styles.Panel
	if focused {
		st = m.c.Styles.PanelFocused
	}
	if st.GetPaddingLeft() == 0 && st.GetPaddingRight() == 0 {
		st = st.PaddingLeft(1).PaddingRight(1)
	}
	return st
}
