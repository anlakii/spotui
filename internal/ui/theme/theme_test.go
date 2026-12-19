package theme

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestNamesAndGet(t *testing.T) {
	want := []string{"spotify",
		"catppuccin-mocha", "catppuccin-macchiato", "catppuccin-frappe", "catppuccin-latte",
		"tokyo-night", "tokyo-night-storm", "tokyo-night-day", "gruvbox", "gruvbox-light",
		"nord", "rose-pine", "rose-pine-moon", "rose-pine-dawn", "dracula", "everforest",
		"kanagawa", "solarized-dark", "solarized-light", "one-dark", "github-dark",
		"github-light", "monokai", "ayu-dark", "nightfox", "synthwave-84", "mono"}
	got := Names()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Names() = %v", got)
	}
	if got[0] != Default {
		t.Fatalf("first theme must be the default")
	}
	for _, n := range got {
		p := Get(n)
		if p.Name != n {
			t.Errorf("Get(%q).Name = %q", n, p.Name)
		}
		if len(p.Gradient) < 2 {
			t.Errorf("%s: gradient needs 2+ stops", n)
		}
		s := NewStyles(p)
		if s.Palette.Name != n {
			t.Errorf("styles palette mismatch")
		}
	}
	if Get("nope").Name != Default {
		t.Errorf("unknown theme should fall back to default")
	}
	for in, want := range map[string]string{
		"Catppuccin Mocha": "catppuccin-mocha", "frappe": "catppuccin-frappe",
		"Rose_Pine_Dawn": "rose-pine-dawn", "onedark": "one-dark", "github": "github-dark",
		"synthwave": "synthwave-84", "storm": "tokyo-night-storm",
	} {
		if got := Get(in).Name; got != want {
			t.Errorf("Get(%q) = %q, want %q", in, got, want)
		}
	}
	// Names must be unique.
	seen := map[string]bool{}
	for _, n := range got {
		if seen[n] {
			t.Errorf("duplicate theme %q", n)
		}
		seen[n] = true
	}
	if Next("mono") != "spotify" || Next("spotify") != "catppuccin-mocha" {
		t.Errorf("Next cycles wrong")
	}
	// Get must return copies.
	p := Get("spotify")
	p.Gradient[0] = "#000000"
	if Get("spotify").Gradient[0] == "#000000" {
		t.Errorf("Get leaked internal slice")
	}
}

func TestContrast(t *testing.T) {
	for _, p := range All() {
		if p.Name == "mono" {
			continue // ANSI colours depend on the terminal's palette
		}
		check := func(what string, fg, bg lipgloss.Color, min float64) {
			if r := Contrast(fg, bg); r < min {
				t.Errorf("%s: %s contrast %.2f < %.1f (%s on %s)", p.Name, what, r, min, fg, bg)
			}
		}
		check("text/base", p.Text, p.Base, 7)
		check("text/selected", p.Text, p.Selected, 4.5)
		check("subtext/base", p.Subtext, p.Base, 4.5)
		check("muted/base", p.Muted, p.Base, 2.8)
		check("accent/base", p.Accent, p.Base, 3)
		check("accent/selected", p.Accent, p.Selected, 2.5)
		check("accent2/base", p.Accent2, p.Base, 3)
		check("error/base", p.Error, p.Base, 3)
		check("base/accent (pill text)", p.Base, p.Accent, 3)
	}
}

func TestBlendAndRamp(t *testing.T) {
	if Blend("#000000", "#FFFFFF", 0) != "#000000" || Blend("#000000", "#FFFFFF", 1) != "#FFFFFF" {
		t.Fatal("blend endpoints")
	}
	mid := Blend("#000000", "#ffffff", 0.5)
	if mid == "#000000" || mid == "#ffffff" || !strings.HasPrefix(string(mid), "#") {
		t.Fatalf("blend mid = %s", mid)
	}
	if Blend("7", "15", 0.5) == "" {
		t.Fatal("ANSI blend failed")
	}
	if Blend("bogus", "#fff", 0.2) != "bogus" {
		t.Fatal("unparseable colour should snap")
	}
	r := Ramp([]lipgloss.Color{"#ff0000", "#00ff00", "#0000ff"}, 5)
	if len(r) != 5 || r[0] != "#ff0000" || r[2] != "#00ff00" || r[4] != "#0000ff" {
		t.Fatalf("ramp = %v", r)
	}
	if Hex("1") != "#800000" {
		t.Fatalf("Hex(1) = %s", Hex("1"))
	}
}

func TestGradient(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	text := "spotui ♫ — héllo 世界"
	out := Gradient(text, Get("spotify").Gradient)
	if ansi.Strip(out) != text {
		t.Fatalf("gradient changed text: %q", ansi.Strip(out))
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("gradient has no colour")
	}
	block := "ab\nabcd"
	out = GradientStyle(block, Get("nord").Gradient, lipgloss.NewStyle().Bold(true))
	if ansi.Strip(out) != block {
		t.Fatalf("block gradient changed text")
	}
	if Gradient("", nil) != "" {
		t.Fatal("empty")
	}
}

func TestFillBackground(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	s := NewStyles(Get("catppuccin-latte"))
	frame := s.Accent.Render("a") + " b\n" + s.Muted.Render("c")
	out := FillBackground(frame, s.Palette.Base)
	if ansi.Strip(out) != ansi.Strip(frame) {
		t.Fatalf("text changed")
	}
	if strings.Count(out, "48;2;239;241;245") < 4 {
		t.Fatalf("background not re-applied: %q", out)
	}

	lipgloss.SetColorProfile(termenv.Ascii)
	if FillBackground("x", "#fff") != "x" {
		t.Fatal("ascii profile must be a no-op")
	}
}
