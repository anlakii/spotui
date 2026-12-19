package ui

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// ---------------------------------------------------------------------------
// confirm overlay: a small y/n question.

type confirmOverlay struct {
	title    string
	question string
	yes      string // label of the confirming action, e.g. "remove"
	onYes    func(m *model) tea.Cmd
}

func (o *confirmOverlay) Init(*model) tea.Cmd { return nil }

func (o *confirmOverlay) Hints(*model) []hint {
	return []hint{{"y/enter", o.yes}, {"n/esc", "cancel"}}
}

func (o *confirmOverlay) Update(m *model, tm tea.Msg) (overlay, tea.Cmd) {
	k, ok := tm.(tea.KeyMsg)
	if !ok {
		return o, nil
	}
	switch k.String() {
	case "y", "Y", "enter":
		return nil, o.onYes(m)
	case "n", "N", "esc", "q", "backspace":
		return nil, nil
	}
	return o, nil
}

func (o *confirmOverlay) View(m *model, w, h int) string {
	s := m.c.Styles
	inner := min(56, max(20, w-8))
	q := lipgloss.NewStyle().Width(inner).Render(s.Text.Render(o.question))
	keys := s.HelpKey.Render("y") + s.Muted.Render(" "+o.yes+"   ") +
		s.HelpKey.Render("n") + s.Muted.Render(" cancel")
	content := q + "\n\n" + keys
	st := m.modalStyle()
	bw := inner + st.GetHorizontalFrameSize()
	bh := lipgloss.Height(content) + st.GetVerticalFrameSize()
	return m.modalBox(o.title, content, min(bw, w), min(bh, h))
}

// ---------------------------------------------------------------------------
// removing tracks from a playlist

// tracksRemovedMsg carries a successful removal back to the shell.
type tracksRemovedMsg struct {
	removed msg.PlaylistTracksRemovedMsg
	name    string
	n       int
}

func (m *model) removeFromPlaylist(t msg.RemoveFromPlaylistMsg) tea.Cmd {
	if len(t.Tracks) == 0 {
		return nil
	}
	pl := t.Playlist
	if pl.ID == "" {
		pl.ID = spotify.IDFromURI(pl.URI)
	}
	if m.meLoaded && !m.editable(pl) {
		return msg.Toast(msg.ToastWarning, "You can only remove songs from playlists you own or collaborate on")
	}
	name := nameOr(pl.Name, "this playlist")
	what := fmt.Sprintf("“%s”", t.Tracks[0].Name)
	if len(t.Tracks) > 1 {
		what = fmt.Sprintf("%d songs", len(t.Tracks))
	}
	tracks := t.Tracks
	cmds := []tea.Cmd{m.openOverlay(&confirmOverlay{
		title:    "Remove from playlist",
		question: fmt.Sprintf("Remove %s from %s?", what, name),
		yes:      "remove",
		onYes:    func(m *model) tea.Cmd { return m.doRemoveFromPlaylist(pl, name, tracks) },
	})}
	if !m.meLoaded {
		cmds = append(cmds, m.loadMe())
	}
	return tea.Batch(cmds...)
}

func (m *model) doRemoveFromPlaylist(pl spotify.Playlist, name string, tracks []spotify.Track) tea.Cmd {
	var uris, ids []string
	seen := map[string]bool{}
	for _, tr := range tracks {
		if tr.URI == "" || seen[tr.URI] {
			continue
		}
		seen[tr.URI] = true
		uris = append(uris, tr.URI)
		ids = append(ids, tr.ID)
	}
	return m.libraryCmd("remove from "+name, func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		snap, err := lib.RemoveFromPlaylist(ctx, pl.ID, pl.SnapshotID, uris...)
		if err != nil {
			return nil, err
		}
		return tracksRemovedMsg{
			removed: msg.PlaylistTracksRemovedMsg{PlaylistID: pl.ID, SnapshotID: snap, IDs: ids},
			name:    name,
			n:       len(uris),
		}, nil
	})
}

func (m *model) onTracksRemoved(t tracksRemovedMsg) tea.Cmd {
	text := fmt.Sprintf("Removed %d songs from %s", t.n, t.name)
	if t.n == 1 {
		text = "Removed from " + t.name
	}
	return tea.Batch(m.broadcastAll(t.removed), msg.Toast(msg.ToastSuccess, text))
}
