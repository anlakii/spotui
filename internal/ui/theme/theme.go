// Package theme holds colour palettes and the shared lipgloss styles.
//
// CONTRACT: Palette and Styles field names are shared by all UI packages.
// The "ui-chrome" agent owns this package: it fills in palettes and
// NewStyles, and may ADD Styles fields (never rename/remove).
package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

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

	// Light marks palettes designed for a light terminal background. The
	// app shell may paint Base behind the whole frame (see FillBackground)
	// so they stay readable on dark terminals.
	Light bool
}

// IsDark reports whether the palette is meant for a dark background.
func (p Palette) IsDark() bool { return !p.Light }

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

	// ---- additions (ui-chrome) ----

	Bold    lipgloss.Style // bold, primary text colour
	Subtext lipgloss.Style // secondary text (artists, album)
	Divider lipgloss.Style // border-coloured rules / separators ("─", "·")

	// Highlight marks fuzzy-match characters / search hits.
	Highlight lipgloss.Style
	// Explicit is the small "E" badge (muted box).
	Explicit lipgloss.Style
	// Liked colours the heart of liked tracks.
	Liked lipgloss.Style
	// Tag is an unboxed coloured label (e.g. queue source "queue").
	Tag lipgloss.Style
	// Cursor colours the selection marker ("▌") left of a selected row.
	Cursor lipgloss.Style

	// Sidebar / navigation entries.
	NavHeader       lipgloss.Style // section header ("LIBRARY")
	NavItem         lipgloss.Style
	NavItemActive   lipgloss.Style // the current page
	NavItemSelected lipgloss.Style // cursor row when the sidebar is focused

	// SectionTitle is a heading inside a page ("Up next", "Top tracks").
	SectionTitle lipgloss.Style
	// Breadcrumb / BreadcrumbActive render the page header path.
	Breadcrumb       lipgloss.Style
	BreadcrumbActive lipgloss.Style

	// Progress bars (fill uses the palette gradient where possible).
	ProgressFill  lipgloss.Style
	ProgressTrack lipgloss.Style
	ProgressKnob  lipgloss.Style

	Spinner     lipgloss.Style
	ModalTitle  lipgloss.Style
	Placeholder lipgloss.Style // input placeholder / empty-state text

	ScrollTrack lipgloss.Style
	ScrollThumb lipgloss.Style
}

// Default is the default theme name.
const Default = "spotify"

func c(s string) lipgloss.Color { return lipgloss.Color(s) }

func grad(cs ...string) []lipgloss.Color {
	out := make([]lipgloss.Color, len(cs))
	for i, s := range cs {
		out[i] = lipgloss.Color(s)
	}
	return out
}

// palettes in display order.
var palettes = []Palette{
	{
		Name: "spotify", Base: c("#121212"), Surface: c("#181818"), Overlay: c("#282828"),
		Text: c("#FFFFFF"), Subtext: c("#B3B3B3"), Muted: c("#7A7A7A"),
		Accent: c("#1DB954"), Accent2: c("#1ED760"),
		Success: c("#1DB954"), Warning: c("#F59B23"), Error: c("#F15E6C"),
		Border: c("#3A3A3A"), Selected: c("#2A2A2A"),
		Gradient: grad("#148A3E", "#1DB954", "#1ED760", "#9AF5BB"),
	},
	{
		Name: "catppuccin-mocha", Base: c("#1E1E2E"), Surface: c("#181825"), Overlay: c("#313244"),
		Text: c("#CDD6F4"), Subtext: c("#A6ADC8"), Muted: c("#7F849C"),
		Accent: c("#CBA6F7"), Accent2: c("#89B4FA"),
		Success: c("#A6E3A1"), Warning: c("#F9E2AF"), Error: c("#F38BA8"),
		Border: c("#45475A"), Selected: c("#313244"),
		Gradient: grad("#CBA6F7", "#F5C2E7", "#FAB387"),
	},
	{
		Name: "catppuccin-latte", Base: c("#EFF1F5"), Surface: c("#E6E9EF"), Overlay: c("#DCE0E8"),
		Text: c("#4C4F69"), Subtext: c("#5C5F77"), Muted: c("#8C8FA1"),
		Accent: c("#8839EF"), Accent2: c("#1E66F5"),
		Success: c("#40A02B"), Warning: c("#DF8E1D"), Error: c("#D20F39"),
		Border: c("#BCC0CC"), Selected: c("#CCD0DA"),
		Gradient: grad("#8839EF", "#EA76CB", "#FE640B"),
		Light:    true,
	},
	{
		Name: "tokyo-night", Base: c("#1A1B26"), Surface: c("#16161E"), Overlay: c("#292E42"),
		Text: c("#C0CAF5"), Subtext: c("#A9B1D6"), Muted: c("#737AA2"),
		Accent: c("#7AA2F7"), Accent2: c("#BB9AF7"),
		Success: c("#9ECE6A"), Warning: c("#E0AF68"), Error: c("#F7768E"),
		Border: c("#3B4261"), Selected: c("#283457"),
		Gradient: grad("#7DCFFF", "#7AA2F7", "#BB9AF7"),
	},
	{
		Name: "gruvbox", Base: c("#282828"), Surface: c("#1D2021"), Overlay: c("#3C3836"),
		Text: c("#EBDBB2"), Subtext: c("#BDAE93"), Muted: c("#928374"),
		Accent: c("#FE8019"), Accent2: c("#FABD2F"),
		Success: c("#B8BB26"), Warning: c("#FABD2F"), Error: c("#FB4934"),
		Border: c("#504945"), Selected: c("#3C3836"),
		Gradient: grad("#FB4934", "#FE8019", "#FABD2F"),
	},
	{
		Name: "nord", Base: c("#2E3440"), Surface: c("#272C36"), Overlay: c("#3B4252"),
		Text: c("#ECEFF4"), Subtext: c("#D8DEE9"), Muted: c("#7B88A1"),
		Accent: c("#88C0D0"), Accent2: c("#81A1C1"),
		Success: c("#A3BE8C"), Warning: c("#EBCB8B"), Error: c("#BF616A"),
		Border: c("#4C566A"), Selected: c("#3B4252"),
		Gradient: grad("#5E81AC", "#81A1C1", "#88C0D0", "#8FBCBB"),
	},
	{
		Name: "rose-pine", Base: c("#191724"), Surface: c("#1F1D2E"), Overlay: c("#26233A"),
		Text: c("#E0DEF4"), Subtext: c("#908CAA"), Muted: c("#6E6A86"),
		Accent: c("#EBBCBA"), Accent2: c("#C4A7E7"),
		Success: c("#9CCFD8"), Warning: c("#F6C177"), Error: c("#EB6F92"),
		Border: c("#403D52"), Selected: c("#2A283E"),
		Gradient: grad("#C4A7E7", "#EBBCBA", "#F6C177"),
	},
	{
		Name: "dracula", Base: c("#282A36"), Surface: c("#21222C"), Overlay: c("#343746"),
		Text: c("#F8F8F2"), Subtext: c("#BFC3D9"), Muted: c("#6272A4"),
		Accent: c("#BD93F9"), Accent2: c("#FF79C6"),
		Success: c("#50FA7B"), Warning: c("#FFB86C"), Error: c("#FF5555"),
		Border: c("#44475A"), Selected: c("#44475A"),
		Gradient: grad("#8BE9FD", "#BD93F9", "#FF79C6"),
	},
	{
		Name: "everforest", Base: c("#2D353B"), Surface: c("#232A2E"), Overlay: c("#343F44"),
		Text: c("#D3C6AA"), Subtext: c("#9DA9A0"), Muted: c("#859289"),
		Accent: c("#A7C080"), Accent2: c("#DBBC7F"),
		Success: c("#A7C080"), Warning: c("#DBBC7F"), Error: c("#E67E80"),
		Border: c("#4F585E"), Selected: c("#3D484D"),
		Gradient: grad("#7FBBB3", "#83C092", "#A7C080", "#DBBC7F"),
	},
	{
		Name: "kanagawa", Base: c("#1F1F28"), Surface: c("#16161D"), Overlay: c("#2A2A37"),
		Text: c("#DCD7BA"), Subtext: c("#C8C093"), Muted: c("#727169"),
		Accent: c("#7E9CD8"), Accent2: c("#D27E99"),
		Success: c("#98BB6C"), Warning: c("#FF9E3B"), Error: c("#E46876"),
		Border: c("#54546D"), Selected: c("#223249"),
		Gradient: grad("#7FB4CA", "#957FB8", "#D27E99"),
	},
	{
		Name: "solarized-dark", Base: c("#002B36"), Surface: c("#00212B"), Overlay: c("#073642"),
		Text: c("#EEE8D5"), Subtext: c("#93A1A1"), Muted: c("#657B83"),
		Accent: c("#2AA198"), Accent2: c("#B58900"),
		Success: c("#859900"), Warning: c("#CB4B16"), Error: c("#DC322F"),
		Border: c("#2C4F58"), Selected: c("#073642"),
		Gradient: grad("#268BD2", "#2AA198", "#859900"),
	},
	{
		// mono uses the 16 basic ANSI colours only, for limited terminals.
		Name: "mono", Base: c("0"), Surface: c("0"), Overlay: c("8"),
		Text: c("15"), Subtext: c("7"), Muted: c("8"),
		Accent: c("15"), Accent2: c("7"),
		Success: c("15"), Warning: c("15"), Error: c("15"),
		Border: c("8"), Selected: c("8"),
		Gradient: grad("7", "15"),
	},
}

// Names lists available themes in display order.
func Names() []string {
	out := make([]string, len(palettes))
	for i, p := range palettes {
		out[i] = p.Name
	}
	return out
}

// Exists reports whether name is a known theme.
func Exists(name string) bool {
	_, ok := lookup(name)
	return ok
}

// Next returns the theme after name in display order (wrapping), for the
// "next theme" key.
func Next(name string) string {
	names := Names()
	for i, n := range names {
		if n == normalize(name) {
			return names[(i+1)%len(names)]
		}
	}
	return names[0]
}

// All returns every palette in display order (copies).
func All() []Palette {
	out := make([]Palette, len(palettes))
	for i, p := range palettes {
		out[i] = clonePalette(p)
	}
	return out
}

func normalize(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.ReplaceAll(n, "_", "-")
	n = strings.ReplaceAll(n, " ", "-")
	switch n {
	case "", "default":
		return Default
	case "catppuccin", "mocha":
		return "catppuccin-mocha"
	case "latte":
		return "catppuccin-latte"
	case "tokyonight":
		return "tokyo-night"
	case "rosepine":
		return "rose-pine"
	case "solarized":
		return "solarized-dark"
	case "monochrome", "grey", "gray":
		return "mono"
	}
	return n
}

func lookup(name string) (Palette, bool) {
	n := normalize(name)
	for _, p := range palettes {
		if p.Name == n {
			return clonePalette(p), true
		}
	}
	return Palette{}, false
}

func clonePalette(p Palette) Palette {
	p.Gradient = append([]lipgloss.Color(nil), p.Gradient...)
	return p
}

// Get returns the palette for name, or the default palette.
func Get(name string) Palette {
	if p, ok := lookup(name); ok {
		return p
	}
	return clonePalette(palettes[0])
}

// NewStyles builds Styles from a palette.
func NewStyles(p Palette) *Styles {
	if len(p.Gradient) == 0 {
		p.Gradient = []lipgloss.Color{p.Accent, p.Accent2}
	}
	n := lipgloss.NewStyle
	s := &Styles{Palette: p}

	s.App = n().Foreground(p.Text)
	s.Title = n().Bold(true).Foreground(p.Text)
	s.Subtitle = n().Foreground(p.Subtext)
	s.Text = n().Foreground(p.Text)
	s.Muted = n().Foreground(p.Muted)
	s.Accent = n().Foreground(p.Accent)
	s.Accent2 = n().Foreground(p.Accent2)
	s.Success = n().Foreground(p.Success)
	s.Warning = n().Foreground(p.Warning)
	s.Error = n().Foreground(p.Error)

	s.Panel = n().Border(lipgloss.RoundedBorder()).BorderForeground(p.Border)
	s.PanelFocused = s.Panel.BorderForeground(p.Accent)

	s.Row = n().Foreground(p.Text)
	s.RowSelected = n().Foreground(p.Text).Background(p.Selected)
	s.RowPlaying = n().Foreground(p.Accent).Bold(true)
	s.RowSelectedPlaying = n().Foreground(p.Accent).Background(p.Selected).Bold(true)
	s.TableHeader = n().Foreground(p.Muted).Bold(true)

	s.Tab = n().Foreground(p.Subtext).Padding(0, 1)
	s.TabActive = n().Foreground(p.Base).Background(p.Accent).Bold(true).Padding(0, 1)
	s.Badge = n().Foreground(p.Base).Background(p.Accent2).Bold(true).Padding(0, 1)

	s.HelpKey = n().Foreground(p.Accent).Bold(true)
	s.HelpDesc = n().Foreground(p.Muted)
	s.HelpSep = n().Foreground(p.Border)

	s.StatusBar = n().Foreground(p.Subtext).Padding(0, 1)
	s.Modal = n().Border(lipgloss.RoundedBorder()).BorderForeground(p.Accent).Padding(1, 2)
	s.Input = n().Foreground(p.Text)
	s.Prompt = n().Foreground(p.Accent).Bold(true)

	s.Bold = n().Foreground(p.Text).Bold(true)
	s.Subtext = n().Foreground(p.Subtext)
	s.Divider = n().Foreground(p.Border)
	s.Highlight = n().Foreground(p.Accent).Bold(true).Underline(true)
	s.Explicit = n().Foreground(p.Base).Background(p.Muted).Bold(true).Padding(0, 1)
	s.Liked = n().Foreground(p.Accent)
	s.Tag = n().Foreground(p.Accent2).Bold(true)
	s.Cursor = n().Foreground(p.Accent).Bold(true)

	s.NavHeader = n().Foreground(p.Muted).Bold(true)
	s.NavItem = n().Foreground(p.Subtext)
	s.NavItemActive = n().Foreground(p.Accent).Bold(true)
	s.NavItemSelected = n().Foreground(p.Text).Background(p.Selected)

	s.SectionTitle = n().Foreground(p.Text).Bold(true)
	s.Breadcrumb = n().Foreground(p.Muted)
	s.BreadcrumbActive = n().Foreground(p.Text).Bold(true)

	s.ProgressFill = n().Foreground(p.Accent)
	s.ProgressTrack = n().Foreground(p.Border)
	s.ProgressKnob = n().Foreground(p.Text).Bold(true)

	s.Spinner = n().Foreground(p.Accent)
	s.ModalTitle = n().Foreground(p.Accent).Bold(true)
	s.Placeholder = n().Foreground(p.Muted).Italic(true)

	s.ScrollTrack = n().Foreground(p.Border)
	s.ScrollThumb = n().Foreground(p.Muted)

	if p.Name == "mono" {
		// Limited terminals: lean on attributes instead of hues.
		s.RowPlaying = s.RowPlaying.Underline(true)
		s.RowSelectedPlaying = s.RowSelectedPlaying.Underline(true)
		s.TabActive = n().Reverse(true).Bold(true).Padding(0, 1)
		s.RowSelected = n().Reverse(true)
		s.RowSelectedPlaying = n().Reverse(true).Bold(true).Underline(true)
		s.NavItemSelected = n().Reverse(true)
		s.Explicit = n().Reverse(true).Padding(0, 1)
		s.Badge = n().Reverse(true).Bold(true).Padding(0, 1)
	}
	return s
}

// Gradient renders text with each grapheme coloured along the palette
// gradient (see the package-level Gradient).
func (s *Styles) Gradient(text string) string {
	return Gradient(text, s.Palette.Gradient)
}

// GradientBold is Gradient with bold text.
func (s *Styles) GradientBold(text string) string {
	return GradientStyle(text, s.Palette.Gradient, lipgloss.NewStyle().Bold(true))
}
