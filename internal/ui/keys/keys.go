// Package keys is the single keymap used by every UI package.
//
// CONTRACT: owned by the integrator. Views must use these bindings
// (key.Matches(msg, c.Keys.X)) rather than hard-coding keys, so help and
// user overrides stay correct. Global playback keys are handled by the app
// shell; views handle navigation and item actions.
package keys

import "github.com/charmbracelet/bubbles/key"

type KeyMap struct {
	// navigation (views)
	Up, Down, PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	Left, Right                                               key.Binding
	Enter, Back, Filter, NextTab, PrevTab                     key.Binding

	// item actions (views)
	PlaySelected  key.Binding // enter also plays tracks
	Queue         key.Binding // add selected track to queue
	Like          key.Binding // like/unlike selected track
	AddToPlaylist key.Binding
	// RemoveFromPlaylist removes the selected track from the open playlist.
	RemoveFromPlaylist key.Binding
	// Radio opens a radio of songs like the selected one.
	Radio key.Binding
	// Owner opens the profile of the open playlist's owner.
	Owner key.Binding
	// Profile opens your profile.
	Profile     key.Binding
	GoAlbum     key.Binding
	GoArtist    key.Binding
	PlayContext key.Binding // play whole album/playlist/artist
	Refresh     key.Binding
	CopyLink    key.Binding

	// focus / pages (app shell)
	FocusNext, FocusPrev key.Binding
	Search               key.Binding
	QueueView            key.Binding
	NowPlaying           key.Binding
	DeviceView           key.Binding
	Help                 key.Binding
	Palette              key.Binding
	Theme                key.Binding
	Quit                 key.Binding
	Jump                 [9]key.Binding // 1..9 sidebar entries

	// playback (app shell, global)
	PlayPause, Next, Prev         key.Binding
	SeekBack, SeekFwd             key.Binding
	VolDown, VolUp, Mute          key.Binding
	Shuffle, Repeat               key.Binding
	LikeCurrent, GoCurrentContext key.Binding
}

func b(help, desc string, k ...string) key.Binding {
	return key.NewBinding(key.WithKeys(k...), key.WithHelp(help, desc))
}

// Default returns the default keymap.
func Default() KeyMap {
	km := KeyMap{
		Up:       b("↑/k", "up", "up", "k"),
		Down:     b("↓/j", "down", "down", "j"),
		PageUp:   b("pgup", "page up", "pgup"),
		PageDown: b("pgdn", "page down", "pgdown"),
		HalfUp:   b("ctrl+u", "half page up", "ctrl+u"),
		HalfDown: b("ctrl+d", "half page down", "ctrl+d"),
		Top:      b("g/home", "top", "g", "home"),
		Bottom:   b("G/end", "bottom", "G", "end"),
		Left:     b("←/h", "left", "left", "h"),
		Right:    b("→/l", "right", "right", "l"),
		Enter:    b("enter", "play / open", "enter"),
		Back:     b("esc/⌫", "back", "esc", "backspace"),
		Filter:   b("f", "filter list", "f"),
		NextTab:  b("]", "next tab", "]"),
		PrevTab:  b("[", "prev tab", "["),

		PlaySelected:       b("enter", "play", "enter"),
		Queue:              b("a", "add to queue", "a"),
		Like:               b("L", "like / unlike", "L"),
		AddToPlaylist:      b("P", "add to playlist", "P"),
		RemoveFromPlaylist: b("d/del", "remove from playlist", "d", "delete"),
		Radio:              b("w", "song radio", "w"),
		Owner:              b("u", "owner's profile", "u"),
		GoAlbum:            b("o", "go to album", "o"),
		GoArtist:           b("i", "go to artist", "i"),
		PlayContext:        b("x", "play all", "x"),
		Refresh:            b("R", "refresh", "R"),
		CopyLink:           b("y", "copy link", "y"),

		FocusNext:  b("tab", "next pane", "tab"),
		FocusPrev:  b("shift+tab", "prev pane", "shift+tab"),
		Search:     b("/", "search", "/"),
		QueueView:  b("Q", "queue", "Q"),
		NowPlaying: b("N", "now playing", "N"),
		Profile:    b("@", "your profile", "@"),
		DeviceView: b("D", "device", "D"),
		Help:       b("?", "help", "?"),
		Palette:    b("ctrl+p/:", "command palette", "ctrl+p", ":"),
		Theme:      b("T", "next theme", "T"),
		Quit:       b("q", "quit", "q", "ctrl+c"),

		PlayPause:        b("space", "play / pause", " "),
		Next:             b("n", "next track", "n"),
		Prev:             b("p", "previous track", "p"),
		SeekBack:         b(",/shift+←", "seek -5s", ",", "shift+left"),
		SeekFwd:          b("./shift+→", "seek +5s", ".", "shift+right"),
		VolDown:          b("-", "volume down", "-", "_"),
		VolUp:            b("+", "volume up", "+", "="),
		Mute:             b("m", "mute", "m"),
		Shuffle:          b("s", "shuffle", "s"),
		Repeat:           b("r", "repeat mode", "r"),
		LikeCurrent:      b("ctrl+l", "like playing track", "ctrl+l"),
		GoCurrentContext: b("c", "go to playing context", "c"),
	}
	for i := range km.Jump {
		d := string(rune('1' + i))
		km.Jump[i] = b(d, "jump", d)
	}
	return km
}

// ViewHelp returns bindings views handle, for the help overlay.
func (k KeyMap) ViewHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Top, k.Bottom, k.PageUp, k.PageDown, k.Enter, k.Back,
		k.Filter, k.PrevTab, k.NextTab, k.Queue, k.Like, k.AddToPlaylist, k.RemoveFromPlaylist, k.Radio, k.GoAlbum, k.GoArtist,
		k.PlayContext, k.Refresh, k.CopyLink}
}

// PlaybackHelp returns global playback bindings.
func (k KeyMap) PlaybackHelp() []key.Binding {
	return []key.Binding{k.PlayPause, k.Next, k.Prev, k.SeekBack, k.SeekFwd, k.VolDown, k.VolUp,
		k.Mute, k.Shuffle, k.Repeat, k.LikeCurrent, k.GoCurrentContext}
}

// AppHelp returns app-level bindings.
func (k KeyMap) AppHelp() []key.Binding {
	return []key.Binding{k.FocusNext, k.Search, k.QueueView, k.NowPlaying, k.Profile, k.DeviceView,
		k.Palette, k.Theme, k.Help, k.Quit}
}
