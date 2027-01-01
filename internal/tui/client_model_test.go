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
		Lyric:       "singing in the terminal",
		EQEnabled:   true,
		EQPreset:    "lofi-warm",
		EQPresets:   []string{"flat", "lofi-warm", "rock"},
		VisMode:     "bebop",
		FFT:         []float64{0.2, 0.8, 0.5, 0.9},
		Wave:        []float64{-0.5, 0.2, 0.7, -0.3},
		Bass:        0.7, Mid: 0.5, High: 0.4,
		UpNext: []ipc.QueueItem{{ID: "r2", Title: "Next One", Artist: "Echo"}},
	})

	view := cm.View()
	for _, want := range []string{"CIEL", "Attached Track", "[bebop]", "EQ lofi-warm", "1.25x", "Next One", "♥", "♪", "singing in the terminal", "q detach"} {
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

	// Right arrow respects default seek_step_sec (10s).
	lastCmd = ""
	_, seekCmd := cm.Update(tea.KeyMsg{Type: tea.KeyRight})
	if seekCmd == nil {
		t.Fatalf("expected right arrow to return seek command")
	}
	_ = seekCmd()
	if lastCmd != "seek:43" {
		t.Fatalf("expected seek:43, got %q", lastCmd)
	}

	// Mouse click on EQ pill cycles preset.
	lastCmd = ""
	var eqX int
	for _, sp := range cm.app.miniPillSpans {
		if sp.action == "eq" {
			eqX = sp.startX
		}
	}
	_, eqMouseCmd := cm.Update(tea.MouseMsg{X: eqX, Y: cm.app.miniPillsY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if eqMouseCmd == nil {
		t.Fatalf("expected EQ pill click to return command")
	}
	_ = eqMouseCmd()
	if lastCmd != "eq:rock" {
		t.Fatalf("expected eq:rock, got %q", lastCmd)
	}

	// Mouse click on seek bar sends proportional seek command.
	lastCmd = ""
	_, seekMouseCmd := cm.Update(tea.MouseMsg{X: 2, Y: cm.app.miniSeekY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if seekMouseCmd == nil {
		t.Fatalf("expected seek bar click to return command")
	}
	_ = seekMouseCmd()
	if lastCmd != "seek:0" {
		t.Fatalf("expected seek:0, got %q", lastCmd)
	}

	// `Z` triggers handoff to full player without stopping daemon in Update itself.
	lastCmd = ""
	_, zCmd := cm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Z'}})
	if zCmd == nil || !cm.SwitchToFull || lastCmd == "shutdown:" {
		t.Fatalf("expected Z to set SwitchToFull and quit client cleanly, SwitchToFull=%v lastCmd=%q", cm.SwitchToFull, lastCmd)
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
