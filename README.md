# Ciel

A local-first terminal audio player and Applied AI knowledge workstation unifying local music, YouTube playlists/tech talks, and RSS podcasts in a single 60 FPS TUI.

## Architecture

```text
+-------------------------------------------------------------------+
|  Go TUI & Audio Engine (Zero-CGo)                                 |
|  bubbletea · lipgloss · oto/v3 · modernc.org/sqlite · godbus/dbus |
|  - 60 FPS radix-2 FFT + 5 Unicode Braille/half-block visualizers  |
|  - ffmpeg PCM decoder (atempo speed, -ss seek, Setpgid cleanup)   |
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

- **Standalone Resilience:** The Go player runs at 60 FPS even if the Python sidecar or Ollama is offline.
- **5 Signature Visualizers (`v` cycle, `V` fullscreen):** `Arc-en-Ciel`, `Bebop`, `Hyperspace`, `Driver's High`, `Podcast Scope`, plus `ciel --monitor --fullscreen --vis hyperspace` for second-screen ricing.
- **Hybrid RAG Search (`/`):** Fuses SQLite FTS5 BM25 and `sqlite-vec` cosine similarity via Reciprocal Rank Fusion (`k=60`); `Enter` plays and seeks directly to `start_sec`.
- **Live Synced Lyrics & Transcripts (`l`):** Auto-follows playback position across timestamped chunks.
- **Grounded AI Copilot (`a`) & Telemetry (`d`):** Executes `queue_tracks`, `seek_to`, and `summarize_segment` (with clickable `[MM:SS]` citations) through deterministic SQLite guardrails, with live Braille latency sparklines in Cockpit (`p`) and Telemetry (`d`) views.

## Keybindings

| Key | Action |
| :--- | :--- |
| `Enter` / `Space` | Play selected track / Pause-Resume |
| `←` / `→` | Seek -10s / +10s |
| `[` / `]` | Playback speed -0.25x / +0.25x |
| `v` / `V` | Cycle visualizer / Fullscreen visualizer |
| `m` | Toggle PipeWire/PulseAudio system monitor |
| `p` | Toggle Compact / Cockpit (`btop`-style) layout |
| `t` / `T` | Live-preview Theme Picker / Cycle theme |
| `R` / `u` | Scan local `music_dirs` / Import YouTube or RSS URL |
| `i` | Enqueue track for RAG ingestion (live SSE progress) |
| `/` | Hybrid RAG Search (jump to timestamp) |
| `l` | Live Synced Lyrics / Transcript follower |
| `a` / `d` | AI Copilot / Telemetry & Guardrails |

## Quickstart

**Requirements:** Go 1.24+, Python 3.12+/3.13 + `uv`, `ffmpeg`, `ffprobe`, `yt-dlp`, and optionally `parec` (PipeWire/PulseAudio) and Ollama (`qwen2.5:3b` + `nomic-embed-text`).

```bash
cd sidecar && uv sync && cd ..
make test-all
make build
./bin/ciel --scan
```

Second-screen system audio visualizer:

```bash
./bin/ciel --monitor --fullscreen --vis hyperspace
```

## Automated Evals

Measured deterministically on the fixture corpus (`sidecar/evals/`):

| Eval Suite | Metric | Result |
| :--- | :--- | :--- |
| **Retrieval (BM25 FTS5)** | Recall@5 / MRR | `0.833` / `0.792` |
| **Retrieval (Vector `sqlite-vec`)** | Recall@5 / MRR | `1.000` / `1.000` |
| **Retrieval (Hybrid RRF, k=60)** | Recall@5 / MRR / Top-1 TS | `1.000` / `0.958` / `0.917` |
| **Deterministic Guardrails** | Adversarial Rejection / Valid Accept | `12/12 (100%)` / `3/3 (100%)` |
| **Agent Tool-Calling & Repair** | Schema Valid / DB-Grounded / Tier Match | `10/10` / `10/10` / `10/10` |
