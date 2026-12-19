// Package views implements every main-area page. Pages load their own data
// through c.Library and emit msg.* messages for app-level actions.
//
// Owned by the "ui-views" agent. Exported constructors are a contract.
// Reusable components live in the tracklist and collection subpackages;
// small rendering helpers in vkit.
package views

import (
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
)

func NewHome(c *common.Common) common.Page      { return newHome(c) }
func NewSearch(c *common.Common) common.Page    { return newSearch(c) }
func NewQueue(c *common.Common) common.Page     { return newQueue(c) }
func NewLiked(c *common.Common) common.Page     { return newLiked(c) }
func NewRecent(c *common.Common) common.Page    { return newRecent(c) }
func NewTop(c *common.Common) common.Page       { return newTop(c) }
func NewAlbums(c *common.Common) common.Page    { return newAlbums(c) }
func NewArtists(c *common.Common) common.Page   { return newArtists(c) }
func NewPlaylists(c *common.Common) common.Page { return newPlaylists(c) }
func NewAlbum(c *common.Common, id, name string) common.Page {
	return newAlbum(c, id, name)
}
func NewArtist(c *common.Common, id, name string) common.Page {
	return newArtist(c, id, name)
}
func NewPlaylist(c *common.Common, id, name string) common.Page {
	return newPlaylist(c, id, name)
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
	case msg.PageRadio:
		return newRadio(c, r)
	case msg.PageProfile:
		return newProfile(c, r.ID, r.Name)
	}
	return nil
}
