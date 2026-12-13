package modals

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/sidecar"
)

func testPalette() Palette {
	return Palette{
		Fg:      lipgloss.Color("#ffffff"),
		Muted:   lipgloss.Color("#888888"),
		Border:  lipgloss.Color("#444444"),
		Accent:  lipgloss.Color("#00ff88"),
		Accent2: lipgloss.Color("#00aaff"),
		Peak:    lipgloss.Color("#ff5555"),
	}
}

func TestSearchModalQueryFilterAndSelect(t *testing.T) {
	m := NewSearchModal()
	for _, r := range "sqlite" {
		if act := m.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}); act != SearchActionNone {
			t.Fatalf("unexpected action while typing: %v", act)
		}
	}
	if act := m.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != SearchActionRun {
		t.Fatalf("expected SearchActionRun on first Enter, got %v", act)
	}

	m.SetResults("sqlite", sidecar.SearchResponse{
		RetrievalMS: 7,
		Results: []sidecar.SearchResult{
			{MediaID: "yt_1", Title: "WAL Internals", Artist: "Systems", StartSec: 42, Snippet: "Readers never block writers.", RRFScore: 0.032, BM25Rank: 1, VecRank: 1},
		},
	}, nil)

	if act := m.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != SearchActionSelect {
		t.Fatalf("expected SearchActionSelect on second Enter, got %v", act)
	}
	sel, ok := m.Selected()
	if !ok || sel.StartSec != 42 {
		t.Fatalf("expected selected result at 42s, got %+v (ok=%v)", sel, ok)
	}

	out := m.View(80, 12, testPalette())
	if !strings.Contains(out, "WAL Internals") || !strings.Contains(out, "[00:42]") {
		t.Fatalf("expected search view to render hit card, got:\n%s", out)
	}

	if act := m.HandleKey(tea.KeyMsg{Type: tea.KeyTab}); act != SearchActionRun || m.MediaKind != "music" {
		t.Fatalf("expected Tab to cycle filter to music and re-run, got act=%v kind=%q", act, m.MediaKind)
	}
}

func TestLyricsModalActiveChunkAndRender(t *testing.T) {
	m := NewLyricsModal()
	m.SetTrack("loc_1", "HONEY", "L'Arc~en~Ciel")
	m.SetChunks("loc_1", []sidecar.Chunk{
		{ID: 1, StartSec: 5, EndSec: 15, Content: "First verse"},
		{ID: 2, StartSec: 15, EndSec: 30, Content: "Second verse"},
	}, nil)

	if idx := m.ActiveChunkIndex(18); idx != 1 {
		t.Fatalf("expected active chunk 1 at 18s, got %d", idx)
	}

	out := m.View(70, 10, 18, testPalette())
	if !strings.Contains(out, "[00:15] Second verse") {
		t.Fatalf("expected lyrics view to render second verse, got:\n%s", out)
	}
}

func TestCopilotTelemetryAndSparkline(t *testing.T) {
	c := NewCopilotModal()
	for _, r := range "summarize" {
		c.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if act := c.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != CopilotActionSubmit {
		t.Fatalf("expected CopilotActionSubmit, got %v", act)
	}
	c.SetResult("summarize", sidecar.AgentCommandResponse{
		Action: sidecar.AgentAction{
			Type:     "summarize_segment",
			MediaID:  "yt_1",
			StartSec: 10,
			EndSec:   50,
			Summary:  "Explains WAL mode.",
			Citations: []sidecar.Citation{
				{MediaID: "yt_1", StartSec: 10, EndSec: 50, Quote: "WAL mode"},
			},
		},
		Telemetry: sidecar.TelemetryRecord{RouteTier: "local", ModelName: "qwen2.5:3b", RetrievalMS: 4, LLMMS: 80, GuardrailOK: true},
	}, "summary [00:10-00:50] (1 citations)", nil)

	if act := c.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != CopilotActionJumpCitation {
		t.Fatalf("expected CopilotActionJumpCitation on second Enter, got %v", act)
	}
	if out := c.View(80, 12, testPalette()); !strings.Contains(out, "Explains WAL mode.") {
		t.Fatalf("expected copilot summary, got:\n%s", out)
	}

	spark := BrailleSparkline([]int{10, 40, 80, 20}, 4)
	if len([]rune(spark)) != 2 {
		t.Fatalf("expected 2 braille cells for 4 values, got %q", spark)
	}

	tm := NewTelemetryModal()
	tm.SetLogs([]sidecar.TelemetryLog{
		{ID: 1, Query: "wal", RouteTier: "local", ModelName: "qwen2.5:3b", RetrievalMS: 5, LLMMS: 90, TokensIn: 50, TokensOut: 15, GuardrailOK: 1, TopRRFScore: 0.03},
	}, nil)
	if out := tm.View(80, 10, testPalette()); !strings.Contains(out, "qwen2.5:3b") || !strings.Contains(out, "pass 100%") {
		t.Fatalf("expected telemetry table, got:\n%s", out)
	}
}
