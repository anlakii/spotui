// Package views implements every main-area page. Pages load their own data
// through c.Library and emit msg.* messages for app-level actions.
//
// STUB: owned by the "ui-views" agent. Exported constructors are a
// contract; add files / subpackages freely (e.g. views/tracklist).
package views

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
)

func NewHome(c *common.Common) common.Page      { return newPlaceholder(c, "Home") }
func NewSearch(c *common.Common) common.Page    { return newPlaceholder(c, "Search") }
func NewQueue(c *common.Common) common.Page     { return newPlaceholder(c, "Queue") }
func NewLiked(c *common.Common) common.Page     { return newPlaceholder(c, "Liked Songs") }
func NewRecent(c *common.Common) common.Page    { return newPlaceholder(c, "Recently Played") }
func NewTop(c *common.Common) common.Page       { return newPlaceholder(c, "Top Tracks & Artists") }
func NewAlbums(c *common.Common) common.Page    { return newPlaceholder(c, "Albums") }
func NewArtists(c *common.Common) common.Page   { return newPlaceholder(c, "Artists") }
func NewPlaylists(c *common.Common) common.Page { return newPlaceholder(c, "Playlists") }
func NewAlbum(c *common.Common, id, name string) common.Page {
	return newPlaceholder(c, name)
}
func NewArtist(c *common.Common, id, name string) common.Page {
	return newPlaceholder(c, name)
}
func NewPlaylist(c *common.Common, id, name string) common.Page {
	return newPlaceholder(c, name)
}

// ForRoute builds the page for r. Returns nil for PageDevice and
// PageNowPlaying, which the app shell / nowplaying package provide.
func ForRoute(c *common.Common, r msg.Route) common.Page {
	switch r.Page {
	case msg.PageHome:
		return NewHome(c)
	case msg.PageSearch:
		return NewSearch(c)
	case msg.PageQueue:
		return NewQueue(c)
	case msg.PageLiked:
		return NewLiked(c)
	case msg.PageRecent:
		return NewRecent(c)
	case msg.PageTop:
		return NewTop(c)
	case msg.PageAlbums:
		return NewAlbums(c)
	case msg.PageArtists:
		return NewArtists(c)
	case msg.PagePlaylists:
		return NewPlaylists(c)
	case msg.PageAlbum:
		return NewAlbum(c, r.ID, r.Name)
	case msg.PageArtist:
		return NewArtist(c, r.ID, r.Name)
	case msg.PagePlaylist:
		return NewPlaylist(c, r.ID, r.Name)
	}
	return nil
}

type placeholder struct {
	c     *common.Common
	title string
}

func newPlaceholder(c *common.Common, t string) common.Page { return &placeholder{c: c, title: t} }

func (p *placeholder) Init() tea.Cmd                         { return nil }
func (p *placeholder) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (p *placeholder) View() string                          { return p.title }
func (p *placeholder) SetSize(int, int)                      {}
func (p *placeholder) Title() string                         { return p.title }
func (p *placeholder) Capturing() bool                       { return false }
func (p *placeholder) Focus()                                {}
func (p *placeholder) Blur()                                 {}
