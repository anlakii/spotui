package overlay

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func strip(s string) string { return ansi.Strip(s) }

func TestOverlayPlain(t *testing.T) {
	bg := "aaaaaaaaaa\nbbbbbbbbbb\ncccccccccc"
	got := strip(Overlay(bg, "XY\nZW", 3, 1))
	want := "aaaaaaaaaa\nbbbXYbbbbb\ncccZWccccc"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// Clipping on all sides.
	got = strip(Overlay(bg, "12345\n67890", 8, 2))
	if got != "aaaaaaaaaa\nbbbbbbbbbb\ncccccccc12" {
		t.Fatalf("right/bottom clip: %q", got)
	}
	got = strip(Overlay(bg, "12345\n67890", -2, -1))
	if got != "890aaaaaaa\nbbbbbbbbbb\ncccccccccc" {
		t.Fatalf("left/top clip: %q", got)
	}
	// Beyond a short bg line: pad with spaces.
	got = strip(Overlay("ab\nabcdefgh", "X", 5, 0))
	if got != "ab   X\nabcdefgh" {
		t.Fatalf("short line: %q", got)
	}
	// Empty fg lines are transparent.
	got = strip(Overlay(bg, "X\n\nY", 0, 0))
	if got != "Xaaaaaaaaa\nbbbbbbbbbb\nYccccccccc" {
		t.Fatalf("transparent: %q", got)
	}
}

func TestOverlayWide(t *testing.T) {
	bg := "世界世界世界" // 12 cells
	// x=3 cuts through 界 (cells 2-3) on the left side, and
	// x+2=5 cuts through 世 (cells 4-5) on the right.
	got := Overlay(bg, "AB", 3, 0)
	if w := ansi.StringWidth(got); w != 12 {
		t.Fatalf("width %d: %q", w, strip(got))
	}
	if s := strip(got); s != "世 AB 界世界" {
		t.Fatalf("got %q", s)
	}
	// Wide fg over narrow bg.
	got = Overlay("abcdefgh", "世界", 1, 0)
	if s := strip(got); s != "a世界fgh" {
		t.Fatalf("got %q", s)
	}
	// Wide fg clipped at the right edge (a half char cannot be drawn).
	got = Overlay("abcdefgh", "世界", 5, 0)
	if s := strip(got); s != "abcde世h" || ansi.StringWidth(got) != 8 {
		t.Fatalf("got %q", s)
	}
	// Wide fg clipped on the left.
	got = Overlay("abcdefgh", "世界", -1, 0)
	if s := strip(got); s != " 界defgh" {
		t.Fatalf("got %q", s)
	}
}

func TestOverlayKeepsStyles(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
	blue := lipgloss.NewStyle().Foreground(lipgloss.Color("#0000ff"))
	bg := red.Render("rrrrrrrrrr")
	fg := blue.Render("BB")
	got := Overlay(bg, fg, 4, 0)
	if strip(got) != "rrrrBBrrrr" {
		t.Fatalf("got %q", strip(got))
	}
	// The right part must be red again: the red SGR has to appear after BB.
	i := strings.Index(got, "BB")
	if !strings.Contains(got[i:], "38;2;255;0;0") {
		t.Fatalf("right side lost its style: %q", got)
	}
	// Modal box over a styled frame keeps exact dimensions.
	frame := strings.Repeat(red.Render(strings.Repeat("x", 40))+"\n", 9) + red.Render(strings.Repeat("x", 40))
	modal := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render("hello 世界")
	out := Center(frame, modal)
	if lipgloss.Height(out) != 10 {
		t.Fatalf("height %d", lipgloss.Height(out))
	}
	for _, l := range strings.Split(out, "\n") {
		if ansi.StringWidth(l) != 40 {
			t.Fatalf("line width %d: %q", ansi.StringWidth(l), strip(l))
		}
	}
	if !strings.Contains(strip(out), "hello 世界") {
		t.Fatal("modal content missing")
	}
}

func TestTopRightAndPlace(t *testing.T) {
	bg := strings.Repeat(".", 20) + "\n" + strings.Repeat(".", 20) + "\n" + strings.Repeat(".", 20)
	got := strip(TopRight(bg, "abc\n\nwxyz", 1, 0))
	want := "................abc.\n....................\n...............wxyz."
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	got = strip(Place(bg, "X", lipgloss.Right, lipgloss.Bottom, 0, 0))
	if !strings.HasSuffix(got, "...X") {
		t.Fatalf("place: %q", got)
	}
	if Overlay(bg, "", 1, 1) != bg {
		t.Fatal("empty fg must be a no-op")
	}
}

func TestDim(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	s := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")).Render("abc") + "\n  "
	d := Dim(s, "#555555")
	if strip(d) != "abc\n  " || strings.Contains(d, "255;0;0") {
		t.Fatalf("dim: %q", d)
	}
}
