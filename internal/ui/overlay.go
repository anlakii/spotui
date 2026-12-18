package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// reset ends any SGR state left open by a truncated line.
const reset = "\x1b[0m"

// fit pads or clips s to exactly w x h cells. Lines are truncated (never
// wrapped) and padded with spaces; missing lines are blank.
func fit(s string, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var b strings.Builder
	b.Grow((w + 8) * h)
	for i := 0; i < h; i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		var line string
		if i < len(lines) {
			line = fitLine(lines[i], w)
		} else {
			line = strings.Repeat(" ", w)
		}
		b.WriteString(line)
	}
	return b.String()
}

// fitLine truncates / pads one line to exactly w cells.
func fitLine(line string, w int) string {
	if w <= 0 {
		return ""
	}
	if strings.ContainsRune(line, '\t') {
		line = strings.ReplaceAll(line, "\t", "    ")
	}
	lw := ansi.StringWidth(line)
	if lw > w {
		line = ansi.Truncate(line, w, "")
		lw = ansi.StringWidth(line)
		if strings.ContainsRune(line, '\x1b') {
			line += reset
		}
	}
	if lw < w {
		line += strings.Repeat(" ", w-lw)
	}
	return line
}

// truncate shortens plain or styled text to w cells with an ellipsis.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return ansi.Truncate(s, w, "…")
}

// place composites fg over bg with fg's top-left corner at (x, y). Both
// are treated as blocks of lines; bg is assumed to be already fitted.
func place(bg, fg string, x, y int) string {
	if fg == "" {
		return bg
	}
	bgLines := strings.Split(bg, "\n")
	fgLines := strings.Split(fg, "\n")
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	for i, fl := range fgLines {
		row := y + i
		if row >= len(bgLines) {
			break
		}
		bl := bgLines[row]
		bw := ansi.StringWidth(bl)
		if x >= bw {
			continue
		}
		fw := ansi.StringWidth(fl)
		if x+fw > bw {
			fl = ansi.Truncate(fl, bw-x, "")
			fw = ansi.StringWidth(fl)
		}
		left := ansi.Truncate(bl, x, "")
		if lw := ansi.StringWidth(left); lw < x {
			left += strings.Repeat(" ", x-lw)
		}
		right := ""
		if x+fw < bw {
			right = ansi.TruncateLeft(bl, x+fw, "")
		}
		bgLines[row] = left + reset + fl + reset + right
	}
	return strings.Join(bgLines, "\n")
}

// placeCenter centres fg over a w x h bg.
func placeCenter(bg, fg string, w, h int) string {
	fw, fh := lipgloss.Width(fg), lipgloss.Height(fg)
	return place(bg, fg, max(0, (w-fw)/2), max(0, (h-fh)/2))
}

// dim renders s line by line in the muted colour, stripping its own
// styling, used to fade the background behind modals.
func dim(s string, st lipgloss.Style) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = st.Render(ansi.Strip(l))
	}
	return strings.Join(lines, "\n")
}

// ---------------------------------------------------------------------------
// colour helpers

type rgb struct{ r, g, b float64 }

func parseHex(c lipgloss.Color) (rgb, bool) {
	s := strings.TrimPrefix(string(c), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return rgb{}, false
	}
	var r, g, b int
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return rgb{}, false
	}
	return rgb{float64(r), float64(g), float64(b)}, true
}

func (c rgb) hex() lipgloss.Color {
	cl := func(v float64) int { return max(0, min(255, int(v+0.5))) }
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", cl(c.r), cl(c.g), cl(c.b)))
}

// gradientAt returns the colour at t (0..1) along stops.
func gradientAt(stops []lipgloss.Color, t float64) lipgloss.Color {
	if len(stops) == 0 {
		return ""
	}
	if len(stops) == 1 || t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	seg := t * float64(len(stops)-1)
	i := int(seg)
	f := seg - float64(i)
	a, ok1 := parseHex(stops[i])
	b, ok2 := parseHex(stops[i+1])
	if !ok1 || !ok2 {
		if f < 0.5 {
			return stops[i]
		}
		return stops[i+1]
	}
	return rgb{a.r + (b.r-a.r)*f, a.g + (b.g-a.g)*f, a.b + (b.b-a.b)*f}.hex()
}

// gradientText colours each rune of s along the gradient.
func gradientText(s string, stops []lipgloss.Color, bold bool) string {
	rs := []rune(s)
	if len(stops) == 0 {
		return s
	}
	var b strings.Builder
	n := len(rs)
	for i, r := range rs {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		st := lipgloss.NewStyle().Foreground(gradientAt(stops, t)).Bold(bold)
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

// box renders content inside st (a bordered style) with an exact outer
// size of w x h; content is fitted to the inner area.
func box(st lipgloss.Style, content string, w, h int) string {
	fw, fh := st.GetHorizontalFrameSize(), st.GetVerticalFrameSize()
	iw, ih := w-fw, h-fh
	if iw <= 0 || ih <= 0 {
		return fit("", w, h)
	}
	st = st.UnsetWidth().UnsetHeight().UnsetMaxWidth().UnsetMaxHeight()
	return fit(st.Render(fit(content, iw, ih)), w, h)
}

// titledBox is box with a title embedded in the top border, e.g.
// "╭─ Title ───╮". Falls back to box when st has no top border.
func titledBox(st lipgloss.Style, title, content string, w, h int) string {
	out := box(st, content, w, h)
	if title == "" || !st.GetBorderTop() || w < 8 {
		return out
	}
	nl := strings.IndexByte(out, '\n')
	if nl < 0 {
		return out
	}
	border := st.GetBorderStyle()
	bs := lipgloss.NewStyle().Foreground(st.GetBorderTopForeground())
	title = truncate(title, w-6)
	tw := ansi.StringWidth(title)
	left := border.TopLeft
	right := border.TopRight
	if left == "" {
		left = " "
	}
	if right == "" {
		right = " "
	}
	fill := w - 2 - 3 - tw
	if fill < 0 {
		return out
	}
	top := bs.Render(left+border.Top) + " " + title + " " + bs.Render(strings.Repeat(border.Top, fill)+right)
	return fitLine(top, w) + out[nl:]
}
