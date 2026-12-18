package theme

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/muesli/termenv"
	"github.com/rivo/uniseg"
)

// ToRGB converts a lipgloss colour ("#rrggbb", "#rgb" or an ANSI index
// "0".."255") to a colorful.Color; ok is false for anything else.
func ToRGB(col lipgloss.Color) (colorful.Color, bool) {
	s := strings.TrimSpace(string(col))
	if s == "" {
		return colorful.Color{}, false
	}
	if strings.HasPrefix(s, "#") {
		if len(s) == 4 { // #rgb
			s = "#" + strings.Repeat(s[1:2], 2) + strings.Repeat(s[2:3], 2) + strings.Repeat(s[3:4], 2)
		}
		cc, err := colorful.Hex(s)
		if err != nil {
			return colorful.Color{}, false
		}
		return cc, true
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		cc, err := colorful.Hex(termenv.ANSI256Color(n).String())
		if err != nil {
			return colorful.Color{}, false
		}
		return cc, true
	}
	return colorful.Color{}, false
}

// Hex returns the "#rrggbb" form of a colour (ANSI indices are resolved
// with the standard xterm palette); unknown values are returned as-is.
func Hex(col lipgloss.Color) lipgloss.Color {
	if cc, ok := ToRGB(col); ok {
		return lipgloss.Color(cc.Clamped().Hex())
	}
	return col
}

// Blend mixes a and b (t=0 → a, t=1 → b) in CIE-Lab space, which keeps
// gradients perceptually even. Colours that cannot be parsed snap to the
// nearer end.
func Blend(a, b lipgloss.Color, t float64) lipgloss.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	ca, okA := ToRGB(a)
	cb, okB := ToRGB(b)
	if !okA || !okB {
		if t < 0.5 {
			return a
		}
		return b
	}
	return lipgloss.Color(ca.BlendLab(cb, t).Clamped().Hex())
}

// At samples a multi-stop gradient at t in [0,1].
func At(colors []lipgloss.Color, t float64) lipgloss.Color {
	switch len(colors) {
	case 0:
		return lipgloss.Color("")
	case 1:
		return colors[0]
	}
	if t <= 0 {
		return colors[0]
	}
	if t >= 1 {
		return colors[len(colors)-1]
	}
	seg := t * float64(len(colors)-1)
	i := int(seg)
	return Blend(colors[i], colors[i+1], seg-float64(i))
}

// Ramp returns n colours evenly sampled along a multi-stop gradient.
func Ramp(colors []lipgloss.Color, n int) []lipgloss.Color {
	if n <= 0 {
		return nil
	}
	out := make([]lipgloss.Color, n)
	for i := range out {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		out[i] = At(colors, t)
	}
	return out
}

// Gradient renders text with its graphemes coloured left to right along
// colors (2+ stops; 1 stop = solid; 0 = plain text).
func Gradient(text string, colors []lipgloss.Color) string {
	return GradientStyle(text, colors, lipgloss.NewStyle())
}

// GradientStyle is Gradient on top of a base style (e.g. bold). Only the
// foreground is varied. Multi-line text is coloured by column, so a block
// of lines (a logo) gets one consistent left-to-right gradient.
func GradientStyle(text string, colors []lipgloss.Color, base lipgloss.Style) string {
	if text == "" {
		return ""
	}
	if len(colors) == 0 {
		return renderLines(text, base)
	}
	if len(colors) == 1 {
		return renderLines(text, base.Foreground(colors[0]))
	}
	lines := strings.Split(text, "\n")
	maxW := 0
	for _, l := range lines {
		maxW = max(maxW, uniseg.StringWidth(l))
	}
	ramp := Ramp(colors, max(maxW, 1))
	for li, l := range lines {
		var sb strings.Builder
		var run strings.Builder
		var runColor lipgloss.Color
		col := 0
		flush := func() {
			if run.Len() > 0 {
				sb.WriteString(base.Foreground(runColor).Render(run.String()))
				run.Reset()
			}
		}
		g := uniseg.NewGraphemes(l)
		for g.Next() {
			cl := g.Str()
			w := g.Width()
			idx := min(col, len(ramp)-1)
			if cl == " " {
				// Spaces need no colour; keep them in the current run.
				run.WriteString(cl)
				col += w
				continue
			}
			if ramp[idx] != runColor {
				flush()
				runColor = ramp[idx]
			}
			run.WriteString(cl)
			col += w
		}
		flush()
		lines[li] = sb.String()
	}
	return strings.Join(lines, "\n")
}

func renderLines(text string, st lipgloss.Style) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = st.Render(l)
		}
	}
	return strings.Join(lines, "\n")
}

// FillBackground paints bg behind an already-rendered frame: it sets the
// background at the start of every line and re-applies it after every SGR
// reset, so that the gaps between styled segments are filled too. Use it
// for light palettes on dark terminals (or to force the palette's Base
// everywhere). It respects the lipgloss colour profile (no-op without
// colour support). Lines are not padded; pad them to the full width
// first if the terminal does not erase with the current background.
func FillBackground(s string, bg lipgloss.Color) string {
	seq := bgSeq(bg)
	if seq == "" || s == "" {
		return s
	}
	r := strings.NewReplacer(
		"\x1b[0m", "\x1b[0m"+seq,
		"\x1b[m", "\x1b[m"+seq,
		"\x1b[49m", "\x1b[49m"+seq,
	)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = seq + r.Replace(l) + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}

// bgSeq returns the SGR sequence that sets bg in the current profile.
func bgSeq(bg lipgloss.Color) string {
	out := lipgloss.NewStyle().Background(bg).Render("x")
	if i := strings.Index(out, "x"); i > 0 {
		return out[:i]
	}
	return ""
}

// Luminance returns the relative luminance (0..1) of a colour.
func Luminance(col lipgloss.Color) float64 {
	cc, ok := ToRGB(col)
	if !ok {
		return 0
	}
	r, g, b := cc.LinearRgb()
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// Contrast returns the WCAG contrast ratio between two colours (1..21).
func Contrast(a, b lipgloss.Color) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
