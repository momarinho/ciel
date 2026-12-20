# Ciel

A local-first terminal audio player and Applied AI knowledge workstation unifying local music, YouTube playlists/tech talks, and RSS podcasts in a single 60 FPS TUI.

## Architecture

```text
+-------------------------------------------------------------------+
|  Go TUI & Audio Engine (Zero-CGo)                                 |
|  bubbletea · lipgloss · oto/v3 · modernc.org/sqlite · godbus/dbus |
|  - 60 FPS radix-2 FFT + 5 Unicode Braille/half-block visualizers  |
|  - ffmpeg PCM decoder (local/RSS) & yt-dlp -o - | ffmpeg (YouTube)|
|  - parec @DEFAULT_MONITOR@ cava-style system audio monitor        |
|  - Local scanner (ffprobe), YouTube (yt-dlp), RSS 2.0, MPRIS      |
+---------------------------------+---------------------------------+
                                  | HTTP + SSE (127.0.0.1:8421)
                                  v
+-------------------------------------------------------------------+
|  Python AI Sidecar (FastAPI + uv)                                 |
|  - Background Ingestion: LRCLIB synced .lrc, yt-dlp VTT,          |
|    faster-whisper (CPU int8) fallback -> timestamped chunks       |
|  - Hybrid RAG: SQLite FTS5 (BM25) + sqlite-vec -> RRF (k=60)      |
|  - Agentic Copilot: Pydantic tools -> Local LLM -> 1-shot Repair  |
|    -> Cloud Escalation -> Deterministic DB Guardrails & Telemetry |
+---------------------------------+---------------------------------+
                                  |
                                  v
                    SQLite WAL (~/.local/share/ciel/library.db)
```

## Key Features

- **Standalone Resilience:** The Go player stays at 60 FPS and 100% functional even if the Python sidecar or Ollama is offline.
- **6 Signature Visualizers (`v` cycle, `V` fullscreen, `c` live config):** `Arc-en-Ciel`, `Bebop`, **`Cava`** (stereo 8-level Unicode `▁..█`, `led`, `block`, `dot`, Monstercat smoothing, theme/custom gradients), `Hyperspace`, `Driver's High`, and `Podcast Scope`, plus `ciel --monitor --fullscreen --vis cava` for second-screen ricing.
- **Radio Browser & Playlist Separation (`g`, `Tab`):** Browse live internet radio categories via the open **Radio Browser API** (with `/` live filtering), import direct HTTP/`.m3u`/`.m3u8`/`.pls` streams via `u` or `--add`, configure optional self-hosted playlist servers via `[radio].custom_servers`, and switch cleanly between `All`, `Local`, `YouTube`, `Podcasts`, and `Radio` with `Tab` / `Shift+Tab`.
- **23 Built-in Themes (`t` live-preview picker, `T` cycle):** Starts with `default` (ANSI terminal colors) plus `btop-emerald`, `ciel-dark`, `bebop-noir`, `tokyo-night`, `catppuccin`, `gruvbox`, `nord`, `dracula`, `rose-pine`, `kanagawa`, and more.
- **Compact & Cockpit Layouts (`p`):** Switch between a minimal queue view and a `btop`-inspired Cockpit with live `RAG / INGEST` coverage bars and `TELEMETRY` Braille latency sparklines.
- **Hybrid RAG Search (`/`):** Fuses SQLite FTS5 BM25 and `sqlite-vec` cosine similarity via Reciprocal Rank Fusion (`k=60`); `Enter` plays and seeks directly to `start_sec`.
- **Live Synced Lyrics & Transcripts (`l`):** Auto-follows playback position across timestamped chunks.
- **Grounded AI Copilot (`a`) & Telemetry (`d`):** Executes `queue_tracks`, `seek_to`, and `summarize_segment` (with jumpable `[MM:SS]` citations) through deterministic SQLite guardrails, with live observability in `d` and Cockpit.

## Requirements

- **Go:** 1.24+ (zero-CGo; uses `modernc.org/sqlite`)
- **Python:** 3.12+ / 3.13 with [`uv`](https://docs.astral.sh/uv/)
- **Media tools:** `ffmpeg`, `ffprobe`, `yt-dlp`
- **Optional:**
  - `parec` (PipeWire / PulseAudio) for `--monitor` / `m` system-audio visualizer mode
  - [Ollama](https://ollama.com/) (`qwen2.5:3b` + `nomic-embed-text`) for local embeddings & local Copilot
  - `CIEL_CLOUD_API_KEY` env var for OpenAI-compatible cloud escalation

## Quickstart

```bash
cd sidecar && uv sync && cd ..
make test-all
make build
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

## CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--scan` | `false` | Scan configured `music_dirs` on startup |
| `--add <url>` | `""` | Import a YouTube playlist/video, RSS podcast, `.m3u`/`.m3u8`/`.pls` playlist, or direct audio stream URL on startup |
| `--monitor` | `false` | Start in PipeWire/PulseAudio system audio monitor mode |
| `--fullscreen` | `false` | Start in unobstructed fullscreen visualizer mode |
| `--vis <mode>` | `""` (uses `config.toml`) | Initial visualizer (`arc-en-ciel`, `bebop`, `cava`, `hyperspace`, `drivers-high`, `scope`) |
| `--theme <name>` | `""` | Override theme from `config.toml` |

## Keybindings

### Main TUI & Fullscreen

| Key | Action |
| :--- | :--- |
| `Enter` / `Space` | Play selected track / Pause-Resume |
| `n` / `N` | Next / Previous track |
| `←` / `→` | Seek -10s / +10s |
| `[` / `]` | Playback speed -0.25x / +0.25x (`0.5x`–`2.0x`) |
| `-` / `+` | Volume -5% / +5% |
| `z` / `r` | Toggle shuffle / Cycle repeat (`off` → `all` → `one`) |
| `A` | Add selected track to Play-Next queue |
| `v` / `V` / `c` | Cycle visualizer / Toggle fullscreen visualizer / Live `[visualizer]` config |
| `g` / `Tab` | Open Radio Browser (`/` filter, `Enter` load/play) / Cycle source tabs (`All` · `Local` · `YouTube` · `Podcasts` · `Radio`) |
| `m` | Toggle PipeWire/PulseAudio system monitor |
| `p` | Toggle Compact / Cockpit layout |
| `t` / `T` | Live-preview Theme Picker / Cycle theme |
| `R` / `u` | Scan local `music_dirs` / Import YouTube or RSS URL |
| `i` | Enqueue selected track for RAG ingestion (live SSE progress) |
| `/` | Hybrid RAG Search |
| `l` | Live Synced Lyrics / Transcript follower |
| `a` / `d` | AI Copilot / Telemetry & Guardrails |
| `q` / `Ctrl+C` | Quit |

### Overlays

- **Hybrid Search (`/`):** Type query, `Enter` to search, `Tab` to cycle `ALL`/`MUSIC`/`SPOKEN`, `↑`/`↓` to select hit, `Enter` to play & seek to `start_sec`, `Esc` to close.
- **Lyrics / Transcript (`l`):** `↑`/`↓` or `j`/`k` for manual scroll, `f` or `g` to resume `[FOLLOW]`, `l`/`Esc` to close.
- **AI Copilot (`a`):** Type prompt, `Enter` to run, `↑`/`↓` to select citation, `Enter` on a citation to jump & seek, `Esc` to close.
- **Telemetry (`d`):** `r` to refresh, `↑`/`↓` to scroll, `d`/`Esc` to close.
- **Theme Picker (`t`):** `↑`/`↓` for live preview, `/` to filter, `Enter` to save to `config.toml`, `Esc` to revert.
- **Visualizer Config (`c`):** `↑`/`↓` select field, `←`/`→` (or `h`/`l`/`Space`) live-adjust style/orientation/width/spacing/Monstercat/gravity/sensitivity, `Enter` save, `Esc` revert.
- **Radio Browser (`g`):** `↑`/`↓` navigate categories/stations/tracks, `/` search (categories) or live filter (stations/tracks), `Enter` load playlist or play live stream, `o` peek playlist tracks, `s` save to library, `Esc` go back/close.

## Configuration

Ciel auto-generates `~/.config/ciel/config.toml` on first run:

```toml
[player]
  music_dirs = ["~/Music"]
  shuffle = false
  repeat = "off"
  theme = "ciel-dark"
  fps = 60

[visualizer]
  mode = "arc-en-ciel" # arc-en-ciel | bebop | cava | hyperspace | drivers-high | scope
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

**Environment Variables:** `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `CIEL_CONFIG_PATH`, `CIEL_DB_PATH`, `CIEL_CLOUD_API_KEY`.

## Automated Evals

Measured deterministically on the fixture corpus (`sidecar/evals/`):

| Eval Suite | Metric | Result |
| :--- | :--- | :--- |
| **Retrieval (BM25 FTS5)** | Recall@5 / MRR | `0.833` / `0.792` |
| **Retrieval (Vector `sqlite-vec`)** | Recall@5 / MRR | `1.000` / `1.000` |
| **Retrieval (Hybrid RRF, k=60)** | Recall@5 / MRR / Top-1 TS | `1.000` / `0.958` / `0.917` |
| **Deterministic Guardrails** | Adversarial Rejection / Valid Accept | `12/12 (100%)` / `3/3 (100%)` |
| **Agent Tool-Calling & Repair** | Schema Valid / DB-Grounded / Tier Match | `10/10` / `10/10` / `10/10` |

Reproduce evals with printed metrics:

```bash
cd sidecar && uv run pytest -v -s evals/
```

## Development & Troubleshooting

- **Targets:** `make build`, `make run`, `make test` (`go test -v -race ./...`), `make test-py`, `make lint-py`, `make test-all`.
- **YouTube private playlists:** Set `cookies_from = "firefox"` (or `"chromium"`) in `config.toml`; public videos/playlists work with `cookies_from = ""` and automatically fall back if cookie extraction fails.
- **Ollama offline:** Search gracefully degrades to FTS5 BM25, and Copilot falls back to deterministic RAG matches (or cloud escalation if `CIEL_CLOUD_API_KEY` is set).

## Content & Third-Party Notice

- Ciel **does not bundle, host, or redistribute** audio files, playlists, lyrics, or transcripts.
- Default open integrations: **Radio Browser API** (community directory of public internet radio streams) and **LRCLIB** (community synced lyrics API for local display).
- All YouTube (`yt-dlp`), RSS, `.m3u`/`.m3u8`/`.pls`, direct stream URLs, local files, and optional `[radio].custom_servers` entries are supplied solely by the user, who is responsible for respecting applicable copyrights and platform terms of service.

## License

Licensed under the [MIT License](LICENSE).
