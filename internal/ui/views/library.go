package views

import (
	"context"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

func newLiked(c *common.Common) *listPage {
	p := &listPage{base: newBase(c), title: "Liked Songs", glyph: vkit.Ic(c).Liked}
	p.tracks = tracklist.New(c, tracklist.Options{
		ContextURI:  backend.LikedSongsURI,
		ContextName: "Liked Songs",
		ShowAdded:   true,
		EmptyText:   "Songs you like will appear here",
		Op:          "load liked songs",
	})
	if lib := p.lib(); lib != nil {
		p.tracks.SetLoader(func(ctx context.Context, offset, limit int) (spotify.Page[spotify.Track], error) {
			return lib.SavedTracks(ctx, offset, limit)
		})
	}
	p.info = func() string { return trackInfo(p.tracks) }
	p.onMsg = func(m tea.Msg) tea.Cmd {
		if v, ok := m.(msg.LikedChangedMsg); ok && !v.Liked {
			p.tracks.RemoveIDs(v.IDs)
		}
		return nil
	}
	return p
}

func newRecent(c *common.Common) *listPage {
	p := &listPage{base: newBase(c), title: "Recently Played", glyph: vkit.Ic(c).Recent}
	p.tracks = tracklist.New(c, tracklist.Options{
		ShowPlayed: true,
		EmptyText:  "Nothing played recently",
		Op:         "load recently played",
	})
	if lib := p.lib(); lib != nil {
		p.tracks.SetLoader(staticTracks(func(ctx context.Context) ([]spotify.Track, error) {
			return lib.RecentlyPlayed(ctx, 50)
		}))
	}
	p.info = func() string {
		if !p.tracks.Loaded() {
			return ""
		}
		return vkit.Plural(len(p.tracks.Tracks()), "track", "tracks")
	}
	return p
}

func newAlbums(c *common.Common) *listPage {
	p := &listPage{base: newBase(c), title: "Albums", glyph: vkit.Ic(c).Album}
	p.coll = collection.New(c, collection.Options{EmptyText: "Albums you save will appear here", Op: "load albums"})
	if lib := p.lib(); lib != nil {
		p.coll.SetLoader(func(ctx context.Context, _ string, offset, limit int) (collection.Page, error) {
			pg, err := lib.SavedAlbums(ctx, offset, limit)
			if err != nil {
				return collection.Page{}, err
			}
			return collection.PageFrom(pg, func(a spotify.Album) collection.Item { return collection.FromAlbum(a, true) }), nil
		})
	}
	p.info = collInfo(p.coll, "album", "albums")
	return p
}

func newArtists(c *common.Common) *listPage {
	p := &listPage{base: newBase(c), title: "Artists", glyph: vkit.Ic(c).Artist}
	p.coll = collection.New(c, collection.Options{EmptyText: "Artists you follow will appear here", Op: "load artists"})
	if lib := p.lib(); lib != nil {
		p.coll.SetLoader(func(ctx context.Context, cursor string, _, limit int) (collection.Page, error) {
			pg, err := lib.FollowedArtists(ctx, cursor, limit)
			if err != nil {
				return collection.Page{}, err
			}
			out := collection.Page{Next: pg.After, More: pg.After != "", Total: pg.Total}
			for _, a := range pg.Items {
				out.Items = append(out.Items, collection.FromArtist(a))
			}
			return out, nil
		})
	}
	p.info = collInfo(p.coll, "artist", "artists")
	return p
}

func newPlaylists(c *common.Common) *listPage {
	p := &listPage{base: newBase(c), title: "Playlists", glyph: vkit.Ic(c).Playlist}
	p.coll = collection.New(c, collection.Options{EmptyText: "Playlists you create or follow will appear here", Op: "load playlists"})
	if lib := p.lib(); lib != nil {
		var mu sync.Mutex
		meID := ""
		p.coll.SetLoader(func(ctx context.Context, _ string, offset, limit int) (collection.Page, error) {
			mu.Lock()
			if meID == "" {
				if me, err := lib.Me(ctx); err == nil {
					meID = me.ID
				}
			}
			id := meID
			mu.Unlock()
			pg, err := lib.MyPlaylists(ctx, offset, limit)
			if err != nil {
				return collection.Page{}, err
			}
			return collection.PageFrom(pg, func(pl spotify.Playlist) collection.Item { return collection.FromPlaylist(pl, id) }), nil
		})
	}
	p.info = collInfo(p.coll, "playlist", "playlists")
	return p
}

func collInfo(c *collection.Model, one, many string) func() string {
	return func() string {
		if !c.Loaded() {
			return ""
		}
		return vkit.Plural(c.Total(), one, many)
	}
}
