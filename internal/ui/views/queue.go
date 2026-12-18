package views

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/soloist"
	"github.com/anlakii/spotui/internal/spotify"
	"github.com/anlakii/spotui/internal/ui/common"
	"github.com/anlakii/spotui/internal/ui/msg"
	"github.com/anlakii/spotui/internal/ui/views/tracklist"
	"github.com/anlakii/spotui/internal/ui/views/vkit"
)

type queueRefreshedMsg struct {
	pid int
	err error
}

// queuePage shows Now playing, Next in queue, Next from <context> and a
// collapsible Recently played section (toggled with [ / ]).
type queuePage struct {
	base
	list        *tracklist.Model
	showHistory bool
	refreshed   bool
	err         error
	queue       soloist.Queue
	upcoming    int
}

func newQueue(c *common.Common) *queuePage {
	p := &queuePage{base: newBase(c)}
	p.list = tracklist.New(c, tracklist.Options{NoHeader: false, EmptyText: "Your queue is empty", Op: "load queue"})
	if c != nil {
		p.queue = c.Queue
	}
	p.rebuild()
	return p
}

func (p *queuePage) Title() string { return "Queue" }

func (p *queuePage) Init() tea.Cmd {
	if p.c == nil || p.c.Player == nil {
		p.refreshed = true
		return nil
	}
	pl, pid := p.c.Player, p.base.id
	return call(func(ctx context.Context) tea.Msg {
		return queueRefreshedMsg{pid: pid, err: pl.RefreshQueue(ctx, 50)}
	})
}

func contextName(e soloist.Entity) string {
	if n := e.Name(); n != "" {
		return n
	}
	switch k := spotify.KindFromURI(e.URI); k {
	case "collection":
		return "Liked Songs"
	case "":
		return ""
	default:
		return vkit.TitleCase(k)
	}
}

func (p *queuePage) rebuild() {
	var items []spotify.Track
	var secs []tracklist.Section
	if p.c != nil && !p.c.State.Item.IsZero() {
		secs = append(secs, tracklist.Section{Title: "Now playing", Start: 0})
		items = append(items, vkit.TrackFromEntity(p.c.State.Item))
	}
	var queued, ctx, auto []spotify.Track
	for _, e := range p.queue.Upcoming {
		t := vkit.TrackFromEntity(e.Item)
		switch e.Source {
		case "queue":
			queued = append(queued, t)
		case "autoplay":
			auto = append(auto, t)
		default:
			ctx = append(ctx, t)
		}
	}
	add := func(title string, ts []spotify.Track) {
		if len(ts) == 0 {
			return
		}
		secs = append(secs, tracklist.Section{Title: title, Start: len(items)})
		items = append(items, ts...)
	}
	add("Next in queue", queued)
	cname := ""
	if p.c != nil {
		cname = contextName(p.c.State.Context)
	}
	if cname != "" {
		add("Next from: "+cname, ctx)
	} else {
		add("Next up", ctx)
	}
	add("Next from: Autoplay", auto)
	p.upcoming = len(queued) + len(ctx) + len(auto)
	if p.showHistory {
		var prev []spotify.Track
		for _, e := range p.queue.Previous {
			prev = append(prev, vkit.TrackFromEntity(e.Item))
		}
		add("Recently played", prev)
	}
	if p.c != nil {
		p.list.SetContext(p.c.PlayingContextURI(), cname)
	}
	p.list.SetSections(secs)
	p.list.SetTracks(items, false, 0)
}

func (p *queuePage) footerH() int {
	if len(p.queue.Previous) > 0 && p.h >= 8 {
		return 2
	}
	return 0
}

func (p *queuePage) headerH() int {
	if p.h >= 10 {
		return 2
	}
	return 0
}

func (p *queuePage) layout() {
	p.list.SetSize(p.w, max(p.h-p.headerH()-p.footerH(), 0))
	if p.focused {
		p.list.Focus()
	} else {
		p.list.Blur()
	}
}

func (p *queuePage) Update(m tea.Msg) (common.Page, tea.Cmd) {
	km := vkit.Km(p.c)
	switch v := m.(type) {
	case msg.TickMsg:
		p.frame++
	case queueRefreshedMsg:
		if v.pid != p.base.id {
			return p, nil
		}
		p.refreshed = true
		p.err = v.err
		return p, errCmd("load queue", v.err)
	case msg.PlayerEventMsg:
		switch e := v.Event.(type) {
		case soloist.QueueChangedEvent:
			p.queue = e.Queue
			p.refreshed = true
			p.rebuild()
			p.layout()
		case soloist.TrackChangedEvent, soloist.PlaybackStateEvent, soloist.ContextChangedEvent:
			if p.c != nil && len(p.c.Queue.Upcoming)+len(p.c.Queue.Previous) > 0 {
				p.queue = p.c.Queue
			}
			p.rebuild()
			p.layout()
		}
		return p, nil
	case tea.KeyMsg:
		if !p.list.Capturing() {
			switch {
			case key.Matches(v, km.NextTab), key.Matches(v, km.PrevTab):
				p.showHistory = !p.showHistory
				p.rebuild()
				p.layout()
				return p, nil
			case key.Matches(v, km.Refresh):
				return p, p.Init()
			case key.Matches(v, km.PlayContext):
				if p.c != nil && p.c.PlayingContextURI() != "" {
					return p, msg.Cmd(msg.PlayURIMsg{URI: p.c.PlayingContextURI(), Name: contextName(p.c.State.Context)})
				}
				return p, nil
			}
		}
	case tea.MouseMsg:
		m = vkit.ShiftMouse(v, 0, p.headerH())
	}
	return p, p.list.Update(m)
}

func (p *queuePage) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	st, ic, km := vkit.St(p.c), vkit.Ic(p.c), vkit.Km(p.c)
	var lines []string
	if p.headerH() > 0 {
		info := ""
		if p.upcoming > 0 {
			info = vkit.Plural(p.upcoming, "track", "tracks") + " up next"
			var d time.Duration
			for _, e := range p.queue.Upcoming {
				d += e.Item.Duration()
			}
			if d > 0 {
				info += vkit.Dot + vkit.FmtLongDuration(d)
			}
		}
		lines = append(lines, pageHeader(p.c, ic.Queue, "Queue", info, p.w)...)
	}
	body := p.h - p.headerH() - p.footerH()
	switch {
	case len(p.list.Tracks()) == 0 && !p.refreshed:
		lines = append(lines, vkit.Lines(vkit.Loading(st, p.frame, "Loading queue…", p.w, body))...)
	case len(p.list.Tracks()) == 0 && p.err != nil:
		lines = append(lines, vkit.Lines(vkit.ErrorState(st, ic, km, "load the queue", p.err, p.w, body))...)
	case len(p.list.Tracks()) == 0:
		lines = append(lines, vkit.Lines(vkit.State(st, ic.Queue, "Your queue is empty", "Play something, or press "+km.Queue.Help().Key+" on a track to add it here.", p.w, body))...)
	default:
		lines = append(lines, strings.Split(p.list.View(), "\n")...)
	}
	if p.footerH() > 0 {
		lines = vkit.Lines(vkit.FitLines(lines, p.w, p.h-p.footerH()))
		arrow := "▸"
		verb := "show"
		if p.showHistory {
			arrow, verb = "▾", "hide"
		}
		label := vkit.MutedStyle(st).Render(arrow+" Recently played") + " " +
			vkit.MutedStyle(st).Render("("+vkit.Thousands(len(p.queue.Previous))+")")
		hint := vkit.HelpLine(st, 24, vkit.HelpItem{Key: "[ ]", Desc: verb})
		lines = append(lines, vkit.Rule(st, p.w), " "+vkit.PadRight(label, p.w-vkit.Width(hint)-2)+hint)
	}
	return vkit.FitLines(lines, p.w, p.h)
}

func (p *queuePage) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

func (p *queuePage) Capturing() bool { return p.list.Capturing() }
func (p *queuePage) Focus()          { p.focused = true; p.layout() }
func (p *queuePage) Blur()           { p.focused = false; p.layout() }
