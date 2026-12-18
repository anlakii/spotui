// Package toast shows stacked transient notifications.
//
// STUB: owned by the "ui-chrome" agent.
package toast

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/components/overlay"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// MaxVisible is the most toasts shown at once (oldest are dropped).
const MaxVisible = 4

// Durations before a toast expires.
var (
	InfoDuration  = 4 * time.Second
	ErrorDuration = 7 * time.Second
)

// MaxWidth caps a toast's width in cells (including its bar and padding).
const MaxWidth = 52

// maxLines caps the wrapped text of a single toast.
const maxLines = 3

type item struct {
	id    int
	level msg.ToastLevel
	text  string
	count int // identical toasts collapse into one with a counter
}

// expireMsg removes toast id; ticks for toasts that were replaced or
// already removed are ignored.
type expireMsg struct{ id int }

type Model struct {
	c      *common.Common
	items  []item
	nextID int
}

func New(c *common.Common) Model { return Model{c: c} }

// Push adds a toast; it expires after ~4s (errors ~7s). Pushing the same
// text again while it is visible refreshes it (with a ×N counter) instead
// of stacking a duplicate.
func (m Model) Push(level msg.ToastLevel, text string) (Model, tea.Cmd) {
	text = strings.TrimSpace(text)
	if text == "" {
		return m, nil
	}
	m.nextID++
	id := m.nextID
	items := make([]item, 0, len(m.items)+1)
	count := 1
	for _, it := range m.items {
		if it.level == level && it.text == text {
			count = it.count + 1
			continue
		}
		items = append(items, it)
	}
	items = append(items, item{id: id, level: level, text: text, count: count})
	if len(items) > MaxVisible {
		items = items[len(items)-MaxVisible:]
	}
	m.items = items
	d := InfoDuration
	if level == msg.ToastError || level == msg.ToastWarning {
		d = ErrorDuration
	}
	return m, tea.Tick(d, func(time.Time) tea.Msg { return expireMsg{id: id} })
}

// Update handles its own expiry messages.
func (m Model) Update(message tea.Msg) (Model, tea.Cmd) {
	if e, ok := message.(expireMsg); ok {
		m = m.remove(e.id)
	}
	return m, nil
}

func (m Model) remove(id int) Model {
	items := make([]item, 0, len(m.items))
	for _, it := range m.items {
		if it.id != id {
			items = append(items, it)
		}
	}
	m.items = items
	return m
}

// Clear dismisses every toast.
func (m Model) Clear() Model {
	m.items = nil
	return m
}

// Len is the number of visible toasts.
func (m Model) Len() int { return len(m.items) }

// Empty reports whether no toast is visible.
func (m Model) Empty() bool { return len(m.items) == 0 }

// View renders the stack (right-aligned boxes, max width w); "" if empty.
// The app shell overlays it at the top-right of the main area (see
// Overlay). Newest toasts are at the bottom; boxes are separated by a
// blank (transparent) line.
func (m Model) View(w int) string {
	if len(m.items) == 0 || w < 8 || m.c == nil || m.c.Styles == nil {
		return ""
	}
	maxW := min(w, MaxWidth)
	boxes := make([]string, 0, len(m.items))
	for _, it := range m.items {
		boxes = append(boxes, m.renderItem(it, maxW))
	}
	return strings.Join(boxes, "\n\n")
}

func (m Model) renderItem(it item, maxW int) string {
	p := m.c.Styles.Palette
	ic := m.c.Icons
	bg := p.Overlay
	var accent lipgloss.Color
	var icon string
	switch it.level {
	case msg.ToastSuccess:
		accent, icon = p.Success, ic.Check
	case msg.ToastWarning:
		accent, icon = p.Warning, ic.Warning
	case msg.ToastError:
		accent, icon = p.Error, ic.Error
	default:
		accent, icon = p.Accent2, ic.Info
	}
	barGlyph := "▌"
	if ic.Name == "ascii" {
		barGlyph = "|"
	}
	text := it.text
	if it.count > 1 {
		text += " ×" + itoa(it.count)
		if ic.Name == "ascii" {
			text = it.text + " x" + itoa(it.count)
		}
	}

	iconW := lipgloss.Width(icon)
	// layout: bar(1) + space + icon + 2 spaces + text + space
	fixed := 1 + 1 + iconW + 2 + 1
	textW := max(maxW-fixed, 4)
	lines := wrap(text, textW, ic.Ellipsis)
	contentW := 0
	for _, l := range lines {
		contentW = max(contentW, ansi.StringWidth(l))
	}

	base := lipgloss.NewStyle().Background(bg)
	barSt := base.Foreground(accent)
	iconSt := base.Foreground(accent).Bold(true)
	textSt := base.Foreground(p.Text)
	if it.level == msg.ToastError {
		textSt = textSt.Bold(true)
	}

	out := make([]string, len(lines))
	for i, l := range lines {
		ico := base.Render(strings.Repeat(" ", iconW))
		if i == 0 {
			ico = iconSt.Render(icon)
		}
		pad := contentW - ansi.StringWidth(l)
		out[i] = barSt.Render(barGlyph) + base.Render(" ") + ico + base.Render("  ") +
			textSt.Render(l+strings.Repeat(" ", pad)) + base.Render(" ")
	}
	return strings.Join(out, "\n")
}

// wrap word-wraps text to width, at most maxLines lines (the last one
// ellipsised when cut).
func wrap(text string, width int, ellipsis string) []string {
	if ellipsis == "" {
		ellipsis = "…"
	}
	text = strings.Join(strings.Fields(text), " ")
	wrapped := ansi.Wrap(text, width, " -/")
	lines := strings.Split(wrapped, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	if len(lines) > maxLines {
		rest := strings.Join(lines[maxLines-1:], " ")
		lines = lines[:maxLines]
		lines[maxLines-1] = ansi.Truncate(rest, width, ellipsis)
	}
	return lines
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// Overlay draws toasts (a View result) over base, right-aligned with a
// one-cell margin from the right edge of a width-wide area and one row
// from the top. Blank lines between toasts stay transparent.
func Overlay(base, toasts string, width int) string {
	if toasts == "" {
		return base
	}
	bw := lipgloss.Width(base)
	margin := 1
	if width > 0 && width < bw {
		margin += bw - width
	}
	return overlay.TopRight(base, toasts, margin, 1)
}
