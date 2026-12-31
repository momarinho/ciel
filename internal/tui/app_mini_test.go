package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
)

func TestMiniModeRenderAndToggle(t *testing.T) {
	mp := &mockPlayer{status: audio.Status{State: audio.StatePlaying, PositionSec: 42, Volume: 0.75, Speed: 1.25}}
	cfg := config.Config{}
	cfg.Player.Volume = 0.75
	cfg.Player.Repeat = "off"
	app := NewApp(Options{
		Config:    cfg,
		Player:    mp,
		StartMini: true,
	})
	app.width = 72
	app.height = 14
	app.items = []db.MediaItem{
		{ID: "t1", Title: "Midnight Signal", Artist: "Wave", SourceType: "local", DurationSec: 200, IsFavorite: true},
		{ID: "t2", Title: "Dawn Drift", Artist: "Echo", SourceType: "youtube", DurationSec: 180},
	}
	app.playingIdx = 0
	it := app.items[0]
	app.playingItem = &it
	app.eqModal.Enabled = true
	app.eqModal.Preset = "lofi-warm"
	app.frame = audio.Frame{Bars: []float64{0.2, 0.7, 0.5, 0.9, 0.3, 0.6}}

	if !app.mini {
		t.Fatalf("expected StartMini to enable mini mode")
	}

	view := app.View()
	for _, want := range []string{"CIEL", "Midnight Signal", "EQ lofi-warm", "1.25x", "VOL 75%", "Dawn Drift", "♥"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected mini view to contain %q, got:\n%s", want, view)
		}
	}

	// Regression: ANSI escape codes must not trigger premature truncation of EQ label.
	app.width = 48
	app.height = 14
	narrow := app.View()
	if !strings.Contains(narrow, "EQ lofi-warm") {
		t.Fatalf("expected 48-col mini view to keep full EQ label, got:\n%s", narrow)
	}

	// Verify tiny terminal doesn't panic.
	app.width = 36
	app.height = 10
	if tiny := app.View(); !strings.Contains(tiny, "CIEL") {
		t.Fatalf("expected tiny mini view to render CIEL header")
	}

	// Verify `v` in mini mode cycles strictly through mini-friendly visualizers (cava -> bebop -> scope -> cava).
	app.vis.Mode = VisRooftop
	if got := app.vis.MiniVisSlug(); got != "cava" {
		t.Fatalf("expected full-screen Rooftop mode to fall back to cava in mini, got %q", got)
	}
	if vOut := app.View(); !strings.Contains(vOut, "[cava]") {
		t.Fatalf("expected mini header to display [cava], got:\n%s", vOut)
	}
	wantCycle := []string{"bebop", "scope", "cava"}
	for _, want := range wantCycle {
		updated, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
		app = updated.(*App)
		if got := app.vis.MiniVisSlug(); got != want {
			t.Fatalf("expected mini vis cycle to land on %q, got %q", want, got)
		}
		if vOut := app.View(); !strings.Contains(vOut, "["+want+"]") {
			t.Fatalf("expected mini header to display [%s]", want)
		}
	}

	// Verify `Z` toggles mini mode off and back on.
	updated, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Z'}})
	app = updated.(*App)
	if app.mini {
		t.Fatalf("expected Z to exit mini mode")
	}
	updated, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Z'}})
	app = updated.(*App)
	if !app.mini {
		t.Fatalf("expected Z to re-enter mini mode")
	}

	// Verify `esc` exits mini mode back to full TUI.
	updated, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = updated.(*App)
	if app.mini {
		t.Fatalf("expected esc to exit mini mode")
	}
}
