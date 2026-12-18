// Package theme holds colour palettes and the shared lipgloss styles.
//
// CONTRACT: Palette and Styles field names are shared by all UI packages.
// The "ui-chrome" agent owns this package: it fills in palettes and
// NewStyles, and may ADD Styles fields (never rename/remove).
package theme

import "github.com/charmbracelet/lipgloss"

// Palette is a theme's colours.
type Palette struct {
	Name string

	Base     lipgloss.Color // app background (used sparingly; most terminals keep their own bg)
	Surface  lipgloss.Color // panels, bars
	Overlay  lipgloss.Color // modals, selection background
	Text     lipgloss.Color // primary text
	Subtext  lipgloss.Color // secondary text (artists, album)
	Muted    lipgloss.Color // hints, durations, borders of unfocused panels
	Accent   lipgloss.Color // brand colour (focused borders, playing track, progress)
	Accent2  lipgloss.Color // secondary accent (headings, badges)
	Success  lipgloss.Color
	Warning  lipgloss.Color
	Error    lipgloss.Color
	Border   lipgloss.Color
	Selected lipgloss.Color // selected row background
	// Gradient is used for progress bars / logo (2+ colours, left to right).
	Gradient []lipgloss.Color
}

// Styles are derived from a Palette by NewStyles.
type Styles struct {
	Palette Palette

	App      lipgloss.Style
	Title    lipgloss.Style // page titles
	Subtitle lipgloss.Style
	Text     lipgloss.Style
	Muted    lipgloss.Style
	Accent   lipgloss.Style
	Accent2  lipgloss.Style
	Success  lipgloss.Style
	Warning  lipgloss.Style
	Error    lipgloss.Style

	Panel        lipgloss.Style // rounded border, unfocused
	PanelFocused lipgloss.Style // rounded border, focused (accent)

	Row                lipgloss.Style
	RowSelected        lipgloss.Style
	RowPlaying         lipgloss.Style
	RowSelectedPlaying lipgloss.Style
	TableHeader        lipgloss.Style

	Tab       lipgloss.Style
	TabActive lipgloss.Style
	Badge     lipgloss.Style

	HelpKey  lipgloss.Style
	HelpDesc lipgloss.Style
	HelpSep  lipgloss.Style

	StatusBar lipgloss.Style
	Modal     lipgloss.Style
	Input     lipgloss.Style
	Prompt    lipgloss.Style
}

// Default is the default theme name.
const Default = "spotify"

// Names lists available themes in display order.
func Names() []string { return []string{Default} }

// Get returns the palette for name, or the default palette.
func Get(name string) Palette {
	return Palette{
		Name: Default, Base: "#121212", Surface: "#181818", Overlay: "#282828",
		Text: "#FFFFFF", Subtext: "#B3B3B3", Muted: "#727272", Accent: "#1DB954",
		Accent2: "#1ED760", Success: "#1DB954", Warning: "#F59B23", Error: "#E91429",
		Border: "#3E3E3E", Selected: "#2A2A2A", Gradient: []lipgloss.Color{"#1DB954", "#1ED760"},
	}
}

// NewStyles builds Styles from a palette. (STUB: ui-chrome agent fills in.)
func NewStyles(p Palette) *Styles {
	s := &Styles{Palette: p}
	s.Title = lipgloss.NewStyle().Bold(true).Foreground(p.Text)
	s.Muted = lipgloss.NewStyle().Foreground(p.Muted)
	s.Accent = lipgloss.NewStyle().Foreground(p.Accent)
	s.Panel = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Border)
	s.PanelFocused = s.Panel.BorderForeground(p.Accent)
	s.RowSelected = lipgloss.NewStyle().Background(p.Selected)
	return s
}
