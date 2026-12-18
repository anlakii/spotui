// Package nowplaying renders the bottom playback bar and the full-screen
// "Now Playing" page.
//
// STUB: owned by the "ui-chrome" agent. Exported signatures are a contract.
package nowplaying

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/ui/common"
)

// Bar is the bottom bar: small cover, title/artists/album, transport
// state, progress bar with elapsed/total, shuffle/repeat/volume, device
// + connection indicator. Reads everything from c.State / c.Auth / c.Conn.
type Bar struct{ c *common.Common }

func NewBar(c *common.Common) Bar { return Bar{c: c} }

// Height is the bar's fixed height in rows (including borders).
func (b Bar) Height() int { return 6 }

func (b Bar) SetWidth(w int) Bar { return b }

// Update handles msg.TickMsg, msg.PlayerEventMsg (track change -> fetch
// cover via coverart.Fetch) and coverart.LoadedMsg.
func (b Bar) Update(tea.Msg) (Bar, tea.Cmd) { return b, nil }

func (b Bar) View() string { return "" }

// ClickSeek maps a mouse x (relative to the bar's left edge) on the
// progress bar row to a seek position fraction 0..1; ok=false if x/y is
// not on the progress bar. y is relative to the bar's top.
func (b Bar) ClickSeek(x, y int) (frac float64, ok bool) { return 0, false }

// NewPage returns the full-screen Now Playing page (big cover art,
// title, artists, album, context, big progress bar, controls legend, and
// the next few queue entries from c.Queue).
func NewPage(c *common.Common) common.Page { return nil }
