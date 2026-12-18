package nowplaying

import (
	"context"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/demo"
	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/keys"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

type fakeLib struct{ backend.Library }

func (fakeLib) Image(_ context.Context, url string) (image.Image, error) {
	return demo.Cover(url), nil
}

func (fakeLib) ContainsTracks(_ context.Context, ids ...string) ([]bool, error) {
	return make([]bool, len(ids)), nil
}

func ent(uri, typ, name string) soloist.Entity {
	return soloist.Entity{URI: uri, EntityType: typ, Decorations: soloist.Decorations{Identity: &soloist.Identity{Name: name}}}
}

func track(id, name string, artists []string, album string, dur time.Duration, explicit bool) soloist.Entity {
	e := ent("spotify:track:"+id, soloist.EntityTrack, name)
	for _, a := range artists {
		e.Decorations.Creators = append(e.Decorations.Creators, soloist.EntityRef{Entity: ent("spotify:artist:"+a, soloist.EntityArtist, a)})
	}
	alb := ent("spotify:album:"+album, soloist.EntityAlbum, album)
	alb.Decorations.VisualIdentity = &soloist.VisualIdentity{Cover: []soloist.Cover{
		{URL: "cover:" + album + ":small", Size: "small"},
		{URL: "cover:" + album + ":large", Size: "large"},
	}}
	e.Decorations.Parent = &soloist.EntityRef{Entity: alb}
	pb := &soloist.PlaybackInfo{DurationMS: dur.Milliseconds()}
	if explicit {
		pb.ContentRatings = []string{"explicit"}
	}
	e.Decorations.Playback = pb
	return e
}

var fixedNow = time.UnixMilli(1_800_000_000_000)

func newCommon(themeName string, ic icons.Set) *common.Common {
	c := &common.Common{
		Styles:   theme.NewStyles(theme.Get(themeName)),
		Icons:    ic,
		Keys:     keys.Default(),
		Library:  fakeLib{},
		Liked:    common.NewLikedCache(),
		CoverArt: true,
		Conn:     soloist.ConnConnected,
		Auth:     soloist.AuthState{LoggedIn: true, IsActive: true, DeviceName: "spotui"},
	}
	c.State = soloist.PlaybackState{
		Status:   soloist.StatusPlaying,
		Item:     track("t1", "Blinding Lights", []string{"The Weeknd"}, "After Hours", 200*time.Second, true),
		Context:  ent("spotify:playlist:p1", soloist.EntityPlaylist, "Today's Top Hits"),
		Position: soloist.Position{PositionMS: 83_000, TimestampMS: fixedNow.UnixMilli(), Speed: 1},
		Volume:   65,
		IsActive: true,
		Options:  soloist.Options{Shuffle: true, Repeat: soloist.RepeatContext},
	}
	c.Liked.Set("t1", true)
	c.Queue = soloist.Queue{Upcoming: []soloist.QueueEntry{
		{UID: "1", Source: "queue", Item: track("t2", "Save Your Tears", []string{"The Weeknd"}, "After Hours", 215*time.Second, false)},
		{UID: "2", Source: "context", Item: track("t3", "Levitating", []string{"Dua Lipa", "DaBaby"}, "Future Nostalgia", 203*time.Second, false)},
		{UID: "3", Source: "context", Item: track("t4", "Heat Waves", []string{"Glass Animals"}, "Dreamland", 238*time.Second, false)},
		{UID: "4", Source: "autoplay", Item: track("t5", "As It Was", []string{"Harry Styles"}, "Harry's House", 167*time.Second, false)},
		{UID: "5", Source: "autoplay", Item: track("t6", "Anti-Hero", []string{"Taylor Swift"}, "Midnights", 200*time.Second, false)},
		{UID: "6", Source: "autoplay", Item: track("t7", "Flowers", []string{"Miley Cyrus"}, "Endless Summer Vacation", 200*time.Second, false)},
		{UID: "7", Source: "autoplay", Item: track("t8", "Kill Bill", []string{"SZA"}, "SOS", 153*time.Second, false)},
	}}
	return c
}

// drain runs cmd (recursively through batches) and returns the messages.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	m := cmd()
	if b, ok := m.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, drain(c)...)
		}
		return out
	}
	if m == nil {
		return nil
	}
	return []tea.Msg{m}
}

func loadedBar(c *common.Common, w int) Bar {
	b := NewBar(c).SetWidth(w)
	b.now = func() time.Time { return fixedNow }
	b, cmd := b.Update(msg.PlayerEventMsg{Event: soloist.TrackChangedEvent{Item: c.State.Item}})
	for _, m := range drain(cmd) {
		b, _ = b.Update(m)
	}
	return b
}

func loadedPage(c *common.Common, w, h int) *Page {
	p := NewPage(c).(*Page)
	p.now = func() time.Time { return fixedNow }
	p.SetSize(w, h)
	cmd := p.Init()
	for _, m := range drain(cmd) {
		p.Update(m)
	}
	return p
}

func checkBlock(t *testing.T, what, s string, w, h int) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) != h {
		t.Fatalf("%s: %d lines, want %d\n%s", what, len(lines), h, ansi.Strip(s))
	}
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("%s: line %d width %d, want %d\n%s", what, i, lw, w, ansi.Strip(s))
		}
	}
}

func states() map[string]func(c *common.Common) {
	return map[string]func(c *common.Common){
		"playing":    func(c *common.Common) {},
		"paused":     func(c *common.Common) { c.State.Status = soloist.StatusPaused },
		"buffering":  func(c *common.Common) { c.State.Status = soloist.StatusBuffering },
		"idle":       func(c *common.Common) { c.State = soloist.PlaybackState{Status: soloist.StatusIdle, Volume: 40} },
		"connecting": func(c *common.Common) { c.Conn = soloist.ConnConnecting },
		"lost":       func(c *common.Common) { c.Conn = soloist.ConnDisconnected },
		"closed":     func(c *common.Common) { c.Conn = soloist.ConnClosed },
		"pairing":    func(c *common.Common) { c.Auth = soloist.AuthState{DeviceName: "spotui"} },
		"repeat1":    func(c *common.Common) { c.State.Options.Repeat = soloist.RepeatTrack; c.State.Volume = 0 },
		"long": func(c *common.Common) {
			c.State.Item = track("x", "A Really Extraordinarily Long Song Title That Never Seems To End (Deluxe Remastered Edition)",
				[]string{"Artist One", "Artist Two", "Artist Three"}, "An Album With A Name Longer Than Most Terminals", 3*time.Hour, true)
			c.State.Context = soloist.Entity{URI: backend.LikedSongsURI}
		},
		"wide-chars": func(c *common.Common) {
			c.State.Item = track("w", "夜に駆ける", []string{"YOASOBI"}, "THE BOOK", 261*time.Second, false)
		},
	}
}

func TestBarDimensions(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	for _, set := range []icons.Set{icons.Unicode(), icons.NerdFont(), icons.ASCII()} {
		for name, mut := range states() {
			for _, w := range []int{20, 30, 44, 52, 60, 73, 80, 94, 100, 120, 160, 240} {
				c := newCommon("spotify", set)
				mut(c)
				b := loadedBar(c, w)
				checkBlock(t, set.Name+"/"+name+"/"+itoa(w), b.View(), w, b.Height())
			}
		}
	}
}

func TestPageDimensions(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	for name, mut := range states() {
		for _, sz := range [][2]int{{30, 10}, {60, 30}, {80, 24}, {100, 30}, {160, 40}, {200, 60}, {90, 50}} {
			c := newCommon("tokyo-night", icons.Unicode())
			mut(c)
			p := loadedPage(c, sz[0], sz[1])
			checkBlock(t, name+"/"+itoa(sz[0])+"x"+itoa(sz[1]), p.View(), sz[0], sz[1])
		}
	}
}

func itoa(n int) string {
	return strings.TrimSpace(strings.Replace(time.Duration(n).String(), "ns", "", 1))
}

func TestCoverLoads(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	c := newCommon("spotify", icons.Unicode())
	b := loadedBar(c, 120)
	if b.cover == "" || !strings.Contains(b.View(), "▀") {
		t.Fatal("bar cover not loaded")
	}
	p := loadedPage(c, 160, 40)
	if p.cover == "" {
		t.Fatal("page cover not loaded")
	}
	// Resize re-renders synchronously from the image cache.
	p.SetSize(120, 36)
	v := p.View()
	w, h := p.wantCover()
	if p.coverW != w || p.coverH != h {
		t.Fatalf("cover %dx%d, want %dx%d", p.coverW, p.coverH, w, h)
	}
	checkBlock(t, "resized", v, 120, 36)
}

func TestClickSeek(t *testing.T) {
	for _, w := range []int{40, 60, 100, 160} {
		c := newCommon("spotify", icons.Unicode())
		b := loadedBar(c, w)
		l := b.layout()
		if _, ok := b.ClickSeek(l.progX, 0); ok {
			t.Fatal("border row must not seek")
		}
		f0, ok := b.ClickSeek(l.progX, l.progY)
		if !ok || f0 > 0.1 {
			t.Fatalf("w=%d start: %v %v", w, f0, ok)
		}
		f1, ok := b.ClickSeek(l.progX+l.progW-1, l.progY)
		if !ok || f1 < 0.9 {
			t.Fatalf("w=%d end: %v %v", w, f1, ok)
		}
		fm, _ := b.ClickSeek(l.progX+l.progW/2, l.progY)
		if fm < 0.4 || fm > 0.6 {
			t.Fatalf("w=%d middle: %v", w, fm)
		}
		// The progress row really is where the bar is drawn.
		lines := strings.Split(ansi.Strip(b.View()), "\n")
		row := []rune(lines[l.progY])
		_ = row
		if !strings.Contains(lines[l.progY], "━") && !strings.Contains(lines[l.progY], "●") {
			t.Fatalf("w=%d: progress not on row %d:\n%s", w, l.progY, strings.Join(lines, "\n"))
		}
		if _, ok := b.ClickSeek(l.progX+l.progW+5, l.progY); ok {
			t.Fatal("far right of the bar must not seek")
		}
	}
	c := newCommon("spotify", icons.Unicode())
	c.State = soloist.PlaybackState{}
	if _, ok := loadedBar(c, 100).ClickSeek(50, 3); ok {
		t.Fatal("idle bar must not seek")
	}
}

type recPlayer struct {
	backend.Player
	calls []string
}

func (r *recPlayer) Pause(context.Context) error { r.calls = append(r.calls, "pause"); return nil }
func (r *recPlayer) Play(context.Context) error  { r.calls = append(r.calls, "play"); return nil }
func (r *recPlayer) Next(context.Context) error  { r.calls = append(r.calls, "next"); return nil }
func (r *recPlayer) SetVolume(_ context.Context, v int) error {
	r.calls = append(r.calls, "vol")
	return nil
}
func (r *recPlayer) Info() backend.PlayerInfo { return backend.PlayerInfo{DeviceName: "spotui"} }

func TestBarClicks(t *testing.T) {
	c := newCommon("spotify", icons.Unicode())
	rp := &recPlayer{}
	c.Player = rp
	b := loadedBar(c, 120)
	l := b.layout()
	row, spans := transport(c, l.transportGap, 0)
	start := l.centerX + (l.centerW-ansi.StringWidth(row))/2
	for _, sp := range spans {
		if sp.act == actPlayPause || sp.act == actNext {
			_, cmd := b.Update(tea.MouseMsg{X: start + sp.x0, Y: l.transY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			drain(cmd)
		}
	}
	_, cmd := b.Update(tea.MouseMsg{X: l.volX + l.volW - 7, Y: l.volY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	drain(cmd)
	if strings.Join(rp.calls, ",") != "pause,next,vol" {
		t.Fatalf("calls = %v", rp.calls)
	}
}

func TestPageBack(t *testing.T) {
	c := newCommon("spotify", icons.Unicode())
	p := loadedPage(c, 100, 30)
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("no command")
	}
	found := false
	for _, m := range drain(cmd) {
		if _, ok := m.(msg.BackMsg); ok {
			found = true
		}
	}
	if !found {
		t.Fatal("esc must emit BackMsg")
	}
	if p.Title() != "Now Playing" || p.Capturing() {
		t.Fatal("page metadata")
	}
}

func TestProgressBar(t *testing.T) {
	s := theme.NewStyles(theme.Get("spotify"))
	ic := icons.Unicode()
	for _, w := range []int{1, 2, 10, 33} {
		for _, f := range []float64{-1, 0, 0.01, 0.5, 0.99, 1, 2} {
			for _, knob := range []bool{false, true} {
				if got := ansi.StringWidth(ProgressBar(s, ic, w, f, knob)); got != w {
					t.Fatalf("w=%d f=%v knob=%v: width %d", w, f, knob, got)
				}
			}
		}
	}
	if got := ansi.Strip(ProgressBar(s, ic, 10, 0.25, false)); got != "━━╸───────" {
		t.Fatalf("quarter = %q", got)
	}
	if got := ansi.Strip(ProgressBar(s, icons.ASCII(), 10, 0.5, true)); got != "=====o----" {
		t.Fatalf("ascii = %q", got)
	}
	if FormatDuration(83*time.Second) != "1:23" || FormatDuration(3723*time.Second) != "1:02:03" || FormatDuration(-time.Second) != "0:00" {
		t.Fatal("FormatDuration")
	}
}

// TestPreview prints the bar and page for eyeballing:
//
//	SPOTUI_PREVIEW=1 go test -run Preview -v ./internal/ui/components/nowplaying/
//
// SPOTUI_PREVIEW_PLAIN=1 strips colours; SPOTUI_THEME / SPOTUI_ICONS pick
// the theme and icon set; SPOTUI_STATE one of the states() keys.
func TestPreview(t *testing.T) {
	if os.Getenv("SPOTUI_PREVIEW") != "1" {
		t.Skip("set SPOTUI_PREVIEW=1")
	}
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	th := os.Getenv("SPOTUI_THEME")
	if th == "" {
		th = "spotify"
	}
	ic := icons.ByName(os.Getenv("SPOTUI_ICONS"))
	state := os.Getenv("SPOTUI_STATE")
	if state == "" {
		state = "playing"
	}
	out := func(s string) {
		if os.Getenv("SPOTUI_PREVIEW_PLAIN") == "1" {
			s = ansi.Strip(s)
		}
		os.Stdout.WriteString(s + "\n")
	}
	for _, w := range []int{60, 100, 160} {
		c := newCommon(th, ic)
		states()[state](c)
		out("bar @" + itoa(w) + " [" + th + "/" + ic.Name + "/" + state + "]")
		out(loadedBar(c, w).View())
	}
	if os.Getenv("SPOTUI_PAGE") == "1" {
		for _, sz := range [][2]int{{100, 30}, {160, 40}, {60, 34}} {
			c := newCommon(th, ic)
			states()[state](c)
			out("page @" + itoa(sz[0]) + "x" + itoa(sz[1]))
			out(loadedPage(c, sz[0], sz[1]).View())
		}
	}
}
