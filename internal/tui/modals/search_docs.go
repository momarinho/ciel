package modals

import (
	"sort"
	"strings"
)

// DocEntry describes one built-in Ciel documentation entry searchable via Ctrl+F.
type DocEntry struct {
	Category string // KEYS | AUDIO | VISUAL | CFG | AI | CLI
	Title    string
	Summary  string
	Keywords string
}

var docCategories = []string{"", "KEYS", "AUDIO", "VISUAL", "CFG", "AI", "CLI"}

var cielDocs = []DocEntry{
	{
		Category: "AUDIO",
		Title:    "10-Band Biquad Equalizer (e)",
		Summary:  "Pure-Go 10-band biquad EQ (~100 µs per 4 KB stereo PCM frame, ~231x real-time, 0 allocs) with 15 built-in presets including flat, lofi-warm, bass-boost, vocal, podcast, rock, power-metal, metal, electronic, hip-hop, jazz, classical, acoustic, v-shape, and late-night. Inside e: ←/→ pick band, ↑/↓ ±1 dB, p opens the auto-hiding preset sidebar, Space toggles on/off, r resets flat, Enter saves to config.toml, Esc reverts.",
		Keywords: "eq equalizer biquad bands presets power-metal rock metal lofi bass boost flat db",
	},
	{
		Category: "AUDIO",
		Title:    "Audio Pipeline, ReplayGain & Crossfade",
		Summary:  "Zero-CGo Go audio engine with a thread-safe mutex ring buffer (~82 ns/op, 0 allocs), 60 FPS stereo radix-2 FFT (~54 µs/op, 0.32% of frame budget), ReplayGain normalization (track/album) with RMS AGC fallback (rms mode), preamp_db + soft limiter, gapless pre-buffering, and optional 0–5s equal-power crossfade.",
		Keywords: "audio dsp pipeline ring buffer fft mutex replaygain normalize rms agc limiter crossfade gapless oto",
	},
	{
		Category: "AUDIO",
		Title:    "System Audio Monitor Mode (M / --monitor)",
		Summary:  "Captures live PipeWire/PulseAudio output via parec (● PC AUDIO) so all visualizers react to any app playing on the system. Enable auto_monitor = true in [player] to visualize system audio automatically when idle or paused; press M to toggle manually.",
		Keywords: "monitor pc audio parec pipewire pulseaudio cava system output live auto_monitor",
	},
	{
		Category: "KEYS",
		Title:    "Playback Controls & Seeking",
		Summary:  "Enter plays the selected track (resuming ◑ saved position); 0 restarts from 00:00. Space pauses/resumes; n/> and N/< skip next/prev; ←/→ seek by seek_step_sec (default 10s, or click the ━●─ bar); [/] adjust speed 0.5x–2.0x; -/+ and m control volume/mute; s/z toggles Fisher-Yates shuffle; r cycles repeat (off/all/one); S cycles sleep timer; q asks quit confirmation (Ctrl+C quits immediately).",
		Keywords: "keys shortcuts play pause seek speed volume mute shuffle repeat sleep quit resume enter space",
	},
	{
		Category: "KEYS",
		Title:    "Library, Playlists, Favorites & Tabs",
		Summary:  "Tab / Shift+Tab switches source tabs (All, Local, YouTube, Podcasts, Radio, Favorites, Recent, Music). Inside [YouTube], imported playlists are browsed separately (Enter open, Esc back). Press p for saved SQLite playlists (create, rename, save queue, import .m3u/.m3u8/.pls, export .m3u, delete with y). Press f to favorite (♥), A for Play Next, / to filter, x/Del to remove, K/J/H/G to reorder inside a saved playlist.",
		Keywords: "playlists favorites recent youtube tabs filter reorder import export m3u pls radio g",
	},
	{
		Category: "KEYS",
		Title:    "Synced Karaoke Lyrics & Captions (l)",
		Summary:  "Pure-Go lyrics fetcher using LRCLIB for music and yt-dlp VTT captions for YouTube, cached locally in SQLite (lyrics_cache) with zero Python required. Automatically indexes cached lyrics into chunks so AI Copilot (a) can analyze them. Press l to open centered active line, Enter to seek to a line, r to refresh, f to resume follow, Tab to toggle indexed chunks. Current lyric line also appears live in fullscreen HUD (V) and mini player (Z).",
		Keywords: "lyrics karaoke lrclib vtt captions sync seek refresh follow hud subtitle",
	},
	{
		Category: "VISUAL",
		Title:    "7 Built-in Visualizers (v / w / V / c)",
		Summary:  "Includes Arc-en-Ciel (3D Braille city flyover: glass/wireframe/neon, canyon/cruise/orbit), Bebop (smooth stereo Braille waves), Cava (8-level Unicode/LED/block/dot spectrum with Monstercat smoothing), Hyperspace (radial starfield warp), Driver's High (retro sun & perspective highway), Podcast Scope (waveform oscilloscope), and Rooftop (monochrome scene with Kitty Graphics on Ghostty/Kitty/WezTerm or Braille fallback). Press v to cycle, w to preview/pick (d deletes [studio] presets), V for fullscreen (i hides HUD), c to configure live.",
		Keywords: "visualizer arc-en-ciel bebop cava hyperspace drivers-high scope rooftop kitty braille fullscreen",
	},
	{
		Category: "VISUAL",
		Title:    "Visualizer Studio v1 (W)",
		Summary:  "Embedded 3-tab compositor (General, Layer 1, Layer 2) for custom hot-reloadable *.toml presets saved in ~/.config/ciel/visualizers/. Supports overlay (over/add/xor blend), split-v/split-h with divider, Swap L1↔L2, independent styles (bars, wave, dots, blocks, braille, ascii, shader, stars), per-layer frequency band/scale/opacity/speed/density, sandboxed AST shader engine (8 presets), MilkDrop decaying RGB trails (0–90%), demo preview when idle, r randomize, and cielvis1:... share codes (c/i). Pressing c on a custom preset opens Studio directly.",
		Keywords: "studio custom visualizer shader layers overlay split blend xor trails share code cielvis1 toml",
	},
	{
		Category: "VISUAL",
		Title:    "Themes (t / T) & Cockpit Layout (o)",
		Summary:  "Ships with 32 built-in themes starting with default (terminal ANSI colors) plus any external *.toml placed in ~/.config/ciel/themes/. Press t for the live-preview searchable picker with 4-dot color swatches or T to cycle. Press o to toggle the right sidebar between Settings/Up Next (Compact) and INDEX/INGEST + TELEMETRY Braille sparkline (Cockpit).",
		Keywords: "theme themes colors picker gruvbox nord dracula catppuccin tokyo-night cockpit layout sidebar",
	},
	{
		Category: "VISUAL",
		Title:    "Mini Player & Hyprland Auto-Resize (Z / --mini)",
		Summary:  "Compact controller showing live visualizer (cava/bebop/scope), seek bar, synced ♪ lyric line, clickable control pills (VOL/EQ/SPD/SHF/RPT), and Up Next with mouse wheel volume. On Hyprland 0.57+, pressing Z (or launching --mini) shrinks the Ciel window to a centered floating 640×270 panel and restores previous floating/tiled geometry when exiting mini mode. Controlled by [player] mini_resize_window = true.",
		Keywords: "mini player Z hyprland resize window floating 640x270 mouse click pills detach",
	},
	{
		Category: "CFG",
		Title:    "Settings Overlay (,) & config.toml",
		Summary:  "Press , for categorized settings across 4 tabs (Player, Audio, Sources, AI) with snapshot and revert on Esc. Saved in-place to ~/.config/ciel/config.toml preserving comments and unknown keys. Supports XDG_CONFIG_HOME, XDG_DATA_HOME, CIEL_CONFIG_PATH, and CIEL_DB_PATH overrides.",
		Keywords: "settings config toml preferences player audio sources ai auto_resume seek_step_sec default_tab default_layout",
	},
	{
		Category: "CFG",
		Title:    "Sources, Radio Browser (g), Subsonic & Plugins",
		Summary:  "Supports Local folders (R scans music_dirs), YouTube playlists/videos (u imports; cookies_from browser option for playback & imports), RSS podcasts, Radio Browser API (g + optional [radio].custom_servers), and Navidrome/Subsonic sync (y, --subsonic-sync, [sync].on_start) with canonical subsonic:// URIs so tokens never touch SQLite or .m3u exports. Plugins in ~/.config/ciel/plugins/<name>/plugin.toml receive on_track_change, on_play, on_pause, on_stop JSON-lines events; ListenBrainz scrobbling supported.",
		Keywords: "sources local youtube cookies rss radio browser subsonic navidrome sync plugins listenbrainz scrobble",
	},
	{
		Category: "AI",
		Title:    "AI Copilot (a) — Lyrics & Podcast Analysis",
		Summary:  "Optional process-isolated Python FastAPI sidecar (127.0.0.1:8421) running hybrid retrieval (SQLite FTS5 BM25 + sqlite-vec fused with RRF k=60) fed into local Ollama (qwen2.5:3b + nomic-embed-text) or OpenAI-compatible cloud fallback (CIEL_CLOUD_API_KEY, e.g. DeepSeek). Generates Pydantic-validated JSON actions (queue_tracks, seek_to, summarize_segment) checked deterministically against SQLite with 1-shot repair. Selected citations wrap in full with PgUp/PgDn scrolling; press Enter on a citation to jump to [MM:SS]. Cached lyrics are auto-indexed into chunks.",
		Keywords: "ai copilot rag llm deepseek ollama qwen hybrid search rrf bm25 sqlite-vec citations guardrails pydantic whisper",
	},
	{
		Category: "AI",
		Title:    "Telemetry (d), Indexing (i) & Offline Degradation",
		Summary:  "Press d to inspect AI routing tiers, latency sparklines, token counts, and guardrail pass rate. Press i on a spoken/YouTube track to enqueue transcription/indexing via SSE (progress appears in Cockpit INDEX / INGEST). If the Python sidecar or Ollama is offline, the Go player stays 100% functional at 60 FPS, Ctrl+F docs search stays instant, and search falls back cleanly to BM25-only when embeddings are absent.",
		Keywords: "telemetry d ingest i index sse offline ollama fallback whisper faster-whisper",
	},
	{
		Category: "CLI",
		Title:    "Headless Daemon, Client Attach & ciel ctl",
		Summary:  "Run `ciel daemon` (status | stop) for headless background playback and Unix socket IPC v3 ($XDG_RUNTIME_DIR/ciel.sock, mode 0600) with NDJSON `subscribe` push streaming for FFT, waveform, energy bands, monitor mode, and live lyrics. Control via `ciel ctl` (status, playpause, next, prev, mute, shuffle, repeat, fav, seek, vol, speed, eq, vis, jump, shutdown). Optional systemd user unit ships at packaging/ciel-daemon.service.",
		Keywords: "daemon client ctl ipc socket subscribe ndjson systemd headless background omarchy",
	},
	{
		Category: "CLI",
		Title:    "CLI Flags & Interactive Setup (ciel setup)",
		Summary:  "Run `ciel setup` for the interactive 2-column setup wizard (theme, folders, tool checks for ffmpeg/ffprobe/yt-dlp/parec/ollama/uv). CLI flags: --scan, --subsonic-sync, --add <url>, --monitor, --fullscreen, --mini, --standalone, --vis <mode>, --theme <name>, --version. Single interactive window lock uses flock in $XDG_RUNTIME_DIR.",
		Keywords: "cli flags setup wizard scan add monitor fullscreen mini standalone vis theme version lock flock",
	},
	{
		Category: "CLI",
		Title:    "Platform Support & Compatibility Roadmap",
		Summary:  "Ciel targets Linux today; the pure-Go core (oto/v3, modernc.org/sqlite, Bubble Tea, FFT, EQ, lyrics, Studio, ffmpeg/yt-dlp) is already cross-platform. Remaining OS-specific items are tracked in README.md: macOS needs MPRIS stub, pbcopy, CoreAudio/BlackHole monitor alternative, and launchd plist; Windows needs LockFileEx, process-group kill abstraction, SIGTERM build tag, AF_UNIX/named-pipe check, MPRIS stub, WASAPI loopback, and clip.",
		Keywords: "linux macos windows compatibility roadmap port cross-platform build tags mpris parec",
	},
}

// SearchCielDocs performs fast, offline multi-token ranking over Ciel's built-in docs.
func SearchCielDocs(query, category string) []DocEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	cat := strings.ToUpper(strings.TrimSpace(category))
	tokens := strings.Fields(q)

	type scored struct {
		entry DocEntry
		score int
		idx   int
	}
	var hits []scored
	for i, e := range cielDocs {
		if cat != "" && e.Category != cat {
			continue
		}
		if len(tokens) == 0 {
			hits = append(hits, scored{entry: e, score: 1, idx: i})
			continue
		}
		titleL := strings.ToLower(e.Title)
		kwL := strings.ToLower(e.Keywords)
		sumL := strings.ToLower(e.Summary)
		catL := strings.ToLower(e.Category)

		total := 0
		matched := 0
		for _, tok := range tokens {
			s := 0
			if strings.Contains(titleL, tok) {
				s += 6
			}
			if strings.Contains(kwL, tok) {
				s += 4
			}
			if strings.Contains(catL, tok) {
				s += 3
			}
			if strings.Contains(sumL, tok) {
				s += 2
			}
			if s > 0 {
				matched++
				total += s
			}
		}
		if matched == 0 {
			continue
		}
		if matched == len(tokens) {
			total += 5
		}
		if strings.Contains(titleL, q) {
			total += 8
		}
		hits = append(hits, scored{entry: e, score: total, idx: i})
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].idx < hits[j].idx
	})
	out := make([]DocEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}
