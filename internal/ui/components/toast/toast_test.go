package toast

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/icons"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/theme"
)

func newCommon() *common.Common {
	return &common.Common{Styles: theme.NewStyles(theme.Get("spotify")), Icons: icons.Unicode()}
}

func TestPushExpire(t *testing.T) {
	m := New(newCommon())
	if !m.Empty() || m.View(80) != "" {
		t.Fatal("new model must be empty")
	}
	m, cmd := m.Push(msg.ToastInfo, "hello")
	if cmd == nil || m.Empty() {
		t.Fatal("push")
	}
	firstID := m.items[0].id
	m, _ = m.Push(msg.ToastSuccess, "two")
	m, _ = m.Push(msg.ToastWarning, "three")
	m, _ = m.Push(msg.ToastError, "four")
	m, _ = m.Push(msg.ToastInfo, "five")
	if m.Len() != MaxVisible {
		t.Fatalf("len %d", m.Len())
	}
	if m.items[0].text != "two" {
		t.Fatalf("oldest should be dropped, first is %q", m.items[0].text)
	}
	// Stale tick for a dropped toast is ignored.
	m, _ = m.Update(expireMsg{id: firstID})
	if m.Len() != MaxVisible {
		t.Fatal("stale expiry removed something")
	}
	m, _ = m.Update(expireMsg{id: m.items[0].id})
	if m.Len() != MaxVisible-1 || m.items[0].text != "three" {
		t.Fatal("expiry failed")
	}
	// Duplicate collapses and refreshes; the old tick becomes stale.
	oldID := m.items[len(m.items)-1].id
	m, _ = m.Push(msg.ToastInfo, "five")
	if m.Len() != MaxVisible-1 || m.items[len(m.items)-1].count != 2 {
		t.Fatalf("duplicate not collapsed: %+v", m.items)
	}
	m, _ = m.Update(expireMsg{id: oldID})
	if m.Len() != MaxVisible-1 {
		t.Fatal("stale tick removed refreshed toast")
	}
	if !strings.Contains(ansi.Strip(m.View(80)), "five ×2") {
		t.Fatal("counter missing")
	}
	if m.Clear().Len() != 0 {
		t.Fatal("clear")
	}
	if m2, cmd := m.Push(msg.ToastInfo, "   "); cmd != nil || m2.Len() != m.Len() {
		t.Fatal("blank toast should be ignored")
	}
}

func TestView(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(prev)

	m := New(newCommon())
	m, _ = m.Push(msg.ToastSuccess, "Added “Blinding Lights” to the queue")
	m, _ = m.Push(msg.ToastError, "load playlist: 429 Too Many Requests — the Spotify Web API is rate limiting this client, retrying in 30 seconds, please wait a little bit and try again later")
	for _, w := range []int{20, 40, 80, 200} {
		v := m.View(w)
		for _, l := range strings.Split(v, "\n") {
			if lw := ansi.StringWidth(l); lw > min(w, MaxWidth) {
				t.Fatalf("w=%d line too wide (%d): %q", w, lw, ansi.Strip(l))
			}
		}
	}
	v := m.View(60)
	lines := strings.Split(v, "\n")
	if lines[1] != "" {
		t.Fatal("toasts should be separated by a blank line")
	}
	if len(lines) != 1+1+maxLines {
		t.Fatalf("error toast should wrap to %d lines, got %d lines total", maxLines, len(lines))
	}

	base := strings.TrimRight(strings.Repeat(strings.Repeat(".", 70)+"\n", 10), "\n")
	out := Overlay(base, v, 70)
	for _, l := range strings.Split(out, "\n") {
		if ansi.StringWidth(l) != 70 {
			t.Fatalf("overlay changed width: %d", ansi.StringWidth(l))
		}
	}
	outLines := strings.Split(ansi.Strip(out), "\n")
	if !strings.HasSuffix(outLines[1], " .") || outLines[2] != strings.Repeat(".", 70) {
		t.Fatalf("bad placement:\n%s", ansi.Strip(out))
	}
	if os.Getenv("SPOTUI_PREVIEW") == "1" {
		t.Log("\n" + out)
	}
}
