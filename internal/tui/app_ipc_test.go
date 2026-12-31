package tui

import (
	"testing"

	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/ipc"
)

func TestHandleIPCExtendedCommands(t *testing.T) {
	mp := &mockPlayer{status: audio.Status{State: audio.StatePlaying, Volume: 0.7, Speed: 1.0}}
	var published ipc.StatusInfo
	var fftCalls int
	var audioSnap ipc.AudioSnapshot
	var audioCalls int
	fftSubscribed := false

	app := NewApp(Options{
		Player: mp,
		OnStatus: func(info ipc.StatusInfo) {
			published = info
		},
		HasFFTSubscriber: func() bool { return fftSubscribed },
		OnFFT:            func(bars []float64) { fftCalls++ },
		OnAudio:          func(snap ipc.AudioSnapshot) { audioCalls++; audioSnap = snap },
	})
	app.items = []db.MediaItem{
		{ID: "m1", Title: "Track 1", Artist: "Artist 1", SourceType: "local", DurationSec: 120},
		{ID: "m2", Title: "Track 2", Artist: "Artist 2", SourceType: "youtube", DurationSec: 200},
		{ID: "m3", Title: "Track 3", Artist: "Artist 3", SourceType: "local", DurationSec: 150},
	}
	app.library = append([]db.MediaItem(nil), app.items...)
	app.playingIdx = 0
	it := app.items[0]
	app.playingItem = &it

	// Favorite toggle on playing track.
	app.handleIPCCommand(ipc.Request{Cmd: "fav"})
	if !app.playingItem.IsFavorite || !app.items[0].IsFavorite || !app.library[0].IsFavorite {
		t.Fatalf("expected playing item favorited across playingItem/items/library")
	}

	// Speed absolute & relative.
	app.handleIPCCommand(ipc.Request{Cmd: "speed", Arg: "1.5"})
	if mp.status.Speed != 1.5 {
		t.Fatalf("expected speed 1.5, got %v", mp.status.Speed)
	}
	app.handleIPCCommand(ipc.Request{Cmd: "speed", Arg: "-0.25"})
	if mp.status.Speed != 1.25 {
		t.Fatalf("expected speed 1.25, got %v", mp.status.Speed)
	}

	// EQ preset / off / invalid.
	app.handleIPCCommand(ipc.Request{Cmd: "eq", Arg: "lofi-warm"})
	if !app.eqModal.Enabled || app.eqModal.Preset != "lofi-warm" {
		t.Fatalf("expected EQ lofi-warm enabled, got enabled=%v preset=%q", app.eqModal.Enabled, app.eqModal.Preset)
	}
	app.handleIPCCommand(ipc.Request{Cmd: "eq", Arg: "nonexistent-preset"})
	if app.eqModal.Preset != "lofi-warm" {
		t.Fatalf("expected invalid EQ preset to be ignored, got %q", app.eqModal.Preset)
	}
	app.handleIPCCommand(ipc.Request{Cmd: "eq", Arg: "off"})
	if app.eqModal.Enabled {
		t.Fatalf("expected EQ disabled")
	}

	// Status payload includes extended fields & Up Next.
	app.publishIPCStatus()
	if published.ID != "m1" || !published.Favorite || published.Speed != 1.25 {
		t.Fatalf("unexpected published status: %+v", published)
	}
	if len(published.EQPresets) == 0 || len(published.UpNext) != 2 || published.UpNext[0].ID != "m2" {
		t.Fatalf("unexpected EQPresets/UpNext: presets=%d upNext=%+v", len(published.EQPresets), published.UpNext)
	}
	if len(published.VisModes) != 3 || published.VisMode == "" {
		t.Fatalf("unexpected VisMode/VisModes: mode=%q modes=%+v", published.VisMode, published.VisModes)
	}

	// Visualizer switching restricted to mini-friendly modes.
	app.handleIPCCommand(ipc.Request{Cmd: "vis", Arg: "scope"})
	if published.VisMode != "scope" {
		t.Fatalf("expected vis mode scope, got %q", published.VisMode)
	}
	app.handleIPCCommand(ipc.Request{Cmd: "vis", Arg: "rooftop"})
	if published.VisMode != "scope" {
		t.Fatalf("expected non-mini vis mode rooftop to be ignored, got %q", published.VisMode)
	}
	app.handleIPCCommand(ipc.Request{Cmd: "vis", Arg: "next"})
	if published.VisMode != "cava" {
		t.Fatalf("expected vis next after scope to wrap to cava, got %q", published.VisMode)
	}

	// FFT & audio snapshot publishing is strictly gated on HasFFTSubscriber.
	app.frame = audio.Frame{
		Bars: []float64{0.1, 0.5, 0.8, 0.3},
		Wave: []float64{-0.8, -0.2, 0.4, 0.9, 0.1},
		Bass: 0.72, Mid: 0.45, High: 0.31, RMS: 0.52,
	}
	app.maybePublishFFT()
	if fftCalls != 0 || audioCalls != 0 {
		t.Fatalf("expected 0 publishes with no subscriber, got fft=%d audio=%d", fftCalls, audioCalls)
	}
	fftSubscribed = true
	app.maybePublishFFT()
	if fftCalls != 1 || audioCalls != 1 {
		t.Fatalf("expected 1 publish when subscribed, got fft=%d audio=%d", fftCalls, audioCalls)
	}
	if len(audioSnap.Wave) == 0 || audioSnap.Bass != 0.72 || audioSnap.Mid != 0.45 || audioSnap.High != 0.31 || audioSnap.RMS != 0.52 {
		t.Fatalf("unexpected audio snapshot: %+v", audioSnap)
	}

	// Jump by Up Next index (0 -> m2).
	app.handleIPCCommand(ipc.Request{Cmd: "jump", Arg: "0"})
	if app.cursor != 1 {
		t.Fatalf("expected jump 0 to target item index 1 (m2), got cursor=%d", app.cursor)
	}
}
