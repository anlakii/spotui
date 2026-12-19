package icons

import (
	"reflect"
	"testing"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

func fields(s Set) map[string]string {
	out := map[string]string{}
	v := reflect.ValueOf(s)
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		if f.Name == "Name" || f.Type.Kind() != reflect.String {
			continue
		}
		out[f.Name] = v.Field(i).String()
	}
	return out
}

func TestGlyphWidths(t *testing.T) {
	cond := runewidth.NewCondition()
	cond.EastAsianWidth = false
	for _, tc := range []struct {
		set      Set
		maxWidth int
	}{
		{Unicode(), 2},
		{ASCII(), 3}, // "</3"
		{NerdFont(), 1},
	} {
		for name, g := range fields(tc.set) {
			if g == "" && name != "BarHalf" {
				t.Errorf("%s.%s is empty", tc.set.Name, name)
				continue
			}
			lw := lipgloss.Width(g)
			aw := ansi.StringWidth(g)
			rw := cond.StringWidth(g)
			if lw != aw || lw != rw {
				t.Errorf("%s.%s %q: inconsistent widths lipgloss=%d ansi=%d runewidth=%d", tc.set.Name, name, g, lw, aw, rw)
			}
			if lw > tc.maxWidth {
				t.Errorf("%s.%s %q: width %d > %d", tc.set.Name, name, g, lw, tc.maxWidth)
			}
			for _, r := range g {
				if r >= 0x1F000 && r < 0xF0000 { // emoji planes
					t.Errorf("%s.%s %q uses an emoji codepoint", tc.set.Name, name, g)
				}
				if r == 0xFE0F {
					t.Errorf("%s.%s %q uses VS16 (emoji presentation)", tc.set.Name, name, g)
				}
			}
		}
		for _, f := range tc.set.Frames() {
			if lipgloss.Width(f) != 1 {
				t.Errorf("%s spinner frame %q not 1 cell", tc.set.Name, f)
			}
		}
	}
}

func TestASCIIIsASCII(t *testing.T) {
	s := ASCII()
	for name, g := range fields(s) {
		for _, r := range g {
			if r > unicode.MaxASCII {
				t.Errorf("ASCII.%s %q has non-ASCII rune", name, g)
			}
		}
	}
	for _, f := range s.Frames() {
		if len(f) != 1 {
			t.Errorf("ascii frame %q", f)
		}
	}
}

func TestByName(t *testing.T) {
	if ByName("nerd").Name != "nerd" || ByName("ascii").Name != "ascii" || ByName("x").Name != "unicode" {
		t.Fatal("ByName")
	}
	u := Unicode()
	if u.Volume(0) != u.VolumeMute || u.Volume(50) != u.VolumeMid || u.Volume(90) != u.VolumeHigh {
		t.Fatal("Volume")
	}
	if u.Frame(-5) == "" || u.Frame(1000) == "" {
		t.Fatal("Frame")
	}
}

// Unicode 16 made these ranges East Asian Wide; go-runewidth still reports
// width 1, so terminals and our layout maths would disagree and lines wrap.
func TestNoUnicode16WideGlyphs(t *testing.T) {
	wide := [][2]rune{{0x2630, 0x2637}, {0x268A, 0x268F}, {0x4DC0, 0x4DFF}}
	for _, name := range Names() {
		set := ByName(name)
		v := reflect.ValueOf(set)
		for i := 0; i < v.NumField(); i++ {
			s, ok := v.Field(i).Interface().(string)
			if !ok {
				continue
			}
			for _, r := range s {
				for _, w := range wide {
					if r >= w[0] && r <= w[1] {
						t.Errorf("%s.%s uses %U, which is wide since Unicode 16", name, v.Type().Field(i).Name, r)
					}
				}
			}
		}
	}
}
