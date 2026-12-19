package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/msg"
)

var (
	spinUnicode = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinASCII   = []string{"|", "/", "-", "\\"}
)

// spinner returns the current spinner frame.
func (m *model) spinner() string {
	frames := spinUnicode
	if m.iconsName == "ascii" {
		frames = spinASCII
	}
	return frames[m.frame%len(frames)]
}

// connectingTooLong reports whether Soloist has been unreachable for > 3s.
func (m *model) connectingTooLong() bool {
	if m.c.Player == nil || m.c.Conn == soloist.ConnConnected || m.c.Conn == soloist.ConnClosed {
		return false
	}
	return m.now().Sub(m.connSince) > 3*time.Second
}

// routeIcon picks a glyph for a route.
func (m *model) routeIcon(k msg.PageKind) string {
	ic := m.c.Icons
	switch k {
	case msg.PageHome:
		return ic.Home
	case msg.PageSearch:
		return ic.Search
	case msg.PageQueue:
		return ic.Queue
	case msg.PageNowPlaying:
		return ic.Music
	case msg.PageLiked:
		return ic.Liked
	case msg.PageRecent:
		return ic.Recent
	case msg.PageTop:
		return ic.Top
	case msg.PageAlbums, msg.PageAlbum:
		return ic.Album
	case msg.PageArtists, msg.PageArtist:
		return ic.Artist
	case msg.PagePlaylists, msg.PagePlaylist:
		return ic.Playlist
	case msg.PageDevice:
		return ic.Device
	case msg.PageRadio:
		return ic.Radio
	case msg.PageProfile:
		return ic.User
	}
	return ic.Dot
}

func (m *model) entryTitle(e *navEntry) string {
	t := ""
	if e.page != nil {
		t = e.page.Title()
	}
	if strings.TrimSpace(t) == "" {
		t = pageName(e.route)
	}
	return t
}

// viewHeader renders the breadcrumb line with connection/user status.
func (m *model) viewHeader(w int) string {
	s := m.c.Styles
	right := m.headerStatus()
	rw := lipgloss.Width(right)

	var crumbs []string
	for i, e := range m.stack {
		t := m.entryTitle(e)
		if i == len(m.stack)-1 {
			crumbs = append(crumbs, s.Title.Render(t))
		} else {
			crumbs = append(crumbs, s.Muted.Render(t))
		}
	}
	icon := ""
	if e := m.active(); e != nil {
		icon = s.Accent.Render(m.routeIcon(e.route.Page)) + " "
	}
	sep := s.Muted.Render(" " + m.c.Icons.Arrow + " ")
	avail := w - rw - 3 - lipgloss.Width(icon)
	left := strings.Join(crumbs, sep)
	// drop leading crumbs until it fits
	for len(crumbs) > 1 && lipgloss.Width(left) > avail {
		crumbs = crumbs[1:]
		left = s.Muted.Render("…") + sep + strings.Join(crumbs, sep)
	}
	if lipgloss.Width(left) > avail {
		left = truncate(left, max(1, avail))
	}
	if len(m.stack) > 1 {
		left += s.Muted.Render("  " + m.c.Keys.Back.Help().Key + " back")
		if lipgloss.Width(left) > avail {
			left = truncate(left, max(1, avail))
		}
	}
	left = " " + icon + left
	gap := w - lipgloss.Width(left) - rw - 1
	if gap < 1 {
		// not enough room: right status wins only if the left is tiny
		return fitLine(left, w)
	}
	return fitLine(left+strings.Repeat(" ", gap)+right+" ", w)
}

// headerStatus is the right part of the header: connection + user.
func (m *model) headerStatus() string {
	s := m.c.Styles
	ic := m.c.Icons
	var parts []string
	if m.c.Player != nil {
		switch m.c.Conn {
		case soloist.ConnConnected:
			name := m.c.Auth.DeviceName
			if name == "" {
				name = m.info.DeviceName
			}
			if name == "" {
				name = "Soloist"
			}
			if !m.c.Auth.LoggedIn && !m.opts.Demo && m.info.Backend != "demo" {
				parts = append(parts, s.Warning.Render(ic.Warning+" "+name+" · not paired"))
			} else {
				parts = append(parts, s.Success.Render(ic.Connected)+" "+s.Subtitle.Render(name))
			}
		case soloist.ConnConnecting:
			parts = append(parts, s.Warning.Render(m.spinner()+" connecting"))
		case soloist.ConnDisconnected:
			parts = append(parts, s.Error.Render(ic.Disconnected)+" "+s.Warning.Render(m.spinner()+" reconnecting"))
		default:
			parts = append(parts, s.Error.Render(ic.Disconnected+" offline"))
		}
	}
	if m.meLoaded {
		parts = append(parts, s.Muted.Render("@")+s.Subtitle.Render(m.me.Name()))
	}
	return strings.Join(parts, s.Muted.Render("  │  "))
}

// hint is one footer key hint.
type hint struct{ key, desc string }

func bindingHint(b key.Binding) hint { return hint{b.Help().Key, b.Help().Desc} }

// footerHints returns context-sensitive hints, most important first.
func (m *model) footerHints() []hint {
	k := m.c.Keys
	if m.overlay != nil {
		return m.overlay.Hints(m)
	}
	if m.capturing() {
		return []hint{{"esc", "done"}, {"enter", "submit"}, bindingHint(k.Palette), {"ctrl+c", "quit"}}
	}
	if m.focus == focusSidebar {
		return []hint{{"↑↓", "move"}, {"enter", "open"}, {"tab", "to page"}, {"1-9", "jump"},
			bindingHint(k.PlayPause), bindingHint(k.Help), bindingHint(k.Quit)}
	}
	hs := []hint{bindingHint(k.PlayPause), {"n/p", "next/prev"}, {",/.", "seek"}, {"-/+", "volume"}}
	if len(m.stack) > 1 {
		hs = append([]hint{{"esc", "back"}}, hs...)
	}
	hs = append(hs, bindingHint(k.Search), hint{":", "palette"}, bindingHint(k.Help), bindingHint(k.Quit))
	return hs
}

func (m *model) renderHints(hs []hint, w int) string {
	s := m.c.Styles
	sep := s.HelpSep.Render(" · ")
	if strings.TrimSpace(sep) == "" || sep == " · " {
		sep = s.Muted.Render(" · ")
	}
	out := ""
	for i, h := range hs {
		part := s.HelpKey.Render(h.key) + " " + s.HelpDesc.Render(h.desc)
		if lipgloss.Width(h.key) > 0 && !hasColor(s.HelpKey.GetForeground()) {
			part = s.Accent.Render(h.key) + " " + s.Muted.Render(h.desc)
		}
		next := out
		if i > 0 {
			next += sep
		}
		next += part
		if lipgloss.Width(next) > w {
			break
		}
		out = next
	}
	return out
}

// viewFooter renders the one-line status / help footer.
func (m *model) viewFooter(w int) string {
	s := m.c.Styles
	var right []string
	if m.statusText != "" {
		st := s.Muted
		switch m.statusLevel {
		case msg.ToastError:
			st = s.Error
		case msg.ToastWarning:
			st = s.Warning
		}
		right = append(right, st.Render(truncate(m.statusText, max(10, w/3))))
	}
	if m.opts.Demo {
		badge := s.Badge.Render(" DEMO ")
		if !hasColor(s.Badge.GetBackground()) {
			badge = lipgloss.NewStyle().Bold(true).Foreground(s.Palette.Base).Background(s.Palette.Accent2).Render(" DEMO ")
		}
		right = append(right, badge)
	}
	r := strings.Join(right, " ")
	rw := lipgloss.Width(r)

	left := " "
	if m.layout.bar.h == 0 && !m.c.State.Item.IsZero() {
		// bar hidden: compact now playing
		ic := m.c.Icons.Pause
		if m.c.State.Playing() {
			ic = m.c.Icons.Play
		}
		np := ic + " " + m.c.State.Item.Name()
		if a := m.c.State.Item.CreatorNames(); len(a) > 0 {
			np += " · " + strings.Join(a, ", ")
		}
		left += s.Accent.Render(truncate(np, max(10, w/2))) + s.Muted.Render("  ")
	}
	left += m.renderHints(m.footerHints(), max(0, w-lipgloss.Width(left)-rw-2))
	gap := w - lipgloss.Width(left) - rw - 1
	line := left
	if gap >= 1 && rw > 0 {
		line += strings.Repeat(" ", gap) + r + " "
	}
	line = fitLine(line, w)
	st := s.StatusBar.UnsetWidth().UnsetMaxWidth().UnsetPadding().UnsetMargins().UnsetBorderStyle()
	return fitLine(st.Render(line), w)
}

// hasColor reports whether c is a real colour (not lipgloss.NoColor).
func hasColor(c lipgloss.TerminalColor) bool {
	if c == nil {
		return false
	}
	_, none := c.(lipgloss.NoColor)
	return !none
}
