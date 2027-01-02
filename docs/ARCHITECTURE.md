# Ciel — Architecture & Engineering Trade-offs

Ciel is split into a **zero-CGo Go core** (`cmd/ciel`, `internal/`) and an **optional Python Applied AI sidecar** (`sidecar/ciel_sidecar/`), communicating over local HTTP + SSE and sharing a single SQLite WAL database (`~/.local/share/ciel/library.db`).

```mermaid
flowchart LR
  subgraph Go["Go Core (Zero-CGo, 60 FPS)"]
    TUI["Bubble Tea TUI<br/>Compact / Cockpit / Fullscreen"]
    DSP["Audio DSP Pipeline<br/>RingBuffer · 10-band EQ · Radix-2 FFT"]
    Ctl["Control & Providers<br/>Local · YT · RSS · Radio · Subsonic · MPRIS · IPC"]
  end
  subgraph Py["Optional Python AI Sidecar (FastAPI + uv)"]
    Ingest["Ingestion Worker<br/>LRCLIB · VTT · faster-whisper (int8)"]
    Search["Hybrid Search<br/>FTS5 BM25 + sqlite-vec → RRF (k=60)"]
    Agent["Grounded AI Copilot<br/>Pydantic JSON Actions · 1-shot Repair · Guardrails"]
  end
  DB[("SQLite WAL<br/>library.db")]
  Go -- "HTTP + SSE (127.0.0.1:8421)" --> Py
  Go <--> DB
  Py <--> DB
```

---

## Key Design Decisions & Trade-offs

### 1. Pure-Go Zero-CGo Core (`modernc.org/sqlite`, `oto/v3`, subprocess pipes)
- **Why:** CGo breaks cross-compilation (`linux/amd64` ↔ `linux/arm64`), couples binaries to host `libsqlite`/`libasound`/`libav` versions, and complicates Arch/GitHub release packaging.
- **Trade-off:** Subprocess decoding via `ffmpeg` (and `parec` for `--monitor`) adds minor process-spawn overhead on track transitions, which is masked by gapless pre-buffering. In return, the Go DSP hot path remains self-contained, race-tested (`go test -race`), and hits **0 allocations** on both the 10-band biquad EQ and ring buffer (`internal/audio/bench_test.go`).

### 2. Process-Isolated Python Sidecar over HTTP + SSE
- **Why:** Applied AI workloads (`faster-whisper`, `sqlite-vec`, Ollama/OpenAI HTTP clients) belong in Python's ecosystem and can allocate hundreds of MBs of RAM or stall for seconds on inference.
- **Trade-off:** Adds a local loopback hop and a lightweight supervisor (`internal/sidecar/supervisor.go`) instead of embedding an interpreter. In return, the Go player degrades gracefully: if the sidecar or Ollama is offline or crashes, playback, visualizers, radio, EQ, playlists, MPRIS, and Unix-socket IPC keep running uninterrupted at 60 FPS.

### 3. Hybrid Search (FTS5 BM25 + `sqlite-vec` → Reciprocal Rank Fusion `k=60`)
- **Why:** Pure vector search misses exact technical terms, library names, and lyric phrases; pure BM25 misses paraphrased questions. Fusing ranked lists with RRF (`1 / (60 + rank)`) requires no score calibration between unbounded BM25 scores and cosine distances.
- **Trade-off:** Requires maintaining both FTS5 and `sqlite-vec` tables in SQLite during ingestion. If the local embedder (`nomic-embed-text` via Ollama) is unavailable, search degrades cleanly to BM25-only instead of failing.

### 4. Deterministic SQLite Guardrails & 1-Shot Repair Loop
- **Why:** Small local models (e.g., `qwen2.5:3b`) occasionally emit non-existent `media_id`s or out-of-bounds `timestamp_sec` values. Every tool action (`queue_tracks`, `seek_to`, `summarize_segment`) is checked deterministically against SQLite before execution.
- **Trade-off:** On guardrail failure, the router runs a targeted 1-shot repair prompt with the exact validation error before optionally escalating to a configured cloud OpenAI-compatible endpoint. This trades slightly higher tail latency on failed drafts (`local_repair` tier) for **100% rejection of hallucinated IDs and invalid seeks** (see `sidecar/evals/test_guardrails.py`).

### 5. Credential Hygiene & Stream Resilience
- **Canonical Remote URIs:** Self-hosted Subsonic/Navidrome auth tokens and salts are resolved only in memory at playback time; SQLite and exported `.m3u` files store canonical `subsonic://` URIs.
- **YouTube Stream Recovery:** Resolved stream URLs are cached with a 2-hour TTL; if a stream stalls or drops mid-playback, the player retries once with a fresh resolved URL before advancing or surfacing an error.
- **Persistent Playlist Separation:** Imported YouTube playlists are stored as distinct SQLite playlists (`playlists` / `playlist_items`) via deterministic IDs (`yt:<playlist_id>`), and the `[YouTube]` tab presents them as browsable collections alongside ungrouped tracks.

---

## Module Boundaries (`module-size-guard`)

Every production Go file in `internal/` and `cmd/` is kept under 650 lines by single responsibility:
- **Core TUI state & loop:** `app.go`
- **Cohesive TUI slices:** `app_keys.go`, `app_library.go`, `app_playlists.go`, `app_youtube_playlists.go`, `app_playback.go`, `app_queue_ops.go`, `app_render.go`, `app_render_overlays.go`, `app_visconfig.go`, `app_sidecar.go`, `app_ipc.go`, `settings.go`
- **DSP & playback:** `internal/audio/{player,decoder,ringbuf,eq,fft,normalize,monitor}.go`
- **AI sidecar:** `sidecar/ciel_sidecar/{main,config,db}.py`, `ingest/`, `rag/`, `agent/`
