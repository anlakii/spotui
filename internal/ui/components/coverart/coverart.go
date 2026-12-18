// Package coverart renders album art in the terminal with Unicode
// half-blocks (two pixels per cell, truecolor with 256-colour fallback via
// lipgloss/termenv), and caches rendered results.
//
// STUB: owned by the "ui-chrome" agent. Exported signatures are a contract.
package coverart

import (
	"image"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
)

// LoadedMsg is delivered when a Fetch completes.
type LoadedMsg struct {
	URL           string
	Width, Height int    // in cells
	Art           string // rendered, exactly Width x Height cells
	Err           error
}

// Render draws img into width x height terminal cells.
func Render(img image.Image, width, height int) string { return "" }

// Placeholder renders an empty cover of the given size (music-note glyph
// on a muted background) for loading / missing art.
func Placeholder(width, height int, glyph string) string { return "" }

// Cached returns a previously rendered cover for url at this size.
func Cached(url string, width, height int) (string, bool) { return "", false }

// Fetch downloads (via lib.Image), renders off the UI goroutine, caches,
// and returns LoadedMsg. Returns nil when url == "" or lib == nil.
func Fetch(lib backend.Library, url string, width, height int) tea.Cmd { return nil }
