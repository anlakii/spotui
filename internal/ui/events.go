package ui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// tickInterval drives progress interpolation and spinners.
const tickInterval = 250 * time.Millisecond

// eventsClosedMsg is returned when Player.Events() is closed.
type eventsClosedMsg struct{}

// tickMsg is the app's private tick; it is forwarded as msg.TickMsg.
type tickMsg struct{}

// waitEvent blocks on the player's event channel.
func waitEvent(ch <-chan soloist.Event) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return eventsClosedMsg{}
		}
		return msg.PlayerEventMsg{Event: ev}
	}
}

// needsTick reports whether something animates: playback progress or a
// connection spinner.
func (m *model) needsTick() bool {
	if m.c.State.Playing() {
		return true
	}
	if m.c.Player != nil && (m.c.Conn == soloist.ConnConnecting || m.c.Conn == soloist.ConnDisconnected) {
		return true
	}
	return false
}

// ensureTick starts the tick loop if it is needed and not running.
func (m *model) ensureTick() tea.Cmd {
	if m.ticking || !m.needsTick() {
		return nil
	}
	m.ticking = true
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) handleTick() tea.Cmd {
	m.ticking = false
	if !m.needsTick() {
		return nil
	}
	m.frame++
	cmd := m.broadcastActive(msg.TickMsg{})
	return tea.Batch(cmd, m.ensureTick())
}

// handleEvent folds a player event into shared state and forwards it.
func (m *model) handleEvent(pe msg.PlayerEventMsg) tea.Cmd {
	var cmds []tea.Cmd
	cmds = append(cmds, waitEvent(m.events))
	c := m.c

	switch e := pe.Event.(type) {
	case soloist.AuthStateEvent:
		c.Auth = e.AuthState
	case soloist.DeviceChangedEvent:
		c.Auth.IsActive = e.IsActive
		if e.DeviceName != "" {
			c.Auth.DeviceName = e.DeviceName
		}
	case soloist.QueueChangedEvent:
		c.Queue = e.Queue
	case soloist.ConnectionEvent:
		prev := c.Conn
		c.Conn = e.State
		if e.State == soloist.ConnConnected {
			if m.wasConn && prev != soloist.ConnConnected {
				cmds = append(cmds, msg.Toast(msg.ToastSuccess, "Reconnected to Soloist"))
			}
			m.wasConn = true
			if m.statusLevel != msg.ToastError {
				m.statusText = ""
			}
		} else if prev == soloist.ConnConnected || m.connSince.IsZero() {
			m.connSince = m.now()
			if prev == soloist.ConnConnected && e.State == soloist.ConnDisconnected {
				text := "Lost connection to Soloist, retrying"
				if e.Err != nil {
					text += ": " + e.Err.Error()
				}
				cmds = append(cmds, msg.Toast(msg.ToastWarning, text))
			}
		}
	case soloist.DaemonLogEvent:
		m.logs.push(e)
	case soloist.DaemonExitEvent:
		text := fmt.Sprintf("Soloist exited (code %d)", e.Code)
		if e.Err != nil {
			text += ": " + e.Err.Error()
		}
		m.statusText, m.statusLevel = text, msg.ToastError
		cmds = append(cmds, msg.Toast(msg.ToastError, text))
	case soloist.ErrorEvent:
		cmds = append(cmds, msg.Toast(msg.ToastError, "Soloist: "+e.Message))
	}
	switch pe.Event.(type) {
	case soloist.AuthStateEvent, soloist.PlaybackStateEvent:
		// a snapshot implies a live connection, even if the backend
		// never reported one
		if c.Conn == soloist.ConnConnecting {
			c.Conn = soloist.ConnConnected
			m.wasConn = true
		}
	}
	switch pe.Event.(type) {
	case soloist.ConnectionEvent, soloist.AuthStateEvent, soloist.DeviceChangedEvent, soloist.DaemonExitEvent:
		m.refreshInfo()
	}
	if c.State.Apply(pe.Event) {
		if c.State.Volume > 0 {
			m.prevVolume = c.State.Volume
		}
	}

	if c.State.Item.URI != m.titleURI {
		cmds = append(cmds, m.windowTitle())
	}

	cmds = append(cmds, m.broadcastActive(pe))
	cmds = append(cmds, m.ensureTick())
	return tea.Batch(cmds...)
}

// windowTitle returns a SetWindowTitle command for the playing track.
func (m *model) windowTitle() tea.Cmd {
	item := m.c.State.Item
	m.titleURI = item.URI
	title := "spotui"
	if name := item.Name(); name != "" {
		title += " — " + name
		if a := item.CreatorNames(); len(a) > 0 {
			title += " · " + strings.Join(a, ", ")
		}
	}
	return tea.SetWindowTitle(title)
}

// logRing is a bounded buffer of daemon log lines.
type logRing struct {
	mu      sync.Mutex
	lines   []soloist.DaemonLogEvent
	max     int
	version int
}

func newLogRing(n int) *logRing { return &logRing{max: n} }

func (r *logRing) push(e soloist.DaemonLogEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, e)
	if len(r.lines) > r.max {
		r.lines = append(r.lines[:0], r.lines[len(r.lines)-r.max:]...)
	}
	r.version++
}

// snapshot returns a copy of the lines and the version.
func (r *logRing) snapshot() ([]soloist.DaemonLogEvent, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]soloist.DaemonLogEvent, len(r.lines))
	copy(out, r.lines)
	return out, r.version
}

func (r *logRing) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.lines)
}
