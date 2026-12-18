// Package overlay composites rendered (ANSI-styled) blocks on top of each
// other at cell positions: modals over the main view, toasts over the top
// right corner, and so on. It is width-aware (wide characters that would
// be cut in half are replaced by spaces) and keeps the styling of the
// background on both sides of the overlaid block.
package overlay

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const reset = "\x1b[0m"

// Overlay composites fg over bg with fg's top-left cell at column x, row
// y (0-based, may be negative). The result has bg's line count; fg lines
// that fall outside bg are clipped, and fg is clipped at the widest bg
// line. Each fg line covers exactly its own width, so an empty fg line
// (or the part right of a short fg line) is transparent.
func Overlay(bg, fg string, x, y int) string {
	if fg == "" {
		return bg
	}
	bgLines := strings.Split(bg, "\n")
	fgLines := strings.Split(fg, "\n")
	maxW := 0
	for _, l := range bgLines {
		maxW = max(maxW, ansi.StringWidth(l))
	}
	for i, fl := range fgLines {
		row := y + i
		if row < 0 || row >= len(bgLines) {
			continue
		}
		bgLines[row] = Splice(bgLines[row], fl, x, maxW)
	}
	return strings.Join(bgLines, "\n")
}

// Splice replaces the cells [x, x+width(fg)) of one background line with
// fg (a single line). limit clips fg at that column (<=0: no limit).
func Splice(bgLine, fgLine string, x, limit int) string {
	if x < 0 {
		fgLine = cutLeft(fgLine, -x)
		x = 0
	}
	if limit > 0 {
		if x >= limit {
			return bgLine
		}
		if ansi.StringWidth(fgLine) > limit-x {
			fgLine = ansi.Truncate(fgLine, limit-x, "")
		}
	}
	fgW := ansi.StringWidth(fgLine)
	if fgW == 0 {
		return bgLine
	}
	bgW := ansi.StringWidth(bgLine)

	var sb strings.Builder
	sb.Grow(len(bgLine) + len(fgLine) + 16)

	// Left part: exactly x cells.
	left := bgLine
	if bgW > x {
		left = ansi.Truncate(bgLine, x, "")
	}
	sb.WriteString(left)
	sb.WriteString(reset)
	if lw := ansi.StringWidth(left); lw < x {
		sb.WriteString(strings.Repeat(" ", x-lw))
	}

	sb.WriteString(fgLine)
	sb.WriteString(reset)

	// Right part: everything after x+fgW.
	end := x + fgW
	if bgW > end {
		want := bgW - end
		right := cutLeft(bgLine, end)
		if rw := ansi.StringWidth(right); rw < want {
			sb.WriteString(strings.Repeat(" ", want-rw))
		}
		sb.WriteString(right)
	}
	return sb.String()
}

// cutLeft drops the first n cells of s, keeping escape sequences. A wide
// character straddling the cut is dropped too; the caller pads.
func cutLeft(s string, n int) string {
	if n <= 0 {
		return s
	}
	right := ansi.TruncateLeft(s, n, "")
	want := ansi.StringWidth(s) - n
	if ansi.StringWidth(right) > want {
		// A wide character starts at n-1: drop it and pad with a space.
		right = " " + ansi.TruncateLeft(s, n+1, "")
	}
	return right
}

// Place positions fg inside bg using lipgloss positions (0 = top/left,
// 0.5 = centre, 1 = bottom/right) plus a cell offset.
func Place(bg, fg string, h, v lipgloss.Position, dx, dy int) string {
	bw, bh := lipgloss.Size(bg)
	fw, fh := lipgloss.Size(fg)
	x := int(float64(bw-fw)*float64(h) + 0.5)
	y := int(float64(bh-fh)*float64(v) + 0.5)
	return Overlay(bg, fg, x+dx, y+dy)
}

// Center places fg in the middle of bg.
func Center(bg, fg string) string {
	return Place(bg, fg, lipgloss.Center, lipgloss.Center, 0, 0)
}

// TopRight places fg in bg's top-right corner, marginX cells from the
// right edge and marginY rows from the top. Lines are right-aligned
// individually, so a stack of different-width boxes hugs the edge and
// blank lines between them stay transparent.
func TopRight(bg, fg string, marginX, marginY int) string {
	bw := lipgloss.Width(bg)
	bgLines := strings.Split(bg, "\n")
	for i, fl := range strings.Split(fg, "\n") {
		row := marginY + i
		if row < 0 || row >= len(bgLines) {
			continue
		}
		w := ansi.StringWidth(fl)
		if w == 0 {
			continue
		}
		bgLines[row] = Splice(bgLines[row], fl, bw-marginX-w, bw)
	}
	return strings.Join(bgLines, "\n")
}

// Dim strips the styling from s and renders it in a single faded colour,
// for a backdrop behind modals.
func Dim(s string, fg lipgloss.Color) string {
	st := lipgloss.NewStyle().Foreground(fg)
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			lines[i] = st.Render(l)
		}
	}
	return strings.Join(lines, "\n")
}
