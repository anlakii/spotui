package demo

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/rand/v2"
	"strings"
)

// CoverSize is the edge length of generated cover images.
const CoverSize = 300

const coverPrefix = "demo://cover/"

// image returns the generated image for a demo:// URL (cached).
func (s *store) image(url string) (image.Image, error) {
	if !strings.HasPrefix(url, coverPrefix) {
		return nil, fmt.Errorf("demo: unsupported image url %q", url)
	}
	seed := strings.TrimPrefix(url, coverPrefix)
	s.imgMu.Lock()
	if img, ok := s.imgCache[seed]; ok {
		s.imgMu.Unlock()
		return img, nil
	}
	s.imgMu.Unlock()

	img := Cover(seed)

	s.imgMu.Lock()
	if len(s.imgCache) > 512 {
		clear(s.imgCache)
	}
	s.imgCache[seed] = img
	s.imgMu.Unlock()
	return img, nil
}

func hashSeed(seed string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(seed))
	return h.Sum64()
}

// Cover renders the deterministic CoverSize×CoverSize artwork for seed.
// Seeds starting with "artist-" produce portraits, "playlist-" mosaics,
// anything else one of several abstract album styles.
func Cover(seed string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, CoverSize, CoverSize))
	r := rand.New(rand.NewPCG(hashSeed(seed), 0xC0FE))
	switch {
	case strings.HasPrefix(seed, "artist-"):
		portrait(img, r)
	case strings.HasPrefix(seed, "playlist-"):
		mosaic(img, seed)
	default:
		styles := []func(*image.RGBA, *rand.Rand, palette){
			sunset, rings, bauhaus, waves, aurora, stripes,
		}
		pal := newPalette(r)
		styles[r.IntN(len(styles))](img, r, pal)
	}
	grain(img, r)
	return img
}

// ---------------------------------------------------------------------------
// colour helpers

type palette struct{ bg1, bg2, a, b, c color.RGBA }

func newPalette(r *rand.Rand) palette {
	h := r.Float64() * 360
	scheme := r.IntN(3)
	var h2, h3 float64
	switch scheme {
	case 0: // analogous
		h2, h3 = h+35, h-35
	case 1: // complementary
		h2, h3 = h+180, h+150
	default: // triadic
		h2, h3 = h+120, h+240
	}
	dark := r.IntN(2) == 0
	bgV := 0.92
	if dark {
		bgV = 0.18
	}
	return palette{
		bg1: hsv(h, 0.55, bgV),
		bg2: hsv(h2, 0.65, math.Max(0.1, bgV-0.12)),
		a:   hsv(h2, 0.75, 0.95),
		b:   hsv(h3, 0.7, 0.85),
		c:   hsv(h+10, 0.35, 0.98),
	}
}

func hsv(h, s, v float64) color.RGBA {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return color.RGBA{uint8((r + m) * 255), uint8((g + m) * 255), uint8((b + m) * 255), 255}
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	t = math.Max(0, math.Min(1, t))
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

func smoothstep(e0, e1, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

// blend paints c over the pixel with coverage t.
func blend(img *image.RGBA, x, y int, c color.RGBA, t float64) {
	if t <= 0 {
		return
	}
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+4 : i+4]
	cur := color.RGBA{p[0], p[1], p[2], 255}
	m := mix(cur, c, t)
	p[0], p[1], p[2], p[3] = m.R, m.G, m.B, 255
}

func gradient(img *image.RGBA, a, b color.RGBA, angle float64) {
	w := float64(img.Bounds().Dx())
	dx, dy := math.Cos(angle), math.Sin(angle)
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			t := ((float64(x)-w/2)*dx+(float64(y)-w/2)*dy)/w + 0.5
			img.SetRGBA(x, y, mix(a, b, t))
		}
	}
}

func disc(img *image.RGBA, cx, cy, rad float64, c color.RGBA) {
	for y := int(cy - rad - 2); y <= int(cy+rad+2); y++ {
		for x := int(cx - rad - 2); x <= int(cx+rad+2); x++ {
			if x < 0 || y < 0 || x >= CoverSize || y >= CoverSize {
				continue
			}
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			blend(img, x, y, c, 1-smoothstep(rad-1, rad+1, d))
		}
	}
}

// ---------------------------------------------------------------------------
// album styles

// sunset: gradient sky, a striped sun and a horizon.
func sunset(img *image.RGBA, r *rand.Rand, p palette) {
	gradient(img, p.bg1, p.bg2, math.Pi/2)
	cx := 90 + r.Float64()*120
	cy := 120 + r.Float64()*50
	rad := 60 + r.Float64()*40
	horizon := cy + rad*0.55
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			fy := float64(y)
			d := math.Hypot(float64(x)-cx, fy-cy)
			cov := 1 - smoothstep(rad-1, rad+1, d)
			// horizontal cut-outs in the lower half of the sun
			if fy > cy && math.Mod(fy-cy, 14) < (fy-cy)/rad*7 {
				cov = 0
			}
			blend(img, x, y, mix(p.a, p.b, (fy-(cy-rad))/(2*rad)), cov)
			if fy > horizon {
				t := (fy - horizon) / (CoverSize - horizon)
				blend(img, x, y, p.bg2, 0.85)
				// perspective grid lines
				gx := (float64(x) - CoverSize/2) / (0.2 + t)
				if math.Mod(math.Abs(gx), 40) < 1.6 || math.Mod(math.Pow(t, 0.5)*120, 12) < 1.2 {
					blend(img, x, y, p.c, 0.55)
				}
			}
		}
	}
}

// rings: concentric circles around an off-centre point.
func rings(img *image.RGBA, r *rand.Rand, p palette) {
	cx := 60 + r.Float64()*180
	cy := 60 + r.Float64()*180
	width := 10 + r.Float64()*16
	cols := []color.RGBA{p.bg1, p.a, p.bg2, p.b, p.c}
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			i := int(d / width)
			f := math.Mod(d, width)
			c := cols[i%len(cols)]
			n := cols[(i+1)%len(cols)]
			img.SetRGBA(x, y, mix(c, n, smoothstep(width-1.2, width, f)))
		}
	}
}

// bauhaus: a grid of tiles with quarter circles and half discs.
func bauhaus(img *image.RGBA, r *rand.Rand, p palette) {
	draw.Draw(img, img.Bounds(), &image.Uniform{p.bg1}, image.Point{}, draw.Src)
	n := 3 + r.IntN(3)
	cell := float64(CoverSize) / float64(n)
	cols := []color.RGBA{p.a, p.b, p.bg2, p.c}
	for gy := 0; gy < n; gy++ {
		for gx := 0; gx < n; gx++ {
			x0, y0 := float64(gx)*cell, float64(gy)*cell
			bg := cols[r.IntN(len(cols))]
			fg := cols[r.IntN(len(cols))]
			for fg == bg {
				fg = cols[r.IntN(len(cols))]
			}
			draw.Draw(img, image.Rect(int(x0), int(y0), int(x0+cell+1), int(y0+cell+1)), &image.Uniform{bg}, image.Point{}, draw.Src)
			kind := r.IntN(4)
			corner := r.IntN(4)
			ccx, ccy := x0, y0
			if corner&1 == 1 {
				ccx += cell
			}
			if corner&2 == 2 {
				ccy += cell
			}
			for y := int(y0); y < int(y0+cell) && y < CoverSize; y++ {
				for x := int(x0); x < int(x0+cell) && x < CoverSize; x++ {
					fx, fy := float64(x), float64(y)
					var cov float64
					switch kind {
					case 0: // quarter circle from a corner
						cov = 1 - smoothstep(cell-1, cell+1, math.Hypot(fx-ccx, fy-ccy))
					case 1: // centred disc
						cov = 1 - smoothstep(cell*0.38-1, cell*0.38+1, math.Hypot(fx-x0-cell/2, fy-y0-cell/2))
					case 2: // half disc on the tile edge
						cov = 1 - smoothstep(cell/2-1, cell/2+1, math.Hypot(fx-x0-cell/2, fy-y0))
					default: // diagonal split
						if (fx-x0)+(fy-y0) > cell {
							cov = 1
						}
					}
					blend(img, x, y, fg, cov)
				}
			}
		}
	}
}

// waves: layered sine bands.
func waves(img *image.RGBA, r *rand.Rand, p palette) {
	gradient(img, p.bg1, p.bg2, r.Float64()*math.Pi)
	layers := 4 + r.IntN(4)
	cols := []color.RGBA{p.a, p.b, p.c, p.bg2}
	for l := 0; l < layers; l++ {
		base := float64(CoverSize) * (0.25 + 0.75*float64(l)/float64(layers))
		amp := 8 + r.Float64()*22
		freq := (1 + r.Float64()*2.5) * 2 * math.Pi / CoverSize
		phase := r.Float64() * 2 * math.Pi
		c := mix(cols[l%len(cols)], p.bg1, 0.15*float64(l%2))
		for x := 0; x < CoverSize; x++ {
			yTop := base + amp*math.Sin(float64(x)*freq+phase)
			for y := int(yTop) - 1; y < CoverSize; y++ {
				if y < 0 {
					continue
				}
				blend(img, x, y, c, smoothstep(yTop-1, yTop+1, float64(y)))
			}
		}
	}
}

// aurora: soft overlapping glows.
func aurora(img *image.RGBA, r *rand.Rand, p palette) {
	gradient(img, p.bg2, p.bg1, math.Pi/2+r.Float64()-0.5)
	cols := []color.RGBA{p.a, p.b, p.c}
	for k := 0; k < 5; k++ {
		cx := r.Float64() * CoverSize
		cy := r.Float64() * CoverSize
		rad := 70 + r.Float64()*110
		c := cols[k%len(cols)]
		strength := 0.45 + r.Float64()*0.4
		for y := 0; y < CoverSize; y++ {
			for x := 0; x < CoverSize; x++ {
				d := math.Hypot(float64(x)-cx, float64(y)-cy) / rad
				if d < 1 {
					blend(img, x, y, c, strength*(1-d)*(1-d))
				}
			}
		}
	}
	// a thin ring for structure
	cx, cy, rad := CoverSize/2.0, CoverSize/2.0, 70+r.Float64()*50
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			d := math.Abs(math.Hypot(float64(x)-cx, float64(y)-cy) - rad)
			blend(img, x, y, p.c, 0.8*(1-smoothstep(1, 2.5, d)))
		}
	}
}

// stripes: bold diagonal bands with a disc.
func stripes(img *image.RGBA, r *rand.Rand, p palette) {
	angle := (0.15 + r.Float64()*0.7) * math.Pi
	dx, dy := math.Cos(angle), math.Sin(angle)
	width := 18 + r.Float64()*30
	cols := []color.RGBA{p.bg1, p.a, p.bg2, p.b}
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			t := float64(x)*dx + float64(y)*dy + 1000
			i := int(t / width)
			f := math.Mod(t, width)
			img.SetRGBA(x, y, mix(cols[i%len(cols)], cols[(i+1)%len(cols)], smoothstep(width-1.2, width, f)))
		}
	}
	disc(img, 70+r.Float64()*160, 70+r.Float64()*160, 40+r.Float64()*40, p.c)
}

// ---------------------------------------------------------------------------

// portrait: a stylised silhouette on a radial gradient (artists).
func portrait(img *image.RGBA, r *rand.Rand) {
	h := r.Float64() * 360
	bgIn, bgOut := hsv(h, 0.45, 0.85), hsv(h+25, 0.7, 0.3)
	for y := 0; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			d := math.Hypot(float64(x)-150, float64(y)-120) / 210
			img.SetRGBA(x, y, mix(bgIn, bgOut, d))
		}
	}
	fig := hsv(h+180, 0.35, 0.18+r.Float64()*0.2)
	headR := 52 + r.Float64()*10
	disc(img, 150, 125, headR, fig)
	// shoulders: half ellipse at the bottom
	for y := 170; y < CoverSize; y++ {
		for x := 0; x < CoverSize; x++ {
			ex := (float64(x) - 150) / 120
			ey := (float64(y) - 320) / 130
			d := math.Sqrt(ex*ex+ey*ey) * 120
			blend(img, x, y, fig, 1-smoothstep(119, 121, d))
		}
	}
	// a rim light
	rim := hsv(h, 0.3, 1)
	for y := 60; y < 190; y++ {
		for x := 80; x < 220; x++ {
			d := math.Hypot(float64(x)-150, float64(y)-125)
			if float64(x) < 150 {
				blend(img, x, y, rim, 0.6*(1-smoothstep(0.8, 2.2, math.Abs(d-headR))))
			}
		}
	}
}

// mosaic: four album-style tiles, like Spotify's generated playlist covers.
func mosaic(img *image.RGBA, seed string) {
	half := CoverSize / 2
	for i := 0; i < 4; i++ {
		sub := Cover(fmt.Sprintf("tile-%s-%d", seed, i))
		x, y := (i%2)*half, (i/2)*half
		// downscale 2:1 by sampling
		for yy := 0; yy < half; yy++ {
			for xx := 0; xx < half; xx++ {
				img.SetRGBA(x+xx, y+yy, sub.RGBAAt(xx*2, yy*2))
			}
		}
	}
}

// grain adds subtle noise so flat areas look printed.
func grain(img *image.RGBA, r *rand.Rand) {
	for i := 0; i < len(img.Pix); i += 4 {
		n := int(r.IntN(9)) - 4
		for k := 0; k < 3; k++ {
			v := int(img.Pix[i+k]) + n
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			img.Pix[i+k] = uint8(v)
		}
	}
}
