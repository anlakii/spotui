package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// devicePage shows Soloist / Connect device status and the daemon log.
type devicePage struct {
	c       *common.Common
	infoFn  func() backend.PlayerInfo
	logs    *logRing
	vp      viewport.Model
	w, h    int
	focused bool
	follow  bool
	logVer  int
	logW    int
}

func newDevicePage(c *common.Common, logs *logRing, info func() backend.PlayerInfo) *devicePage {
	return &devicePage{c: c, logs: logs, infoFn: info, vp: viewport.New(10, 3), follow: true, logVer: -1}
}

func (d *devicePage) Init() tea.Cmd    { return nil }
func (d *devicePage) Title() string    { return "Device" }
func (d *devicePage) Capturing() bool  { return false }
func (d *devicePage) Focus()           { d.focused = true }
func (d *devicePage) Blur()            { d.focused = false }
func (d *devicePage) SetSize(w, h int) { d.w, d.h = w, h }

func (d *devicePage) info() backend.PlayerInfo {
	if d.infoFn != nil {
		return d.infoFn()
	}
	if d.c.Player == nil {
		return backend.PlayerInfo{}
	}
	return d.c.Player.Info()
}

func (d *devicePage) Update(tm tea.Msg) (common.Page, tea.Cmd) {
	km := d.c.Keys
	switch t := tm.(type) {
	case tea.KeyMsg:
		switch {
		case keyMatches(t, km.Up):
			d.vp.ScrollUp(1)
			d.follow = false
		case keyMatches(t, km.Down):
			d.vp.ScrollDown(1)
			d.follow = d.vp.AtBottom()
		case keyMatches(t, km.PageUp):
			d.vp.PageUp()
			d.follow = false
		case keyMatches(t, km.PageDown):
			d.vp.PageDown()
			d.follow = d.vp.AtBottom()
		case keyMatches(t, km.HalfUp):
			d.vp.HalfPageUp()
			d.follow = false
		case keyMatches(t, km.HalfDown):
			d.vp.HalfPageDown()
			d.follow = d.vp.AtBottom()
		case keyMatches(t, km.Top):
			d.vp.GotoTop()
			d.follow = false
		case keyMatches(t, km.Bottom):
			d.vp.GotoBottom()
			d.follow = true
		case keyMatches(t, km.Enter):
			return d, d.activate()
		case keyMatches(t, km.Refresh):
			return d, d.refresh()
		}
	case tea.MouseMsg:
		if t.Action == tea.MouseActionPress {
			switch t.Button {
			case tea.MouseButtonWheelUp:
				d.vp.ScrollUp(3)
				d.follow = false
			case tea.MouseButtonWheelDown:
				d.vp.ScrollDown(3)
				d.follow = d.vp.AtBottom()
			}
		}
	}
	return d, nil
}

func (d *devicePage) activate() tea.Cmd {
	p := d.c.Player
	if p == nil {
		return msg.Cmd(msg.ErrMsg{Op: "activate this device", Err: errNoPlayer})
	}
	name := d.c.Auth.DeviceName
	if name == "" {
		name = d.info().DeviceName
	}
	c := d.c
	return tea.Batch(msg.Toast(msg.ToastInfo, "Activating "+nameOr(name, "this device")+"…"), func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		if err := p.Activate(ctx); err != nil {
			return msg.ErrMsg{Op: "activate this device", Err: err}
		}
		return nil
	})
}

func (d *devicePage) refresh() tea.Cmd {
	p := d.c.Player
	if p == nil {
		return nil
	}
	c := d.c
	return func() tea.Msg {
		ctx, cancel := c.Ctx()
		defer cancel()
		if err := p.RefreshState(ctx); err != nil {
			return msg.ErrMsg{Op: "refresh playback state", Err: err}
		}
		return msg.ToastMsg{Level: msg.ToastInfo, Text: "Refreshed playback state"}
	}
}

// kv renders aligned "label  value" rows.
func (d *devicePage) kv(rows [][2]string, w int) string {
	s := d.c.Styles
	lw := 0
	for _, r := range rows {
		lw = max(lw, lipgloss.Width(r[0]))
	}
	var out []string
	for _, r := range rows {
		label := s.Muted.Render(r[0] + strings.Repeat(" ", lw-lipgloss.Width(r[0])))
		out = append(out, label+"  "+truncate(r[1], max(1, w-lw-2)))
	}
	return strings.Join(out, "\n")
}

func yesNo(s lipgloss.Style, ok lipgloss.Style, b bool, yes, no string) string {
	if b {
		return ok.Render(yes)
	}
	return s.Render(no)
}

func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "—"
	}
	return v
}

func (d *devicePage) View() string {
	w, h := d.w, d.h
	if w <= 0 || h <= 0 {
		return ""
	}
	s := d.c.Styles
	ic := d.c.Icons
	info := d.info()

	// connection
	conn := ""
	switch d.c.Conn {
	case soloist.ConnConnected:
		conn = s.Success.Render(ic.Connected + " connected")
	case soloist.ConnConnecting:
		conn = s.Warning.Render(ic.Spinner + " connecting")
	case soloist.ConnDisconnected:
		conn = s.Error.Render(ic.Disconnected + " disconnected (retrying)")
	default:
		conn = s.Error.Render(ic.Disconnected + " closed")
	}
	devName := d.c.Auth.DeviceName
	if devName == "" {
		devName = info.DeviceName
	}
	demo := info.Backend == "demo"
	vol := itoa(d.c.State.Volume) + "%"
	if d.c.State.Volume == 0 {
		vol = ic.VolumeMute + " muted"
	}

	cardW := w
	twoCol := w >= 72
	if twoCol {
		cardW = (w - 1) / 2
	}
	inner := cardW - s.Panel.GetHorizontalFrameSize()

	connect := d.kv([][2]string{
		{"Connection", conn},
		{"Logged in", yesNo(s.Warning, s.Success, d.c.Auth.LoggedIn || demo, ic.Check+" yes", ic.Warning+" no — pair below")},
		{"Device", orDash(devName)},
		{"Active", yesNo(s.Muted, s.Success, d.c.Auth.IsActive || d.c.State.IsActive, ic.Check+" playing here", "inactive")},
		{"Volume", vol},
	}, inner)
	backendName := orDash(info.Backend)
	if info.Managed {
		backendName += s.Muted.Render(" (managed by spotui)")
	} else if info.Backend == "soloist" {
		backendName += s.Muted.Render(" (external)")
	}
	pid := "—"
	if info.PID > 0 {
		pid = itoa(info.PID)
	}
	daemon := d.kv([][2]string{
		{"Backend", backendName},
		{"Version", orDash(info.Version)},
		{"Binary", orDash(info.Binary)},
		{"PID", pid},
		{"WebSocket", orDash(info.WSAddr)},
		{"Data dir", orDash(info.DataDir)},
	}, inner)

	cardH := 6 + s.Panel.GetVerticalFrameSize()
	c1 := titledBox(s.Panel.PaddingLeft(1).PaddingRight(1), s.Accent.Bold(true).Render("Spotify Connect"), connect, cardW, cardH)
	c2 := titledBox(s.Panel.PaddingLeft(1).PaddingRight(1), s.Accent.Bold(true).Render("Soloist"), daemon, cardW, cardH)
	var top []string
	if twoCol {
		l1, l2 := strings.Split(c1, "\n"), strings.Split(c2, "\n")
		for i := range l1 {
			top = append(top, l1[i]+" "+l2[i])
		}
	} else {
		top = append(top, strings.Split(c1, "\n")...)
		if h >= 2*cardH+8 {
			top = append(top, strings.Split(c2, "\n")...)
		}
	}

	// pairing / actions
	if !d.c.Auth.LoggedIn && !demo && d.c.Conn == soloist.ConnConnected {
		name := orDash(devName)
		top = append(top, "",
			s.Warning.Render(ic.Info+" Not paired yet"),
			s.Text.Render(truncate("Open Spotify on your phone or computer on the same network, open the device picker", w)),
			s.Text.Render(truncate("and choose ‘"+name+"’. Playback controls work once it is connected.", w)))
	}
	hk := func(k, d string) string { return s.Accent.Render(k) + " " + s.Muted.Render(d) }
	top = append(top, "", hk("enter", "activate this device")+s.Muted.Render("  ·  ")+
		hk(d.c.Keys.Refresh.Help().Key, "refresh")+s.Muted.Render("  ·  ")+
		hk("↑↓", "scroll log")+s.Muted.Render("  ·  ")+hk(d.c.Keys.Bottom.Help().Key, "follow"))

	logH := h - len(top) - 1
	if logH < 4 {
		// not enough room: drop the log
		return fit(strings.Join(top, "\n"), w, h)
	}
	logBox := d.viewLog(w, logH)
	return fit(strings.Join(top, "\n")+"\n\n"+logBox, w, h)
}

// viewLog renders the scrollable daemon log in a titled box.
func (d *devicePage) viewLog(w, h int) string {
	s := d.c.Styles
	st := s.Panel
	if d.focused {
		st = s.PanelFocused
	}
	st = st.PaddingLeft(1).PaddingRight(1)
	iw := max(1, w-st.GetHorizontalFrameSize())
	ih := max(1, h-st.GetVerticalFrameSize())
	lines, ver := d.logs.snapshot()
	if ver != d.logVer || iw != d.logW || d.vp.Height != ih {
		d.vp.Width, d.vp.Height = iw, ih
		d.logVer, d.logW = ver, iw
		var b strings.Builder
		if len(lines) == 0 {
			b.WriteString(s.Muted.Render("No daemon output yet."))
			if d.c.Player != nil && !d.info().Managed {
				b.WriteString(s.Muted.Render(" Soloist is not managed by spotui, so its log is not captured."))
			}
		}
		for i, l := range lines {
			if i > 0 {
				b.WriteByte('\n')
			}
			ts := ""
			if !l.Time.IsZero() {
				ts = s.Muted.Render(l.Time.Format("15:04:05")) + " "
			}
			text := truncate(strings.TrimRight(l.Line, "\r\n"), max(1, iw-9))
			if l.Stderr {
				text = s.Warning.Render(text)
			} else {
				text = s.Text.Render(text)
			}
			b.WriteString(ts + text)
		}
		d.vp.SetContent(b.String())
		if d.follow {
			d.vp.GotoBottom()
		}
	}
	title := s.Accent.Bold(true).Render("Daemon log") + s.Muted.Render(" "+itoa(len(lines))+" lines")
	if !d.follow {
		title += s.Muted.Render(" · paused")
	}
	return titledBox(st, title, d.vp.View(), w, h)
}

// ---------------------------------------------------------------------------

// fallbackPage stands in when a page constructor returns nil.
type fallbackPage struct {
	c     *common.Common
	title string
	w, h  int
}

func newFallbackPage(c *common.Common, title string) *fallbackPage {
	return &fallbackPage{c: c, title: title}
}

func (p *fallbackPage) Init() tea.Cmd                         { return nil }
func (p *fallbackPage) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (p *fallbackPage) SetSize(w, h int)                      { p.w, p.h = w, h }
func (p *fallbackPage) Title() string                         { return p.title }
func (p *fallbackPage) Capturing() bool                       { return false }
func (p *fallbackPage) Focus()                                {}
func (p *fallbackPage) Blur()                                 {}

func (p *fallbackPage) View() string {
	s := p.c.Styles
	lines := []string{s.Title.Render(p.title), ""}
	item := p.c.State.Item
	if !item.IsZero() {
		lines = append(lines, s.Accent.Render(p.c.Icons.Music+" "+item.Name()),
			s.Muted.Render(strings.Join(item.CreatorNames(), ", ")))
	} else {
		lines = append(lines, s.Muted.Render("Nothing here yet."))
	}
	return strings.Join(lines, "\n")
}
