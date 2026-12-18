// Package logo renders the spotui wordmark: a one-line gradient logo for
// the sidebar header and a three-row block wordmark for the splash.
package logo

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/anlakii/spotui/internal/ui/theme"
)

// Name is the product name.
const Name = "spotui"

// Tagline is shown under the splash wordmark.
const Tagline = "spotify in your terminal"

// wordmark is "spotui" in a box-drawing block font (3 rows x 16 cells).
var wordmark = []string{
	"┏━┓┏━┓┏━┓╺┳╸╻ ╻╻",
	"┗━┓┣━┛┃ ┃ ┃ ┃ ┃┃",
	"┗━┛╹  ┗━┛ ╹ ┗━┛╹",
}

// WordmarkWidth / WordmarkHeight are the block wordmark's size in cells.
const (
	WordmarkWidth  = 16
	WordmarkHeight = 3
)

// Logo is the one-line logo: a note glyph in the accent colour followed
// by the bold, gradient-coloured name (8 cells wide).
func Logo(styles *theme.Styles) string {
	return LogoWith(styles, "♫")
}

// LogoWith is Logo with a custom mark glyph (e.g. icons.Set.Logo); an
// empty mark renders the name only.
func LogoWith(styles *theme.Styles, mark string) string {
	name := styles.GradientBold(Name)
	if mark == "" {
		return name
	}
	return styles.Accent.Bold(true).Render(mark) + " " + name
}

// Wordmark is the 3-row block wordmark with the palette gradient.
func Wordmark(styles *theme.Styles) string {
	return theme.GradientStyle(strings.Join(wordmark, "\n"), styles.Palette.Gradient,
		lipgloss.NewStyle().Bold(true))
}

// Splash renders a centred splash screen of exactly width x height cells:
// the block wordmark, the tagline and a status line (e.g. a spinner frame
// and "Connecting to Soloist…"). Falls back to the one-line logo when
// there is no room for the wordmark.
func Splash(styles *theme.Styles, width, height int, status string) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	var block []string
	if width >= WordmarkWidth+2 && height >= WordmarkHeight+4 {
		block = append(block, strings.Split(Wordmark(styles), "\n")...)
		block = append(block, "", styles.Muted.Render(spaced(Tagline)))
	} else {
		block = append(block, Logo(styles))
	}
	if status != "" {
		block = append(block, "", status)
	}
	// Centre each line, then the block vertically.
	lines := make([]string, 0, height)
	top := max(0, (height-len(block))/2)
	for i := 0; i < top; i++ {
		lines = append(lines, strings.Repeat(" ", width))
	}
	for _, l := range block {
		if len(lines) == height {
			break
		}
		lines = append(lines, centerLine(l, width))
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}

func spaced(s string) string {
	if len(s) > 40 {
		return s
	}
	return strings.Join(strings.Split(s, ""), " ")
}

func centerLine(s string, w int) string {
	sw := ansi.StringWidth(s)
	if sw > w {
		s = ansi.Truncate(s, w, "…")
		sw = ansi.StringWidth(s)
	}
	l := (w - sw) / 2
	return strings.Repeat(" ", l) + s + strings.Repeat(" ", w-sw-l)
}
