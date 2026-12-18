// Package icons provides glyph sets: Nerd Font and plain Unicode.
//
// CONTRACT: field names are shared. Owned by the "ui-chrome" agent, which
// may ADD fields and must make Unicode() render on Windows Terminal,
// macOS Terminal/iTerm and common Linux terminals without special fonts.
package icons

type Set struct {
	Play, Pause, Stop, Next, Prev     string
	Shuffle, Repeat, RepeatOne        string
	VolumeMute, VolumeLow, VolumeHigh string
	Heart, HeartEmpty                 string
	Music, Album, Artist, Playlist    string
	Home, Search, Queue, Recent, Top  string
	Device, Library, Liked            string
	Explicit, Check, Warning, Error   string
	Info, Spinner, Dot, Arrow         string
	Connected, Disconnected           string
}

// Unicode is the default, font-independent set.
func Unicode() Set {
	return Set{
		Play: "▶", Pause: "⏸", Stop: "■", Next: "⏭", Prev: "⏮",
		Shuffle: "⤮", Repeat: "↻", RepeatOne: "↻¹",
		VolumeMute: "🔇", VolumeLow: "🔈", VolumeHigh: "🔊",
		Heart: "♥", HeartEmpty: "♡",
		Music: "♪", Album: "◉", Artist: "☺", Playlist: "≡",
		Home: "⌂", Search: "⌕", Queue: "☰", Recent: "◷", Top: "★",
		Device: "◈", Library: "▤", Liked: "♥",
		Explicit: "E", Check: "✓", Warning: "!", Error: "✗",
		Info: "i", Spinner: "◐", Dot: "•", Arrow: "›",
		Connected: "●", Disconnected: "○",
	}
}

// NerdFont uses Nerd Font glyphs. (STUB: ui-chrome agent fills in.)
func NerdFont() Set { return Unicode() }

// ASCII is a pure-ASCII fallback for legacy consoles. (STUB.)
func ASCII() Set { return Unicode() }

// ByName returns "nerd", "ascii" or "unicode" (default) sets.
func ByName(name string) Set {
	switch name {
	case "nerd", "nerdfont":
		return NerdFont()
	case "ascii":
		return ASCII()
	}
	return Unicode()
}
