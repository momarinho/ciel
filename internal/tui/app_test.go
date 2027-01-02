package tui

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/sidecar"
)

type mockPlayer struct {
	tap        *audio.SampleTap
	status     audio.Status
	monitor    bool
	eqEnabled  bool
	eqBands    [audio.EQBandCount]float64
	preloaded  string
	replayGain audio.ReplayGain
	normCfg    audio.NormalizeConfig
	crossfade  int
}

func newMockPlayer() *mockPlayer {
	return &mockPlayer{
		tap:    audio.NewSampleTap(audio.FFTSize),
		status: audio.Status{Speed: 1.0, Volume: 1.0},
	}
}

func (m *mockPlayer) Tap() *audio.SampleTap { return m.tap }
func (m *mockPlayer) Play(s string, pos int) error {
	m.status.Source = s
	m.status.State = audio.StatePlaying
	return nil
}
func (m *mockPlayer) Seek(pos int) error        { m.status.PositionSec = float64(pos); return nil }
func (m *mockPlayer) SetSpeed(sp float64) error { m.status.Speed = sp; return nil }
func (m *mockPlayer) TogglePause() {
	switch m.status.State {
	case audio.StatePlaying:
		m.status.State = audio.StatePaused
	case audio.StatePaused:
		m.status.State = audio.StatePlaying
	}
}
func (m *mockPlayer) SetVolume(v float64) { m.status.Volume = v }
func (m *mockPlayer) SetEQ(enabled bool, bands [audio.EQBandCount]float64) {
	m.eqEnabled = enabled
	m.eqBands = bands
}
func (m *mockPlayer) SetNormalize(cfg audio.NormalizeConfig) { m.normCfg = cfg }
func (m *mockPlayer) SetReplayGain(g audio.ReplayGain)       { m.replayGain = g }
func (m *mockPlayer) SetCrossfade(sec int)                   { m.crossfade = sec }
func (m *mockPlayer) Preload(source string) error            { m.preloaded = source; return nil }
func (m *mockPlayer) StartSystemMonitor() error {
	m.monitor = true
	m.status.State = audio.StateMonitor
	return nil
}
func (m *mockPlayer) Stop()                { m.monitor = false; m.status.State = audio.StateStopped }
func (m *mockPlayer) Status() audio.Status { return m.status }

func TestAppModesAndThemeRevert(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Player: mp,
	})

	// Toggle Cockpit mode with 'o'.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if app.layout != LayoutCockpit {
		t.Fatalf("expected LayoutCockpit after pressing o")
	}
	if out := app.View(); !strings.Contains(out, "INDEX / INGEST") {
		t.Fatalf("expected Cockpit view to render INDEX / INGEST panel")
	}

	// Open Theme picker, preview next theme, then Esc to revert.
	orig := app.theme.Name
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.theme.Name == orig {
		t.Fatalf("expected live preview to switch theme")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.theme.Name != orig {
		t.Fatalf("expected Esc to revert theme to %q, got %q", orig, app.theme.Name)
	}

	// Toggle System Monitor mode with 'M'.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	if !mp.monitor {
		t.Fatalf("expected System Monitor mode to activate on 'M'")
	}
}

func TestPlaybackAppliesReplayGainMetadata(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Player: mp,
	})
	item := db.MediaItem{
		ID:                "loc_gain",
		SourceType:        "local",
		SourceURI:         "/tmp/gain.flac",
		MediaKind:         "music",
		Title:             "Gain",
		ReplayGainTrackDB: sql.NullFloat64{Float64: -6, Valid: true},
		ReplayGainAlbumDB: sql.NullFloat64{Float64: 2, Valid: true},
	}
	app.playingItem = &item
	app.playingIdx = 0
	app.items = []db.MediaItem{item}
	app.Update(streamResolvedMsg{item: item, streamURL: item.SourceURI})
	if !mp.replayGain.HasTrack || mp.replayGain.TrackDB != -6 || !mp.replayGain.HasAlbum || mp.replayGain.AlbumDB != 2 {
		t.Fatalf("expected ReplayGain metadata on player, got %+v", mp.replayGain)
	}
}

type mockSidecar struct {
	searchResp sidecar.SearchResponse
	chunks     []sidecar.Chunk
	enqueued   []string
}

func (m *mockSidecar) Health(context.Context) (sidecar.HealthResponse, error) {
	return sidecar.HealthResponse{Status: "ok", DB: true, Ollama: true}, nil
}

func (m *mockSidecar) EnqueueIngest(_ context.Context, mediaIDs []string) (sidecar.IngestResponse, error) {
	m.enqueued = append(m.enqueued, mediaIDs...)
	return sidecar.IngestResponse{Queued: len(mediaIDs), MediaIDs: mediaIDs}, nil
}

func (m *mockSidecar) Search(context.Context, string, string, int) (sidecar.SearchResponse, error) {
	return m.searchResp, nil
}

func (m *mockSidecar) Chunks(context.Context, string) ([]sidecar.Chunk, error) {
	return m.chunks, nil
}

func TestSearchJumpLyricsAndSSE(t *testing.T) {
	mp := newMockPlayer()
	ms := &mockSidecar{
		searchResp: sidecar.SearchResponse{
			RetrievalMS: 5,
			Results: []sidecar.SearchResult{
				{MediaID: "yt_1", Title: "SQLite Talk", Artist: "Systems", StartSec: 95, Snippet: "WAL mode", RRFScore: 0.03},
			},
		},
		chunks: []sidecar.Chunk{
			{ID: 1, MediaID: "yt_1", ChunkIndex: 0, StartSec: 90, EndSec: 120, Content: "WAL mode lets readers run."},
		},
	}

	app := NewApp(Options{
		Config:  config.Default(),
		Player:  mp,
		Sidecar: ms,
	})
	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "yt_1", SourceType: "youtube", SourceURI: "https://youtu.be/1", MediaKind: "spoken", Title: "SQLite Talk", Artist: "Systems", DurationSec: 300},
		},
	})

	// Open ASK CIEL (Ctrl+F), verify clean opening, submit question, verify grounded answer.
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	if app.overlay != OverlaySearch {
		t.Fatalf("expected OverlaySearch after Ctrl+F")
	}
	for _, r := range "biquad equalizer" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if out := app.View(); !strings.Contains(out, "ASK CIEL") || !strings.Contains(out, "power-metal") {
		t.Fatalf("expected ASK CIEL local RAG answer for biquad equalizer, got:\n%s", out)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Play track before checking Lyrics chunks & SSE ingest.
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if playCmd == nil {
		t.Fatalf("expected stream resolve command on Enter")
	}
	app.Update(playCmd())
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("expected player to start playing on Enter")
	}

	// Open Lyrics (l) and load chunks.
	_, lyrCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if app.overlay != OverlayLyrics || lyrCmd == nil {
		t.Fatalf("expected OverlayLyrics and chunk fetch cmd")
	}
	if batch, ok := lyrCmd().(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				if msg := sub(); msg != nil {
					if _, isChunks := msg.(chunksLoadedMsg); isChunks {
						app.Update(msg)
					}
				}
			}
		}
	} else {
		app.Update(lyrCmd())
	}
	if out := app.View(); !strings.Contains(out, "WAL mode lets readers run.") {
		t.Fatalf("expected lyrics view to render chunk, got:\n%s", out)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Trigger ingest (i) and verify SSE IngestEventMsg updates Cockpit.
	_, ingCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if ingCmd == nil {
		t.Fatalf("expected ingest command")
	}
	app.Update(ingCmd())
	if len(ms.enqueued) != 1 || ms.enqueued[0] != "yt_1" {
		t.Fatalf("expected yt_1 enqueued, got %v", ms.enqueued)
	}

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	app.Update(IngestEventMsg{Event: sidecar.IngestEvent{MediaID: "yt_1", Status: "running", Stage: "subtitles", Pending: 1}})
	if out := app.View(); !strings.Contains(out, "Sidecar: subtitles") {
		t.Fatalf("expected Cockpit to show live SSE stage, got:\n%s", out)
	}
}

func (m *mockSidecar) AgentCommand(context.Context, string, string) (sidecar.AgentCommandResponse, error) {
	return sidecar.AgentCommandResponse{
		Action: sidecar.AgentAction{
			Type:         "seek_to",
			MediaID:      "yt_1",
			TimestampSec: 120,
			Reason:       "WAL",
		},
		Telemetry: sidecar.TelemetryRecord{
			RouteTier:   "local",
			ModelName:   "qwen2.5:3b",
			RetrievalMS: 4,
			LLMMS:       95,
			GuardrailOK: true,
		},
	}, nil
}

func (m *mockSidecar) RecentTelemetry(context.Context, int) ([]sidecar.TelemetryLog, error) {
	return []sidecar.TelemetryLog{
		{ID: 1, Query: "jump to WAL", RouteTier: "local", ModelName: "qwen2.5:3b", RetrievalMS: 4, LLMMS: 95, GuardrailOK: 1, TopRRFScore: 0.03},
	}, nil
}

func TestCopilotTelemetryAndCockpitSparkline(t *testing.T) {
	mp := newMockPlayer()
	ms := &mockSidecar{}
	app := NewApp(Options{
		Config:  config.Default(),
		Player:  mp,
		Sidecar: ms,
	})
	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "yt_1", SourceType: "youtube", SourceURI: "https://youtu.be/1", MediaKind: "spoken", Title: "SQLite Talk", Artist: "Systems", DurationSec: 300},
		},
	})

	// Open Copilot ('a'), submit prompt, execute seek_to action.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if app.overlay != OverlayCopilot {
		t.Fatalf("expected OverlayCopilot after 'a'")
	}
	for _, r := range "jump" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected agentCommandCmd")
	}
	_, followCmd := app.Update(cmd())
	if followCmd == nil {
		t.Fatalf("expected follow-up cmds from agentCommandMsg")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Open Telemetry ('d') and verify rendered log.
	_, telCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if app.overlay != OverlayTelemetry || telCmd == nil {
		t.Fatalf("expected OverlayTelemetry and fetchTelemetryCmd")
	}
	app.Update(telCmd())
	if out := app.View(); !strings.Contains(out, "TELEMETRY & GUARDRAILS") || !strings.Contains(out, "qwen2.5:3b") {
		t.Fatalf("expected telemetry modal output, got:\n%s", out)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Switch to Cockpit ('o') and verify Router + Braille sparkline.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if out := app.View(); !strings.Contains(out, "Router: local (100%)") || !strings.Contains(out, "LLM ms:") {
		t.Fatalf("expected Cockpit telemetry sparkline, got:\n%s", out)
	}
}

func TestVisualizerConfigOverlayLivePreviewAndRevert(t *testing.T) {
	mp := newMockPlayer()
	cfg := config.Default()
	cfg.Visualizer.Mode = "cava"
	app := NewApp(Options{
		Config:   cfg,
		Player:   mp,
		StartVis: VisCava,
	})

	// Open visualizer config overlay with 'c'.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if app.overlay != OverlayVisConfig {
		t.Fatalf("expected OverlayVisConfig after pressing 'c'")
	}
	if out := app.View(); !strings.Contains(out, "VISUALIZER CONFIG") {
		t.Fatalf("expected visualizer config UI in view")
	}

	// Move down to Bar Style ('cava' -> 'led') and verify live preview update.
	origStyle := app.cfg.Visualizer.BarStyle
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.cfg.Visualizer.BarStyle == origStyle {
		t.Fatalf("expected live preview to change bar_style from %q", origStyle)
	}
	if app.vis.Cava.BarStyle != app.cfg.Visualizer.BarStyle {
		t.Fatalf("expected Visualizer.Cava.BarStyle to stay synced")
	}

	// Esc reverts to previous config.
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.overlay != OverlayNone {
		t.Fatalf("expected OverlayNone after Esc")
	}
	if app.cfg.Visualizer.BarStyle != origStyle {
		t.Fatalf("expected Esc to revert bar_style to %q, got %q", origStyle, app.cfg.Visualizer.BarStyle)
	}

	// Re-open, change Orientation, and Enter to commit.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	app.Update(tea.KeyMsg{Type: tea.KeyDown}) // bar style
	app.Update(tea.KeyMsg{Type: tea.KeyDown}) // orientation
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.cfg.Visualizer.Orientation != "top" {
		t.Fatalf("expected orientation 'top' committed on Enter, got %q", app.cfg.Visualizer.Orientation)
	}
}

func TestRadioOverlayPlaySeekAndRAGGuard(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Player: mp,
		Radio:  provider.NewRadioProvider(nil),
	})

	// Open radio browser ('g') and verify it starts on categories (no auto-search).
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if app.overlay != OverlayRadio {
		t.Fatalf("expected OverlayRadio after pressing 'g'")
	}
	if out := app.View(); !strings.Contains(out, "RADIO / CATEGORIES") || !strings.Contains(out, "Lofi") {
		t.Fatalf("expected radio categories view, got:\n%s", out)
	}

	// Simulate loaded station and play it.
	app.Update(radioStationsMsg{
		heading: "Lofi",
		stations: []provider.RadioStation{
			{ID: "rad_lofi", Name: "Chill Lofi 24/7", StreamURL: "https://stream.example.com/lofi.mp3", Codec: "MP3", Bitrate: 128, IsLive: true},
		},
	})
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if playCmd == nil {
		t.Fatalf("expected resolve/play command for radio station")
	}
	if m := playCmd(); m != nil {
		if batch, ok := m.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					app.Update(sub())
				}
			}
		} else {
			app.Update(m)
		}
	}
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("expected player to play radio stream")
	}

	// Seeking a live radio stream should be blocked.
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.statusNotice != "cannot seek live radio" {
		t.Fatalf("expected live seek guard notice, got %q", app.statusNotice)
	}

	// Ingesting a live radio stream into RAG should be blocked.
	_, ingCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if ingCmd == nil {
		t.Fatalf("expected ingest guard message cmd")
	}
	app.Update(ingCmd())
	if !strings.Contains(app.statusNotice, "cannot ingest live radio") {
		t.Fatalf("expected live radio RAG guard notice, got %q", app.statusNotice)
	}

	// Verify radio playlist is isolated from YouTube library and shuffle prints feedback.
	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "yt_1", SourceType: "youtube", SourceURI: "https://youtu.be/1", MediaKind: "music", Title: "YT Track"},
			{ID: "loc_1", SourceType: "local", SourceURI: "/tmp/a.mp3", MediaKind: "music", Title: "Local Track"},
		},
	})
	if app.customPlaylistName != "LIVE: Chill Lofi 24/7" || len(app.items) != 1 || app.items[0].SourceType != "radio" {
		t.Fatalf("expected live radio to stay isolated as single LIVE item, name=%q items=%+v", app.customPlaylistName, app.items)
	}

	// Verify loading a playlist-style custom server station populates actual tracks.
	app.Update(radioTracksMsg{
		heading:      "Lofi",
		loadPlaylist: true,
		tracks: []provider.RadioStation{
			{ID: "t1", Name: "Chill LoFi Beat", Artist: "AurosonMusic", StreamURL: "https://example.com/t1", IsLive: false},
			{ID: "t2", Name: "Heat Wave", Artist: "AvapXia", StreamURL: "https://example.com/t2", IsLive: false},
		},
	})
	if app.customPlaylistName != "Lofi" || len(app.items) != 2 {
		t.Fatalf("expected 2 tracks loaded into Lofi playlist, name=%q count=%d", app.customPlaylistName, len(app.items))
	}
	if out := app.View(); !strings.Contains(out, "Chill LoFi Beat") || !strings.Contains(out, "Heat Wave") {
		t.Fatalf("expected track titles rendered in main playlist view, got:\n%s", out)
	}

	// Tab returns to library tabs and separates sources.
	app.Update(tea.KeyMsg{Type: tea.KeyTab}) // All
	if len(app.items) != 2 || app.customPlaylistName != "" {
		t.Fatalf("expected Tab to return to All library (2 items), got %d name=%q", len(app.items), app.customPlaylistName)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyTab}) // Local
	if len(app.items) != 1 || app.items[0].ID != "loc_1" {
		t.Fatalf("expected Local tab to contain only local track, got %+v", app.items)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyTab}) // YouTube
	if len(app.items) != 1 || app.items[0].ID != "yt_1" {
		t.Fatalf("expected YouTube tab to contain only youtube track, got %+v", app.items)
	}

	// Toggle shuffle ('z') shows clear notice.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if !app.shuffle || !strings.Contains(app.statusNotice, "shuffle: ON") {
		t.Fatalf("expected shuffle ON notice, shuffle=%v notice=%q", app.shuffle, app.statusNotice)
	}
}

func TestSaveRadioPlaylistStationPersistsTracks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lofi/tracks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{"id": "t1", "title": "Midnight Tape", "artist": "Beatmaker", "url": "/audio/1.mp3"},
					{"id": "t2", "title": "Rain Loop", "artist": "Auroson", "url": "/audio/2.mp3"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(Options{
		Config: config.Default(),
		Store:  store,
		Radio:  provider.NewRadioProvider([]string{srv.URL}),
	})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	playlistStation := provider.RadioStation{
		ID:          "lofi",
		Name:        "Lofi",
		StreamURL:   "https://radio.example.com/lofi/stream",
		TracksURL:   srv.URL + "/lofi/tracks",
		TrackCount:  2,
		ServerURL:   srv.URL,
		Description: "Lofi 24/7",
	}
	app.Update(radioStationsMsg{heading: "Custom", stations: []provider.RadioStation{playlistStation}})

	// 's' on a playlist station saves every track as a persistent playlist.
	_, saveCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if saveCmd == nil {
		t.Fatalf("expected save playlist command")
	}
	app.Update(saveCmd())

	ctx := context.Background()
	pls, err := store.ListPlaylists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pls) != 1 || pls[0].Name != "Lofi" || pls[0].ItemCount != 2 {
		t.Fatalf("expected persistent Lofi playlist with 2 tracks, got %+v err=%v", pls, err)
	}
	plItems, err := store.ListPlaylistItems(ctx, pls[0].ID)
	if err != nil || len(plItems) != 2 || plItems[0].Title != "Midnight Tape" || plItems[1].Title != "Rain Loop" {
		t.Fatalf("expected playlist tracks in order, got %+v err=%v", plItems, err)
	}
	if !strings.Contains(app.statusNotice, "saved playlist: Lofi (2)") {
		t.Fatalf("expected saved playlist notice, got %q", app.statusNotice)
	}
	lib, err := store.ListMediaItems(ctx)
	if err != nil || len(lib) != 2 {
		t.Fatalf("expected tracks in library without the station placeholder, got %+v err=%v", lib, err)
	}

	// Saving the same playlist station again must not duplicate the playlist.
	_, saveCmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if saveCmd == nil {
		t.Fatalf("expected save playlist command on repeat")
	}
	app.Update(saveCmd())
	pls, err = store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].ItemCount != 2 {
		t.Fatalf("expected repeat save to keep one playlist with 2 tracks, got %+v err=%v", pls, err)
	}

	// Live stations still save as a single radio item.
	liveStation := provider.RadioStation{
		ID:        "live_lofi",
		Name:      "Chill Lofi 24/7",
		StreamURL: "https://stream.example.com/live.mp3",
		IsLive:    true,
	}
	app.Update(radioStationsMsg{heading: "Lofi", stations: []provider.RadioStation{liveStation}})
	_, saveCmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if saveCmd == nil {
		t.Fatalf("expected save radio command for live station")
	}
	app.Update(saveCmd())
	pls, err = store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 {
		t.Fatalf("expected live station save to keep playlists unchanged, got %+v err=%v", pls, err)
	}
	lib, err = store.ListMediaItems(ctx)
	if err != nil || len(lib) != 3 {
		t.Fatalf("expected live station saved as single library item, got %+v err=%v", lib, err)
	}

	// Individual playlist tracks still save as a single library item.
	app.Update(radioTracksMsg{
		heading: "Lofi",
		tracks: []provider.RadioStation{
			{ID: "rad_single", Name: "Single Track", Artist: "Someone", StreamURL: "https://example.com/single.mp3"},
		},
	})
	_, saveCmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if saveCmd == nil {
		t.Fatalf("expected save radio command for individual track")
	}
	app.Update(saveCmd())
	pls, err = store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 {
		t.Fatalf("expected track save to keep playlists unchanged, got %+v err=%v", pls, err)
	}
	lib, err = store.ListMediaItems(ctx)
	if err != nil || len(lib) != 4 {
		t.Fatalf("expected single track saved to library, got %+v err=%v", lib, err)
	}
}

func TestDynamicControlsHelpAndQueueFilter(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Player: mp,
	})
	app.width = 120
	app.height = 30
	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "t1", SourceType: "local", SourceURI: "/tmp/a.mp3", MediaKind: "music", Title: "Morning Coffee"},
			{ID: "t2", SourceType: "local", SourceURI: "/tmp/b.mp3", MediaKind: "music", Title: "Midnight Rain"},
		},
	})

	// Stopped footer shows play hint.
	if out := app.View(); !strings.Contains(out, "↵ play") || !strings.Contains(out, "? help") {
		t.Fatalf("expected stopped footer controls, got:\n%s", out)
	}

	// Filter with '/' to isolate second track, keep filter, then Enter to play real index 1.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "rain" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // exit filter typing, keep filter
	if app.queueFilter != "rain" || app.queueFiltering {
		t.Fatalf("expected active filter 'rain', got filter=%q typing=%v", app.queueFilter, app.queueFiltering)
	}
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if playCmd == nil {
		t.Fatalf("expected play cmd for filtered track")
	}
	runCmd := func(c tea.Cmd) {
		if c == nil {
			return
		}
		m := c()
		if batch, ok := m.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					app.Update(sub())
				}
			}
			return
		}
		app.Update(m)
	}
	runCmd(playCmd)
	if app.playingItem == nil || app.playingItem.ID != "t2" {
		t.Fatalf("expected filtered track t2 playing, got %+v", app.playingItem)
	}

	// Clear filter with Esc.
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.queueFilter != "" {
		t.Fatalf("expected Esc to clear queue filter, got %q", app.queueFilter)
	}

	// While playing normal track, footer switches to playback controls.
	app.statusNotice = ""
	if out := app.View(); !strings.Contains(out, "␣ pause") || !strings.Contains(out, "n/N skip") || !strings.Contains(out, "s shf") {
		t.Fatalf("expected playing footer controls, got:\n%s", out)
	}

	// Paused switches to resume hint.
	mp.status.State = audio.StatePaused
	if out := app.View(); !strings.Contains(out, "␣ resume") {
		t.Fatalf("expected paused footer controls, got:\n%s", out)
	}

	// Live radio hides seek/skip controls.
	mp.status.State = audio.StatePlaying
	live := db.MediaItem{ID: "r1", SourceType: "radio", SourceURI: "https://example.com/live", TagsJSON: `["radio","live"]`}
	app.playingItem = &live
	if out := app.View(); strings.Contains(out, "←→ seek") || strings.Contains(out, "n/N skip") {
		t.Fatalf("expected live radio footer to omit seek/skip, got:\n%s", out)
	}

	// '?' opens full shortcuts help overlay; down/up scroll works; Esc closes it.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if app.overlay != OverlayHelp {
		t.Fatalf("expected OverlayHelp on '?'")
	}
	if out := app.View(); !strings.Contains(out, "KEYBOARD SHORTCUTS") {
		t.Fatalf("expected help overlay contents, got:\n%s", out)
	}
	app.height = 20 // force scrollable help viewport
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.helpScroll != 1 {
		t.Fatalf("expected helpScroll=1 after KeyDown, got %d", app.helpScroll)
	}
	outScrolled := app.View()
	if !strings.Contains(outScrolled, "scroll") {
		t.Fatalf("expected scroll indicator in small help view, got:\n%s", outScrolled)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyUp})
	if app.helpScroll != 0 {
		t.Fatalf("expected helpScroll=0 after KeyUp, got %d", app.helpScroll)
	}
	app.height = 30
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.overlay != OverlayNone {
		t.Fatalf("expected Esc to close OverlayHelp")
	}

	// Switch to Driver's High and open 'c' to verify mode-aware config fields.
	app.vis.Mode = VisDriversHigh
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if out := app.View(); !strings.Contains(out, "Sun Style") || !strings.Contains(out, "Skyline") || !strings.Contains(out, "Palette") {
		t.Fatalf("expected Driver's High config options in overlay, got:\n%s", out)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown})  // Sun Style
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // striped -> solid
	if app.cfg.Visualizer.DriversHigh.SunStyle != "solid" {
		t.Fatalf("expected live preview to set sun_style='solid', got %q", app.cfg.Visualizer.DriversHigh.SunStyle)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.cfg.Visualizer.DriversHigh.SunStyle != "striped" {
		t.Fatalf("expected Esc to revert sun_style to 'striped', got %q", app.cfg.Visualizer.DriversHigh.SunStyle)
	}

	// Verify every other visualizer shows its own dedicated fields in 'c'.
	cases := []struct {
		mode VisMode
		want string
	}{
		{VisArcEnCiel, "Camera"},
		{VisBebop, "Source"},
		{VisCava, "Monstercat"},
		{VisHyperspace, "Core Glow"},
		{VisDriversHigh, "Skyline"},
		{VisPodcastScope, "Stereo"},
		{VisRooftop, "Clouds"},
	}
	for _, tc := range cases {
		app.vis.Mode = tc.mode
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
		if out := app.View(); !strings.Contains(out, tc.want) {
			t.Fatalf("mode %s: expected overlay field %q, got:\n%s", tc.mode, tc.want, out)
		}
		app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	}
}

func TestBlock1MuteSleepRemovePersistAndExternalThemes(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	themesDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	customTheme := `
name = "omarchy-custom"
accent = "#ff79c6"
`
	if err := os.WriteFile(filepath.Join(themesDir, "omarchy.toml"), []byte(customTheme), 0o644); err != nil {
		t.Fatal(err)
	}
	// Invalid TOML file must be ignored safely.
	_ = os.WriteFile(filepath.Join(themesDir, "broken.toml"), []byte("[[[invalid"), 0o644)

	mp := newMockPlayer()
	cfg := config.Default()
	cfg.Player.Theme = "omarchy-custom"
	app := NewApp(Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Player:     mp,
		ThemesDir:  themesDir,
	})
	if app.theme.Name != "omarchy-custom" || len(app.themes) != len(Themes)+1 {
		t.Fatalf("expected external theme loaded, active=%q total=%d", app.theme.Name, len(app.themes))
	}

	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "t1", SourceType: "local", SourceURI: "/tmp/a.mp3", MediaKind: "music", Title: "One", DurationSec: 120},
			{ID: "t2", SourceType: "local", SourceURI: "/tmp/b.mp3", MediaKind: "music", Title: "Two", DurationSec: 120},
		},
	})

	// Mute / Unmute ('m') restores previous volume.
	mp.status.Volume = 0.75
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if !app.muted || mp.status.Volume != 0 {
		t.Fatalf("expected muted at 0, muted=%v vol=%.2f", app.muted, mp.status.Volume)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if app.muted || mp.status.Volume != 0.75 {
		t.Fatalf("expected unmuted back to 0.75, muted=%v vol=%.2f", app.muted, mp.status.Volume)
	}

	// Sleep timer ('S') cycles and expires by pausing playback.
	mp.status.State = audio.StatePlaying
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'S'}})
	if app.sleepEndAt.IsZero() || !strings.Contains(app.statusNotice, "15m") {
		t.Fatalf("expected 15m sleep timer, end=%v notice=%q", app.sleepEndAt, app.statusNotice)
	}
	app.sleepEndAt = time.Now().Add(-time.Second)
	app.checkSleepTimer()
	if mp.status.State != audio.StatePaused || !app.sleepEndAt.IsZero() {
		t.Fatalf("expected sleep timer expiry to pause playback, state=%v", mp.status.State)
	}

	// Shuffle + Repeat persist to config.toml.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if !loaded.Player.Shuffle || loaded.Player.Repeat != "all" || loaded.Player.Theme != "omarchy-custom" {
		t.Fatalf("expected persisted state, got %+v", loaded.Player)
	}

	// Toggle shuffle back off to restore deterministic [t1, t2] order before testing delete.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	// Mouse wheel moves cursor; 'x' removes selected track.
	app.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if app.cursor != 1 {
		t.Fatalf("expected wheel down to move cursor to 1, got %d", app.cursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if len(app.items) != 1 || app.items[0].ID != "t1" {
		t.Fatalf("expected t2 removed leaving t1, got %+v", app.items)
	}

	// 10-band EQ overlay ('e'): cycle preset, save, and verify config + player sync.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if app.overlay != OverlayEQ {
		t.Fatalf("expected OverlayEQ after 'e'")
	}
	if out := app.View(); !strings.Contains(out, "10-BAND EQUALIZER") {
		t.Fatalf("expected EQ view, got:\n%s", out)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}) // flat -> lofi-warm
	if !mp.eqEnabled || app.eqModal.Preset != "lofi-warm" {
		t.Fatalf("expected lofi-warm EQ applied live, enabled=%v preset=%q", mp.eqEnabled, app.eqModal.Preset)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.overlay != OverlayNone || !app.cfg.Audio.EQ.Enabled {
		t.Fatalf("expected EQ saved and closed")
	}
	reloaded, err := config.Load(cfgPath)
	if err != nil || !reloaded.Audio.EQ.Enabled || reloaded.Audio.EQ.Preset != "lofi-warm" {
		t.Fatalf("expected EQ persisted to config.toml, got %+v err=%v", reloaded.Audio.EQ, err)
	}
}

func TestBlock3FavoritesHistoryAndPlaylists(t *testing.T) {
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	item := db.MediaItem{ID: "loc_1", SourceType: "local", SourceURI: "/tmp/lofi.flac", MediaKind: "music", Title: "Warm Tape", Artist: "Beats", DurationSec: 120}
	if err := store.UpsertMediaItem(ctx, item); err != nil {
		t.Fatal(err)
	}

	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Store:  store,
		Player: mp,
	})
	app.Update(app.loadLibraryCmd("")())

	// Toggle favorite ('f') and check Favorites tab.
	_, favCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if favCmd != nil {
		app.Update(favCmd())
	}
	if !app.items[0].IsFavorite {
		t.Fatalf("expected item favorited")
	}
	app.sourceTab = 5 // Favorites
	app.applySourceTab()
	if len(app.items) != 1 || app.items[0].ID != "loc_1" {
		t.Fatalf("expected Favorites tab to include loc_1, got %+v", app.items)
	}
	if out := app.View(); !strings.Contains(out, "♥") {
		t.Fatalf("expected heart badge in Favorites view, got:\n%s", out)
	}

	// Play track to record history and check Recent tab.
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if playCmd != nil {
		playCmd()
	}
	app.sourceTab = 6 // Recent
	app.applySourceTab()
	if len(app.items) != 1 || app.items[0].PlayCount != 1 {
		t.Fatalf("expected Recent tab to show loc_1 with play_count=1, got %+v", app.items)
	}

	// Open Playlists ('p'), create playlist, add current track, and open it.
	_, listCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if app.overlay != OverlayPlaylists || listCmd == nil {
		t.Fatalf("expected OverlayPlaylists after 'p'")
	}
	app.Update(listCmd())

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	for _, r := range "Focus" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, createCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if createCmd == nil {
		t.Fatalf("expected create playlist cmd")
	}
	app.Update(createCmd())

	_, addCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if addCmd == nil {
		t.Fatalf("expected add-to-playlist cmd")
	}
	app.Update(addCmd())

	_, openCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if openCmd == nil {
		t.Fatalf("expected open playlist cmd")
	}
	app.Update(openCmd())
	if app.customPlaylistName != "Focus" || len(app.items) != 1 || app.items[0].ID != "loc_1" {
		t.Fatalf("expected Focus playlist loaded with loc_1, name=%q items=%+v", app.customPlaylistName, app.items)
	}
}

func TestAutoMonitorStartsOnInitAndResumesAfterQueueEnd(t *testing.T) {
	mp := newMockPlayer()
	cfg := config.Default()
	cfg.Player.AutoMonitor = true

	app := NewApp(Options{
		Config: cfg,
		Player: mp,
	})
	_ = app.Init()
	if !mp.monitor || mp.status.State != audio.StateMonitor {
		t.Fatalf("expected auto monitor to start on Init, monitor=%v state=%v", mp.monitor, mp.status.State)
	}

	// Playing a track switches seamlessly from monitor to track playback.
	app.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "t1", SourceType: "local", SourceURI: "/tmp/a.mp3", MediaKind: "music", Title: "Song A"},
		},
	})
	mp.monitor = false
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m := playCmd(); m != nil {
		if batch, ok := m.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					app.Update(sub())
				}
			}
		}
	}
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("expected track playing after Enter, got %v", mp.status.State)
	}

	// Ending the queue with repeat=off returns automatically to system monitor.
	app.Update(TrackEndedMsg{})
	if !mp.monitor || mp.status.State != audio.StateMonitor {
		t.Fatalf("expected auto monitor to resume after queue ends, monitor=%v state=%v", mp.monitor, mp.status.State)
	}

	// Pressing 'M' manually disables auto monitor.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	if mp.monitor || !app.autoMonitorOff {
		t.Fatalf("expected 'M' to turn auto monitor off, monitor=%v off=%v", mp.monitor, app.autoMonitorOff)
	}
}

func TestPlayingTrackFollowAndIndicator(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{Config: config.Default(), Player: mp})
	app.width = 100
	app.height = 24
	items := make([]db.MediaItem, 20)
	for i := range items {
		id := fmt.Sprintf("trk-%02d", i+1)
		items[i] = db.MediaItem{ID: id, SourceType: "local", SourceURI: "/tmp/" + id, MediaKind: "music", Title: id}
	}
	app.Update(libraryLoadedMsg{items: items})
	app.startTrackAt(0)

	// Browse freely down to item 15 while track 1 plays; header still shows ▶ #1.
	app.cursor = 14
	if out := app.View(); !strings.Contains(out, "▶ #1") {
		t.Fatalf("expected playing track indicator in queue header, got:\n%s", out)
	}

	// Advancing to next track moves cursor to track 2 (following playback automatically).
	app.playNextTrack()
	if app.playingIdx != 1 || app.cursor != 1 {
		t.Fatalf("expected cursor to follow next playing track (1), got playingIdx=%d cursor=%d", app.playingIdx, app.cursor)
	}

	// When actively typing a queue filter, advancing does not hijack filter cursor.
	app.queueFiltering = true
	app.cursor = 0
	app.playNextTrack()
	if app.playingIdx != 2 || app.cursor != 0 {
		t.Fatalf("expected filter typing to keep cursor at 0, got playingIdx=%d cursor=%d", app.playingIdx, app.cursor)
	}
}

func TestCheckPlaybackStallReconnectsOnce(t *testing.T) {
	mp := newMockPlayer()
	mp.status = audio.Status{
		State:       audio.StatePlaying,
		Source:      "https://example.test/track.mp3",
		PositionSec: 34,
		Speed:       1.0,
		Volume:      1.0,
		Stalled:     true,
	}
	app := NewApp(Options{Config: config.Default(), Player: mp})
	it := db.MediaItem{ID: "rad_1", SourceType: "radio", SourceURI: mp.status.Source, TagsJSON: `["radio","track"]`, Title: "Pixel Dreams"}
	app.playingItem = &it

	app.checkPlaybackStall()
	if !strings.Contains(app.statusNotice, "reconnecting") || app.stallRetriedID != "rad_1" {
		t.Fatalf("expected single auto-reconnect notice, got %q retried=%q", app.statusNotice, app.stallRetriedID)
	}

	app.checkPlaybackStall()
	if !strings.Contains(app.statusNotice, "press Enter") {
		t.Fatalf("expected retry hint after second stall without loop, got %q", app.statusNotice)
	}
}

func TestHeaderMonitorNoticeAndVisibleShuffleRestore(t *testing.T) {
	mp := newMockPlayer()
	mp.status.State = audio.StateMonitor
	app := NewApp(Options{Config: config.Default(), Player: mp})
	app.width = 110
	app.height = 30

	if out := app.View(); !strings.Contains(out, "PC AUDIO") || !strings.Contains(out, "bars follow system output") {
		t.Fatalf("expected clear monitor explanation in header, got:\n%s", out)
	}

	// Build a 10-track list, pin track 2 while playing, shuffle, verify pinned at 0, then restore.
	items := make([]db.MediaItem, 10)
	for i := range items {
		items[i] = db.MediaItem{ID: string(rune('a' + i)), SourceType: "local", SourceURI: "/tmp/" + string(rune('a'+i)), MediaKind: "music", Title: "Track " + string(rune('A'+i))}
	}
	app.Update(libraryLoadedMsg{items: items})
	playing := items[2]
	app.playingItem = &playing
	app.playingIdx = 2

	app.setShuffle(true)
	if !app.shuffle || app.items[0].ID != playing.ID || app.playingIdx != 0 {
		t.Fatalf("expected playing track pinned at index 0 after shuffle, got idx=%d first=%s", app.playingIdx, app.items[0].ID)
	}
	if len(app.unshuffledItems) != 10 {
		t.Fatalf("expected original order saved, got %d", len(app.unshuffledItems))
	}

	// Turning shuffle off restores exact original order and playingIdx.
	app.setShuffle(false)
	if app.shuffle || app.items[2].ID != playing.ID || app.playingIdx != 2 {
		t.Fatalf("expected original order restored with playingIdx=2, got idx=%d item[2]=%s", app.playingIdx, app.items[2].ID)
	}

	// Opening a saved playlist with shuffle ON shuffles it and keeps its own unshuffled order.
	app.setShuffle(true)
	plItems := make([]db.MediaItem, 12)
	for i := range plItems {
		id := fmt.Sprintf("pl-%02d", i)
		plItems[i] = db.MediaItem{ID: id, SourceType: "radio", SourceURI: "https://example.test/" + id, MediaKind: "music", Title: id}
	}
	app.Update(playlistItemsLoadedMsg{id: "pl-1", name: "My Mix", items: plItems})
	if len(app.unshuffledItems) != len(plItems) || app.unshuffledItems[0].ID != plItems[0].ID {
		t.Fatalf("expected saved playlist original order tracked in unshuffledItems, got len=%d", len(app.unshuffledItems))
	}
	shuffledDiffers := false
	for i := range plItems {
		if app.items[i].ID != plItems[i].ID {
			shuffledDiffers = true
			break
		}
	}
	if !shuffledDiffers {
		t.Fatalf("expected saved playlist to be shuffled on open when shuffle is ON")
	}
	// Turning shuffle off restores the playlist (not the previous library tab).
	app.setShuffle(false)
	if len(app.items) != len(plItems) || app.items[0].ID != plItems[0].ID || app.items[len(plItems)-1].ID != plItems[len(plItems)-1].ID {
		t.Fatalf("expected shuffle OFF to restore saved playlist order, got first=%s len=%d", app.items[0].ID, len(app.items))
	}

	// Loading a radio playlist with shuffle ON must not always pin track 0.
	app.setShuffle(true)
	tracks := make([]provider.RadioStation, 20)
	for i := range tracks {
		id := fmt.Sprintf("tr-%02d", i)
		tracks[i] = provider.RadioStation{ID: id, Name: id, StreamURL: "https://example.test/" + id + ".mp3"}
	}
	firstChanged := false
	for range 12 {
		app.Update(radioTracksMsg{heading: "Lofi", tracks: tracks, loadPlaylist: true})
		if app.items[0].Title != tracks[0].Name {
			firstChanged = true
			break
		}
	}
	if !firstChanged {
		t.Fatalf("expected radio playlist load with shuffle ON to shuffle track 0 as well")
	}

	// Verify default_tab = "music" filters out podcasts and live radio.
	musicCfg := config.Default()
	musicCfg.Player.DefaultTab = "music"
	app2 := NewApp(Options{Config: musicCfg, Player: newMockPlayer()})
	app2.Update(libraryLoadedMsg{
		items: []db.MediaItem{
			{ID: "m1", SourceType: "local", MediaKind: "music", Title: "Beat"},
			{ID: "p1", SourceType: "rss", MediaKind: "spoken", Title: "Podcast"},
			{ID: "r1", SourceType: "radio", MediaKind: "music", TagsJSON: `["radio","live"]`, Title: "Live FM"},
		},
	})
	if len(app2.items) != 1 || app2.items[0].ID != "m1" {
		t.Fatalf("expected Music tab to keep only m1, got %+v", app2.items)
	}
	// Empty optional tabs (YouTube, Favorites, Recent) are hidden; populated ones stay visible.
	visTabs := app2.visibleSourceTabs()
	for _, idx := range visTabs {
		if sourceTabs[idx].sourceType == "youtube" || sourceTabs[idx].sourceType == "fav" || sourceTabs[idx].sourceType == "recent" {
			t.Fatalf("expected empty optional tab %q hidden, got visible=%v", sourceTabs[idx].label, visTabs)
		}
	}
}

func runAppCmd(app *App, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				app.Update(sub())
			}
		}
		return
	}
	app.Update(msg)
}

func TestPlaylistsRenameSaveQueueBulkAddAndReorder(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	items := []db.MediaItem{
		{ID: "t1", SourceType: "local", SourceURI: "/tmp/t1.mp3", MediaKind: "music", Title: "One", DurationSec: 60},
		{ID: "t2", SourceType: "local", SourceURI: "/tmp/t2.mp3", MediaKind: "music", Title: "Two", DurationSec: 60},
	}
	for _, item := range items {
		if err := store.UpsertMediaItem(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	targetID := provider.DeterministicID("pl", "Target")
	if err := store.CreatePlaylist(ctx, targetID, "Target"); err != nil {
		t.Fatal(err)
	}

	app := NewApp(Options{Config: config.Default(), Store: store, Player: newMockPlayer()})
	app.Update(libraryLoadedMsg{items: items})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	runAppCmd(app, cmd)

	// 'A' bulk-adds the whole active queue to the selected playlist.
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd == nil {
		t.Fatalf("expected add-queue command")
	}
	runAppCmd(app, cmd)
	targetItems, err := store.ListPlaylistItems(ctx, targetID)
	if err != nil || len(targetItems) != 2 {
		t.Fatalf("expected queue bulk-added to Target, got %+v err=%v", targetItems, err)
	}

	// 's' saves the active queue as a new playlist.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected save-queue command")
	}
	runAppCmd(app, cmd)
	pls, err := store.ListPlaylists(ctx)
	if err != nil || len(pls) != 2 {
		t.Fatalf("expected Queue and Target playlists, got %+v err=%v", pls, err)
	}

	// Rename Target to Renamed.
	for i, pl := range app.playlistsModal.Playlists {
		if pl.Name == "Target" {
			app.playlistsModal.Cursor = i
		}
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	for range len("Target") {
		app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	for _, r := range "Renamed" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected rename command")
	}
	runAppCmd(app, cmd)
	pls, err = store.ListPlaylists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var renamedID string
	for _, pl := range pls {
		if pl.Name == "Renamed" {
			renamedID = pl.ID
		}
	}
	if renamedID != targetID {
		t.Fatalf("expected Target to be renamed, got %+v", pls)
	}

	// J reorders the first item down inside an opened saved playlist.
	app.customPlaylistID = renamedID
	app.customPlaylistName = "Renamed"
	app.items = append([]db.MediaItem(nil), items...)
	app.cursor = 0
	app.overlay = OverlayNone
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'J'}})
	if cmd == nil {
		t.Fatalf("expected reorder command")
	}
	runAppCmd(app, cmd)
	reordered, err := store.ListPlaylistItems(ctx, renamedID)
	if err != nil || len(reordered) != 2 || reordered[0].ID != "t2" || reordered[1].ID != "t1" {
		t.Fatalf("expected reordered playlist [t2 t1], got %+v err=%v", reordered, err)
	}

	// H moves selected track straight to #1; G moves it to the end.
	app.cursor = 1
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
	runAppCmd(app, cmd)
	if app.cursor != 0 || app.items[0].ID != "t1" {
		t.Fatalf("expected 'H' to move t1 to #1, got cursor=%d first=%s", app.cursor, app.items[0].ID)
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	runAppCmd(app, cmd)
	if app.cursor != 1 || app.items[1].ID != "t1" {
		t.Fatalf("expected 'G' to move t1 to end, got cursor=%d last=%s", app.cursor, app.items[1].ID)
	}

	// Esc exits saved/radio playlist straight back to the main library (no radio loop trap).
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.overlay != OverlayNone || app.customPlaylistName != "" || app.customPlaylistID != "" {
		t.Fatalf("expected Esc to exit playlist back to library home, got overlay=%v name=%q id=%q", app.overlay, app.customPlaylistName, app.customPlaylistID)
	}
}

func TestSettingsOverlayPersistsAndAppliesAudio(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("# keep this comment\nunknown_key = \"keep\"\n[player]\n  theme = \"default\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mp := newMockPlayer()
	app := NewApp(Options{ConfigPath: cfgPath, Config: config.Default(), Player: mp})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{','}})
	if app.overlay != OverlaySettings {
		t.Fatalf("expected settings overlay")
	}
	find := func(label string) int {
		for i, f := range app.settingsFields() {
			if f.label == label {
				return i
			}
		}
		t.Fatalf("settings field %q not found on tab %d", label, app.settingsTab)
		return -1
	}

	// Switch to Sources tab (3) for Subsonic URL.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	app.settingsCursor = find("Subsonic URL")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, r := range "http://sub.example" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// Switch to Audio tab (2) for Normalize enabled and Crossfade seconds.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	app.settingsCursor = find("Normalize enabled")
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	app.settingsCursor = find("Crossfade seconds")
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if app.overlay != OverlayNone {
		t.Fatalf("expected settings overlay closed after save")
	}
	if mp.crossfade != 2 || !mp.normCfg.Enabled {
		t.Fatalf("expected audio settings applied, crossfade=%d norm=%+v", mp.crossfade, mp.normCfg)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# keep this comment") || !strings.Contains(string(data), "unknown_key = \"keep\"") {
		t.Fatalf("settings save lost comments/unknown keys:\n%s", data)
	}
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Subsonic.URL != "http://sub.example" || !loaded.Audio.Normalize.Enabled || loaded.Audio.CrossfadeSec != 2 {
		t.Fatalf("unexpected persisted settings: subsonic=%+v audio=%+v", loaded.Subsonic, loaded.Audio)
	}
	if cmd != nil {
		runAppCmd(app, cmd)
	}
}

func TestSyncServersFromTUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/getPlaylists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"playlists": map[string]any{
						"playlist": []map[string]any{{"id": "pl1", "name": "Jazz", "songCount": 2}},
					},
				},
			})
		case "/rest/getPlaylist":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"playlist": map[string]any{
						"id":   "pl1",
						"name": "Jazz",
						"entry": []map[string]any{
							{"id": "1", "title": "Blue", "artist": "Miles", "duration": 100},
							{"id": "2", "title": "Green", "artist": "Miles", "duration": 200},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("TEST_SUB_PW", "secret")
	cfg := config.Default()
	cfg.Subsonic = config.SubsonicConfig{URL: srv.URL, Username: "me", PasswordEnv: "TEST_SUB_PW"}
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(Options{Config: cfg, Store: store, Player: newMockPlayer()})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatalf("expected sync command")
	}
	msg := cmd()
	_, refresh := app.Update(msg)
	if refresh != nil {
		app.Update(refresh())
	}
	pls, err := store.ListPlaylists(context.Background())
	if err != nil || len(pls) != 1 || pls[0].Name != "Jazz" || pls[0].ItemCount != 2 {
		t.Fatalf("expected synced Jazz playlist, got %+v err=%v", pls, err)
	}
	if !strings.Contains(app.statusNotice, "sync: 1 playlist(s), 2 track(s)") {
		t.Fatalf("expected sync summary notice, got %q", app.statusNotice)
	}
}

func TestSettingsProviderValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/ping" {
			_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok"}})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("TEST_SUB_PW", "secret")
	t.Setenv("TEST_LB_TOKEN", "token")
	cfg := config.Default()
	cfg.Subsonic = config.SubsonicConfig{URL: srv.URL, Username: "me", PasswordEnv: "TEST_SUB_PW"}
	cfg.Scrobble = config.ScrobbleConfig{
		ListenBrainzEnabled:  true,
		ListenBrainzTokenEnv: "TEST_LB_TOKEN",
	}
	app := NewApp(Options{Config: cfg, Player: newMockPlayer()})
	msg := app.validateProvidersCmd()().(settingsValidatedMsg)
	if !strings.Contains(msg.summary, "subsonic ok") || !strings.Contains(msg.summary, "listenbrainz configured") {
		t.Fatalf("expected successful provider summary, got %+v", msg)
	}
	if len(msg.errors) != 0 {
		t.Fatalf("expected no validation errors, got %+v", msg)
	}
}

func TestPluginEventsEmittedByPlayback(t *testing.T) {
	pluginRoot := t.TempDir()
	pluginDir := filepath.Join(pluginRoot, "notify")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `name = "capture"
command = ["sh", "capture.sh"]
events = ["on_track_change", "on_play", "on_pause", "on_stop"]
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "capture.sh"), []byte("#!/bin/sh\ncat >> events.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mp := newMockPlayer()
	app := NewApp(Options{Config: config.Default(), Player: mp, Plugins: plugin.Load(pluginRoot)})
	app.Update(libraryLoadedMsg{items: []db.MediaItem{
		{ID: "t1", SourceType: "local", SourceURI: "/tmp/t1.mp3", MediaKind: "music", Title: "One", DurationSec: 60},
	}})
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runAppCmd(app, cmd)
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	app.Update(MPRISMsg{Action: mpris.ActionStop})

	eventsPath := filepath.Join(pluginDir, "events.log")
	deadline := time.Now().Add(3 * time.Second)
	var captured string
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(eventsPath)
		if err == nil {
			captured = string(data)
			if strings.Contains(captured, `"event":"on_track_change"`) &&
				strings.Count(captured, `"event":"on_play"`) >= 2 &&
				strings.Contains(captured, `"event":"on_pause"`) &&
				strings.Contains(captured, `"event":"on_stop"`) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, event := range []string{"on_track_change", "on_play", "on_pause", "on_stop"} {
		if !strings.Contains(captured, `"event":"`+event+`"`) {
			t.Fatalf("expected plugin event %s, captured:\n%s", event, captured)
		}
	}
	if strings.Count(captured, `"event":"on_play"`) < 2 {
		t.Fatalf("expected on_play for start and resume, captured:\n%s", captured)
	}
}

func TestMainFlowScanLibraryPlayFilterAndSaveQueue(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Morning Coffee.mp3", "Midnight Rain.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	local := &provider.LocalProvider{ProbeMetadata: false}
	items, err := local.ScanDirs(context.Background(), []string{dir})
	if err != nil || len(items) != 2 {
		t.Fatalf("local scan: items=%+v err=%v", items, err)
	}
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, item := range items {
		if err := store.UpsertMediaItem(context.Background(), item); err != nil {
			t.Fatal(err)
		}
	}
	mp := newMockPlayer()
	app := NewApp(Options{Config: config.Default(), Store: store, Player: mp})
	runAppCmd(app, app.loadLibraryCmd(""))
	if len(app.items) != 2 {
		t.Fatalf("expected 2 library items, got %+v", app.items)
	}
	_, playCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runAppCmd(app, playCmd)
	if mp.status.State != audio.StatePlaying || app.playingItem == nil {
		t.Fatalf("expected track playing from library")
	}

	// Filter the queue, keep the filter, then play the filtered item.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "rain" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.queueFilter != "rain" || app.queueFiltering {
		t.Fatalf("expected active filter 'rain', got %q typing=%v", app.queueFilter, app.queueFiltering)
	}
	_, playCmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runAppCmd(app, playCmd)
	if app.playingItem == nil || !strings.Contains(app.playingItem.Title, "Midnight Rain") {
		t.Fatalf("expected filtered track to play, got %+v", app.playingItem)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Save the active queue as a playlist.
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	runAppCmd(app, cmd)
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runAppCmd(app, cmd)
	pls, err := store.ListPlaylists(context.Background())
	if err != nil || len(pls) != 1 || pls[0].Name != "Queue" || pls[0].ItemCount != 2 {
		t.Fatalf("expected saved Queue playlist, got %+v err=%v", pls, err)
	}
}

func TestLibraryLoadedOpensImportedPlaylistAndFiltersByAlbum(t *testing.T) {
	allItems := []db.MediaItem{
		{ID: "yt_1", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=1", MediaKind: "music", Title: "Alpha", Artist: "A", Album: "Anime OPs"},
		{ID: "yt_2", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=2", MediaKind: "music", Title: "Beta", Artist: "B", Album: "City Pop"},
	}
	plItems := []db.MediaItem{allItems[0]}

	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	app.Update(libraryLoadedMsg{
		items:         allItems,
		playlistID:    "pl_yt_ops",
		playlistName:  "Anime OPs",
		playlistItems: plItems,
		notice:        "playlist saved: Anime OPs (1)",
	})
	if app.customPlaylistID != "pl_yt_ops" || app.customPlaylistName != "Anime OPs" {
		t.Fatalf("expected imported playlist opened, got id=%q name=%q", app.customPlaylistID, app.customPlaylistName)
	}
	if len(app.items) != 1 || app.items[0].ID != "yt_1" {
		t.Fatalf("expected only playlist items active, got %+v", app.items)
	}

	// Esc returns cleanly to the library view where '/' filters by Album (playlist name).
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.customPlaylistName != "" || len(app.items) != 2 {
		t.Fatalf("expected Esc to return to library (2 items), got name=%q len=%d", app.customPlaylistName, len(app.items))
	}
	app.queueFilter = "city pop"
	vis := app.visibleItemIndices()
	if len(vis) != 1 || app.items[vis[0]].ID != "yt_2" {
		t.Fatalf("expected '/' filter to match Album 'City Pop', got %v", vis)
	}
}

func TestFullscreenHUDShowsTrackAndTogglesWithI(t *testing.T) {
	mp := newMockPlayer()
	mp.status.State = audio.StatePlaying
	mp.status.PositionSec = 83
	mp.status.Volume = 0.45

	app := NewApp(Options{Config: config.Default(), Player: mp, StartFullscreen: true})
	app.width = 100
	app.height = 24
	app.playingItem = &db.MediaItem{
		ID:          "yt_dh",
		SourceType:  "youtube",
		Title:       "Driver's High",
		Artist:      "L'Arc~en~Ciel",
		DurationSec: 250,
		IsFavorite:  true,
	}

	view := app.View()
	lines := strings.Split(view, "\n")
	if len(lines) != 24 {
		t.Fatalf("expected 24 fullscreen lines with HUD, got %d", len(lines))
	}
	if !strings.Contains(view, "L'Arc~en~Ciel — Driver's High") || !strings.Contains(view, "♥") || !strings.Contains(view, "04:10") {
		t.Fatalf("expected fullscreen HUD to show track, favorite, and duration, got:\n%s", lines[len(lines)-1])
	}

	// 'i' hides the HUD cleanly while keeping exact terminal height.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if !app.fullscreenHideHUD {
		t.Fatalf("expected fullscreenHideHUD=true after pressing 'i'")
	}
	viewHidden := app.View()
	if len(strings.Split(viewHidden, "\n")) != 24 {
		t.Fatalf("expected 24 fullscreen lines with HUD hidden")
	}
	if strings.Contains(viewHidden, "Driver's High") {
		t.Fatalf("expected HUD hidden after pressing 'i'")
	}

	// Pressing 'i' again brings the HUD back.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if app.fullscreenHideHUD || !strings.Contains(app.View(), "Driver's High") {
		t.Fatalf("expected HUD visible again after toggling 'i' twice")
	}
}

func TestYouTubeTabBrowsesPlaylistsSeparately(t *testing.T) {
	allItems := []db.MediaItem{
		{ID: "yt_1", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=1", MediaKind: "music", Title: "Fav One", Artist: "A", Album: "Favorites"},
		{ID: "yt_2", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=2", MediaKind: "music", Title: "Fav Two", Artist: "B", Album: "Favorites"},
		{ID: "yt_loose", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=3", MediaKind: "music", Title: "Loose Track", Artist: "C"},
	}
	ytPls := []db.Playlist{
		{ID: "pl_fav", Name: "Favorites", ItemCount: 2},
	}
	ytGrouped := map[string]bool{"yt_1": true, "yt_2": true}

	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	app.width = 100
	app.height = 24
	app.Update(libraryLoadedMsg{
		items:        allItems,
		ytPlaylists:  ytPls,
		ytGroupedIDs: ytGrouped,
	})

	// Switch to YouTube tab -> enters YouTube playlists index view.
	app.sourceTab = sourceTabIndex("youtube")
	app.applySourceTab()
	if !app.isYouTubeIndexView() {
		t.Fatalf("expected YouTube tab to show playlists index view")
	}
	cols := app.visibleYouTubeCollections()
	if len(cols) != 3 {
		t.Fatalf("expected 3 collections (Favorites, Other YouTube, All YouTube), got %+v", cols)
	}
	if cols[0].Name != "Favorites" || cols[0].Count != 2 {
		t.Fatalf("unexpected first collection: %+v", cols[0])
	}
	if cols[1].Kind != "ungrouped" || cols[1].Count != 1 {
		t.Fatalf("unexpected second collection: %+v", cols[1])
	}
	if cols[2].Kind != "all" || cols[2].Count != 3 {
		t.Fatalf("unexpected third collection: %+v", cols[2])
	}

	view := app.View()
	if !strings.Contains(view, "Favorites") || !strings.Contains(view, "Other YouTube") || !strings.Contains(view, "All YouTube") {
		t.Fatalf("expected rendered YouTube index to contain all collections, got:\n%s", view)
	}

	// Pressing 'x' or 'delete' on the index view must NOT delete any track.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	app.Update(tea.KeyMsg{Type: tea.KeyDelete})
	if len(app.library) != 3 {
		t.Fatalf("expected library untouched (3 items), got %d", len(app.library))
	}

	// Enter opens Favorites (2 items) with customPlaylistID set.
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.customPlaylistID != "pl_fav" || app.customPlaylistName != "Favorites" || len(app.items) != 2 {
		t.Fatalf("expected Favorites opened (2 items), got id=%q name=%q len=%d", app.customPlaylistID, app.customPlaylistName, len(app.items))
	}

	// Esc returns cleanly to the YouTube playlists index.
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !app.isYouTubeIndexView() {
		t.Fatalf("expected Esc to return to YouTube playlists index")
	}

	// Move down to Other YouTube (ungrouped) and press Enter -> opens 1 ungrouped item.
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.customPlaylistName != "Other YouTube" || len(app.items) != 1 || app.items[0].ID != "yt_loose" {
		t.Fatalf("expected Other YouTube opened (1 item yt_loose), got name=%q items=%+v", app.customPlaylistName, app.items)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !app.isYouTubeIndexView() {
		t.Fatalf("expected Esc from Other YouTube to return to index")
	}

	// Filtering with '/' inside the YouTube index filters by playlist name.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "other" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	filtered := app.visibleYouTubeCollections()
	if len(filtered) != 1 || filtered[0].Kind != "ungrouped" {
		t.Fatalf("expected filter 'other' to keep only Other YouTube, got %+v", filtered)
	}
}

func TestWideTwoColumnLayoutAndControlsPane(t *testing.T) {
	mp := newMockPlayer()
	mp.status.State = audio.StatePlaying
	mp.status.PositionSec = 45
	mp.status.Volume = 0.6

	items := []db.MediaItem{
		{ID: "t1", SourceType: "local", Title: "Alpha Track", Artist: "Artist A", DurationSec: 180},
		{ID: "t2", SourceType: "local", Title: "Beta Track", Artist: "Artist B", DurationSec: 210},
		{ID: "t3", SourceType: "local", Title: "Gamma Track", Artist: "Artist C", DurationSec: 240},
	}

	app := NewApp(Options{Config: config.Default(), Player: mp})
	app.width = 120
	app.height = 30
	app.library = items
	app.items = items
	app.playingIdx = 0
	app.playingItem = &items[0]

	view := app.View()
	for _, want := range []string{"Settings", "VOL", "EQ", "Up Next", "Artist B - Beta Track", "●"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected wide 2-column view to contain %q, got:\n%s", want, view)
		}
	}

	// 'o' switches the right column to INDEX / INGEST and TELEMETRY.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	cockpit := app.View()
	if !strings.Contains(cockpit, "INDEX / INGEST") || !strings.Contains(cockpit, "TELEMETRY") {
		t.Fatalf("expected wide cockpit view to show INDEX/TELEMETRY panels, got:\n%s", cockpit)
	}
}

func TestVisPickerLivePreviewRevertAndSave(t *testing.T) {
	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer(), StartVis: VisArcEnCiel})
	app.width = 100
	app.height = 24

	// 'w' opens the visualizer picker.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	if app.overlay != OverlayVisPicker {
		t.Fatalf("expected OverlayVisPicker after pressing w, got %v", app.overlay)
	}
	if !strings.Contains(app.View(), "Visualizers") {
		t.Fatalf("expected Visualizers header in picker view")
	}

	// Down previews next visualizer live; Esc reverts.
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	if app.vis.Mode != VisBebop {
		t.Fatalf("expected live preview VisBebop, got %v", app.vis.Mode)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.overlay != OverlayNone || app.vis.Mode != VisArcEnCiel {
		t.Fatalf("expected Esc to close picker and revert to VisArcEnCiel, got overlay=%v mode=%v", app.overlay, app.vis.Mode)
	}

	// Open again, move down twice (Cava), and Enter saves.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if app.overlay != OverlayNone || app.vis.Mode != VisCava || app.cfg.Visualizer.Mode != "cava" {
		t.Fatalf("expected Enter to save VisCava, got overlay=%v mode=%v cfg=%q", app.overlay, app.vis.Mode, app.cfg.Visualizer.Mode)
	}
}

func TestMarqueeScrollsLongTitle(t *testing.T) {
	short := marquee("Short", 12, 500)
	if short != "Short" {
		t.Fatalf("expected short title unchanged, got %q", short)
	}
	long := "A Very Long Podcast Episode Title About Go DSP"
	m0 := marquee(long, 16, 0)
	mLater := marquee(long, 16, 12*15)
	if len([]rune(m0)) != 16 || len([]rune(mLater)) != 16 {
		t.Fatalf("expected marquee output length 16, got %d and %d", len([]rune(m0)), len([]rune(mLater)))
	}
	if m0 == mLater {
		t.Fatalf("expected marquee to advance over ticks, both were %q", m0)
	}
}

func TestHelpOverlayDocumentsNewViewsAndLegend(t *testing.T) {
	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	all := strings.Join(app.helpLines(), "\n")
	for _, want := range []string{
		"Live-preview visualizer picker",
		"Settings & Up Next",
		"Index & Telemetry (Cockpit)",
		"Ask Ciel — local multi-turn RAG chat",
		"Track & Queue Icons Legend",
		"[IDX]",
		"◑",
		"✓",
		"♥",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("expected help overlay to contain %q", want)
		}
	}
}

func TestResumeAnyTrackWithEnterAndRestartWithZero(t *testing.T) {
	items := []db.MediaItem{
		{
			ID:              "loc_mix",
			SourceType:      "local",
			SourceURI:       "/tmp/mix.mp3",
			MediaKind:       "music",
			Title:           "Long Mix",
			Artist:          "DJ Test",
			DurationSec:     200,
			LastPositionSec: 65,
		},
	}

	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	app.width = 100
	app.height = 24
	app.library = items
	app.items = append([]db.MediaItem(nil), items...)

	if !canResumeItem(app.items[0]) {
		t.Fatalf("expected music track with saved position 65/200 to be resumable")
	}
	if !strings.Contains(app.View(), "◑") {
		t.Fatalf("expected View to show ◑ for resumable track")
	}

	extractResolved := func(cmd tea.Cmd) (streamResolvedMsg, bool) {
		msg := cmd()
		if res, ok := msg.(streamResolvedMsg); ok {
			return res, true
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub == nil {
					continue
				}
				if res, ok := sub().(streamResolvedMsg); ok {
					return res, true
				}
			}
		}
		return streamResolvedMsg{}, false
	}

	// Pressing Enter resumes automatically at 01:05.
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected playback command on Enter")
	}
	res, ok := extractResolved(cmd)
	if !ok {
		t.Fatalf("expected streamResolvedMsg from Enter command")
	}
	if res.startSec != 65 {
		t.Fatalf("expected resume startSec=65, got %d", res.startSec)
	}
	app.Update(res)
	if !strings.Contains(app.statusNotice, "resumed at 01:05") {
		t.Fatalf("expected statusNotice 'resumed at 01:05', got %q", app.statusNotice)
	}

	// Pressing '0' restarts from 00:00 and clears LastPositionSec.
	_, cmd0 := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'0'}})
	if cmd0 == nil {
		t.Fatalf("expected restart command on '0'")
	}
	res0, ok := extractResolved(cmd0)
	if !ok {
		t.Fatalf("expected streamResolvedMsg from '0' command")
	}
	if res0.startSec != 0 {
		t.Fatalf("expected restart startSec=0, got %d", res0.startSec)
	}
	if app.items[0].LastPositionSec != 0 || app.library[0].LastPositionSec != 0 {
		t.Fatalf("expected LastPositionSec cleared on restart, got items=%d lib=%d",
			app.items[0].LastPositionSec, app.library[0].LastPositionSec)
	}
}

func TestSettingsOverlayTabsRevertAndPlayerPreferences(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	cfgPath := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Player.Theme = "default"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}

	app := NewApp(Options{ConfigPath: cfgPath, Config: cfg, Player: newMockPlayer()})
	app.width = 120
	app.height = 36

	find := func(label string) int {
		for i, f := range app.settingsFields() {
			if f.label == label {
				return i
			}
		}
		t.Fatalf("settings field %q not found on tab %d", label, app.settingsTab)
		return -1
	}

	// Open settings, preview Theme + tweak Seek step, then Esc reverts both.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{','}})
	if app.settingsTab != 0 {
		t.Fatalf("expected initial settings tab 0, got %d", app.settingsTab)
	}
	app.settingsCursor = find("Theme")
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.theme.Name == "default" {
		t.Fatalf("expected live theme preview to change theme")
	}
	app.settingsCursor = find("Seek step")
	app.Update(tea.KeyMsg{Type: tea.KeyRight})
	if app.cfg.Player.SeekStepSec != 15 {
		t.Fatalf("expected SeekStepSec=15 after right, got %d", app.cfg.Player.SeekStepSec)
	}
	// Tab navigation check.
	app.Update(tea.KeyMsg{Type: tea.KeyTab})
	if app.settingsTab != 1 {
		t.Fatalf("expected tab=1 after Tab, got %d", app.settingsTab)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	if app.settingsTab != 3 {
		t.Fatalf("expected tab=3 after '4', got %d", app.settingsTab)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.overlay != OverlayNone || app.theme.Name != "default" || app.cfg.Player.SeekStepSec != 10 {
		t.Fatalf("expected Esc to revert theme and cfg, got overlay=%v theme=%q seek=%d",
			app.overlay, app.theme.Name, app.cfg.Player.SeekStepSec)
	}

	// Re-open, modify Player/Sources/AI fields, and save.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{','}})
	app.settingsCursor = find("Auto resume")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // spoken
	app.settingsCursor = find("Seek step")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // 15
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // 30
	app.settingsCursor = find("Default layout")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // cockpit
	app.settingsCursor = find("Show right panel")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // false
	app.settingsCursor = find("Fullscreen HUD")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // false
	app.settingsCursor = find("FPS")
	app.Update(tea.KeyMsg{Type: tea.KeyLeft}) // 30

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	app.settingsCursor = find("YouTube cookies")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // firefox
	app.settingsCursor = find("Local music dirs")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app.settingsInput = "~/Music, ~/Audio"
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app.settingsCursor = find("Custom radio servers")
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app.settingsInput = "https://radio.example"
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	app.settingsCursor = find("Whisper model")
	app.Update(tea.KeyMsg{Type: tea.KeyRight}) // small

	// Render check ensures settings_render.go works without panic.
	if rendered := app.renderSettings(80, 12); !strings.Contains(rendered, "[AI]") || !strings.Contains(rendered, "Whisper model") {
		t.Fatalf("expected AI tab rendered, got:\n%s", rendered)
	}

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Player.AutoResume != "spoken" || loaded.Player.SeekStepSec != 30 ||
		loaded.Player.DefaultLayout != "cockpit" || loaded.Player.ShowRightPanel ||
		loaded.Player.FullscreenHUD || loaded.Player.FPS != 30 {
		t.Fatalf("unexpected persisted player prefs: %+v", loaded.Player)
	}
	if loaded.YouTube.CookiesFrom != "firefox" || len(loaded.Radio.CustomServers) != 1 || loaded.Sidecar.WhisperModel != "small" {
		t.Fatalf("unexpected persisted sources/ai prefs: yt=%+v radio=%+v sidecar=%+v",
			loaded.YouTube, loaded.Radio, loaded.Sidecar)
	}
	if app.layout != LayoutCockpit || !app.fullscreenHideHUD || app.fps != 30 {
		t.Fatalf("expected live apply of layout/hud/fps, got layout=%v hideHUD=%v fps=%d",
			app.layout, app.fullscreenHideHUD, app.fps)
	}

	// shouldResumeItem honors all | spoken | off.
	music := db.MediaItem{ID: "m1", MediaKind: "music", DurationSec: 200, LastPositionSec: 60}
	spoken := db.MediaItem{ID: "s1", MediaKind: "spoken", DurationSec: 200, LastPositionSec: 60}
	app.cfg.Player.AutoResume = "all"
	if !app.shouldResumeItem(music) || !app.shouldResumeItem(spoken) {
		t.Fatalf("expected auto_resume=all to resume both music and spoken")
	}
	app.cfg.Player.AutoResume = "spoken"
	if app.shouldResumeItem(music) || !app.shouldResumeItem(spoken) {
		t.Fatalf("expected auto_resume=spoken to resume only spoken")
	}
	app.cfg.Player.AutoResume = "off"
	if app.shouldResumeItem(music) || app.shouldResumeItem(spoken) {
		t.Fatalf("expected auto_resume=off to disable resume")
	}

	// ShowRightPanel == false hides the right sidebar in wide compact mode, but cockpit keeps it.
	app.layout = LayoutCompact
	app.cfg.Player.ShowRightPanel = false
	app.overlay = OverlayNone
	if view := app.View(); strings.Contains(view, "Up Next") {
		t.Fatalf("expected right panel hidden in compact mode when show_right_panel=false")
	}
	app.layout = LayoutCockpit
	if view := app.View(); !strings.Contains(view, "INDEX / INGEST") {
		t.Fatalf("expected cockpit layout to still render side panels when show_right_panel=false")
	}
}

func TestQuitConfirmationAndCancel(t *testing.T) {
	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	app.width = 100
	app.height = 30

	// First 'q' in normal mode prompts instead of quitting.
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if !app.confirmQuit || cmd != nil {
		t.Fatalf("expected first 'q' to ask confirmation, got confirmQuit=%v cmd=%v", app.confirmQuit, cmd)
	}
	if view := app.View(); !strings.Contains(view, "Quit Ciel?") {
		t.Fatalf("expected footer quit confirmation prompt, got:\n%s", view)
	}

	// 'n' cancels confirmation.
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if app.confirmQuit || cmd != nil {
		t.Fatalf("expected 'n' to cancel quit confirmation, got confirmQuit=%v cmd=%v", app.confirmQuit, cmd)
	}

	// 'Esc' also cancels confirmation.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.confirmQuit || cmd != nil {
		t.Fatalf("expected Esc to cancel quit confirmation, got confirmQuit=%v cmd=%v", app.confirmQuit, cmd)
	}

	// Pressing 'q' twice confirms quit.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatalf("expected second 'q' to return tea.Quit")
	}

	// Pressing 'q' then 'y' confirms quit.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatalf("expected 'y' to confirm quit")
	}

	// Fullscreen with hidden HUD still shows prompt and Enter confirms quit.
	app.fullscreen = true
	app.fullscreenHideHUD = true
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if !app.confirmQuit || cmd != nil {
		t.Fatalf("expected fullscreen first 'q' to ask confirmation")
	}
	if view := app.View(); !strings.Contains(view, "Quit Ciel?") {
		t.Fatalf("expected fullscreen quit prompt even when HUD is hidden")
	}
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected Enter to confirm quit in fullscreen")
	}

	// Ctrl+C quits immediately without confirmation.
	app.confirmQuit = false
	_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected Ctrl+C to quit immediately")
	}
}

func TestAppMPRISPlayPauseSemantics(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{Config: config.Default(), Player: mp})

	mp.status.State = audio.StatePaused
	app.Update(MPRISMsg{Action: mpris.ActionPause})
	if mp.status.State != audio.StatePaused {
		t.Fatalf("Pause while paused should be a no-op, got %v", mp.status.State)
	}

	mp.status.State = audio.StatePlaying
	app.Update(MPRISMsg{Action: mpris.ActionPlay})
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("Play while playing should be a no-op, got %v", mp.status.State)
	}

	mp.status.State = audio.StatePaused
	app.Update(MPRISMsg{Action: mpris.ActionPlay})
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("Play while paused should resume, got %v", mp.status.State)
	}

	app.Update(MPRISMsg{Action: mpris.ActionPause})
	if mp.status.State != audio.StatePaused {
		t.Fatalf("Pause while playing should pause, got %v", mp.status.State)
	}
}
