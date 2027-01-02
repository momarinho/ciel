# Ciel

[![CI](https://github.com/momarinho/ciel/actions/workflows/ci.yml/badge.svg)](https://github.com/momarinho/ciel/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Python](https://img.shields.io/badge/Python-3.12+-3776AB?logo=python&logoColor=white)](sidecar/pyproject.toml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A **zero-CGo 60 FPS terminal audio DSP engine** and **local-first Applied AI workstation** written in Go with an optional process-isolated Python sidecar. Unifies local libraries, YouTube playlists/tech talks, RSS podcasts, online radio, and Navidrome/Subsonic servers behind real-time FFT visualizers, hybrid search (`FTS5` BM25 + `sqlite-vec` → RRF), a retrieval-grounded AI Copilot with deterministic SQLite guardrails, and live observability.

![Ciel terminal audio player demo](docs/demo.gif)

<sub>Recorded with <a href="docs/demo.tape">vhs</a> using synthetic audio &amp; an isolated config. Static preview: <a href="docs/screenshot.png">screenshot.png</a>.</sub>

## Feature & Applied AI Showcase

Beyond playback and 60 FPS visualizers, Ciel pairs an offline multi-turn doc assistant with an optional process-isolated FastAPI sidecar so indexing, transcription, and grounded LLM actions never stall the audio core:

| **Cockpit Layout (`o`) — Index Coverage & Sparkline** | **Ask Ciel (`Ctrl+F`) — Local Multi-Turn RAG** |
| :---: | :---: |
| ![Cockpit layout](docs/cockpit.png) | ![Ask Ciel local RAG chat](docs/ask-ciel.png) |

| **AI Copilot (`a`) — Lyrics Analysis & `[MM:SS]` Citations** | **Visualizer Studio (`W`) — Layers & Live Preview** |
| :---: | :---: |
| ![AI Copilot with grounded citations](docs/copilot-telemetry.png) | ![Visualizer Studio](docs/studio.png) |

| **Interactive Setup (`ciel setup`)** | **Mini Player (`Z`) — Hyprland `640×270` Float** |
| :---: | :---: |
| ![Interactive setup wizard](docs/setup.png) | ![Mini player](docs/mini.png) |

| **10-Band Equalizer (`e` + `p` Presets)** | **Synced Karaoke Lyrics (`l`)** |
| :---: | :---: |
| ![10-band equalizer](docs/eq.png) | ![Synced karaoke lyrics](docs/lyrics.png) |

<sub>Captured against an isolated config and library using CC BY 2.5 audio (<i>"Persephone"</i> — Snowflake).</sub>

## Engineering Highlights

- **Zero-CGo Audio Pipeline (`internal/audio/`):** Thread-safe ring buffer (`~82 ns/op`, `0 allocs`), 60 FPS stereo radix-2 FFT (`~53–55 µs/op`, `0.32%` of frame budget), 10-band biquad EQ (`~100 µs/op`, `0 allocs`, `~231×` real-time), ReplayGain (`track`/`album`) with RMS AGC fallback (`rms` mode), gapless pre-buffering, and equal-power crossfade.
- **Modular TUI (`internal/tui/`):** Built with Bubble Tea & Lipgloss; borderless, responsive 2-column wide layout (aligned queue + live `Settings`/`EQ`/`Up Next` or `INDEX`/`TELEMETRY` sidebar) with full-width `━●─` scrub bar, smooth title marquee, and every production Go file across `cmd/` and `internal/` under **650 lines**.
- **Graceful Offline Degradation:** Full playback, visualizers, radio, EQ, playlists, MPRIS, and IPC keep running at 60 FPS even when the Python AI sidecar or Ollama is offline.
- **Credential Hygiene & Stream Recovery:** Subsonic tokens are resolved only in memory at playback time (SQLite and `.m3u` exports store canonical `subsonic://` URIs); YouTube stream URLs use TTL caching with automatic stall recovery and retry.
- **Quality & Release:** Go race detector (90 tests), `go vet`, `gofmt`, `pytest` + `ruff` (18 unit tests & Applied AI evals), DSP micro-benchmarks, comment-preserving TOML writer, and cross-compiled `linux/amd64` + `linux/arm64` releases.

## Architecture

> **Deep dive on design trade-offs:** see [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (zero-CGo vs native bindings, sidecar isolation, RRF `k=60`, SQLite-grounded guardrails, and credential hygiene).

```mermaid
flowchart TB
  subgraph Go["Go Core (Zero-CGo)"]
    TUI["Bubble Tea TUI (60 FPS)<br/>7 audio-reactive visualizers"]
    Audio["Audio Pipeline<br/>ffmpeg / yt-dlp / parec → FFT → EQ → Normalize → oto/v3"]
    Providers["Providers & Control<br/>Local · YouTube · RSS · Radio · Subsonic · MPRIS · IPC · Plugins"]
    TUI <--> Audio
    TUI <--> Providers
  end

  subgraph Py["Optional Python AI Sidecar (FastAPI + uv)"]
    Ingest["Ingestion Worker<br/>LRCLIB · VTT · faster-whisper (int8)"]
    Search["Hybrid Search<br/>FTS5 (BM25) + sqlite-vec → RRF (k=60)"]
    Copilot["Grounded AI Copilot<br/>Pydantic-validated JSON actions · 1-shot repair · Guardrails"]
  end

  DB[("SQLite WAL<br/>~/.local/share/ciel/library.db")]

  Go -- "HTTP + SSE (127.0.0.1:8421)" --> Py
  Go <--> DB
  Py <--> DB
```

## Key Features

- **Standalone Resilience:** The Go player stays at 60 FPS and 100% functional even if the Python sidecar or Ollama is offline.
- **7 Built-in Visualizers + Embedded Visualizer Studio v1 (`w` picker, `W` Studio, `v` cycle, `V` fullscreen, `i` HUD toggle, `c` live config):** **`Arc-en-Ciel`** (3D wireframe city flyover in Braille with `glass`/`wireframe`/`neon` towers and `canyon`/`cruise`/`orbit` cameras), **`Bebop`** (smooth Braille waves modulated by live FFT), **`Cava`** (full stereo 8-level Unicode `▁..█`, `led`, `block`, `dot`, Monstercat smoothing, theme/custom gradients), `Hyperspace`, **`Driver's High`** (retro circular sun, occluding mountains/EQ skyline, and perspective highway), `Podcast Scope`, and **`Rooftop`** (high-contrast monochrome rooftop scene with audio-reactive sky clouds, animated smoke, and optional local `image_path` — supporting `auto` and `braille`). Open **Visualizer Studio (`W`)** to build 2-layer hot-reloadable `*.toml` presets in `~/.config/ciel/visualizers/` with `overlay` (`over`/`add`/`xor` blend), `split-v`/`split-h` layouts, sandboxed AST shaders (8 built-in presets), MilkDrop-style decaying RGB trails, idle demo preview, `r` randomize, and `cielvis1:...` share codes (`c`/`i`). Delete custom presets right inside `w` with `d`.
- **Interactive Setup (`ciel setup`) & Categorized Settings (`,`):** Run `ciel setup` for a 2-column onboarding wizard covering theme, music folders, and tool detection (`ffmpeg`, `ffprobe`, `yt-dlp`, `parec`, `ollama`, `uv`). Inside the TUI, `,` opens 4 categorized tabs (`Player`, `Audio`, `Sources`, `AI`) with snapshot and revert on `Esc`.
- **Mini Player (`Z` / `--mini`) & Hyprland Auto-Resize:** Compact controller with live visualizer (`cava`/`bebop`/`scope`), synced `♪` lyric line, clickable seek bar, clickable control pills (`VOL`/`EQ`/`SPD`/`SHF`/`RPT`), and `Up Next`. On Hyprland 0.57+, `Z` (or `--mini`) automatically shrinks the window to a centered floating `640×270` panel and restores the previous floating/tiled geometry on exit (`[player] mini_resize_window = true`).
- **10-Band Real-Time Equalizer (`e`), Normalization & Crossfade:** Pure-Go biquad EQ bank with **15 presets** (including `power-metal`, `metal`, `rock`, `jazz`, `classical`, `hip-hop`, `acoustic`, `podcast`, `v-shape`, `lofi-warm`, `bass-boost`) and an auto-hiding selectable preset list (`p`), optional ReplayGain normalization (`track`/`album`) with RMS AGC fallback (`rms` mode), gapless pre-buffering, and optional 0–5s equal-power crossfade.
- **Radio Browser, Playlists & Favorites (`g`, `p`, `f`, `Tab`):** Open **Radio Browser API** categories, direct HTTP and `.m3u`/`.m3u8`/`.pls` import (URL or local file; export writes `.m3u`), optional self-hosted `[radio].custom_servers`, persistent SQLite playlists (`p` — create, rename, save queue, bulk-add, reorder, import, `.m3u` export, delete with confirmation; imported YouTube playlists are saved automatically as separate playlists), Favorites (`f`), and `Recent` history tabs.
- **Built-in + External Themes (`t`, `T`):** 32 built-in themes starting with `default` (ANSI terminal colors) plus any `*.toml` placed in `~/.config/ciel/themes/`.
- **Auto System-Audio Monitor (`auto_monitor = true`):** Opens right into live PC audio (`● PC AUDIO`) so the visualizer reacts to system output when idle or paused, switching seamlessly to track audio on play.
- **Dynamic Controls, Mouse & MPRIS:** Context-aware playback footer, full shortcuts help (`?`/`F1`), live queue filter (`/`), visible Fisher-Yates shuffle (`s`/`z`), Mute (`m`), Sleep Timer (`S`), click-to-seek/scroll mouse support, persisted player state, and MPRIS playback controls (`Play`, `Pause`, `PlayPause`, `Seek`, `Position`, `Volume`, `Shuffle`, `LoopStatus`).
- **Source Tabs & Playlists (`Tab`, `p`, `f`):** `All`, `Local`, and `Music` always visible, while optional tabs (`YouTube`, `Podcasts`, `Radio`, `Favorites`, `Recent`) appear automatically once populated (configurable via `default_tab`). Inside `[YouTube]`, imported playlists are browsed separately (`Enter` to open, `Esc` to return, `/` to filter) alongside ungrouped tracks and `All YouTube`.
- **Compact & Cockpit Layouts (`o`):** Switch between a minimal queue view and a `btop`-inspired Cockpit with live `INDEX / INGEST` coverage bars and `TELEMETRY` Braille latency sparklines.
- **Ask Ciel (`Ctrl+F`):** Clean multi-turn local RAG chat over Ciel's built-in docs and live session state (theme, visualizer, EQ, volume, playing track, indexed count, sidecar status) with **zero LLM or API calls**. Supports Portuguese & English via bilingual synonym expansion and IDF-weighted sentence extraction (`Ctrl+S` toggles source passages, `↑`/`↓`/`PgUp`/`PgDn` scrolls, `Ctrl+L` clears history).
- **Pure-Go Auto-Synced Karaoke Lyrics & Captions (`l`):** Automatically fetches timestamped lyrics from **LRCLIB** (music) or **YouTube VTT captions** via `yt-dlp` and caches them in SQLite (`lyrics_cache`), automatically indexing lyric chunks into `chunks`/`chunks_fts` so the AI Copilot (`a`) can analyze your music immediately without manual ingestion. Highlights the active line centered in `l` (`Enter` seeks to that line, `r` refreshes, `Tab` toggles indexed chunks), and shows the current lyric line live in the fullscreen HUD (`V`) and mini player (`Z`).
- **Grounded AI Copilot (`a`) & Telemetry (`d`):** Executes `queue_tracks`, `seek_to`, and `summarize_segment` (with jumpable `[MM:SS]` citations) through deterministic Python guardrails grounded in the SQLite catalog, with live observability in `d` and Cockpit.
- **Self-Hosted Server Sync (`--subsonic-sync`, `y`, or `[sync] on_start`):** Idempotently mirrors Navidrome/Subsonic playlists into SQLite, reports per-playlist errors, and resolves authenticated stream URLs at playback time without persisting tokens.
- **Settings, Sync & Plugin Events (`,`, `y`):** In-TUI settings for providers, scrobble, normalization, crossfade, plugins, and sync-on-start; plugins receive `on_track_change`, `on_play`, `on_pause`, and `on_stop`.

## Requirements

- **Go:** 1.27.5+ (zero-CGo; uses `modernc.org/sqlite`)
- **Python:** 3.12+ / 3.13 with [`uv`](https://docs.astral.sh/uv/)
- **Media tools:** `ffmpeg`, `ffprobe`, `yt-dlp`
- **Optional:**
  - `parec` (PipeWire / PulseAudio) for `--monitor` / `M` system-audio visualizer mode
  - [Ollama](https://ollama.com/) (`qwen2.5:3b` + `nomic-embed-text`) for local embeddings & local Copilot
  - `CIEL_CLOUD_API_KEY` env var for OpenAI-compatible cloud escalation
  - `notify-send` for the example desktop-notification plugin

### Platform Compatibility Checklist (Roadmap)

Ciel targets **Linux** today. The core engine (audio via `oto/v3`, SQLite via `modernc.org/sqlite`, Bubble Tea TUI, FFT, EQ, lyrics, Studio/shaders, `ffmpeg`/`yt-dlp`, and the Python sidecar) is already pure Go / cross-platform. Remaining OS-specific work before macOS and Windows support:

**macOS (closest — builds mostly with stubs):**
- [ ] Gate `godbus`/MPRIS (`internal/mpris/`) behind Linux build tags with a no-op stub (optional future native `MPNowPlayingInfoCenter`)
- [ ] Add `pbcopy` fallback for Studio share codes (`internal/tui/app_vis_studio.go`)
- [ ] Replace `parec` system-audio monitor (`internal/audio/monitor.go`) with CoreAudio loopback / BlackHole guidance
- [ ] Add optional `launchd` plist template alongside `packaging/ciel-daemon.service`

**Windows:**
- [ ] Abstract single-window lock (`syscall.Flock` in `internal/daemon/lock.go`) with `LockFileEx` or socket check
- [ ] Abstract daemon detach & process-group kill (`Setsid`/`Setpgid`/`Kill(-pid)` in `internal/daemon/daemon.go`, `internal/audio/decoder.go`, `internal/audio/monitor.go`, `internal/sidecar/supervisor.go`)
- [ ] Gate `syscall.SIGTERM` (`cmd/ciel/main.go`) behind Unix build tags
- [ ] Verify `AF_UNIX` IPC or add named-pipe / loopback TCP fallback (`internal/ipc/ipc.go`)
- [ ] Gate `godbus`/MPRIS with a no-op stub (optional future native SMTC)
- [ ] Add WASAPI loopback backend for system-audio monitor mode
- [ ] Add `clip` fallback for Studio share codes
- [ ] Add optional Startup / Task Scheduler guide for `ciel daemon`

## Quickstart

```bash
cd sidecar && uv sync && cd ..
make test-all
make build
./bin/ciel setup      # interactive onboarding wizard (theme, dirs, tool checks)
./bin/ciel --scan
```

Enable local AI models with Ollama (optional):

```bash
ollama pull qwen2.5:3b
ollama pull nomic-embed-text
```

Second-screen system audio visualizer (`cava` mode):

```bash
./bin/ciel --monitor --fullscreen --vis hyperspace
```

### Arch Linux Package (`ciel-player-git`)

```bash
cd packaging
makepkg -si
```

Builds `ciel-player-git` (named to avoid colliding with the unrelated `ciel-rs` AUR package) with `provides=('ciel')` and `conflicts=('ciel')`. Installs `/usr/bin/ciel`, the sidecar sources under `/usr/share/ciel/sidecar`, `ciel.desktop`, and the scalable pixel-art icon (`ciel.svg`), declaring `python`/`uv` as runtime dependencies. The first sidecar start provisions its isolated environment under the user cache and needs network access once to fetch Python packages. Run `makepkg -si` again inside `packaging/` to update.

### Release Builds

```bash
make release VERSION=0.2.0
./bin/ciel --version
```

`make release` cross-builds `linux/amd64` and `linux/arm64` binaries with version, commit, and build-date metadata. The `Release` GitHub workflow packages archives and `SHA256SUMS` for tags or manual dispatches; the ordinary CI workflow validates tests, `go vet`, formatting, coverage, and the release cross-build.

## CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--scan` | `false` | Scan configured `music_dirs` on startup |
| `--subsonic-sync` | `false` | Sync playlists from configured Navidrome / Subsonic server on startup |
| `--add <url>` | `""` | Import a YouTube playlist/video, RSS podcast, `.m3u`/`.m3u8`/`.pls` file/URL, or direct audio stream URL on startup |
| `--monitor` | `false` | Start in PipeWire/PulseAudio system audio monitor mode |
| `--fullscreen` | `false` | Start in unobstructed fullscreen visualizer mode |
| `--mini` | `false` | Compact mini-player client (`Z` toggles from main TUI; auto-spawns `ciel daemon` if needed) |
| `--standalone` | `false` | Run without attaching to or spawning `ciel daemon` |
| `--vis <mode>` | `""` (uses `config.toml`) | Initial visualizer (`arc-en-ciel`, `bebop`, `cava`, `hyperspace`, `drivers-high`, `scope`, `rooftop`; `rooftop` supports `auto` — native 1:1 Kitty Graphics on Ghostty/Kitty/WezTerm with `braille` fallback — or `braille` in `c`, plus optional local `image_path`) |
| `--theme <name>` | `""` | Override theme from `config.toml` |
| `--version` | `false` | Print version, commit and build date |

## Keybindings

### Main TUI & Fullscreen

| Key | Action |
| :--- | :--- |
| `Enter` / `Space` | Play selected track / Pause-Resume |
| `n` / `>` and `N` / `<` | Next / Previous track |
| `←` / `→` | Seek -10s / +10s |
| `[` / `]` | Playback speed -0.25x / +0.25x (`0.5x`–`2.0x`) |
| `-` / `+` / `m` | Volume -5% / +5% / Toggle mute |
| `e` / `S` | 10-band Equalizer (`p` presets) / Sleep timer (`15m`–`60m` / `off`) |
| `s` (or `z`) / `r` | Toggle visible Fisher-Yates shuffle / Cycle repeat (`off` → `all` → `one`) |
| `A` / `f` / `x` | Queue Play-Next / Toggle Favorite (`♥`) / Remove track |
| `p` / `/` / `?` | Saved Playlists (rename, save queue, reorder, import/export) / Live queue filter / Shortcuts help |
| `v` / `w` / `W` / `V` / `c` | Cycle visualizer / Live-preview picker (`d` deletes custom) / Visualizer Studio / Fullscreen / Live config |
| `Z` | Toggle Mini Player (auto-resizes window to `640×270` float on Hyprland) |
| `g` / `Tab` | Open Radio Browser (`/` filter, `Enter` load/play) / Cycle source tabs (`All` · `Local` · `YouTube` · `Podcasts` · `Radio` · `Favorites` · `Recent` · `Music`) |
| `,` / `y` | Settings overlay / Sync all configured self-hosted servers |
| `K` / `J` / `H` / `G` | Move track up / down / to #1 (top) / to end inside a saved playlist (`Esc` returns to library) |
| `M` | Toggle PipeWire/PulseAudio system monitor |
| `o` | Toggle Compact / Cockpit layout |
| `t` / `T` | Live-preview Theme Picker / Cycle theme |
| `R` / `u` | Scan local `music_dirs` / Import YouTube, RSS, `.m3u`/`.pls`, or stream URL |
| `i` | Enqueue selected track for transcript/lyric indexing (live SSE progress) |
| `Ctrl+F` | Ask Ciel — local multi-turn RAG chat over docs & session (no LLM/API) |
| `l` | Live Synced Lyrics / Transcript follower |
| `a` / `d` | AI Copilot / Telemetry & Guardrails |
| `q` / `Ctrl+C` | Quit |

### Headless Daemon & Remote Clients (`ciel daemon` / `ciel ctl`)

Run Ciel headless in the background so playback, EQ, queue, MPRIS, and visualizers stay live across terminal closes and desktop shells:

```bash
ciel daemon                # run headless audio daemon (foreground)
ciel daemon status         # check whether $XDG_RUNTIME_DIR/ciel.sock is active
ciel daemon stop           # gracefully persist state and stop the daemon
ciel --mini                # attach compact mini-player (auto-spawns daemon if stopped)
```

In attached client mode, `q`/`Esc` **detaches** leaving playback running, while `Shift+Q` stops the daemon. An optional user unit ships at `packaging/ciel-daemon.service`.

Control any running Ciel instance or daemon over Unix socket IPC (`$XDG_RUNTIME_DIR/ciel.sock`, mode `0600`):

```bash
ciel ctl status
ciel ctl playpause
ciel ctl next
ciel ctl prev
ciel ctl mute
ciel ctl shuffle
ciel ctl repeat
ciel ctl fav
ciel ctl seek 90
ciel ctl vol 70
ciel ctl speed 1.25
ciel ctl eq lofi-warm      # or: on | off | toggle
ciel ctl vis scope         # mini-friendly cycle: cava | bebop | scope | next
ciel ctl jump 0            # jump by Up Next index or media ID
ciel ctl shutdown          # cleanly stop daemon
```

IPC v3 also supports opt-in real-time `include_fft` (`fft_bands`), `include_wave` (`wave_samples`), `bass`/`mid`/`high`/`rms`/`vis_phase`, and persistent NDJSON push streaming via `{"cmd":"subscribe"}` (all strictly gated on active subscribers for zero idle overhead).

### Overlays

- **Ask Ciel (`Ctrl+F`):** Opens clean with zero wall of docs. Ask in PT or EN about shortcuts, EQ, Studio, daemon, config, or your active session, `Enter` to send, `Ctrl+S` to toggle source passages, `↑`/`↓`/`PgUp`/`PgDn` to scroll, `Ctrl+L` to clear, `Esc` to close.
- **Lyrics / Transcript (`l`):** `↑`/`↓` or `j`/`k` for manual scroll, `f` or `g` to resume `[FOLLOW]`, `l`/`Esc` to close.
- **AI Copilot (`a`):** Type prompt, `Enter` to run, `↑`/`↓` to select citation, `Enter` on a citation to jump & seek, `Esc` to close.
- **Telemetry (`d`):** `r` to refresh, `↑`/`↓` to scroll, `d`/`Esc` to close.
- **Theme Picker (`t`):** `↑`/`↓` for live preview, `/` to filter, `Enter` to save to `config.toml`, `Esc` to revert.
- **Visualizer Config (`c`):** `↑`/`↓` select field, `←`/`→` (or `h`/`l`/`Space`) live-adjust style/orientation/width/spacing/Monstercat/gravity/sensitivity, `Enter` save, `Esc` revert.
- **Radio Browser (`g`):** `↑`/`↓` navigate categories/stations/tracks, `/` search (categories) or live filter (stations/tracks), `Enter` load playlist or play live stream, `o` peek playlist tracks, `s` save to library (or save a playlist station's tracks to Saved Playlists, accessible with `p`), `Esc` go back/close.
- **Equalizer (`e`):** `←`/`→` select band, `↑`/`↓` adjust `±1 dB`, `p`/`Tab` cycle presets, `Space` toggle on/off, `r` reset flat, `Enter` save to `config.toml`, `Esc` revert.
- **Playlists (`p`):** `Enter` open, `a` add selected/playing track, `A` add the whole active queue, `s` save the active queue as a new playlist, `r` rename, `n` new playlist, `i` import local `.m3u`/`.m3u8`/`.pls`, `w` export active list to `.m3u`, `d`/`x` delete (press `y` to confirm), `Esc` close. Inside a saved playlist, `K`/`J` move up/down, `H` moves to #1 (top), `G` moves to end, `x` removes, and `Esc` returns to the library.
- **Visualizer Studio (`W`):** `Tab`/`1-3` switch `General`/`Layer 1`/`Layer 2`, `↑`/`↓` select field, `←`/`→` adjust, `Enter` edit text/shader, `r` randomize, `c`/`i` copy/import `cielvis1:...` share code, `s` save to `~/.config/ciel/visualizers/`, `Esc` revert cleanly.
- **Settings (`,`):** `Tab`/`1-4` switch `Player`/`Audio`/`Sources`/`AI`, `↑`/`↓` select field, `←`/`→` adjust or toggle, `Enter` edit/commit text fields, `s` save and validate providers, `Esc` revert snapshot. Provider credentials remain environment references and are never stored in plaintext.

## Configuration

Ciel auto-generates `~/.config/ciel/config.toml` on first run:

```toml
[player]
  music_dirs = ["~/Music"]
  shuffle = false
  repeat = "off"
  theme = "ciel-dark"
  fps = 60
  volume = 1.0
  mouse = true
  auto_monitor = true
  mini_resize_window = true
  default_tab = "all" # all | music | local | youtube | podcasts | radio | favorites | recent

[audio]
  crossfade_sec = 0 # 0 = gapless only, 1..5 = equal-power crossfade seconds
  [audio.eq]
    enabled = false
    preset = "flat"
    bands = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
  [audio.normalize]
    enabled = false
    mode = "track"   # track | album | rms
    preamp_db = 0.0
    limiter = true

[visualizer]
  mode = "arc-en-ciel" # arc-en-ciel | bebop | cava | hyperspace | drivers-high | scope | rooftop
  bar_style = "cava"   # cava | led | block | dot
  bars = 0             # 0 = auto fit terminal width
  bar_width = 2
  bar_spacing = 1
  orientation = "bottom" # bottom | top | center | stereo-mirror
  reverse = false
  gradient = []        # empty = interpolate active theme (Low -> Mid -> High -> Peak)
  peak_hold = true
  peak_char = "▔"
  monstercat = true
  gravity = 1.0
  noise_reduction = 0.77
  sensitivity = 1.0

[radio]
  custom_servers = [] # optional: self-hosted servers exposing /stations and /<id>/tracks

[subsonic]
  url = ""                              # optional: Navidrome / Subsonic server URL
  username = ""
  password_env = "CIEL_SUBSONIC_PASSWORD"

[plugins]
  enabled = true                        # loads ~/.config/ciel/plugins/<name>/plugin.toml (JSON-lines hooks)

[sync]
  on_start = false                      # mirror configured Subsonic playlists at startup

[scrobble]
  listenbrainz_enabled = false
  listenbrainz_token_env = "CIEL_LISTENBRAINZ_TOKEN"

[youtube]
  cookies_from = "" # set e.g. "firefox" or "chromium" only if you need private playlists

[sidecar]
  enabled = true
  host = "127.0.0.1"
  port = 8421
  whisper_model = "base"

[llm]
  [llm.local]
    base_url = "http://127.0.0.1:11434/v1"
    api_key = "ollama"
    chat_model = "qwen2.5:3b"
    embed_model = "nomic-embed-text"
    embed_dims = 768

  [llm.cloud]
    enabled = true
    base_url = "https://api.openai.com/v1"
    api_key_env = "CIEL_CLOUD_API_KEY"
    chat_model = "gpt-4o-mini"
```

**Normalization modes:** with `[audio.normalize] enabled = true`, local files use `replaygain_track_gain` or `replaygain_album_gain` read by `ffprobe`. `track` uses the track gain; `album` prefers the album gain and falls back to track gain; `rms` always uses the built-in AGC. When no ReplayGain tag is available, `track` and `album` fall back to the gentle RMS AGC; `preamp_db` and the soft limiter are applied in all modes.

`config.toml` is updated in place: comments, unknown keys, and unknown sections are preserved when Ciel saves settings or player state.

**Environment Variables:** `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `CIEL_CONFIG_PATH`, `CIEL_DB_PATH`, `CIEL_CLOUD_API_KEY`, `CIEL_SUBSONIC_PASSWORD`, `CIEL_LISTENBRAINZ_TOKEN`.

## Plugins

Plugins live in `~/.config/ciel/plugins/<name>/plugin.toml` and run as isolated subprocesses with a two-second timeout. Each event is delivered as one JSON line on stdin with `event`, `title`, `artist`, `album`, `source_type`, `duration_sec`, and `timestamp`.

```toml
name = "desktop-notify"
command = ["sh", "notify.sh"]
events = ["on_track_change", "on_play", "on_pause", "on_stop"]
```

Supported events are `on_track_change`, `on_play` (start and resume), `on_pause`, and `on_stop` (explicit stop, monitor handoff, or shutdown). A working example is provided in [`examples/plugins/notify/`](examples/plugins/notify/): copy that directory to `~/.config/ciel/plugins/notify/` to show desktop notifications when `notify-send` is available.

## Engineering Proof: Benchmarks & Evals

### Zero-CGo Go DSP Micro-Benchmarks

Measured via `go test -bench=. -benchmem -benchtime=1s ./internal/audio/...` on Linux `amd64` (`AMD Ryzen 5 8600G`):

| Benchmark | Latency / Throughput | Memory / Op | 60 FPS Budget (`16.67 ms`) |
| :--- | ---: | ---: | ---: |
| `BenchmarkAnalyzeStereoFFT` (48 bars, Monstercat) | `~54 µs/op` | `8,448 B` / `9 allocs` | **0.32%** |
| `BenchmarkBiquadEQ10Band` (4 KB stereo s16le PCM) | `~100 µs/op` (`~40.9 MB/s`) | **`0 B` / `0 allocs`** | **0.60%** (~231× real-time) |
| `BenchmarkRingBufferWriteRead` (4 KB cycle) | `~82 ns/op` (`~50 GB/s`) | **`0 B` / `0 allocs`** | < 0.01% |
| `BenchmarkSampleTapWriteAndSnapshot` | `1.41 µs/op` (`1.46 GB/s`) | **`0 B` / `0 allocs`** | < 0.01% |

### Automated Applied AI Evals & Test Matrix

- **Go Core:** **90 tests** passing with `-race` (`go test -race ./...`), `go vet`, and `gofmt`.
- **Python Sidecar:** **18 tests & evals** passing with `ruff` + `pytest` (`cd sidecar && uv run pytest -v -s evals/`):

| Eval Suite | Metric | Result |
| :--- | :--- | :--- |
| **Retrieval (BM25 FTS5)** | Recall@5 / MRR | `0.833` / `0.792` |
| **Retrieval (Vector `sqlite-vec`)** | Recall@5 / MRR | `1.000` / `1.000` |
| **Retrieval (Hybrid RRF, k=60)** | Recall@5 / MRR / Top-1 TS | `1.000` / `0.958` / `0.917` |
| **Deterministic Guardrails** | Adversarial Rejection / Valid Accept | `12/12 (100%)` / `3/3 (100%)` |
| **Agent Action Schema & Repair** | Schema Valid / DB-Grounded / Tier Match | `10/10` / `10/10` / `10/10` |

## Development & Troubleshooting

- **Targets:** `make build`, `make run`, `make test` (`go test -v -race ./...`), `make test-py`, `make lint-py`, `make test-all`.
- **YouTube private playlists:** Set `cookies_from = "firefox"` (or `"chromium"`) in `config.toml`; public videos/playlists work with `cookies_from = ""` and automatically fall back if cookie extraction fails.
- **Ollama offline:** Search gracefully degrades to FTS5 BM25, and Copilot falls back to deterministic retrieval matches (or cloud escalation if `CIEL_CLOUD_API_KEY` is set).

## Content & Third-Party Notice

- **Inspiration:** Ciel is an independent implementation written from scratch, inspired by [cliamp](https://github.com/bjarneo/cliamp) for its terminal player UX and customization spirit.
- Ciel **does not bundle, host, or redistribute** audio files, playlists, lyrics, or transcripts.
- Default open integrations: **Radio Browser API** (community directory of public internet radio streams) and **LRCLIB** (community synced lyrics API for local display).
- All YouTube (`yt-dlp`), RSS, `.m3u`/`.m3u8`/`.pls`, direct stream URLs, local files, and optional `[radio].custom_servers` entries are supplied solely by the user, who is responsible for respecting applicable copyrights and platform terms of service.

## License

Licensed under the [MIT License](LICENSE).
