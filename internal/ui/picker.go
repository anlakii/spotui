package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/backend"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/msg"
)

// newPlaylistTitle is the picker's first entry.
const newPlaylistTitle = "＋ New playlist…"

// picker is the "Add to playlist" modal.
type picker struct {
	tracks []spotify.Track
	list   filterList
	items  []*spotify.Playlist // nil entry = new playlist
	titles []string

	naming bool
	name   textinput.Model
}

func (m *model) openPicker(tracks []spotify.Track) tea.Cmd {
	if len(tracks) == 0 {
		return nil
	}
	if m.c.Library == nil {
		return m.libraryCmd("", nil)
	}
	p := &picker{tracks: tracks, list: newFilterList(m, "Filter playlists…")}
	p.list.pinFirst = true
	p.name = textinput.New()
	p.name.Prompt = m.c.Icons.Playlist + " "
	p.name.Placeholder = "Playlist name"
	p.name.CharLimit = 100
	p.name.PromptStyle = m.c.Styles.Accent
	p.name.PlaceholderStyle = m.c.Styles.Muted
	p.refresh(m)
	cmds := []tea.Cmd{m.openOverlay(p)}
	if !m.plLoaded {
		cmds = append(cmds, m.loadPlaylists())
	}
	if !m.meLoaded {
		cmds = append(cmds, m.loadMe())
	}
	return tea.Batch(cmds...)
}

// editable reports whether the user can add tracks to pl.
func (m *model) editable(pl spotify.Playlist) bool {
	if !m.meLoaded {
		return true
	}
	return pl.Collaborative || pl.Owner.ID == "" || pl.Owner.ID == m.me.ID
}

// refresh rebuilds the entries from the loaded playlists.
func (p *picker) refresh(m *model) {
	p.items = []*spotify.Playlist{nil}
	p.titles = []string{newPlaylistTitle}
	for i := range m.playlists {
		pl := &m.playlists[i]
		if m.editable(*pl) {
			p.items = append(p.items, pl)
			p.titles = append(p.titles, pl.Name)
		}
	}
	p.list.setTitles(p.titles)
}

func (p *picker) Init(*model) tea.Cmd { return p.list.input.Focus() }

func (p *picker) Hints(*model) []hint {
	if p.naming {
		return []hint{{"enter", "create"}, {"esc", "cancel"}}
	}
	return []hint{{"↑↓", "select"}, {"enter", "add"}, {"esc", "close"}}
}

func (p *picker) uris() []string {
	var out []string
	for _, t := range p.tracks {
		if t.URI != "" {
			out = append(out, t.URI)
		}
	}
	return out
}

func (p *picker) what() string {
	if len(p.tracks) == 1 {
		return nameOr(p.tracks[0].Name, "1 track")
	}
	return fmt.Sprintf("%d tracks", len(p.tracks))
}

func (p *picker) Update(m *model, tm tea.Msg) (overlay, tea.Cmd) {
	if p.naming {
		if k, ok := tm.(tea.KeyMsg); ok {
			switch k.String() {
			case "esc":
				p.naming = false
				p.name.Blur()
				return p, p.list.input.Focus()
			case "enter":
				name := strings.TrimSpace(p.name.Value())
				if name == "" {
					return p, nil
				}
				return nil, p.create(m, name)
			}
		}
		var cmd tea.Cmd
		p.name, cmd = p.name.Update(tm)
		return p, cmd
	}
	switch t := tm.(type) {
	case tea.KeyMsg:
		switch t.String() {
		case "esc":
			return nil, nil
		case "enter":
			idx, ok := p.list.selected()
			if !ok {
				return p, nil
			}
			pl := p.items[idx]
			if pl == nil {
				p.naming = true
				p.list.input.Blur()
				p.name.SetValue(strings.TrimSpace(p.list.input.Value()))
				p.name.CursorEnd()
				return p, p.name.Focus()
			}
			return nil, p.add(m, *pl)
		}
		cmd, _ := p.list.handleKey(t, 8)
		return p, cmd
	case tea.MouseMsg:
		if t.Action == tea.MouseActionPress {
			switch t.Button {
			case tea.MouseButtonWheelUp:
				p.list.scroll(-1)
			case tea.MouseButtonWheelDown:
				p.list.scroll(1)
			}
		}
		return p, nil
	}
	var cmd tea.Cmd
	p.list.input, cmd = p.list.input.Update(tm)
	return p, cmd
}

func (p *picker) add(m *model, pl spotify.Playlist) tea.Cmd {
	uris := p.uris()
	what := p.what()
	return m.libraryCmd("add to playlist", func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		if err := addInChunks(ctx, lib, pl.ID, uris); err != nil {
			return nil, err
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Added " + what + " to " + nameOr(pl.Name, "playlist")}, nil
	})
}

func (p *picker) create(m *model, name string) tea.Cmd {
	uris := p.uris()
	what := p.what()
	return m.libraryCmd("create playlist", func(ctx context.Context, lib backend.Library) (tea.Msg, error) {
		pl, err := lib.CreatePlaylist(ctx, name, "Created with spotui", false)
		if err != nil {
			return nil, err
		}
		if err := addInChunks(ctx, lib, pl.ID, uris); err != nil {
			return nil, err
		}
		return tea.BatchMsg{
			msg.Toast(msg.ToastSuccess, "Created "+nameOr(name, "playlist")+" with "+what),
			msg.Cmd(playlistCreatedMsg{pl: pl}),
		}, nil
	})
}

// addInChunks adds uris 100 at a time (the Web API limit).
func addInChunks(ctx context.Context, lib backend.Library, id string, uris []string) error {
	for i := 0; i < len(uris); i += 100 {
		end := min(i+100, len(uris))
		if err := lib.AddToPlaylist(ctx, id, uris[i:end]...); err != nil {
			return err
		}
	}
	return nil
}

func (p *picker) View(m *model, w, h int) string {
	s := m.c.Styles
	st := m.modalStyle()
	frameW, frameH := st.GetHorizontalFrameSize(), st.GetVerticalFrameSize()
	bw := min(w-4, 60)
	iw := bw - frameW
	sub := s.Muted.Render(truncate("Add "+p.what()+" to…", iw))
	if p.naming {
		p.name.Width = max(4, iw-4)
		lines := []string{sub, "", s.Text.Render("Name your new playlist:"), fitLine(p.name.View(), iw), "",
			s.Muted.Render("enter create · esc back")}
		return m.modalBox("New playlist", strings.Join(lines, "\n"), bw, len(lines)+frameH)
	}
	rows := max(3, min(12, h-6-frameH-4))
	p.list.input.Width = max(4, iw-4)
	lines := []string{sub, fitLine(p.list.input.View(), iw), s.Muted.Render(strings.Repeat("─", iw))}
	body := p.list.view(rows, func(idx int, matched []int, selected bool) string {
		pl := p.items[idx]
		right := ""
		if pl != nil {
			if pl.TrackCount > 0 {
				right = itoa(pl.TrackCount) + " tracks"
			}
			if pl.Collaborative {
				right = strings.TrimSpace("collab " + right)
			}
		}
		return m.renderMatchRow(p.titles[idx], matched, right, selected, iw)
	})
	if !m.plLoaded {
		body = append(body, s.Muted.Render("  "+m.spinner()+" loading playlists…"))
	}
	for len(body) < rows {
		body = append(body, "")
	}
	lines = append(lines, body...)
	return m.modalBox("Add to playlist", strings.Join(lines, "\n"), bw, len(lines)+frameH)
}
