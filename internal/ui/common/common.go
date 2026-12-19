// Package common holds state shared by the app shell and all pages.
//
// CONTRACT: owned by the integrator.
package common

import (
	"context"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/theme"
)

// Common is created once by the app shell and passed by pointer to every
// component. Fields are only mutated on the Bubble Tea goroutine (in the
// app's Update), so components may read them freely in Update/View.
type Common struct {
	Styles  *theme.Styles
	Icons   icons.Set
	Keys    keys.KeyMap
	Player  backend.Player
	Library backend.Library // may be nil when not logged in to the Web API

	// State is the current playback snapshot (events already applied).
	State soloist.PlaybackState
	Auth  soloist.AuthState
	Queue soloist.Queue
	Conn  soloist.ConnState

	// Liked caches Liked Songs membership by track ID.
	Liked *LikedCache

	// CoverArt enables image rendering. SeekStep / VolumeStep from config.
	CoverArt   bool
	SeekStep   time.Duration
	VolumeStep int

	// Width/Height is the full terminal size.
	Width, Height int
}

// Ctx returns a context for backend calls with a sensible timeout.
func (c *Common) Ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

// PlayingURI returns the URI of the playing item ("" if none).
func (c *Common) PlayingURI() string { return c.State.Item.URI }

// PlayingContextURI returns the URI of the playing context ("" if none).
func (c *Common) PlayingContextURI() string { return c.State.Context.URI }

// Page is a main-area page. Pages load their own data from c.Library in
// Init and emit msg.* messages for actions that involve the app shell.
type Page interface {
	Init() tea.Cmd
	Update(tea.Msg) (Page, tea.Cmd)
	View() string
	SetSize(width, height int)
	// Title is shown in the page header / breadcrumbs.
	Title() string
	// Capturing reports whether the page is consuming text input (search
	// box, filter); the app shell then passes all keys to the page and
	// skips global single-key bindings (ctrl/alt keys still work).
	Capturing() bool
	// Focus / Blur tell the page whether it has keyboard focus.
	Focus()
	Blur()
}

// LikedCache is a concurrency-safe set of liked track IDs with a
// "known" bit (unknown IDs are fetched lazily via Fetch).
type LikedCache struct {
	mu    sync.RWMutex
	liked map[string]bool
}

func NewLikedCache() *LikedCache { return &LikedCache{liked: map[string]bool{}} }

// Get returns (liked, known).
func (l *LikedCache) Get(id string) (bool, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	v, ok := l.liked[id]
	return v, ok
}

func (l *LikedCache) Set(id string, liked bool) {
	l.mu.Lock()
	l.liked[id] = liked
	l.mu.Unlock()
}

// Unknown filters ids to those not yet known.
func (l *LikedCache) Unknown(ids []string) []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := l.liked[id]; !ok {
			out = append(out, id)
		}
	}
	return out
}

// LikedLoadedMsg is returned by FetchLiked.
type LikedLoadedMsg struct{ IDs []string }

// FetchLiked returns a command that looks up unknown ids via the library
// and stores them; it yields LikedLoadedMsg so lists can redraw.
func (c *Common) FetchLiked(ids []string) tea.Cmd {
	if c.Library == nil || c.Liked == nil {
		return nil
	}
	unknown := c.Liked.Unknown(ids)
	if len(unknown) == 0 {
		return nil
	}
	lib, cache := c.Library, c.Liked
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for i := 0; i < len(unknown); i += 50 {
			end := min(i+50, len(unknown))
			res, err := lib.ContainsTracks(ctx, unknown[i:end]...)
			if err != nil {
				return nil
			}
			for j, v := range res {
				if i+j < end {
					cache.Set(unknown[i+j], v)
				}
			}
		}
		return LikedLoadedMsg{IDs: unknown}
	}
}

// TrackSelector is implemented by pages that show a track list; the
// command palette uses it to act on the selected song.
type TrackSelector interface {
	SelectedTrack() (spotify.Track, bool)
}

// PlaylistViewer is implemented by the playlist page.
type PlaylistViewer interface {
	OpenPlaylist() (spotify.Playlist, bool)
}
