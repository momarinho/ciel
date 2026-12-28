package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/config"
)

func TestSetupModelNavigationSaveAndLaunch(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Player.Theme = "default"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}

	sm := NewSetupModel(cfgPath, cfg, "")
	sm.width = 100
	sm.height = 28

	out := sm.View()
	if !strings.Contains(out, "CIEL SETUP") || !strings.Contains(out, "Appearance & Theme") {
		t.Fatalf("unexpected setup view:\n%s", out)
	}

	// Enter Appearance & Theme detail pane and cycle Theme.
	sm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	sm.Update(tea.KeyMsg{Type: tea.KeyRight})
	if sm.Theme.Name == "default" {
		t.Fatalf("expected Theme to change on right arrow")
	}

	// Esc backs out to category list, then navigate to System & Tools.
	sm.Update(tea.KeyMsg{Type: tea.KeyEsc})
	sm.Update(tea.KeyMsg{Type: tea.KeyDown})
	sm.Update(tea.KeyMsg{Type: tea.KeyDown})
	if view := sm.View(); !strings.Contains(view, "ffmpeg") {
		t.Fatalf("expected System & Tools view to list ffmpeg, got:\n%s", view)
	}

	// Press 'p' to save and flag LaunchPlayer.
	sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if !sm.LaunchPlayer {
		t.Fatalf("expected LaunchPlayer=true on 'p'")
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Player.Theme == "default" {
		t.Fatalf("expected updated theme persisted to config.toml, got %q", loaded.Player.Theme)
	}
}
