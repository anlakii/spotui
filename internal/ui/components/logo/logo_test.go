package logo

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/anlakii/spotui/internal/ui/theme"
)

func TestLogo(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)
	s := theme.NewStyles(theme.Get("spotify"))

	if got := ansi.Strip(Logo(s)); got != "♫ spotui" {
		t.Fatalf("logo = %q", got)
	}
	wm := Wordmark(s)
	if ansi.Strip(wm) != strings.Join(wordmark, "\n") {
		t.Fatal("wordmark text changed")
	}
	for _, l := range wordmark {
		if ansi.StringWidth(l) != WordmarkWidth {
			t.Fatalf("wordmark row width %d", ansi.StringWidth(l))
		}
	}
	for _, sz := range [][2]int{{80, 24}, {20, 8}, {10, 3}, {5, 1}, {200, 60}} {
		sp := Splash(s, sz[0], sz[1], "◐ Connecting to Soloist…")
		lines := strings.Split(sp, "\n")
		if len(lines) != sz[1] {
			t.Fatalf("%v: %d lines", sz, len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) != sz[0] {
				t.Fatalf("%v: line width %d", sz, ansi.StringWidth(l))
			}
		}
	}
	if os.Getenv("SPOTUI_PREVIEW") == "1" {
		for _, n := range theme.Names() {
			st := theme.NewStyles(theme.Get(n))
			t.Logf("%-18s %s\n%s", n, Logo(st), Wordmark(st))
		}
		t.Log("\n" + Splash(s, 60, 12, s.Spinner.Render("◐")+" "+s.Muted.Render("Connecting to Soloist…")))
	}
}
