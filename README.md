<div align="center">

# ♪ spotui

**A fast, good-looking Spotify client for your terminal.**

Playback by [Spotify Soloist](https://developer.spotify.com/documentation/soloist/tutorials/getting-started) · library by the Spotify Web API · built with [Charm](https://charm.sh)

[![CI](https://github.com/anlakii/spotui/actions/workflows/ci.yml/badge.svg)](https://github.com/anlakii/spotui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/anlakii/spotui)](https://github.com/anlakii/spotui/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

</div>

```
╭─ ♪ spotui ──────────────╮╭─ Late Night Drive ───────────────────────────────────────────────╮
│ ⌂  Home                 ││  #  Title                     Artist                Album    3:12 │
│ ⌕  Search               ││  1  Neon Highways             Neon Tamarind         Orbits   4:05 │
│ ♥  Liked Songs          ││▶ 2  Chasing Satellites        Velvet Cartographers  Tides    3:47 │
│ ≡  Playlists            ││  3  After the Overpass        Okapi Drift           Rooms    5:21 │
│ ◉  Albums               ││  4  Quiet Engine              Lumen Ferrous         Signals  6:02 │
│ ☺  Artists              ││  5  Salt Lanterns             Mira Solenne          Weather  2:58 │
│ ◷  Recently played      ││  6  Painting the Station      Glasshouse Meridian   Atlas    4:44 │
│ ★  Top                  ││  …                                                                │
│ ≣  Queue                ││                                                                   │
╰─────────────────────────╯╰───────────────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────╮
│ ▓▓▓▓  Chasing Satellites                                         ⤮ on  ↻ context  🔊 64%     │
│ ▓▓▓▓  Velvet Cartographers · Tides & Echoes                                                  │
│ ▓▓▓▓  ⏮  ⏸  ⏭   1:42 ━━━━━━━━━━━━━━━━━━━●────────────────────────────── 3:47   ♥             │
╰──────────────────────────────────────────────────────────────────────────────────────────────╯
```

> Screenshots: _coming soon_ — try it yourself in ten seconds with `spotui --demo`.

## Features

- **Real Spotify playback in the terminal** — spotui launches and manages a
  [Soloist](https://developer.spotify.com/documentation/soloist/tutorials/getting-started)
  daemon (a headless Spotify Connect player) and drives it over its local
  WebSocket API. Or attach to one already running, even on another machine.
- **Your whole library** — liked songs, playlists, saved albums, followed
  artists, recently played and top tracks/artists, plus album, artist and
  playlist pages.
- **Search** across tracks, albums, artists and playlists.
- **Context playback** — play a track inside its album or playlist, so the
  rest follows (with shuffle and repeat), via the Web API on your Soloist device.
- **Queue view**, like/unlike, add to and remove from playlists, create playlists, copy links.
- **Album art** right in the terminal, 12 colour themes, Unicode / Nerd Font /
  ASCII icon sets, mouse support.
- **Song radio** (`w`): songs like the selected one. spotui uses Spotify's
  recommendations where your app can use them, and otherwise mixes the song's
  artists with others from the same genres.
- **Profiles**: yours (`@`) and playlist owners' (`u`), with their public
  playlists.
- **Command palette** with commands for the selected song, the playing song
  and the open playlist (add to or remove from a playlist, queue, radio,
  go to album, artist or owner, copy link), plus a full **help overlay** (`?`).
- **`spotui ctl`** for scripts and global hotkeys (`spotui ctl toggle`).
- **`spotui doctor`** explains exactly what is missing.
- **Offline demo** (`spotui --demo`) with an invented catalog and generated
  cover art — no account needed.
- Single static binary for **Linux, macOS and Windows**.

## Requirements

| What | Why |
| --- | --- |
| **Spotify Premium** | Soloist (like every Spotify Connect player) needs Premium. |
| **Spotify Soloist** for your platform | The playback engine. spotui does not bundle or redistribute it. |
| **A Soloist API key** | From [developer.spotify.com/dashboard/soloist](https://developer.spotify.com/dashboard/soloist). |
| **A Spotify app client ID** (optional, recommended) | For your library, search and context playback via the Web API. |
| A terminal with true colour | Most modern terminals; Windows Terminal works great. |

Soloist builds exist for **Linux** (x86-64, ARM64, ARMv7), **macOS on Apple
Silicon** and **Windows x86-64**. On an **Intel Mac** (or any other platform
without a build) spotui still runs, but it cannot launch Soloist locally: run
Soloist on another machine and use `spotui --attach host:port`, or explore with
`spotui --demo`.

## Install

**With Go 1.24+**

```sh
go install github.com/anlakii/spotui/cmd/spotui@latest
```

**Pre-built binaries** for Linux, macOS and Windows are on the
[releases page](https://github.com/anlakii/spotui/releases).

**From source**

```sh
git clone https://github.com/anlakii/spotui && cd spotui
make build        # ./spotui
make demo         # try it without an account
```

**Docker** (Linux images for amd64, arm64 and arm/v7 on GHCR)

```sh
docker run --rm -it ghcr.io/anlakii/spotui --demo
```

Soloist may not be redistributed, so the image does not include it. Mount
your own Linux Soloist build and the host's sound server:

```sh
docker run --rm -it --network host \
  -e SOLOIST_API_KEY \
  -v "$PWD/soloist:/opt/soloist/soloist:ro" \
  -v spotui-config:/config -v spotui-data:/data \
  -v "$XDG_RUNTIME_DIR/pulse/native:/run/pulse/native" \
  -e PULSE_SERVER=unix:/run/pulse/native \
  ghcr.io/anlakii/spotui
```

`--network host` lets the Spotify app discover the device for pairing and
lets `spotui login` receive its callback on `127.0.0.1:8898`. Run
`docker run --rm -it --network host -v spotui-config:/config ghcr.io/anlakii/spotui setup`
(and `… login`) once first. Build locally with `docker build -t spotui .`.

## Setup

1. **Get Soloist.** Follow Spotify's
   [getting started guide](https://developer.spotify.com/documentation/soloist/tutorials/getting-started)
   and download the build for your platform from the
   [downloads page](https://developer.spotify.com/documentation/soloist/reference/downloads-and-updates).
   Put `soloist` (`soloist.exe` on Windows) somewhere in your `PATH`, e.g.
   `~/.local/bin` — or tell spotui where it is during setup.

2. **Create a Soloist API key** at
   [developer.spotify.com/dashboard/soloist](https://developer.spotify.com/dashboard/soloist)
   and export it (or let `spotui setup` store it in the config):

   ```sh
   export SOLOIST_API_KEY=…            # bash/zsh
   $env:SOLOIST_API_KEY = "…"          # PowerShell
   ```

3. **Create a Spotify app** at [developer.spotify.com/dashboard](https://developer.spotify.com/dashboard):
   - Redirect URI: **`http://127.0.0.1:8898/callback`**
   - APIs used: tick **Web API**
   - Copy the **Client ID** (no secret needed — spotui uses PKCE).
   - While the app is in development mode, add your account under *User Management*.

4. **Run the wizard and log in:**

   ```sh
   spotui setup      # binary, API key, device name, client ID, theme, icons
   spotui login      # opens the browser; prints the URL too (for SSH/headless)
   ```

5. **Start it:** `spotui`

6. **First-time pairing.** The first time Soloist runs it has no Spotify
   credentials yet. Open the Spotify app on your phone or computer, **on the
   same network**, and select the device (e.g. *spotui (myhost)*) from the
   Connect device list once. Soloist stores the credentials and logs in by
   itself from then on.

Check everything at any time with `spotui doctor`.

## Usage

```
spotui [flags]                start the player
spotui setup                  interactive first-run wizard
spotui login [--no-browser]   log in to the Spotify Web API
spotui logout                 forget the stored token
spotui doctor                 check installation and configuration
spotui ctl <command>          control a running Soloist
spotui config path|edit|show  show or edit the config
spotui version
```

| Flag | |
| --- | --- |
| `--config PATH` | use another config file |
| `--demo` | offline demo backend (fake catalog, simulated player) |
| `--attach ADDR\|auto` | use a running Soloist instead of launching one |
| `--theme NAME` | colour theme |
| `--icons SET` | `unicode`, `nerd` or `ascii` |
| `--no-cover` | disable album art |
| `--no-mouse` | disable mouse support |
| `--debug` | write a debug log (`spotui.log` in spotui's data dir; never contains secrets) |

### `spotui ctl`

Talks to a running Soloist (found through its data dir, or `--attach host:port`).
Great for window-manager keybindings and status bars:

```sh
spotui ctl toggle            # play/pause
spotui ctl next | prev
spotui ctl vol +5            # vol N | +N | -N
spotui ctl seek -10          # seek S | +S | -S (seconds)
spotui ctl shuffle toggle    # on | off | toggle
spotui ctl repeat cycle      # off | context | track | cycle
spotui ctl open spotify:album:…
spotui ctl queue spotify:track:…
spotui ctl status [--json]
```

Set `keep_running = true` to leave Soloist playing after you quit spotui, then
control it with `spotui ctl` or reattach with `spotui --attach auto`.

## Key bindings

Press `?` in the app for the full list.

### Playback (global)

| Key | Action |
| --- | --- |
| `space` | play / pause |
| `n` / `p` | next / previous track |
| `,` / `shift+←` | seek back 5 s |
| `.` / `shift+→` | seek forward 5 s |
| `-` / `+` (`=`) | volume down / up |
| `m` | mute |
| `s` | shuffle |
| `r` | repeat mode (off → context → track) |
| `ctrl+l` | like the playing track |
| `c` | go to the playing context |

### Navigation and items

| Key | Action |
| --- | --- |
| `↑`/`k`, `↓`/`j` | up / down |
| `pgup` / `pgdn` | page up / down |
| `ctrl+u` / `ctrl+d` | half page up / down |
| `g`/`home`, `G`/`end` | top / bottom |
| `←`/`h`, `→`/`l` | left / right |
| `enter` | play / open |
| `esc` / `backspace` | back |
| `f` | filter the list |
| `[` / `]` | previous / next tab |
| `a` | add to queue |
| `L` | like / unlike |
| `P` | add to playlist |
| `d` / `del` | remove from playlist (your own or collaborative playlists; asks first) |
| `w` | song radio |
| `u` | playlist owner's profile (on a playlist) |
| `o` | go to album |
| `i` | go to artist |
| `x` | play all (whole album / playlist / artist) |
| `R` | refresh |
| `y` | copy link |

### App

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | next / previous pane |
| `/` | search |
| `Q` | queue |
| `N` | now playing |
| `@` | your profile |
| `D` | device (Soloist status and logs) |
| `ctrl+p` / `:` | command palette |
| `T` | next theme (saved to the config) |
| `1` … `9` | jump to sidebar entry |
| `?` | help |
| `q` / `ctrl+c` | quit |

## Configuration

`spotui config path` prints the location:

| OS | Path |
| --- | --- |
| Linux | `~/.config/spotui/config.toml` |
| macOS | `~/Library/Application Support/spotui/config.toml` |
| Windows | `%AppData%\spotui\config.toml` |

The Web API token is stored next to it in `token.json` (mode 0600).
[`config.example.toml`](config.example.toml) documents every key:

| Key | Default | |
| --- | --- | --- |
| `soloist.binary` | auto-detect | path to `soloist` |
| `soloist.api_key` | `""` | API key (plain text — prefer the env var) |
| `soloist.api_key_env` | `SOLOIST_API_KEY` | env var holding the key |
| `soloist.device_name` | `spotui (<host>)` | Connect device name |
| `soloist.data_dir` | Soloist default | credentials, `ws.port`, … |
| `soloist.cache_dir` | Soloist default | audio cache |
| `soloist.cache_size_mb` | `0` | 0 = default, else ≥ 100 |
| `soloist.initial_volume` | `-1` | -1 = Soloist default, 0–100 |
| `soloist.pipewire_device` | `""` | Linux PipeWire sink |
| `soloist.attach` | `""` | `""` launch, `auto`, or `host:port` |
| `soloist.keep_running` | `false` | leave Soloist running on exit |
| `spotify.client_id` | `""` | your Spotify app's client ID |
| `spotify.redirect_port` | `8898` | login callback port |
| `ui.theme` | `spotify` | see below |
| `ui.icons` | `unicode` | `unicode`, `nerd`, `ascii` |
| `ui.cover_art` | `true` | album art |
| `ui.mouse` | `true` | mouse support |
| `ui.seek_step_seconds` | `5` | seek step |
| `ui.volume_step` | `5` | volume step |
| `ui.start_page` | `home` | `liked`, `playlists`, `search`, … |

Themes: `spotify`, `catppuccin-mocha`, `catppuccin-latte`, `tokyo-night`,
`gruvbox`, `nord`, `rose-pine`, `dracula`, `everforest`, `kanagawa`,
`solarized-dark`, `mono`.

## Troubleshooting

Start with **`spotui doctor`** — it checks the binary, version, platform, API
key, data dirs, a running daemon and your Web API login.

- **"Soloist binary not found"** — download it (see [Setup](#setup)), put it in
  `PATH`, or set `soloist.binary`.
- **"Soloist has no build for darwin/amd64"** — Intel Macs can't run Soloist.
  Run it elsewhere (`soloist --ws 0.0.0.0:7700 …`) and use
  `spotui --attach otherhost:7700`, or try `--demo`.
- **"This Soloist build has expired"** — Soloist builds expire; download the
  latest one.
- **The device never logs in / nothing plays** — do the
  [first-time pairing](#setup): select the device once from the Spotify app on
  the same network. Check that your account is Premium.
- **"played without context"** — spotui could not start the album/playlist
  through the Web API (not logged in, or the device isn't visible to the Web
  API yet), so it played the track and queued what follows. Run
  `spotui login`, and pair the device once as above.
- **Radio sounds like the same few artists** or **profiles of other people
  show only playlists from your library**: since 2026 Spotify no longer gives
  new (Personal-tier) apps recommendations, other users' profiles or their
  playlists. spotui uses those endpoints when your app has them and falls back
  otherwise. The Web API has never listed who you follow (people), your
  followers, or friends' listening activity, so spotui can't show those.
- **Library pages say "not logged in"** — run `spotui login`. If login fails,
  check the redirect URI is exactly `http://127.0.0.1:8898/callback` in your
  app and that your account is listed under *User Management*.
- **Logging in over SSH** — `ssh -L 8898:127.0.0.1:8898 host`, then
  `spotui login --no-browser` and open the printed URL locally.
- **"already running"** — another Soloist uses the same data dir; spotui
  attaches to it automatically. Stop it or use `--attach auto` explicitly.
- **Odd glyphs** — try `--icons ascii`, or install a
  [Nerd Font](https://www.nerdfonts.com) and use `--icons nerd`.
- **Anything else** — run `spotui --debug` and look at `spotui.log` in spotui's
  data dir (`~/.local/share/spotui`, `~/Library/Application Support/spotui`,
  `%LOCALAPPDATA%\spotui`).

## Development

```sh
make test      # go test ./...
make lint      # go vet + gofmt check
make demo      # run against the offline demo backend
make cross     # linux/darwin/windows binaries in dist/
```

The architecture is described in [`CONTRACTS.md`](CONTRACTS.md).

## Credits

- [Spotify Soloist](https://developer.spotify.com/documentation/soloist/tutorials/getting-started)
  and the [Spotify Web API](https://developer.spotify.com/documentation/web-api).
- [Bubble Tea](https://github.com/charmbracelet/bubbletea),
  [Bubbles](https://github.com/charmbracelet/bubbles),
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) and
  [Huh](https://github.com/charmbracelet/huh) by Charm.
- [coder/websocket](https://github.com/coder/websocket),
  [BurntSushi/toml](https://github.com/BurntSushi/toml),
  [sahilm/fuzzy](https://github.com/sahilm/fuzzy).
- Inspired by [spotify-tui](https://github.com/Rigellute/spotify-tui) and
  [spotify-player](https://github.com/aome510/spotify-player).

spotui is not affiliated with or endorsed by Spotify. Spotify and Soloist are
trademarks of Spotify AB. spotui does not include or redistribute Soloist.

## License

[MIT](LICENSE) © spotui contributors
