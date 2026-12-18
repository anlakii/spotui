package views

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/collection"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

// SearchDebounce is the delay after the last keystroke before searching.
const SearchDebounce = 350 * time.Millisecond

// SearchLimit is the number of results requested per type.
const SearchLimit = 10

// lastSearch remembers the query across page instances (UI goroutine only).
var lastSearch string

type searchFocus int

const (
	focusInput searchFocus = iota
	focusTop
	focusResults
)

type searchDebounceMsg struct{ pid, seq int }

type searchResultMsg struct {
	pid   int
	query string
	res   spotify.SearchResults
	err   error
}

type topResult struct {
	kind     string
	title    string
	subtitle string
	track    *spotify.Track
	item     *collection.Item
}

var searchTabs = []string{"Tracks", "Albums", "Artists", "Playlists"}

type searchPage struct {
	base
	input     textinput.Model
	focus     searchFocus
	seq       int
	query     string
	searching bool
	err       error
	hasRes    bool
	tab       int
	top       *topResult

	tracks    *tracklist.Model
	albums    *collection.Model
	artists   *collection.Model
	playlists *collection.Model
}

func newSearch(c *common.Common) *searchPage {
	st := vkit.St(c)
	p := &searchPage{base: newBase(c)}
	p.input = vkit.NewInput(st, vkit.Ic(c).Search+" ", "What do you want to listen to?")
	p.tracks = tracklist.New(c, tracklist.Options{EmptyText: "No tracks found"})
	p.albums = collection.New(c, collection.Options{EmptyText: "No albums found"})
	p.artists = collection.New(c, collection.Options{EmptyText: "No artists found"})
	p.playlists = collection.New(c, collection.Options{EmptyText: "No playlists found"})
	return p
}

func (p *searchPage) Title() string {
	if p.query != "" {
		return "Search: " + p.query
	}
	return "Search"
}

func (p *searchPage) Init() tea.Cmd {
	if p.lib() == nil {
		return nil
	}
	if lastSearch != "" && p.query == "" {
		p.input.SetValue(lastSearch)
		p.input.CursorEnd()
		p.focus = focusResults
		p.input.Blur()
		p.layout()
		return p.run(lastSearch)
	}
	p.focus = focusInput
	p.layout()
	return p.input.Focus()
}

func (p *searchPage) run(q string) tea.Cmd {
	q = strings.TrimSpace(q)
	if q == "" || p.lib() == nil {
		return nil
	}
	p.query = q
	lastSearch = q
	p.searching = true
	p.err = nil
	lib, pid := p.lib(), p.base.id
	return call(func(ctx context.Context) tea.Msg {
		res, err := lib.Search(ctx, q, SearchLimit)
		return searchResultMsg{pid: pid, query: q, res: res, err: err}
	})
}

func (p *searchPage) setResults(r spotify.SearchResults) {
	p.hasRes = true
	p.tracks.SetTracks(r.Tracks.Items, false, 0)
	var al, ar, pl []collection.Item
	for _, a := range r.Albums.Items {
		if a.ID != "" {
			al = append(al, collection.FromAlbum(a, true))
		}
	}
	for _, a := range r.Artists.Items {
		if a.ID != "" {
			ar = append(ar, collection.FromArtist(a))
		}
	}
	for _, x := range r.Playlists.Items {
		if x.ID != "" {
			pl = append(pl, collection.FromPlaylist(x, ""))
		}
	}
	p.albums.SetItems(al, false, 0)
	p.artists.SetItems(ar, false, 0)
	p.playlists.SetItems(pl, false, 0)
	p.top = pickTop(p.query, r, ar, al)
	p.layout()
}

func pickTop(q string, r spotify.SearchResults, artists, albums []collection.Item) *topResult {
	eq := func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), q) }
	for i := range artists {
		if eq(artists[i].Title) {
			return &topResult{kind: "Artist", title: artists[i].Title, subtitle: artists[i].Subtitle, item: &artists[i]}
		}
	}
	for i := range albums {
		if eq(albums[i].Title) {
			return &topResult{kind: vkit.AlbumKind(*albums[i].Album), title: albums[i].Title, subtitle: vkit.ArtistNames(albums[i].Album.Artists), item: &albums[i]}
		}
	}
	if len(r.Tracks.Items) > 0 {
		t := r.Tracks.Items[0]
		return &topResult{kind: "Song", title: t.Name, subtitle: t.ArtistNames(), track: &t}
	}
	if len(artists) > 0 {
		return &topResult{kind: "Artist", title: artists[0].Title, subtitle: artists[0].Subtitle, item: &artists[0]}
	}
	return nil
}

// layout ------------------------------------------------------------------------

func (p *searchPage) inputH() int {
	if p.h >= 14 {
		return 3
	}
	return 1
}

func (p *searchPage) showTop() bool {
	return p.tab == 0 && p.top != nil && p.h >= 24
}

func (p *searchPage) bodyTop() int {
	n := p.inputH() + 2 // input, tabs, gap
	if p.showTop() {
		n += 5 // heading, 3-line card, gap
	}
	return n
}

func (p *searchPage) layout() {
	bh := max(p.h-p.bodyTop(), 0)
	iw := p.w - 6
	if p.inputH() == 1 {
		iw = p.w - 4
	}
	p.input.Width = max(iw-vkit.Width(p.input.Prompt), 1)
	p.tracks.SetSize(p.w, bh)
	p.albums.SetSize(p.w, bh)
	p.artists.SetSize(p.w, bh)
	p.playlists.SetSize(p.w, bh)
	for i, l := range []interface {
		Focus()
		Blur()
	}{p.tracks, p.albums, p.artists, p.playlists} {
		if p.focused && p.focus == focusResults && i == p.tab {
			l.Focus()
		} else {
			l.Blur()
		}
	}
	if p.focus == focusTop && !p.showTop() {
		p.focus = focusResults
	}
}

func (p *searchPage) active(m tea.Msg) tea.Cmd {
	switch p.tab {
	case 0:
		return p.tracks.Update(m)
	case 1:
		return p.albums.Update(m)
	case 2:
		return p.artists.Update(m)
	}
	return p.playlists.Update(m)
}

func (p *searchPage) activeAtTop() bool {
	switch p.tab {
	case 0:
		return p.tracks.AtTop() && !p.tracks.Filtered()
	case 1:
		return p.albums.AtTop() && !p.albums.Filtered()
	case 2:
		return p.artists.AtTop() && !p.artists.Filtered()
	}
	return p.playlists.AtTop() && !p.playlists.Filtered()
}

func (p *searchPage) listCapturing() bool {
	return p.tracks.Capturing() || p.albums.Capturing() || p.artists.Capturing() || p.playlists.Capturing()
}

// Update ---------------------------------------------------------------------------

func (p *searchPage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	km := vkit.Km(p.c)
	switch v := m.(type) {
	case searchDebounceMsg:
		if v.pid != p.base.id || v.seq != p.seq {
			return p, nil
		}
		if q := strings.TrimSpace(p.input.Value()); q != "" && q != p.query {
			return p, p.run(q)
		}
		return p, nil
	case searchResultMsg:
		if v.pid != p.base.id || v.query != p.query {
			return p, nil
		}
		p.searching = false
		if v.err != nil {
			p.err = v.err
			return p, errCmd("search", v.err)
		}
		p.setResults(v.res)
		return p, p.active(nil)
	case msg.TickMsg:
		p.frame++
		return p, tea.Batch(p.tracks.Update(m), p.albums.Update(m), p.artists.Update(m), p.playlists.Update(m))
	case tea.KeyMsg:
		return p, p.handleKey(v, km)
	case tea.MouseMsg:
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			switch {
			case v.Y < p.inputH():
				p.focus = focusInput
				p.layout()
				return p, p.input.Focus()
			case v.Y >= p.bodyTop():
				p.focus = focusResults
				p.input.Blur()
				p.layout()
			}
		}
		return p, p.active(vkit.ShiftMouse(v, 0, p.bodyTop()))
	}
	return p, p.active(m)
}

func (p *searchPage) handleKey(k tea.KeyMsg, km keys.KeyMap) tea.Cmd {
	if p.lib() == nil {
		if key.Matches(k, km.Back) {
			return msg.Cmd(msg.BackMsg{})
		}
		return nil
	}
	if p.focus == focusInput {
		switch k.Type {
		case tea.KeyEnter:
			p.focus = focusResults
			p.input.Blur()
			p.layout()
			q := strings.TrimSpace(p.input.Value())
			if q != "" && (q != p.query || p.err != nil) {
				return p.run(q)
			}
			return nil
		case tea.KeyEsc, tea.KeyDown:
			p.input.Blur()
			p.focus = focusResults
			if p.showTop() {
				p.focus = focusTop
			}
			p.layout()
			return nil
		}
		before := p.input.Value()
		var cmd tea.Cmd
		p.input, cmd = p.input.Update(k)
		if p.input.Value() != before {
			p.seq++
			seq, pid := p.seq, p.base.id
			cmd = tea.Batch(cmd, tea.Tick(SearchDebounce, func(time.Time) tea.Msg {
				return searchDebounceMsg{pid: pid, seq: seq}
			}))
		}
		return cmd
	}
	if p.listCapturing() {
		return p.active(k)
	}
	switch {
	case key.Matches(k, km.Search):
		p.focus = focusInput
		p.layout()
		p.input.CursorEnd()
		return p.input.Focus()
	case key.Matches(k, km.NextTab):
		p.tab = (p.tab + 1) % len(searchTabs)
		p.layout()
		return p.active(nil)
	case key.Matches(k, km.PrevTab):
		p.tab = (p.tab + len(searchTabs) - 1) % len(searchTabs)
		p.layout()
		return p.active(nil)
	case key.Matches(k, km.Refresh):
		if p.query != "" {
			return p.run(p.query)
		}
		return nil
	}
	if p.focus == focusTop {
		switch {
		case key.Matches(k, km.Up):
			p.focus = focusInput
			p.layout()
			return p.input.Focus()
		case key.Matches(k, km.Down):
			p.focus = focusResults
			p.layout()
			return nil
		case key.Matches(k, km.Back):
			return msg.Cmd(msg.BackMsg{})
		}
		return p.topAction(k, km)
	}
	if key.Matches(k, km.Up) && p.activeAtTop() {
		if p.showTop() {
			p.focus = focusTop
		} else {
			p.focus = focusInput
			p.layout()
			return p.input.Focus()
		}
		p.layout()
		return nil
	}
	return p.active(k)
}

func (p *searchPage) topAction(k tea.KeyMsg, km keys.KeyMap) tea.Cmd {
	t := p.top
	if t == nil {
		return nil
	}
	if t.track != nil {
		if key.Matches(k, km.Enter) || key.Matches(k, km.PlayContext) {
			return msg.Cmd(msg.PlayTrackMsg{Track: *t.track, TrackURIs: p.tracks.URIs()})
		}
		return tracklist.TrackAction(p.c, km, k, *t.track)
	}
	return collection.ItemAction(km, k, *t.item)
}

// View --------------------------------------------------------------------------

func (p *searchPage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	if p.lib() == nil {
		return vkit.NotLoggedIn(st, ic, p.w, p.h)
	}
	var lines []string
	// input
	inputView := p.input.View()
	if p.inputH() == 3 {
		bc := st.Palette.Border
		if p.focus == focusInput && p.focused {
			bc = st.Palette.Accent
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(bc).
			Padding(0, 1).Width(max(p.w-2, 1)).MaxWidth(p.w)
		lines = append(lines, vkit.Lines(vkit.Fit(box.Render(vkit.Trunc(inputView, max(p.w-4, 1))), p.w, 3))...)
	} else {
		lines = append(lines, " "+inputView)
	}
	// tabs with counts
	labels := make([]string, len(searchTabs))
	counts := []int{len(p.tracks.Tracks()), len(p.albums.Items()), len(p.artists.Items()), len(p.playlists.Items())}
	for i, t := range searchTabs {
		labels[i] = t
		if p.hasRes {
			labels[i] += " " + strconv.Itoa(counts[i])
		}
	}
	tabs := vkit.Tabs(st, labels, p.tab, p.w-2)
	hint := ""
	if p.searching {
		hint = vkit.AccentStyle(st).Render(vkit.Spinner(p.frame)) + " " + vkit.MutedStyle(st).Render("searching…")
	} else {
		hint = vkit.HelpLine(st, 24, vkit.HelpItem{Key: "[ ]", Desc: "tabs"}, vkit.H(km.Search, "edit"))
	}
	if vkit.Width(tabs)+vkit.Width(hint)+3 <= p.w {
		lines = append(lines, " "+vkit.PadRight(tabs, p.w-vkit.Width(hint)-2)+hint)
	} else {
		lines = append(lines, " "+tabs)
	}
	lines = append(lines, "")
	body := p.h - len(lines)
	switch {
	case p.err != nil && !p.hasRes:
		lines = append(lines, vkit.Lines(vkit.ErrorState(st, ic, km, "search", p.err, p.w, body))...)
		return vkit.FitLines(lines, p.w, p.h)
	case !p.hasRes && p.searching:
		lines = append(lines, vkit.Lines(vkit.Loading(st, p.frame, "Searching for “"+p.query+"”…", p.w, body))...)
		return vkit.FitLines(lines, p.w, p.h)
	case !p.hasRes:
		lines = append(lines, vkit.Lines(vkit.State(st, ic.Search, "Search Spotify",
			"Find songs, albums, artists and playlists. Type to search, enter to jump to results.", p.w, body))...)
		return vkit.FitLines(lines, p.w, p.h)
	}
	if p.showTop() {
		lines = append(lines, " "+vkit.Heading(st, "Top result", "", p.w-2))
		lines = append(lines, p.topCard(p.w)...)
		lines = append(lines, "")
	}
	var lv string
	switch p.tab {
	case 0:
		lv = p.tracks.View()
	case 1:
		lv = p.albums.View()
	case 2:
		lv = p.artists.View()
	default:
		lv = p.playlists.View()
	}
	lines = append(lines, strings.Split(lv, "\n")...)
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *searchPage) topCard(w int) []string {
	st, km := vkit.St(p.c), vkit.Km(p.c)
	t := p.top
	sel := p.focus == focusTop && p.focused
	mark := "  "
	if sel {
		mark = vkit.AccentStyle(st).Render("▌") + " "
	}
	ts := vkit.TitleStyle(st)
	if sel {
		ts = ts.Foreground(st.Palette.Accent)
	}
	action := "open"
	if t.track != nil {
		action = "play"
	}
	l1 := mark + ts.Render(t.title)
	l2 := "  " + vkit.Badge(st, strings.ToUpper(t.kind)) + vkit.MutedStyle(st).Render(vkit.Dot+t.subtitle)
	l3 := "  " + vkit.HelpLine(st, w-4, vkit.H(km.Enter, action), vkit.H(km.Queue, "queue"), vkit.H(km.CopyLink, "copy link"))
	return []string{vkit.PadRight(" "+l1, w), vkit.PadRight(" "+l2, w), vkit.PadRight(" "+l3, w)}
}

func (p *searchPage) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

func (p *searchPage) Capturing() bool {
	return p.focused && ((p.focus == focusInput && p.lib() != nil) || p.listCapturing())
}

func (p *searchPage) Focus() {
	p.focused = true
	if p.focus == focusInput {
		p.input.Focus()
	}
	p.layout()
}

func (p *searchPage) Blur() {
	p.focused = false
	p.input.Blur()
	p.layout()
}

// IsSearch marks the search page so the app shell forwards the Search key
// to it (to refocus the input) instead of re-navigating.
func (p *searchPage) IsSearch() bool { return true }
