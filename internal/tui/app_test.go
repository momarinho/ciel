package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/sidecar"
)

type mockPlayer struct {
	tap     *audio.SampleTap
	status  audio.Status
	monitor bool
}

func newMockPlayer() *mockPlayer {
	return &mockPlayer{
		tap:    audio.NewSampleTap(audio.FFTSize),
		status: audio.Status{Speed: 1.0, Volume: 1.0},
	}
}

func (m *mockPlayer) Tap() *audio.SampleTap        { return m.tap }
func (m *mockPlayer) Play(s string, pos int) error { m.status.Source = s; m.status.State = audio.StatePlaying; return nil }
func (m *mockPlayer) Seek(pos int) error           { m.status.PositionSec = float64(pos); return nil }
func (m *mockPlayer) SetSpeed(sp float64) error    { m.status.Speed = sp; return nil }
func (m *mockPlayer) TogglePause()                 { m.status.State = audio.StatePaused }
func (m *mockPlayer) SetVolume(v float64)          { m.status.Volume = v }
func (m *mockPlayer) StartSystemMonitor() error    { m.monitor = true; m.status.State = audio.StateMonitor; return nil }
func (m *mockPlayer) Stop()                        { m.monitor = false; m.status.State = audio.StateStopped }
func (m *mockPlayer) Status() audio.Status         { return m.status }

func TestAppModesAndThemeRevert(t *testing.T) {
	mp := newMockPlayer()
	app := NewApp(Options{
		Config: config.Default(),
		Player: mp,
	})

	// Toggle Cockpit mode with 'p'.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if app.layout != LayoutCockpit {
		t.Fatalf("expected LayoutCockpit after pressing p")
	}
	if out := app.View(); !strings.Contains(out, "RAG / INGEST") {
		t.Fatalf("expected Cockpit view to render RAG / INGEST panel")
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

	// Toggle System Monitor mode with 'm'.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if !mp.monitor {
		t.Fatalf("expected System Monitor mode to activate on 'm'")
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

	// Open Search (/), type query, run, and select result to seek to 95s.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if app.overlay != OverlaySearch {
		t.Fatalf("expected OverlaySearch after '/'")
	}
	for _, r := range "wal" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected search command")
	}
	app.Update(cmd())

	_, jumpCmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if jumpCmd == nil {
		t.Fatalf("expected stream resolve command on result select")
	}
	resolved := jumpCmd()
	app.Update(resolved)
	if mp.status.State != audio.StatePlaying {
		t.Fatalf("expected player to start playing after search jump")
	}

	// Open Lyrics (l) and load chunks.
	_, lyrCmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if app.overlay != OverlayLyrics || lyrCmd == nil {
		t.Fatalf("expected OverlayLyrics and chunk fetch cmd")
	}
	app.Update(lyrCmd())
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

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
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

	// Switch to Cockpit ('p') and verify Router + Braille sparkline.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if out := app.View(); !strings.Contains(out, "Router: local (100%)") || !strings.Contains(out, "LLM ms:") {
		t.Fatalf("expected Cockpit telemetry sparkline, got:\n%s", out)
	}
}
