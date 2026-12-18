// Package demo is an offline backend: a deterministic fake music catalog
// (backend.Library) and a simulated Soloist player (backend.Player), so the
// TUI runs without a Spotify account, Soloist or network access.
//
// All artists, albums, tracks and playlists are invented.
package demo

import (
	"fmt"
	"image"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/anlakii/spotui/internal/spotify"
)

// store holds the catalog and the user's (mutable) library. NewPlayer and
// NewLibrary share one store, so playlists created in the library are
// playable and plays show up in "recently played".
type store struct {
	mu sync.RWMutex

	user spotify.User

	artists     []spotify.Artist
	artistByID  map[string]int
	albums      []spotify.Album // Tracks left empty; see albumTracks
	albumByID   map[string]int
	albumTracks map[string][]string // album id -> track ids
	tracks      map[string]spotify.Track
	trackOrder  []string            // catalog order
	artistAlbum map[string][]string // artist id -> album ids

	playlists   map[string]*playlist
	myPlaylists []string // ids in sidebar order

	liked       []saved // newest first
	savedAlbums []saved // newest first
	followed    []string
	recent      []played // newest first

	topTracks  map[spotify.TimeRange][]string
	topArtists map[spotify.TimeRange][]string

	imgMu    sync.Mutex
	imgCache map[string]image.Image

	seq int // id counter for created playlists
}

type playlist struct {
	spotify.Playlist
	items []saved
}

type saved struct {
	id string
	at time.Time
}

type played struct {
	id string
	at time.Time
}

var (
	defaultOnce  sync.Once
	defaultStore *store
)

// shared returns the process-wide demo store.
func shared() *store {
	defaultOnce.Do(func() { defaultStore = newStore(time.Now()) })
	return defaultStore
}

// ---------------------------------------------------------------------------
// word lists (all invented)

var artistNames = []string{
	"Velvet Cartographers",
	"Mira Solenne",
	"The Paper Lantern Union",
	"Okapi Drift",
	"Hollow Pine Choir",
	"Juno Vale & the Static",
	"Neon Tamarind",
	"Kestrel Abernathy-Moon",
	"Glasshouse Meridian",
	"Lumen Ferrous",
	"The Quiet Antennas",
	"Saffron Circuitry",
}

var artistGenres = [][]string{
	{"dream pop", "shoegaze"},
	{"art pop", "chamber pop"},
	{"indie folk"},
	{"downtempo", "trip hop"},
	{"choral folk", "ambient"},
	{"garage rock", "post-punk"},
	{"synthwave", "electropop"},
	{"neo soul", "jazz rap"},
	{"indie rock"},
	{"techno", "minimal"},
	{"slowcore", "lo-fi"},
	{"afrobeat fusion", "funk"},
}

var albumsPerArtist = []int{3, 3, 3, 2, 2, 3, 3, 2, 3, 2, 2, 2}

var adjectives = []string{
	"Midnight", "Paper", "Silver", "Distant", "Electric", "Hidden", "Golden",
	"Northern", "Velvet", "Hollow", "Quiet", "Wandering", "Neon", "Lucid",
	"Amber", "Borrowed", "Crooked", "Gentle", "Restless", "Salt", "Static",
	"Tender", "Violet", "Wild", "Fading", "Copper", "Paper-Thin", "Slow",
}

var nouns = []string{
	"Atlas", "Tides", "Gardens", "Signals", "Orbits", "Weather", "Rooms",
	"Satellites", "Echoes", "Harbors", "Lanterns", "Machines", "Rivers",
	"Postcards", "Horizons", "Lighthouses", "Cassettes", "Comets", "Bridges",
	"Window Seats", "Fireflies", "Afternoons", "Highways", "Moths", "Rooftops",
	"Telegrams", "Constellations", "Glaciers", "Arcades", "Ferries",
}

var singular = []string{
	"Heart", "Engine", "Ocean", "Summer", "Mirror", "Lantern", "Signal",
	"Garden", "Window", "Kite", "Compass", "Island", "Letter", "Ghost",
	"Ribbon", "Harbor", "Mountain", "Telephone", "Balcony", "Echo", "Static",
	"Polaroid", "Satellite", "Avenue", "Tide", "Wildfire", "Daydream",
}

var verbs = []string{
	"Chasing", "Folding", "Counting", "Holding", "Burning", "Leaving",
	"Painting", "Waiting for", "Calling", "Dancing with", "Running from",
	"Building", "Losing", "Finding", "Drawing", "Carrying",
}

var places = []string{
	"the Pier", "Room 214", "the Overpass", "the Last Train", "the Rooftop",
	"Saturday", "the Morning", "the Old Cinema", "Blue Street", "the Valley",
	"the Station", "Low Tide", "the Edge of Town", "the Laundromat", "July",
}

var tails = []string{"", "", "", "", "", " (Interlude)", " (Reprise)", " (Demo)", " Pt. II", " (Live at the Annex)"}

var labels = []string{"Lanternlight Records", "Paper Moth", "Signal & Tide", "Hollow Oak Audio", "Kite Machine"}

var playlistDefs = []struct{ name, desc string }{
	{"Late Night Drive", "Neon, reverb and empty highways."},
	{"Morning Coffee", "Gentle songs for slow starts."},
	{"Deep Focus", "Instrumental-leaning tracks to get things done."},
	{"Rainy Window", "Grey skies, warm headphones."},
	{"Weekend Garden", "Sunlit indie for pottering about."},
	{"Running Mix", "Keep the pace up."},
	{"Lo-Fi Lanterns", "Hazy beats and tape hiss."},
	{"Throwbacks", "Older favourites from the catalog."},
	{"Sleepy Sundays", "Wind down."},
	{"New Arrivals", "The latest releases from artists you follow."},
}

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func makeID(r *rand.Rand) string {
	var b [22]byte
	for i := range b {
		b[i] = base62[r.IntN(len(base62))]
	}
	return string(b[:])
}

func coverURL(seed string) string { return "demo://cover/" + seed }

func coverImages(seed string) []spotify.Image {
	u := coverURL(seed)
	return []spotify.Image{
		{URL: u, Width: 640, Height: 640},
		{URL: u, Width: 300, Height: 300},
		{URL: u, Width: 64, Height: 64},
	}
}

func pick[T any](r *rand.Rand, xs []T) T { return xs[r.IntN(len(xs))] }

// newStore builds the deterministic catalog. now only anchors timestamps
// (added at, played at); content does not depend on it.
func newStore(now time.Time) *store {
	r := rand.New(rand.NewPCG(0x5907, 0x1d8))
	s := &store{
		user: spotify.User{
			ID: "demo-listener", DisplayName: "Demo Listener",
			URI: "spotify:user:demo-listener", Product: "premium", Country: "SE",
			Images: coverImages("artist-user"),
		},
		artistByID:  map[string]int{},
		albumByID:   map[string]int{},
		albumTracks: map[string][]string{},
		tracks:      map[string]spotify.Track{},
		artistAlbum: map[string][]string{},
		playlists:   map[string]*playlist{},
		topTracks:   map[spotify.TimeRange][]string{},
		topArtists:  map[spotify.TimeRange][]string{},
		imgCache:    map[string]image.Image{},
	}
	s.user.Followers.Total = 17

	for i, name := range artistNames {
		id := makeID(r)
		a := spotify.Artist{
			ID: id, URI: "spotify:artist:" + id, Name: name,
			Genres:     artistGenres[i],
			Images:     coverImages(fmt.Sprintf("artist-%02d", i)),
			Popularity: 35 + r.IntN(60),
		}
		a.Followers.Total = 1200 + r.IntN(900000)
		s.artistByID[id] = len(s.artists)
		s.artists = append(s.artists, a)
	}

	usedAlbum := map[string]bool{}
	albumName := func() string {
		for {
			var n string
			switch r.IntN(4) {
			case 0:
				n = pick(r, adjectives) + " " + pick(r, nouns)
			case 1:
				n = pick(r, nouns) + " & " + pick(r, nouns)
			case 2:
				n = "The " + pick(r, adjectives) + " " + pick(r, nouns)
			default:
				n = pick(r, singular) + " of " + pick(r, nouns)
			}
			if !usedAlbum[n] {
				usedAlbum[n] = true
				return n
			}
		}
	}
	usedTrack := map[string]bool{}
	trackName := func() string {
		for {
			var n string
			switch r.IntN(6) {
			case 0:
				n = pick(r, adjectives) + " " + pick(r, singular)
			case 1:
				n = pick(r, verbs) + " " + pick(r, nouns)
			case 2:
				n = pick(r, singular) + " in " + pick(r, places)
			case 3:
				n = "After " + pick(r, places)
			case 4:
				n = pick(r, verbs) + " " + pick(r, places)
			default:
				n = pick(r, adjectives) + " " + pick(r, nouns)
			}
			n += pick(r, tails)
			if !usedTrack[n] {
				usedTrack[n] = true
				return n
			}
		}
	}

	albumNo := 0
	for ai, count := range albumsPerArtist {
		artist := s.artists[ai]
		simple := spotify.Artist{ID: artist.ID, URI: artist.URI, Name: artist.Name}
		year := 2008 + r.IntN(6)
		for k := 0; k < count; k++ {
			id := makeID(r)
			kind := "album"
			n := 9 + r.IntN(5)
			if albumNo%10 == 7 {
				kind, n = "single", 2
			} else if albumNo%10 == 3 && n > 10 {
				kind, n = "album", 6 // an EP-sized album
			}
			year += 1 + r.IntN(4)
			if year > 2026 {
				year = 2026
			}
			artists := []spotify.Artist{simple}
			if r.IntN(8) == 0 {
				o := s.artists[(ai+1+r.IntN(len(s.artists)-1))%len(s.artists)]
				artists = append(artists, spotify.Artist{ID: o.ID, URI: o.URI, Name: o.Name})
			}
			al := spotify.Album{
				ID: id, URI: "spotify:album:" + id, Name: albumName(), AlbumType: kind,
				Artists: artists, Images: coverImages(fmt.Sprintf("album-%02d", albumNo)),
				ReleaseDate:          fmt.Sprintf("%d-%02d-%02d", year, 1+r.IntN(12), 1+r.IntN(28)),
				ReleaseDatePrecision: "day", TotalTracks: n,
				Label: pick(r, labels), Genres: artist.Genres, Popularity: 20 + r.IntN(75),
			}
			if kind == "single" {
				al.Name = trackName()
			}
			s.albumByID[id] = len(s.albums)
			s.albums = append(s.albums, al)
			s.artistAlbum[artist.ID] = append(s.artistAlbum[artist.ID], id)
			albumNo++

			ref := al // simplified album embedded in tracks
			ref.Tracks = spotify.Page[spotify.Track]{}
			for tn := 1; tn <= n; tn++ {
				tid := makeID(r)
				name := trackName()
				if kind == "single" && tn == 1 {
					name = al.Name
				}
				dur := int64(125_000 + r.IntN(270_000))
				if tn == n && r.IntN(3) == 0 {
					dur += 120_000 // long closer
				}
				tr := spotify.Track{
					ID: tid, URI: "spotify:track:" + tid, Name: name,
					Artists: artists, Album: ref, DurationMS: dur,
					Explicit: r.IntN(8) == 0, TrackNumber: tn, DiscNumber: 1,
					Popularity: clampInt(al.Popularity+r.IntN(40)-20, 1, 100),
					Type:       "track",
				}
				if len(artists) == 1 && r.IntN(9) == 0 {
					o := s.artists[r.IntN(len(s.artists))]
					if o.ID != artist.ID {
						tr.Artists = append([]spotify.Artist{simple}, spotify.Artist{ID: o.ID, URI: o.URI, Name: o.Name})
					}
				}
				s.tracks[tid] = tr
				s.trackOrder = append(s.trackOrder, tid)
				s.albumTracks[id] = append(s.albumTracks[id], tid)
			}
		}
	}

	// Playlists: mostly the user's own, two followed from other curators.
	curator := spotify.User{ID: "spotui-curators", DisplayName: "spotui curators", URI: "spotify:user:spotui-curators"}
	for i, def := range playlistDefs {
		id := makeID(r)
		owner := s.user
		if i == 7 || i == 9 {
			owner = curator
		}
		pl := &playlist{Playlist: spotify.Playlist{
			ID: id, URI: "spotify:playlist:" + id, Name: def.name, Description: def.desc,
			Owner: owner, Images: coverImages(fmt.Sprintf("playlist-%02d", i)),
			Public: i%3 != 0, SnapshotID: "snap-1", Followers: r.IntN(5000),
		}}
		n := 22 + r.IntN(50)
		perm := r.Perm(len(s.trackOrder))
		for k := 0; k < n; k++ {
			pl.items = append(pl.items, saved{
				id: s.trackOrder[perm[k]],
				at: now.Add(-time.Duration(400-k*5-r.IntN(4)) * 24 * time.Hour),
			})
		}
		if i == 9 { // "New Arrivals": newest albums first
			pl.items = pl.items[:0]
			idx := make([]int, len(s.albums))
			for k := range idx {
				idx[k] = k
			}
			sort.SliceStable(idx, func(a, b int) bool { return s.albums[idx[a]].ReleaseDate > s.albums[idx[b]].ReleaseDate })
			for k, ai := range idx[:8] {
				tids := s.albumTracks[s.albums[ai].ID]
				pl.items = append(pl.items, saved{id: tids[r.IntN(len(tids))], at: now.Add(-time.Duration(k) * 26 * time.Hour)})
			}
		}
		pl.TrackCount = len(pl.items)
		s.playlists[id] = pl
		s.myPlaylists = append(s.myPlaylists, id)
	}

	// Liked songs, newest first.
	perm := r.Perm(len(s.trackOrder))
	for k := 0; k < 96; k++ {
		s.liked = append(s.liked, saved{
			id: s.trackOrder[perm[k]],
			at: now.Add(-time.Duration(k)*31*time.Hour - time.Duration(r.IntN(3600))*time.Second),
		})
	}
	perm = r.Perm(len(s.albums))
	for k := 0; k < 9; k++ {
		s.savedAlbums = append(s.savedAlbums, saved{id: s.albums[perm[k]].ID, at: now.Add(-time.Duration(k) * 9 * 24 * time.Hour)})
	}
	perm = r.Perm(len(s.artists))
	for k := 0; k < 8; k++ {
		s.followed = append(s.followed, s.artists[perm[k]].ID)
	}
	at := now.Add(-12 * time.Minute)
	for k := 0; k < 30; k++ {
		id := s.liked[r.IntN(len(s.liked))].id
		if r.IntN(3) == 0 {
			id = s.trackOrder[r.IntN(len(s.trackOrder))]
		}
		s.recent = append(s.recent, played{id: id, at: at})
		at = at.Add(-time.Duration(s.tracks[id].DurationMS)*time.Millisecond - time.Duration(r.IntN(40))*time.Minute)
	}

	// Top items: popularity with per-range jitter.
	for i, tr := range []spotify.TimeRange{spotify.ShortTerm, spotify.MediumTerm, spotify.LongTerm} {
		rr := rand.New(rand.NewPCG(uint64(i+11), 77))
		ids := append([]string(nil), s.trackOrder...)
		score := map[string]int{}
		for _, id := range ids {
			score[id] = s.tracks[id].Popularity + rr.IntN(60)
		}
		sort.SliceStable(ids, func(a, b int) bool { return score[ids[a]] > score[ids[b]] })
		s.topTracks[tr] = ids[:50]
		aids := make([]string, len(s.artists))
		ascore := map[string]int{}
		for k, a := range s.artists {
			aids[k] = a.ID
			ascore[a.ID] = a.Popularity + rr.IntN(50)
		}
		sort.SliceStable(aids, func(a, b int) bool { return ascore[aids[a]] > ascore[aids[b]] })
		s.topArtists[tr] = aids
	}
	return s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// --- lookups (callers hold s.mu) ---

func (s *store) track(id string) (spotify.Track, bool) {
	t, ok := s.tracks[id]
	return t, ok
}

func (s *store) album(id string) (spotify.Album, bool) {
	i, ok := s.albumByID[id]
	if !ok {
		return spotify.Album{}, false
	}
	return s.albums[i], true
}

func (s *store) artist(id string) (spotify.Artist, bool) {
	i, ok := s.artistByID[id]
	if !ok {
		return spotify.Artist{}, false
	}
	return s.artists[i], true
}

// artistTrackIDs lists an artist's tracks, most popular first.
func (s *store) artistTrackIDs(id string) []string {
	var ids []string
	for _, aid := range s.artistAlbum[id] {
		ids = append(ids, s.albumTracks[aid]...)
	}
	for _, tid := range s.trackOrder { // features on other albums
		t := s.tracks[tid]
		for k, a := range t.Artists {
			if k > 0 && a.ID == id {
				ids = append(ids, tid)
			}
		}
	}
	sort.SliceStable(ids, func(a, b int) bool { return s.tracks[ids[a]].Popularity > s.tracks[ids[b]].Popularity })
	return ids
}

// contextTrackIDs resolves a context URI to its ordered track ids.
func (s *store) contextTrackIDs(uri string) ([]string, bool) {
	if uri == likedSongsURI {
		ids := make([]string, len(s.liked))
		for i, l := range s.liked {
			ids[i] = l.id
		}
		return ids, true
	}
	id := spotify.IDFromURI(uri)
	switch spotify.KindFromURI(uri) {
	case "album":
		ids, ok := s.albumTracks[id]
		return append([]string(nil), ids...), ok
	case "playlist":
		pl, ok := s.playlists[id]
		if !ok {
			return nil, false
		}
		ids := make([]string, len(pl.items))
		for i, it := range pl.items {
			ids[i] = it.id
		}
		return ids, true
	case "artist":
		if _, ok := s.artistByID[id]; !ok {
			return nil, false
		}
		return s.artistTrackIDs(id), true
	}
	return nil, false
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), sub)
}
