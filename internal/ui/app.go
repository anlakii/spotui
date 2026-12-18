// Package ui is the Bubble Tea application shell: layout, sidebar,
// routing, global keys, player event pump, overlays.
//
// STUB: owned by the "ui-app" agent. Options / New / Run are a contract.
package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
)

// Options configures the app.
type Options struct {
	Player  backend.Player
	Library backend.Library // nil when not logged in to the Web API

	Theme      string // theme.Names() entry
	Icons      string // "unicode", "nerd", "ascii"
	CoverArt   bool
	Mouse      bool
	SeekStep   time.Duration
	VolumeStep int
	StartPage  string // "home", "liked", "playlists", ...

	// Demo marks the offline demo backend (shown in the status line).
	Demo bool
	// LibraryError explains why Library is nil (shown on the home page).
	LibraryError string
	// SaveTheme persists a theme change made with the Theme key (may be nil).
	SaveTheme func(name string) error
}

// New builds the root model.
func New(opts Options) tea.Model { return model{} }

// Run starts the program (alt screen, optional mouse) and blocks.
func Run(opts Options) error {
	_, err := tea.NewProgram(New(opts), tea.WithAltScreen()).Run()
	return err
}

type model struct{}

func (model) Init() tea.Cmd                         { return tea.Quit }
func (m model) Update(tea.Msg) (tea.Model, tea.Cmd) { return m, nil }
func (model) View() string                          { return "" }
