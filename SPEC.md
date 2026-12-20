# Ciel Technical Specification

## 1. Architecture & Hard Invariants

Ciel is split into a zero-CGo Go core (TUI, audio engine, media providers, MPRIS, sidecar supervisor) and a Python FastAPI sidecar (ingestion, Hybrid RAG, agentic copilot, telemetry, evals) communicating over HTTP/SSE on `127.0.0.1:8421` and sharing a single SQLite WAL database.

| Layer | Stack | Owns | Never Touches |
| :--- | :--- | :--- | :--- |
| **Go Core** | `bubbletea`, `lipgloss`, `oto/v3`, `modernc.org/sqlite`, `godbus/dbus/v5` | TUI, 60 FPS FFT & visualizers, `ffmpeg`/`yt-dlp` PCM decoding, `parec` monitor, local/YouTube/RSS/radio/Subsonic/Jellyfin/Plex providers, MPRIS, IPC, scrobble, plugins, sidecar supervisor | Embeddings, Whisper, LLM SDKs, prompt engineering |
| **Python Sidecar** | Python 3.12+/3.13, `uv`, `FastAPI`, `Pydantic`, `httpx`, `openai`, `sqlite-vec`, `faster-whisper` | Lyrics/caption/Whisper ingestion, timestamped chunking, FTS5 + `sqlite-vec` Hybrid RAG, Hybrid LLM router, guardrails, telemetry, evals | Audio hardware, PCM streams, terminal rendering |
| **Shared State** | SQLite WAL (`~/.local/share/ciel/library.db`) | `media_items`, `chunks`, `chunks_fts`, `chunks_vec`, `ingestion_jobs`, `telemetry_logs` | Ephemeral playback state (play/pause, active queue, volume) |

### Invariants
1. **Zero-CGo Go binary:** Go uses `modernc.org/sqlite` and owns the base schema + `chunks_fts` triggers. Python loads `sqlite-vec` and initializes `chunks_vec`.
2. **SQLite Write Ownership (`WAL`, `busy_timeout=5000`, `foreign_keys=ON`):**
   - **Go writes:** `media_items` (catalog upserts, ReplayGain metadata, `last_position_sec`, favorites, play counts), `playlists`/`playlist_items` (create, rename, reorder, transactional sync), `ingestion_jobs` (enqueue `pending`).
   - **Python writes:** `chunks`, `chunks_fts`, `chunks_vec`, `ingestion_jobs` (`running` -> `done`/`failed`), `media_items.indexed_at`, `telemetry_logs`.
3. **Standalone Resilience:** Go remains 60 FPS and fully playable when the sidecar or Ollama is offline.
4. **Process Safety:** Subprocesses (`ffmpeg`, `yt-dlp`, `parec`, `uvicorn`, plugin commands) run in their own process groups or bounded contexts (`Setpgid: true` / `start_new_session=True` / 2s plugin timeout) and are killed on cancel/exit.
5. **Credential Hygiene:** Jellyfin/Plex/Subsonic credentials are resolved only at playback time; `media_items.source_uri` and exported `.m3u` files store canonical or redacted URIs, never API keys/tokens.
6. **Idempotent Provider Sync:** remote playlist sync upserts by stable media ID and replaces playlist contents transactionally, reporting per-playlist errors instead of silently continuing.

---

## 2. Audio Engine & DSP (`internal/audio/`)

- **PCM Format:** Signed 16-bit little-endian (`s16le`), `44100 Hz`, `2` channels (`176,400 bytes/sec`).
- **Decoder (`decoder.go`):**
  - Local files and RSS streams: `ffmpeg -nostdin -hide_banner -loglevel error [-ss <sec>] -i <source> -vn [-af atempo=<speed>] -f s16le -acodec pcm_s16le -ar 44100 -ac 2 pipe:1`.
  - YouTube URLs (`youtube.com/` / `youtu.be/`): streams `yt-dlp --no-warnings -f bestaudio[ext=m4a]/bestaudio/best --no-playlist -o - <url>` piped directly into `ffmpeg -i pipe:0 [-ss <sec>] ...` (avoiding `googlevideo.com` HTTP 403s on bare `ffmpeg`).
- **Ring Buffer & Visualizer Sync (`ringbuf.go`, `player.go`):**
  - Bounded `RingBuffer` (~1.5s PCM) decouples decoder I/O from `oto/v3`.
  - `tapReader` feeds `SampleTap` on the **reader** side as `oto` pulls frames, keeping 60 FPS visuals locked to speaker output.
  - `tapReader` only fires `onEOF` when `bytesRead > 0`, preventing zero-byte decode failures from triggering auto-advance skip loops.
- **System Monitor (`monitor.go`):** Captures `parec --device=@DEFAULT_MONITOR@ --latency-msec=15` directly into `SampleTap`.
- **FFT (`fft.go`):** 1024-point Hann-windowed radix-2 Cooley-Tukey FFT mapped to logarithmic bins (`40 Hz`–`16 kHz`) with fast-attack/smooth-decay bars, gravity peak caps, and Bass/Mid/High/RMS energies.
- **ReplayGain/Normalization (`normalize.go`):** local scanner reads `replaygain_track_gain`/`replaygain_album_gain` via `ffprobe`; `track` uses track gain, `album` prefers album gain then track gain, and `rms`/missing-tag cases use bounded RMS AGC. Preamp, soft limiter, and bypass are applied in the `tapReader` before the visualizer tap.
- **Crossfade (`player.go`):** optional `0..5s` equal-power crossfade mixes the outgoing decoder ring with the pre-buffered next track; disabled for live radio and repeat-one. Gapless handoff remains the default (`crossfade_sec = 0`).

---

## 3. Shared SQLite WAL Schema

- `media_items(id PK, source_type, source_uri UNIQUE, media_kind, title, artist, album, duration_sec, replaygain_track_db, replaygain_album_db, last_position_sec, tags_json, is_favorite, play_count, last_played_at, indexed_at, created_at)`
- `playlists(id PK, name UNIQUE, created_at)` and `playlist_items(playlist_id, media_id, position)` with cascade deletes
- `chunks(id PK, media_id FK CASCADE, chunk_index, start_sec, end_sec, content)`
- `chunks_fts` (`fts5`, `tokenize='unicode61'`, `content='chunks'`) kept in sync by `chunks_ai` / `chunks_ad` / `chunks_au` triggers.
- `chunks_vec` (`vec0(chunk_id INTEGER PRIMARY KEY, embedding FLOAT[768])`) initialized by Python; `SidecarDB.replace_chunks` explicitly deletes from `chunks_vec` before replacing `chunks`.
- `ingestion_jobs(id PK, media_id FK CASCADE, status, stage, error_msg, updated_at)`
- `telemetry_logs(id PK, created_at, query, route_tier, model_name, retrieval_ms, llm_ms, tokens_in, tokens_out, guardrail_ok, repaired, top_rrf_score)`

---

## 4. Go <-> Python Sidecar API (`127.0.0.1:8421`)

| Method & Path | Request | Response |
| :--- | :--- | :--- |
| `GET /health` | — | `{ status, db, ollama, cloud_configured, pending_jobs, version }` |
| `POST /ingest` | `{ media_ids: [...] }` | `{ queued, media_ids }` (deduplicates `pending`/`running` jobs) |
| `GET /events` | — | SSE stream: `event: ingest_progress` with `{ media_id, status, stage, pending, error? }` |
| `GET /chunks/{media_id}` | — | `{ media_id, chunks: [{ id, media_id, chunk_index, start_sec, end_sec, content }] }` |
| `POST /search` | `{ query, media_kind, top_k }` | `{ retrieval_ms, results: [{ media_id, title, artist, start_sec, end_sec, snippet, rrf_score, bm25_rank, vec_rank }] }` |
| `POST /agent/command` | `{ prompt, current_media_id }` | `{ action, telemetry, error? }` |
| `GET /telemetry/recent?limit=10` | — | `{ logs: [...] }` |

---

## 5. Ingestion, Hybrid RAG & Agentic Copilot

- **Ingestion Worker (`sidecar/ciel_sidecar/ingest/`):**
  - `music`: queries LRCLIB (`lrclib.net/api/get` -> `/api/search`), parses `.lrc` timestamps (`chunk_lyrics`), or falls back to a metadata chunk if no lyrics exist.
  - `spoken`: fetches YouTube VTT captions (`yt-dlp --write-sub --write-auto-sub`) first, falling back to `faster-whisper` (`device="cpu", compute_type="int8"`), then packs into ~35–45s windows with ~5s overlap (`chunk_transcript`).
  - Embeddings are computed in batches via `EmbeddingClient`; if Ollama is offline, text chunks + FTS5 still complete and mark `indexed_at`.
- **Hybrid RAG (`sidecar/ciel_sidecar/rag/`):**
  - Fuses FTS5 `bm25(chunks_fts)` and L2-normalized `sqlite-vec` KNN results via Reciprocal Rank Fusion (`score = sum(1 / (60 + rank))`).
- **Agentic Copilot & Guardrails (`sidecar/ciel_sidecar/agent/`):**
  - Discriminated union actions (`ConfigDict(extra="forbid")`): `queue_tracks`, `seek_to`, `summarize_segment`.
  - Deterministic validator checks every `media_id` exists in `media_items` and all timestamps satisfy `0 <= t <= duration_sec`.
  - Router flow: Hybrid RAG context -> Local LLM -> 1-shot targeted repair pass with exact validation error -> Cloud escalation (if configured) -> Deterministic RAG fallback; every run logs to `telemetry_logs`.

---

## 6. Repository Layout

```text
cmd/ciel/                 CLI entrypoint, flags, sidecar supervisor & SSE wiring
internal/audio/           RingBuffer, SampleTap, yt-dlp|ffmpeg decoder, parec monitor, oto player, FFT
internal/config/          TOML config loader, comment-preserving updates & XDG/env path resolution
internal/db/              modernc.org/sqlite WAL store, migrations & idempotent playlist/replace helpers
internal/mpris/           Linux D-Bus MPRIS media keys server
internal/plugin/          JSON-lines subprocess plugin loader/dispatcher
internal/provider/        Local, YouTube, RSS, Radio Browser/custom radio, Subsonic, Jellyfin, Plex, playlist-file parsers & sync
internal/sidecar/         HTTP/SSE client & uvicorn process-group supervisor
internal/tui/             Bubble Tea app, 23 themes, 6 visualizers, settings, modals (search, lyrics, copilot, telemetry, radio, playlists)
internal/version/         Build metadata injected via -ldflags
sidecar/ciel_sidecar/     FastAPI app, SQLite+vec store, ingest worker, Hybrid RAG, agent router & guardrails
examples/plugins/         Runnable plugin examples
sidecar/tests/            Unit & API integration tests
sidecar/evals/            Deterministic retrieval, guardrail, and tool-calling evals
```

## 7. Configuration, Sync & Distribution

- **Paths:** `CIEL_CONFIG_PATH` and `CIEL_DB_PATH` override XDG paths in both the Go core and the Python sidecar; otherwise `XDG_CONFIG_HOME`/`XDG_DATA_HOME` are honored. The config is updated in place while preserving comments, unknown keys, and unknown tables.
- **Runtime settings:** `,` opens an in-TUI settings overlay for Subsonic/Jellyfin/Plex, scrobble, normalization, crossfade, plugins, and `sync.on_start`. Secrets remain environment-variable references.
- **Server sync:** `--subsonic-sync`, `--jellyfin-sync`, `--plex-sync`, `y`, or `sync.on_start = true` mirror remote playlists transactionally. Remote items use canonical `subsonic://`, `jellyfin://`, and `plex://` URIs; authenticated stream URLs are resolved only at playback.
- **Packaging:** the Arch package installs the sidecar source and declares `python` and `uv` as runtime dependencies. The sidecar lazily provisions an isolated environment in the user cache on first start.
- **Versioning/release:** `make build` and `make release` inject version, commit, and build date through `internal/version`; `ciel --version` prints them. The Release workflow produces Linux amd64/arm64 archives and `SHA256SUMS`; the regular CI validates tests, race detector, `go vet`, formatting, coverage, and release cross-builds.
