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
		Name: "catppuccin-macchiato", Base: c("#24273A"), Surface: c("#1E2030"), Overlay: c("#363A4F"),
		Text: c("#CAD3F5"), Subtext: c("#A5ADCB"), Muted: c("#8087A2"),
		Accent: c("#C6A0F6"), Accent2: c("#8AADF4"),
		Success: c("#A6DA95"), Warning: c("#EED49F"), Error: c("#ED8796"),
		Border: c("#494D64"), Selected: c("#363A4F"),
		Gradient: grad("#C6A0F6", "#F5BDE6", "#F5A97F"),
	},
	{
		Name: "catppuccin-frappe", Base: c("#303446"), Surface: c("#292C3C"), Overlay: c("#414559"),
		Text: c("#D4DCF8"), Subtext: c("#B5BDDC"), Muted: c("#8F97B3"),
		Accent: c("#CA9EE6"), Accent2: c("#8CAAEE"),
		Success: c("#A6D189"), Warning: c("#E5C890"), Error: c("#E78284"),
		Border: c("#51576D"), Selected: c("#414559"),
		Gradient: grad("#CA9EE6", "#F4B8E4", "#EF9F76"),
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
		Name: "tokyo-night-storm", Base: c("#24283B"), Surface: c("#1F2335"), Overlay: c("#292E42"),
		Text: c("#C0CAF5"), Subtext: c("#A9B1D6"), Muted: c("#7A82AB"),
		Accent: c("#7AA2F7"), Accent2: c("#BB9AF7"),
		Success: c("#9ECE6A"), Warning: c("#E0AF68"), Error: c("#F7768E"),
		Border: c("#3B4261"), Selected: c("#2E3C64"),
		Gradient: grad("#7DCFFF", "#7AA2F7", "#BB9AF7"),
	},
	{
		Name: "tokyo-night-day", Base: c("#E1E2E7"), Surface: c("#D0D5E3"), Overlay: c("#C4C8DA"),
		Text: c("#273159"), Subtext: c("#3D4A80"), Muted: c("#6E76A1"),
		Accent: c("#2E5FD0"), Accent2: c("#7847BD"),
		Success: c("#4B6630"), Warning: c("#8C6C3E"), Error: c("#C4214F"),
		Border: c("#A8AECB"), Selected: c("#C4CDEA"),
		Gradient: grad("#007197", "#2E5FD0", "#7847BD"),
		Light:    true,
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
		Name: "gruvbox-light", Base: c("#FBF1C7"), Surface: c("#F2E5BC"), Overlay: c("#EBDBB2"),
		Text: c("#3C3836"), Subtext: c("#504945"), Muted: c("#7C6F64"),
		Accent: c("#AF3A03"), Accent2: c("#076678"),
		Success: c("#79740E"), Warning: c("#B57614"), Error: c("#9D0006"),
		Border: c("#D5C4A1"), Selected: c("#EBDBB2"),
		Gradient: grad("#9D0006", "#AF3A03", "#B57614"),
		Light:    true,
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
		Name: "rose-pine-moon", Base: c("#232136"), Surface: c("#2A273F"), Overlay: c("#393552"),
		Text: c("#E0DEF4"), Subtext: c("#A8A4C4"), Muted: c("#817C9C"),
		Accent: c("#EA9A97"), Accent2: c("#C4A7E7"),
		Success: c("#9CCFD8"), Warning: c("#F6C177"), Error: c("#EB6F92"),
		Border: c("#44415A"), Selected: c("#393552"),
		Gradient: grad("#C4A7E7", "#EA9A97", "#F6C177"),
	},
	{
		Name: "rose-pine-dawn", Base: c("#FAF4ED"), Surface: c("#FFFAF3"), Overlay: c("#F2E9E1"),
		Text: c("#464261"), Subtext: c("#625E7D"), Muted: c("#8F8A9E"),
		Accent: c("#286983"), Accent2: c("#7D6797"),
		Success: c("#3E7D88"), Warning: c("#B3741A"), Error: c("#B4637A"),
		Border: c("#DFDAD9"), Selected: c("#EAE2DA"),
		Gradient: grad("#286983", "#907AA9", "#D7827E"),
		Light:    true,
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
		Name: "solarized-light", Base: c("#FDF6E3"), Surface: c("#EEE8D5"), Overlay: c("#EEE8D5"),
		Text: c("#073642"), Subtext: c("#4F6369"), Muted: c("#7F8E8F"),
		Accent: c("#1F72AD"), Accent2: c("#6C71C4"),
		Success: c("#677600"), Warning: c("#B5420F"), Error: c("#C82B28"),
		Border: c("#D9D2BF"), Selected: c("#EEE8D5"),
		Gradient: grad("#268BD2", "#2AA198", "#859900"),
		Light:    true,
	},
	{
		Name: "one-dark", Base: c("#282C34"), Surface: c("#21252B"), Overlay: c("#2C313A"),
		Text: c("#DCDFE4"), Subtext: c("#ABB2BF"), Muted: c("#7F848E"),
		Accent: c("#61AFEF"), Accent2: c("#C678DD"),
		Success: c("#98C379"), Warning: c("#E5C07B"), Error: c("#E06C75"),
		Border: c("#3E4452"), Selected: c("#3A3F4B"),
		Gradient: grad("#56B6C2", "#61AFEF", "#C678DD"),
	},
	{
		Name: "github-dark", Base: c("#0D1117"), Surface: c("#010409"), Overlay: c("#161B22"),
		Text: c("#E6EDF3"), Subtext: c("#9198A1"), Muted: c("#6E7681"),
		Accent: c("#58A6FF"), Accent2: c("#BC8CFF"),
		Success: c("#3FB950"), Warning: c("#D29922"), Error: c("#F85149"),
		Border: c("#30363D"), Selected: c("#1C2532"),
		Gradient: grad("#3FB950", "#58A6FF", "#BC8CFF"),
	},
	{
		Name: "github-light", Base: c("#FFFFFF"), Surface: c("#F6F8FA"), Overlay: c("#EAEEF2"),
		Text: c("#1F2328"), Subtext: c("#59636E"), Muted: c("#818B98"),
		Accent: c("#0969DA"), Accent2: c("#8250DF"),
		Success: c("#1A7F37"), Warning: c("#9A6700"), Error: c("#CF222E"),
		Border: c("#D1D9E0"), Selected: c("#DDF4FF"),
		Gradient: grad("#1A7F37", "#0969DA", "#8250DF"),
		Light:    true,
	},
	{
		Name: "monokai", Base: c("#272822"), Surface: c("#1E1F1C"), Overlay: c("#3E3D32"),
		Text: c("#F8F8F2"), Subtext: c("#CFCFC2"), Muted: c("#8A8672"),
		Accent: c("#A6E22E"), Accent2: c("#66D9EF"),
		Success: c("#A6E22E"), Warning: c("#FD971F"), Error: c("#F92672"),
		Border: c("#49483E"), Selected: c("#3E3D32"),
		Gradient: grad("#66D9EF", "#A6E22E", "#E6DB74", "#FD971F", "#F92672"),
	},
	{
		Name: "ayu-dark", Base: c("#0B0E14"), Surface: c("#0D1017"), Overlay: c("#131721"),
		Text: c("#BFBDB6"), Subtext: c("#9DA2A6"), Muted: c("#6C7380"),
		Accent: c("#E6B450"), Accent2: c("#59C2FF"),
		Success: c("#AAD94C"), Warning: c("#FF8F40"), Error: c("#F07178"),
		Border: c("#1E232B"), Selected: c("#1C2A3A"),
		Gradient: grad("#59C2FF", "#E6B450", "#FF8F40"),
	},
	{
		Name: "nightfox", Base: c("#192330"), Surface: c("#131A24"), Overlay: c("#212E3F"),
		Text: c("#CDCECF"), Subtext: c("#AEAFB0"), Muted: c("#738091"),
		Accent: c("#719CD6"), Accent2: c("#63CDCF"),
		Success: c("#81B29A"), Warning: c("#DBC074"), Error: c("#D16983"),
		Border: c("#39506D"), Selected: c("#2B3B51"),
		Gradient: grad("#63CDCF", "#719CD6", "#9D79D6"),
	},
	{
		Name: "synthwave-84", Base: c("#262335"), Surface: c("#241B2F"), Overlay: c("#34294F"),
		Text: c("#FFFFFF"), Subtext: c("#C9C6DE"), Muted: c("#848BBD"),
		Accent: c("#FF7EDB"), Accent2: c("#36F9F6"),
		Success: c("#72F1B8"), Warning: c("#FEDE5D"), Error: c("#FE4450"),
		Border: c("#495495"), Selected: c("#463465"),
		Gradient: grad("#FF7EDB", "#F97E72", "#FEDE5D"),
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
	case "macchiato":
		return "catppuccin-macchiato"
	case "frappe", "frappé", "catppuccin-frappé":
		return "catppuccin-frappe"
	case "storm":
		return "tokyo-night-storm"
	case "tokyonight-day", "tokyo-day":
		return "tokyo-night-day"
	case "rosepine-moon", "moon":
		return "rose-pine-moon"
	case "rosepine-dawn", "dawn":
		return "rose-pine-dawn"
	case "onedark", "one":
		return "one-dark"
	case "github":
		return "github-dark"
	case "ayu":
		return "ayu-dark"
	case "synthwave", "synthwave84":
		return "synthwave-84"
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
