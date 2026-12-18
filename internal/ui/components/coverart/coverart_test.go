package coverart

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/anlakii/spotui/internal/backend"
)

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 128, 255})
		}
	}
	return img
}

func checkDims(t *testing.T, art string, w, h int) {
	t.Helper()
	lines := strings.Split(art, "\n")
	if len(lines) != h {
		t.Fatalf("got %d lines, want %d", len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Fatalf("line %d: width %d, want %d (%q)", i, got, w, ansi.Strip(l))
		}
		if got := lipgloss.Width(l); got != w {
			t.Fatalf("line %d: lipgloss width %d, want %d", i, got, w)
		}
	}
	if lipgloss.Height(art) != h {
		t.Fatalf("lipgloss height %d", lipgloss.Height(art))
	}
}

func TestRenderDimensions(t *testing.T) {
	for _, p := range []termenv.Profile{termenv.TrueColor, termenv.ANSI256, termenv.ANSI, termenv.Ascii} {
		for _, sz := range [][2]int{{1, 1}, {8, 4}, {20, 10}, {37, 13}, {64, 32}} {
			for _, src := range []image.Image{testImage(64, 64), testImage(300, 120), testImage(50, 400), testImage(1, 1)} {
				art := RenderProfile(src, sz[0], sz[1], p)
				checkDims(t, art, sz[0], sz[1])
			}
		}
	}
	if Render(testImage(4, 4), 0, 3) != "" || Render(testImage(4, 4), 3, 0) != "" {
		t.Fatal("zero size must render empty")
	}
}

func TestRenderSequences(t *testing.T) {
	art := RenderProfile(testImage(16, 16), 4, 2, termenv.TrueColor)
	if !strings.Contains(art, "\x1b[38;2;") || !strings.Contains(art, "48;2;") {
		t.Fatalf("expected truecolor sequences: %q", art)
	}
	for _, l := range strings.Split(art, "\n") {
		if !strings.HasSuffix(l, "\x1b[0m") {
			t.Fatalf("line must end with reset: %q", l)
		}
	}
	art = RenderProfile(testImage(16, 16), 4, 2, termenv.ANSI256)
	if !strings.Contains(art, "\x1b[38;5;") || strings.Contains(art, "38;2;") {
		t.Fatalf("expected 256-colour sequences: %q", art)
	}
	art = RenderProfile(testImage(16, 16), 4, 2, termenv.Ascii)
	if strings.Contains(art, "▀") {
		t.Fatal("ascii profile should give a placeholder")
	}
}

func TestTo256(t *testing.T) {
	cases := []struct {
		r, g, b uint8
		want    uint8
	}{
		{0, 0, 0, 16},
		{255, 255, 255, 231},
		{255, 0, 0, 196},
		{128, 128, 128, 244},
		{0, 0, 255, 21},
	}
	for _, c := range cases {
		if got := To256(c.r, c.g, c.b); got != c.want {
			t.Errorf("To256(%d,%d,%d) = %d, want %d", c.r, c.g, c.b, got, c.want)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	prev := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(prev)
	for _, p := range []termenv.Profile{termenv.TrueColor, termenv.Ascii} {
		lipgloss.SetColorProfile(p)
		for _, sz := range [][2]int{{1, 1}, {2, 1}, {8, 4}, {9, 5}, {40, 20}} {
			for _, g := range []string{"", "♪", "世", "\U000F0387", "abc"} {
				checkDims(t, Placeholder(sz[0], sz[1], g), sz[0], sz[1])
			}
		}
	}
	lipgloss.SetColorProfile(termenv.Ascii)
	if !strings.Contains(Placeholder(5, 3, "♪"), "♪") {
		t.Fatal("glyph missing")
	}
}

type fakeLib struct {
	backend.Library
	calls atomic.Int32
	fail  bool
}

func (f *fakeLib) Image(ctx context.Context, url string) (image.Image, error) {
	f.calls.Add(1)
	if f.fail {
		return nil, errors.New("boom")
	}
	return testImage(64, 64), nil
}

func TestFetchAndCache(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	Purge()

	if Fetch(nil, "u", 4, 2) != nil || Fetch(&fakeLib{}, "", 4, 2) != nil {
		t.Fatal("Fetch should be nil without lib/url")
	}
	lib := &fakeLib{}
	msg := Fetch(lib, "http://x/a.jpg", 8, 4)().(LoadedMsg)
	if msg.Err != nil || msg.URL != "http://x/a.jpg" || msg.Width != 8 || msg.Height != 4 {
		t.Fatalf("bad msg: %+v", msg)
	}
	checkDims(t, msg.Art, 8, 4)
	if art, ok := Cached("http://x/a.jpg", 8, 4); !ok || art != msg.Art {
		t.Fatal("not cached")
	}
	// Other size: no second download.
	msg = Fetch(lib, "http://x/a.jpg", 20, 10)().(LoadedMsg)
	checkDims(t, msg.Art, 20, 10)
	if lib.calls.Load() != 1 {
		t.Fatalf("downloads = %d, want 1", lib.calls.Load())
	}

	// Concurrent fetches of a new URL download once.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			Fetch(lib, "http://x/b.jpg", 4+i, 4)()
		}(i)
	}
	wg.Wait()
	if lib.calls.Load() != 2 {
		t.Fatalf("downloads = %d, want 2", lib.calls.Load())
	}

	bad := &fakeLib{fail: true}
	msg = Fetch(bad, "http://x/c.jpg", 4, 2)().(LoadedMsg)
	if msg.Err == nil {
		t.Fatal("expected error")
	}
}

func TestLRUEviction(t *testing.T) {
	c := newLRU[int](3)
	for i, k := range []string{"a", "b", "c"} {
		c.put(k, i)
	}
	c.get("a")
	c.put("d", 4)
	if _, ok := c.get("b"); ok {
		t.Fatal("b should be evicted")
	}
	if _, ok := c.get("a"); !ok || c.len() != 3 {
		t.Fatal("a should remain")
	}
}

func BenchmarkRender(b *testing.B) {
	img := testImage(640, 640)
	for i := 0; i < b.N; i++ {
		RenderProfile(img, 40, 20, termenv.TrueColor)
	}
}
