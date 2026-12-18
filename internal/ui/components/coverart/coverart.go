// Package coverart renders album art in the terminal with Unicode
// half-blocks (two pixels per cell, truecolor with 256-colour fallback via
// lipgloss/termenv), and caches rendered results.
//
// STUB: owned by the "ui-chrome" agent. Exported signatures are a contract.
package coverart

import (
	"container/list"
	"context"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	xdraw "golang.org/x/image/draw"

	"github.com/anlakii/spotui/internal/backend"
)

// LoadedMsg is delivered when a Fetch completes.
type LoadedMsg struct {
	URL           string
	Width, Height int    // in cells
	Art           string // rendered, exactly Width x Height cells
	Err           error
}

// DefaultGlyph is the placeholder glyph used when none is given.
const DefaultGlyph = "♪"

// Render draws img into width x height terminal cells using the current
// lipgloss colour profile: truecolor, nearest xterm-256 colour, or a
// Placeholder when the terminal has fewer colours.
func Render(img image.Image, width, height int) string {
	return RenderProfile(img, width, height, lipgloss.ColorProfile())
}

// RenderProfile is Render for an explicit colour profile.
func RenderProfile(img image.Image, width, height int, p termenv.Profile) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	if img == nil || p == termenv.Ascii || p == termenv.ANSI {
		return Placeholder(width, height, DefaultGlyph)
	}
	px := scale(img, width, height*2)
	var sb strings.Builder
	sb.Grow(width * height * 40)
	for row := 0; row < height; row++ {
		var lastTop, lastBot [3]uint8
		first := true
		for x := 0; x < width; x++ {
			top := rgbAt(px, x, row*2)
			bot := rgbAt(px, x, row*2+1)
			if first || top != lastTop || bot != lastBot {
				writeSGR(&sb, p, top, bot, first || top != lastTop, first || bot != lastBot)
				lastTop, lastBot, first = top, bot, false
			}
			sb.WriteString("▀")
		}
		sb.WriteString("\x1b[0m")
		if row < height-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func rgbAt(img *image.RGBA, x, y int) [3]uint8 {
	i := img.PixOffset(x, y)
	return [3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}
}

func writeSGR(sb *strings.Builder, p termenv.Profile, fg, bg [3]uint8, setFG, setBG bool) {
	sb.WriteString("\x1b[")
	if setFG {
		if p == termenv.TrueColor {
			sb.WriteString("38;2;")
			writeRGB(sb, fg)
		} else {
			sb.WriteString("38;5;")
			sb.WriteString(strconv.Itoa(int(To256(fg[0], fg[1], fg[2]))))
		}
	}
	if setBG {
		if setFG {
			sb.WriteByte(';')
		}
		if p == termenv.TrueColor {
			sb.WriteString("48;2;")
			writeRGB(sb, bg)
		} else {
			sb.WriteString("48;5;")
			sb.WriteString(strconv.Itoa(int(To256(bg[0], bg[1], bg[2]))))
		}
	}
	sb.WriteByte('m')
}

func writeRGB(sb *strings.Builder, c [3]uint8) {
	sb.WriteString(strconv.Itoa(int(c[0])))
	sb.WriteByte(';')
	sb.WriteString(strconv.Itoa(int(c[1])))
	sb.WriteByte(';')
	sb.WriteString(strconv.Itoa(int(c[2])))
}

// scale crops img to the target aspect ratio (centred; a square cover into
// a square target is not cropped) and resamples it to w x h pixels,
// composited over black.
func scale(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	src := b
	if sw > 0 && sh > 0 {
		// target aspect w:h; crop the longer source side.
		if sw*h > sh*w { // source wider than target
			nw := sh * w / h
			off := (sw - nw) / 2
			src = image.Rect(b.Min.X+off, b.Min.Y, b.Min.X+off+nw, b.Max.Y)
		} else if sw*h < sh*w { // source taller
			nh := sw * h / w
			off := (sh - nh) / 2
			src = image.Rect(b.Min.X, b.Min.Y+off, b.Max.X, b.Min.Y+off+nh)
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(dst, dst.Bounds(), image.NewUniform(color.Black), image.Point{}, xdraw.Src)
	kernel := xdraw.CatmullRom
	if src.Dx() > 0 && src.Dy() > 0 {
		kernel.Scale(dst, dst.Bounds(), img, src, xdraw.Over, nil)
	}
	return dst
}

// To256 maps an RGB colour to the nearest xterm-256 palette index (6x6x6
// cube or greyscale ramp).
func To256(r, g, b uint8) uint8 {
	q := func(v uint8) int {
		switch {
		case v < 48:
			return 0
		case v < 115:
			return 1
		default:
			return int(v-35) / 40
		}
	}
	levels := [6]int{0, 95, 135, 175, 215, 255}
	qr, qg, qb := q(r), q(g), q(b)
	cr, cg, cb := levels[qr], levels[qg], levels[qb]
	cubeIdx := 16 + 36*qr + 6*qg + qb

	avg := (int(r) + int(g) + int(b)) / 3
	greyIdx := 0
	if avg > 238 {
		greyIdx = 23
	} else if avg >= 3 {
		greyIdx = (avg - 3) / 10
	}
	gv := 8 + 10*greyIdx

	dist := func(x, y, z int) int {
		dr, dg, db := int(r)-x, int(g)-y, int(b)-z
		return dr*dr + dg*dg + db*db
	}
	if dist(gv, gv, gv) < dist(cr, cg, cb) {
		return uint8(232 + greyIdx)
	}
	return uint8(cubeIdx)
}

// ---------------------------------------------------------------------------
// Placeholder

var (
	phMu sync.RWMutex
	phBG = []lipgloss.Color{"#2a2a2a", "#1c1c1c"}
	phFG = lipgloss.Color("#7a7a7a")
)

// SetPlaceholderColors sets the placeholder's background (top and bottom
// of a vertical gradient) and glyph colour; call it when the theme
// changes (e.g. Overlay, Surface, Muted).
func SetPlaceholderColors(top, bottom, glyph lipgloss.Color) {
	phMu.Lock()
	phBG = []lipgloss.Color{top, bottom}
	phFG = glyph
	phMu.Unlock()
}

// Placeholder renders an empty cover of the given size (music-note glyph
// on a muted background) for loading / missing art. Colours come from
// SetPlaceholderColors; see PlaceholderWith for explicit colours.
func Placeholder(width, height int, glyph string) string {
	phMu.RLock()
	top, bot, fg := phBG[0], phBG[1], phFG
	phMu.RUnlock()
	return PlaceholderWith(width, height, glyph, top, bot, fg)
}

// PlaceholderWith is Placeholder with explicit colours: the background is
// a vertical gradient from top to bottom, the glyph is drawn in fg.
func PlaceholderWith(width, height int, glyph string, top, bottom, fg lipgloss.Color) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	if glyph == "" {
		glyph = DefaultGlyph
	}
	gw := lipgloss.Width(glyph)
	if gw > width {
		glyph, gw = "", 0
	}
	midRow := (height - 1) / 2
	lines := make([]string, height)
	for row := 0; row < height; row++ {
		t := 0.0
		if height > 1 {
			t = float64(row) / float64(height-1)
		}
		st := lipgloss.NewStyle().Background(blendHex(top, bottom, t))
		if row == midRow && gw > 0 {
			left := (width - gw) / 2
			right := width - gw - left
			lines[row] = st.Render(strings.Repeat(" ", left)) +
				st.Foreground(fg).Bold(true).Render(glyph) +
				st.Render(strings.Repeat(" ", right))
			continue
		}
		lines[row] = st.Render(strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}

func blendHex(a, b lipgloss.Color, t float64) lipgloss.Color {
	pa, okA := parseHex(string(a))
	pb, okB := parseHex(string(b))
	if !okA || !okB {
		if t < 0.5 {
			return a
		}
		return b
	}
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", mix(pa[0], pb[0]), mix(pa[1], pb[1]), mix(pa[2], pb[2])))
}

func parseHex(s string) ([3]uint8, bool) {
	var out [3]uint8
	if len(s) != 7 || s[0] != '#' {
		return out, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return out, false
	}
	return [3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

// ---------------------------------------------------------------------------
// Caches

type lru[V any] struct {
	mu  sync.Mutex
	cap int
	ll  *list.List
	m   map[string]*list.Element
}

type entry[V any] struct {
	key string
	val V
}

func newLRU[V any](capacity int) *lru[V] {
	return &lru[V]{cap: capacity, ll: list.New(), m: map[string]*list.Element{}}
}

func (c *lru[V]) get(k string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.m[k]; ok {
		c.ll.MoveToFront(e)
		return e.Value.(*entry[V]).val, true
	}
	var zero V
	return zero, false
}

func (c *lru[V]) put(k string, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.m[k]; ok {
		e.Value.(*entry[V]).val = v
		c.ll.MoveToFront(e)
		return
	}
	c.m[k] = c.ll.PushFront(&entry[V]{k, v})
	for c.ll.Len() > c.cap {
		last := c.ll.Back()
		c.ll.Remove(last)
		delete(c.m, last.Value.(*entry[V]).key)
	}
}

func (c *lru[V]) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	c.m = map[string]*list.Element{}
}

func (c *lru[V]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

var (
	rendered = newLRU[string](64)      // url|w|h|profile -> art
	images   = newLRU[image.Image](16) // url -> decoded image (re-render on resize)

	inflightMu sync.Mutex
	inflight   = map[string]*sync.WaitGroup{}
)

func key(url string, w, h int, p termenv.Profile) string {
	return fmt.Sprintf("%s|%d|%d|%d", url, w, h, p)
}

// Cached returns a previously rendered cover for url at this size.
func Cached(url string, width, height int) (string, bool) {
	if url == "" {
		return "", false
	}
	return rendered.get(key(url, width, height, lipgloss.ColorProfile()))
}

// Rerender returns the cover for url at a new size synchronously when its
// image is already downloaded (rendered results are cached); ok is false
// when the image is not in memory and Fetch is needed. Use it after a
// resize to avoid a flash of the placeholder.
func Rerender(url string, width, height int) (string, bool) {
	if url == "" || width <= 0 || height <= 0 {
		return "", false
	}
	p := lipgloss.ColorProfile()
	k := key(url, width, height, p)
	if art, ok := rendered.get(k); ok {
		return art, true
	}
	img, ok := images.get(url)
	if !ok {
		return "", false
	}
	art := RenderProfile(img, width, height, p)
	rendered.put(k, art)
	return art, true
}

// FetchTimeout bounds a single cover download.
var FetchTimeout = 20 * time.Second

// Fetch downloads (via lib.Image), renders off the UI goroutine, caches,
// and returns LoadedMsg. Returns nil when url == "" or lib == nil.
// Re-fetching the same URL at another size reuses the decoded image.
func Fetch(lib backend.Library, url string, width, height int) tea.Cmd {
	if url == "" || lib == nil || width <= 0 || height <= 0 {
		return nil
	}
	profile := lipgloss.ColorProfile()
	return func() tea.Msg {
		k := key(url, width, height, profile)
		if art, ok := rendered.get(k); ok {
			return LoadedMsg{URL: url, Width: width, Height: height, Art: art}
		}
		img, err := loadImage(lib, url)
		if err != nil {
			return LoadedMsg{URL: url, Width: width, Height: height, Err: err}
		}
		art := RenderProfile(img, width, height, profile)
		rendered.put(k, art)
		return LoadedMsg{URL: url, Width: width, Height: height, Art: art}
	}
}

// loadImage returns the decoded image for url, downloading it at most once
// concurrently.
func loadImage(lib backend.Library, url string) (image.Image, error) {
	for {
		if img, ok := images.get(url); ok {
			return img, nil
		}
		inflightMu.Lock()
		if wg, ok := inflight[url]; ok {
			inflightMu.Unlock()
			wg.Wait()
			if img, ok := images.get(url); ok {
				return img, nil
			}
			// The other download failed; try ourselves.
			inflightMu.Lock()
			if _, again := inflight[url]; again {
				inflightMu.Unlock()
				continue
			}
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		inflight[url] = wg
		inflightMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), FetchTimeout)
		img, err := lib.Image(ctx, url)
		cancel()
		if err == nil && img == nil {
			err = fmt.Errorf("coverart: empty image for %s", url)
		}
		if err == nil {
			images.put(url, img)
		}
		inflightMu.Lock()
		delete(inflight, url)
		inflightMu.Unlock()
		wg.Done()
		return img, err
	}
}

// Purge clears both caches (e.g. after a colour-profile change).
func Purge() {
	rendered.clear()
	images.clear()
}
