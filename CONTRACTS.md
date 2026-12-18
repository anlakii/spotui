# spotui — architecture & ownership

spotui is a Spotify TUI (Go + Charm: bubbletea v1, bubbles, lipgloss v1, huh)
that uses **Spotify Soloist** (headless Spotify Connect daemon) for playback
through its local WebSocket API, and the **Spotify Web API** for library,
search and browsing. Targets: Windows, Linux, macOS.

```
cmd/spotui                 CLI entry (platform)
internal/config            TOML config (platform)
internal/soloist           Soloist WS client + daemon manager (soloist)
internal/spotify           Web API client + PKCE auth (spotify)
internal/backend           Player/Library interfaces (integrator) + Soloist-backed Player impl (platform)
internal/demo              offline demo Player + Library (platform)
internal/ui                app shell: layout, sidebar, routing, overlays (ui-app)
internal/ui/common         shared state + Page interface (integrator)
internal/ui/keys, msg      keymap + messages (integrator)
internal/ui/theme, icons   palettes, styles, glyphs (ui-chrome)
internal/ui/components/*   coverart, nowplaying, toast (ui-chrome)
internal/ui/views          all main-area pages (ui-views)
```

## Rules for every agent
- Only edit files in packages you own. Files marked CONTRACT are read-only;
  exported signatures in STUB files must keep their names and types (you
  may add exported things).
- Do NOT edit go.mod/go.sum. Every dependency you may need is already
  required: bubbletea v1.3.10, bubbles v0.21.0, lipgloss v1.1.0, huh v0.7.0,
  coder/websocket v1.8.14, BurntSushi/toml, sahilm/fuzzy, golang.org/x/image
  v0.24.0, pkg/browser. Standard library otherwise. If you truly need
  something else, say so in your final report instead.
- Build and test only your packages (`go build ./internal/<pkg>/...`,
  `go test ./internal/<pkg>/...`, `go vet`), since other agents are editing
  other packages concurrently. `GOTOOLCHAIN=local` — Go 1.24.
- Cross-platform: no cgo, no OS-specific code without build tags; use
  filepath, os.UserConfigDir, etc. Verify with
  `GOOS=windows go build ./internal/<pkg>/...` and `GOOS=linux`.
- Do not run git commands; the integrator commits.
- gofmt everything.
