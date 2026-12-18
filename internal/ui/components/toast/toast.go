// Package toast shows stacked transient notifications.
//
// STUB: owned by the "ui-chrome" agent.
package toast

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
)

type Model struct{ c *common.Common }

func New(c *common.Common) Model { return Model{c: c} }

// Push adds a toast; it expires after ~4s (errors ~7s).
func (m Model) Push(level msg.ToastLevel, text string) (Model, tea.Cmd) { return m, nil }

// Update handles its own expiry messages.
func (m Model) Update(tea.Msg) (Model, tea.Cmd) { return m, nil }

// Empty reports whether no toast is visible.
func (m Model) Empty() bool { return true }

// View renders the stack (right-aligned boxes, max width w); "" if empty.
// The app shell overlays it at the top-right of the main area.
func (m Model) View(w int) string { return "" }
