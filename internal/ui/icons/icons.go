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
	Radio, User                       string
	Explicit, Check, Warning, Error   string
	Info, Spinner, Dot, Arrow         string
	Connected, Disconnected           string

	// ---- additions (ui-chrome) ----

	// Name is "unicode", "nerd" or "ascii".
	Name string
	// VolumeMid sits between VolumeLow and VolumeHigh.
	VolumeMid string
	// Episode (podcast), Clock (durations), Plus (add), Link (copy link),
	// Back (navigation), Logo (brand mark).
	Episode, Clock, Plus, Link, Back, Logo string
	// Progress bar parts: a full cell, a half cell (may be "" when the set
	// has no half-cell glyph), the empty track and the position knob.
	BarFull, BarHalf, BarEmpty, BarKnob string
	// Sep separates inline metadata ("Artist · Album").
	Sep string
	// Ellipsis marks truncated text.
	Ellipsis string
}

// Unicode is the default, font-independent set. Every glyph is a
// text-presentation character (no emoji) that is one cell wide in common
// terminals; Next/Prev/RepeatOne are two cells.
func Unicode() Set {
	return Set{
		Name: "unicode",
		Play: "▶", Pause: "‖", Stop: "■", Next: "▶▏", Prev: "▕◀",
		Shuffle: "⇄", Repeat: "↻", RepeatOne: "↻¹",
		VolumeMute: "◌", VolumeLow: "◔", VolumeMid: "◑", VolumeHigh: "●",
		Heart: "♥", HeartEmpty: "♡",
		Music: "♪", Album: "◉", Artist: "☺", Playlist: "≡",
		Home: "⌂", Search: "⌕", Queue: "≣", Recent: "◷", Top: "★",
		Device: "◈", Library: "▤", Liked: "♥",
		Radio: "∿", User: "@",
		Explicit: "E", Check: "✓", Warning: "▲", Error: "✗",
		Info: "i", Spinner: "◐", Dot: "•", Arrow: "›",
		Connected: "●", Disconnected: "○",
		Episode: "≋", Clock: "◷", Plus: "+", Link: "↗", Back: "‹", Logo: "♫",
		BarFull: "━", BarHalf: "╸", BarEmpty: "─", BarKnob: "●",
		Sep: "·", Ellipsis: "…",
	}
}

// NerdFont uses Nerd Font (v3) Material Design glyphs (nf-md-*). They need
// a patched font; the "Mono" Nerd Font variants keep them one cell wide.
func NerdFont() Set {
	return Set{
		Name:         "nerd",
		Play:         "\U000F040A", // nf-md-play
		Pause:        "\U000F03E4", // nf-md-pause
		Stop:         "\U000F04DB", // nf-md-stop
		Next:         "\U000F04AD", // nf-md-skip_next
		Prev:         "\U000F04AE", // nf-md-skip_previous
		Shuffle:      "\U000F049F", // nf-md-shuffle_variant
		Repeat:       "\U000F0456", // nf-md-repeat
		RepeatOne:    "\U000F0458", // nf-md-repeat_once
		VolumeMute:   "\U000F0581", // nf-md-volume_off
		VolumeLow:    "\U000F057F", // nf-md-volume_low
		VolumeMid:    "\U000F0580", // nf-md-volume_medium
		VolumeHigh:   "\U000F057E", // nf-md-volume_high
		Heart:        "\U000F02D1", // nf-md-heart
		HeartEmpty:   "\U000F02D5", // nf-md-heart_outline
		Music:        "\U000F0387", // nf-md-music_note
		Album:        "\U000F0025", // nf-md-album
		Artist:       "\U000F0803", // nf-md-account_music
		Playlist:     "\U000F0CB8", // nf-md-playlist_music
		Home:         "\U000F02DC", // nf-md-home
		Search:       "\U000F0349", // nf-md-magnify
		Queue:        "\U000F0411", // nf-md-playlist_play
		Recent:       "\U000F02DA", // nf-md-history
		Top:          "\U000F04CE", // nf-md-star
		Device:       "\U000F04C3", // nf-md-speaker
		Library:      "\U000F0331", // nf-md-library
		Liked:        "\U000F02D1", // nf-md-heart
		Radio:        "\U000F0439", // nf-md-radio
		User:         "\U000F0004", // nf-md-account
		Explicit:     "\U000F0B0C", // nf-md-alpha_e_box
		Check:        "\U000F012C", // nf-md-check
		Warning:      "\U000F0026", // nf-md-alert
		Error:        "\U000F0159", // nf-md-close_circle
		Info:         "\U000F02FC", // nf-md-information
		Spinner:      "\U000F0772", // nf-md-loading
		Dot:          "\U000F09DF", // nf-md-circle_small
		Arrow:        "\U000F0142", // nf-md-chevron_right
		Connected:    "\U000F012F", // nf-md-checkbox_blank_circle
		Disconnected: "\U000F0130", // nf-md-checkbox_blank_circle_outline
		Episode:      "\U000F0994", // nf-md-podcast
		Clock:        "\U000F0150", // nf-md-clock_outline
		Plus:         "\U000F0415", // nf-md-plus
		Link:         "\U000F0337", // nf-md-link
		Back:         "\U000F004D", // nf-md-arrow_left
		Logo:         "\U000F04C7", // nf-md-spotify
		BarFull:      "━", BarHalf: "╸", BarEmpty: "─", BarKnob: "●",
		Sep: "·", Ellipsis: "…",
	}
}

// ASCII is a pure-ASCII fallback for legacy consoles.
func ASCII() Set {
	return Set{
		Name: "ascii",
		Play: ">", Pause: "||", Stop: "[]", Next: ">>", Prev: "<<",
		Shuffle: "S", Repeat: "R", RepeatOne: "R1",
		VolumeMute: "x", VolumeLow: "v", VolumeMid: "v", VolumeHigh: "V",
		Heart: "<3", HeartEmpty: "</3",
		Music: "~", Album: "o", Artist: "@", Playlist: "=",
		Home: "#", Search: "/", Queue: "Q", Recent: "%", Top: "^",
		Device: "D", Library: "L", Liked: "<3",
		Radio: "((", User: "@",
		Explicit: "E", Check: "+", Warning: "!", Error: "x",
		Info: "i", Spinner: "|", Dot: "*", Arrow: ">",
		Connected: "*", Disconnected: "o",
		Episode: "~", Clock: "@", Plus: "+", Link: "^", Back: "<", Logo: "~",
		BarFull: "=", BarHalf: "-", BarEmpty: "-", BarKnob: "o",
		Sep: "-", Ellipsis: "~",
	}
}

// Frames returns spinner animation frames for the set (index them with a
// counter advanced on msg.TickMsg).
func (s Set) Frames() []string {
	switch s.Name {
	case "nerd":
		return []string{
			"\U000F0A9E", "\U000F0A9F", "\U000F0AA0", "\U000F0AA1",
			"\U000F0AA2", "\U000F0AA3", "\U000F0AA4", "\U000F0AA5",
		} // nf-md-circle_slice_1..8
	case "ascii":
		return []string{"|", "/", "-", "\\"}
	}
	return []string{"◐", "◓", "◑", "◒"}
}

// Frame returns spinner frame i (any int, wraps).
func (s Set) Frame(i int) string {
	f := s.Frames()
	if i < 0 {
		i = -i
	}
	return f[i%len(f)]
}

// Volume returns the volume glyph for a 0..100 level.
func (s Set) Volume(level int) string {
	switch {
	case level <= 0:
		return s.VolumeMute
	case level < 34:
		return s.VolumeLow
	case level < 67:
		if s.VolumeMid != "" {
			return s.VolumeMid
		}
		return s.VolumeLow
	default:
		return s.VolumeHigh
	}
}

// Names lists the available sets.
func Names() []string { return []string{"unicode", "nerd", "ascii"} }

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
