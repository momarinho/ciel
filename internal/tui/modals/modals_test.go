package modals

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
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

func TestLyricsModalSyncedLinesAndSeek(t *testing.T) {
	m := NewLyricsModal()
	m.SetTrack("yt_1", "Carry On", "Angra")
	m.SetLyrics("yt_1", provider.LyricsData{
		Source: "lrclib",
		Synced: true,
		Lines: []provider.LyricLine{
			{TimeSec: 10.0, Text: "Line one", Timed: true},
			{TimeSec: 22.5, Text: "Line two", Timed: true},
		},
	}, nil)

	if idx := m.ActiveLineIndex(23.0); idx != 1 {
		t.Fatalf("expected active line 1 at 23s, got %d", idx)
	}
	out := m.ViewPrecise(70, 8, 23.0, testPalette())
	if !strings.Contains(out, "Line two") || !strings.Contains(out, "lrclib·sync") {
		t.Fatalf("unexpected synced lyrics view:\n%s", out)
	}

	m.HandleKey(tea.KeyMsg{Type: tea.KeyUp})
	if act := m.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != LyricsActionSeek || m.SeekTarget != 10 {
		t.Fatalf("expected seek to 10s, got act=%v target=%d", act, m.SeekTarget)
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

func TestRadioModalCategoriesStationsAndBack(t *testing.T) {
	rm := NewRadioModal(provider.DefaultRadioCategories())
	if rm.ViewMode != RadioViewCategories {
		t.Fatalf("expected initial view to be categories")
	}
	if out := rm.View(80, 10, testPalette()); !strings.Contains(out, "RADIO / CATEGORIES") || !strings.Contains(out, "Lofi") {
		t.Fatalf("expected categories list, got:\n%s", out)
	}

	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != RadioActionOpenCategory {
		t.Fatalf("expected RadioActionOpenCategory, got %v", act)
	}
	rm.SetStations("Lofi", []provider.RadioStation{
		{ID: "rad_1", Name: "Night Lofi", StreamURL: "https://example.com/lofi.mp3", Codec: "MP3", Bitrate: 128, Country: "BR", IsLive: true},
		{ID: "rad_2", Name: "Jazz Beats", StreamURL: "https://example.com/jazz.mp3", Codec: "AAC", Bitrate: 192, Country: "US", IsLive: true},
	}, nil)
	if rm.ViewMode != RadioViewStations {
		t.Fatalf("expected RadioViewStations after SetStations")
	}
	// Test '/' live filter inside Stations view.
	rm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "jazz" {
		rm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if st, ok := rm.ActiveStation(); !ok || st.Name != "Jazz Beats" {
		t.Fatalf("expected filter to isolate 'Jazz Beats', got %+v ok=%v", st, ok)
	}
	// First Esc clears filter, keeping user inside Stations view.
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyEsc}); act != RadioActionNone || rm.ViewMode != RadioViewStations {
		t.Fatalf("expected first Esc to clear filter in Stations view, act=%v mode=%v", act, rm.ViewMode)
	}
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}); act != RadioActionSave {
		t.Fatalf("expected RadioActionSave on 's', got %v", act)
	}
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != RadioActionPlay {
		t.Fatalf("expected RadioActionPlay on Enter, got %v", act)
	}
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyEsc}); act != RadioActionNone || rm.ViewMode != RadioViewCategories {
		t.Fatalf("expected Esc from stations to return to categories, act=%v mode=%v", act, rm.ViewMode)
	}

	// Custom playlist stations: Enter loads whole playlist directly; 'o' peeks tracks.
	rm.SetStations("Custom", []provider.RadioStation{
		{ID: "lofi", Name: "Lofi", ServerURL: "https://example.com", TrackCount: 120, IsLive: false},
	}, nil)
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}); act != RadioActionSave {
		t.Fatalf("expected RadioActionSave on 's' for playlist station, got %v", act)
	}
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}}); act != RadioActionOpenTracks {
		t.Fatalf("expected RadioActionOpenTracks on 'o', got %v", act)
	}
	if act := rm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != RadioActionLoadPlaylist {
		t.Fatalf("expected RadioActionLoadPlaylist on Enter for playlist station, got %v", act)
	}
}

func TestEQModalControlsAndRevert(t *testing.T) {
	eq := NewEQModal(false, "flat", [10]float64{})
	eq.Open(false, "flat", [10]float64{})

	if act := eq.HandleKey(tea.KeyMsg{Type: tea.KeyRight}); act != EQActionNone || eq.Cursor != 1 {
		t.Fatalf("expected cursor at band 1, got %d act=%v", eq.Cursor, act)
	}
	if act := eq.HandleKey(tea.KeyMsg{Type: tea.KeyUp}); act != EQActionChanged || eq.Bands[1] != 1 || !eq.Enabled {
		t.Fatalf("expected band 1 bumped to +1dB & enabled, got %+v", eq)
	}
	if act := eq.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}); act != EQActionChanged || eq.Preset != "flat" {
		// custom -> flat (index 0)
		t.Fatalf("expected cycle from custom to flat, got preset=%q act=%v", eq.Preset, act)
	}
	if act := eq.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}); act != EQActionChanged || eq.Preset != "lofi-warm" {
		t.Fatalf("expected cycle to lofi-warm, got preset=%q act=%v", eq.Preset, act)
	}
	out := eq.View(80, 12, testPalette())
	if !strings.Contains(out, "10-BAND EQUALIZER") || !strings.Contains(out, "lofi-warm") {
		t.Fatalf("expected EQ view output, got:\n%s", out)
	}
	if act := eq.HandleKey(tea.KeyMsg{Type: tea.KeyEsc}); act != EQActionRevert || eq.Enabled || eq.Preset != "flat" {
		t.Fatalf("expected Esc to revert EQ state, got enabled=%v preset=%q act=%v", eq.Enabled, eq.Preset, act)
	}
}

func TestPlaylistsModalCreateOpenAndExport(t *testing.T) {
	pm := NewPlaylistsModal()
	pm.Open([]db.Playlist{{ID: "pl_1", Name: "Night Drive", ItemCount: 12}})

	if out := pm.View(80, 10, testPalette()); !strings.Contains(out, "Night Drive") || !strings.Contains(out, "12 tracks") {
		t.Fatalf("expected playlist rendered, got:\n%s", out)
	}
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != PlaylistActionOpen {
		t.Fatalf("expected PlaylistActionOpen, got %v", act)
	}
	pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	for _, r := range "Chill" {
		pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != PlaylistActionCreate || pm.Input != "Chill" {
		t.Fatalf("expected PlaylistActionCreate with input Chill, got act=%v input=%q", act, pm.Input)
	}
}

func TestPlaylistsModalRenameQueueAndConfirmedDelete(t *testing.T) {
	pm := NewPlaylistsModal()
	pm.Open([]db.Playlist{{ID: "pl_1", Name: "Night Drive", ItemCount: 2}})

	// Rename starts with the current name prefilled.
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}}); act != PlaylistActionNone || pm.Prompt != plPromptRename || pm.Input != "Night Drive" {
		t.Fatalf("expected rename prompt prefilled, act=%v prompt=%v input=%q", act, pm.Prompt, pm.Input)
	}
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != PlaylistActionRename {
		t.Fatalf("expected PlaylistActionRename, got %v", act)
	}

	// Save queue as a new playlist.
	pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if pm.Prompt != plPromptSaveQueue {
		t.Fatalf("expected save-queue prompt, got %v", pm.Prompt)
	}
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}); act != PlaylistActionSaveQueue || pm.Input != "Queue" {
		t.Fatalf("expected PlaylistActionSaveQueue with default Queue, act=%v input=%q", act, pm.Input)
	}

	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}}); act != PlaylistActionAddQueue {
		t.Fatalf("expected PlaylistActionAddQueue, got %v", act)
	}

	// Delete requires confirmation.
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}}); act != PlaylistActionNone || !pm.ConfirmDelete {
		t.Fatalf("expected delete confirmation state, act=%v confirm=%v", act, pm.ConfirmDelete)
	}
	if out := pm.View(80, 10, testPalette()); !strings.Contains(out, "delete playlist") || !strings.Contains(out, "(y/N)") {
		t.Fatalf("expected delete confirmation prompt, got:\n%s", out)
	}
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}); act != PlaylistActionNone || pm.ConfirmDelete {
		t.Fatalf("expected cancellation, act=%v confirm=%v", act, pm.ConfirmDelete)
	}
	pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if act := pm.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}); act != PlaylistActionDelete {
		t.Fatalf("expected confirmed PlaylistActionDelete, got %v", act)
	}
}

func TestSearchModalExpandsSelectedSnippetAndScrolls(t *testing.T) {
	m := NewSearchModal()
	longSnippet := "The 10-band biquad equalizer runs in 100 microseconds per 4 KB stereo PCM frame with zero allocations and fifteen classic presets including power-metal."
	m.SetResults("biquad", sidecar.SearchResponse{
		RetrievalMS: 9,
		Results: []sidecar.SearchResult{
			{MediaID: "t1", Title: "DSP Talk", Artist: "Systems", StartSec: 42, Snippet: longSnippet, RRFScore: 0.032, BM25Rank: 1, VecRank: 0},
			{MediaID: "t2", Title: "Second Talk", Artist: "Systems", StartSec: 90, Snippet: "Second result tail token UNIQUE_SECOND_LINE.", RRFScore: 0.015, BM25Rank: 2, VecRank: 0},
		},
	}, nil)

	out := m.View(64, 10, testPalette())
	if !strings.Contains(out, "HYBRID SEARCH") || strings.Contains(out, "HYBRID RAG SEARCH") {
		t.Fatalf("expected HYBRID SEARCH title, got:\n%s", out)
	}
	if !strings.Contains(out, "power-metal.") {
		t.Fatalf("expected full wrapped snippet for selected hit without ellipsis, got:\n%s", out)
	}

	// Compact viewport with PgDown scrolls down cleanly.
	small := m.View(48, 5, testPalette())
	m.HandleKey(tea.KeyMsg{Type: tea.KeyPgDown})
	scrolled := m.View(48, 5, testPalette())
	if scrolled == small {
		t.Fatalf("expected PgDown to scroll search viewport")
	}
	m.HandleKey(tea.KeyMsg{Type: tea.KeyPgUp})
	if m.ScrollLines != 0 {
		t.Fatalf("expected PgUp to return ScrollLines to 0, got %d", m.ScrollLines)
	}
}

func TestCopilotModalWrapsSelectedCitationAndScrolls(t *testing.T) {
	c := NewCopilotModal()
	longQuote := "Her soul in hiding, of power afraid, a galaxy turning, stardust remade across the dark realm of winter until dawn arrives."
	c.SetResult("summarize", sidecar.AgentCommandResponse{
		Action: sidecar.AgentAction{
			Type:     "summarize_segment",
			MediaID:  "demo-1",
			StartSec: 0,
			EndSec:   60,
			Summary:  "Line one summary explaining the entire poetic structure and contrast across multiple sentences so the response wraps nicely across narrow viewports.",
			Citations: []sidecar.Citation{
				{MediaID: "demo-1", StartSec: 20, EndSec: 44, Quote: longQuote},
			},
		},
	}, "summary [00:00-01:00] (1 citations)", nil)

	out := c.View(64, 14, testPalette())
	if !strings.Contains(out, "dawn arrives.") {
		t.Fatalf("expected full selected citation wrapped without ellipsis, got:\n%s", out)
	}

	// Tall response in a short viewport scrolls with PgDown/PgUp.
	top := c.View(48, 6, testPalette())
	c.HandleKey(tea.KeyMsg{Type: tea.KeyPgDown})
	bot := c.View(48, 6, testPalette())
	if bot == top {
		t.Fatalf("expected PgDown to scroll copilot response")
	}
	c.HandleKey(tea.KeyMsg{Type: tea.KeyPgUp})
	if c.Scroll != 0 {
		t.Fatalf("expected PgUp to return Scroll to 0, got %d", c.Scroll)
	}
}
