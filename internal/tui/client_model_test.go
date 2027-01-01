package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/ipc"
)

func TestClientModelRendersRemoteStateAndDetaches(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ciel.sock")
	var lastCmd string
	srv, err := ipc.StartServer(sock, func(req ipc.Request) ipc.Response {
		lastCmd = req.Cmd + ":" + req.Arg
		return ipc.Response{OK: true, Status: &ipc.StatusInfo{State: "playing", Title: "Remote Track", VisMode: "scope"}}
	})
	if err != nil {
		t.Fatalf("StartServer: %v", err)
	}
	defer srv.Close()

	cfg := config.Config{}
	cfg.Player.Volume = 0.8
	cm := NewClientModel(sock, cfg, "", true)
	cm.app.width = 76
	cm.app.height = 14

	cm.applyStatus(ipc.StatusInfo{
		State:       "playing",
		ID:          "r1",
		Title:       "Attached Track",
		Artist:      "Daemon Band",
		SourceType:  "youtube",
		PositionSec: 33,
		DurationSec: 210,
		Volume:      0.8,
		Speed:       1.25,
		Favorite:    true,
		EQEnabled:   true,
		EQPreset:    "lofi-warm",
		VisMode:     "bebop",
		FFT:         []float64{0.2, 0.8, 0.5, 0.9},
		Wave:        []float64{-0.5, 0.2, 0.7, -0.3},
		Bass:        0.7, Mid: 0.5, High: 0.4,
		UpNext: []ipc.QueueItem{{ID: "r2", Title: "Next One", Artist: "Echo"}},
	})

	view := cm.View()
	for _, want := range []string{"CIEL", "Attached Track", "[bebop]", "EQ lofi-warm", "1.25x", "Next One", "♥"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected client view to contain %q, got:\n%s", want, view)
		}
	}

	// `v` sends vis:next command to daemon.
	_, cmd := cm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	if cmd == nil {
		t.Fatalf("expected vis key to return IPC command")
	}
	_ = cmd()
	if lastCmd != "vis:next" {
		t.Fatalf("expected vis:next, got %q", lastCmd)
	}

	// `q` detaches cleanly without sending shutdown.
	lastCmd = ""
	_, quitCmd := cm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if quitCmd == nil || lastCmd == "shutdown:" {
		t.Fatalf("expected q to detach without shutdown, lastCmd=%q", lastCmd)
	}
}

func TestClientModelMonitorState(t *testing.T) {
	cfg := config.Config{}
	cfg.Player.Volume = 0.8
	cm := NewClientModel(filepath.Join(t.TempDir(), "unused.sock"), cfg, "", true)
	cm.app.width = 76
	cm.app.height = 14

	cm.applyStatus(ipc.StatusInfo{
		State:   "monitor",
		Volume:  0.8,
		VisMode: "cava",
		FFT:     []float64{0.3, 0.7, 0.4, 0.8},
		Wave:    []float64{-0.2, 0.5, -0.4, 0.3},
		Bass:    0.6, Mid: 0.4, High: 0.5,
	})

	if got := cm.app.opts.Player.Status().State; got != audio.StateMonitor {
		t.Fatalf("expected StateMonitor, got %v", got)
	}
	view := cm.View()
	for _, want := range []string{"◉", "PC AUDIO", "system output", "LIVE"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected monitor view to contain %q, got:\n%s", want, view)
		}
	}
}
