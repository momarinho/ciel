package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/ipc"
	"github.com/momarinho/ciel/internal/tui"
)

func TestDaemonSubscribeAndCommands(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ciel.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{}
	cfg.Player.Volume = 0.65
	cfg.Player.Repeat = "off"

	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, Options{
			SocketPath: sock,
			TickRate:   40 * time.Millisecond,
			AppOptions: tui.Options{Config: cfg},
		})
	}()

	// Wait until IPC server responds.
	deadline := time.Now().Add(2 * time.Second)
	for !ipc.Probe(sock) {
		if time.Now().After(deadline) {
			t.Fatalf("daemon did not become ready in time")
		}
		time.Sleep(20 * time.Millisecond)
	}

	subDone := make(chan struct{})
	got := make(chan ipc.StatusInfo, 8)
	go func() {
		_ = ipc.Subscribe(sock, ipc.Request{IncludeFFT: true, IncludeWave: true}, subDone, func(r ipc.Response) bool {
			if r.OK && r.Status != nil {
				select {
				case got <- *r.Status:
				default:
				}
			}
			return true
		})
	}()

	// Initial pushed snapshot arrives immediately.
	select {
	case st := <-got:
		if st.VisMode == "" {
			t.Fatalf("expected non-empty VisMode in initial snapshot: %+v", st)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for initial subscribe snapshot")
	}

	// Send vis command and confirm live push updates subscriber.
	if _, err := ipc.Send(sock, ipc.Request{Cmd: "vis", Arg: "scope"}); err != nil {
		t.Fatalf("send vis: %v", err)
	}
	foundScope := false
	timeout := time.After(1 * time.Second)
	for !foundScope {
		select {
		case st := <-got:
			if st.VisMode == "scope" {
				foundScope = true
			}
		case <-timeout:
			t.Fatalf("timed out waiting for vis=scope push")
		}
	}

	// Clean shutdown via IPC.
	close(subDone)
	if _, err := ipc.Send(sock, ipc.Request{Cmd: "shutdown"}); err != nil {
		t.Fatalf("send shutdown: %v", err)
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("daemon returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("daemon did not shut down cleanly")
	}
}

func TestAttachAudioSnapshotStates(t *testing.T) {
	snap := &ipc.AudioSnapshot{
		Bars:  []float64{0.2, 0.8, 0.4, 0.6},
		Wave:  []float64{-0.5, 0.5, -0.2, 0.2},
		Bass:  0.7,
		Mid:   0.5,
		High:  0.3,
		RMS:   0.45,
		Phase: 1.25,
	}
	req := ipc.Request{IncludeFFT: true, IncludeWave: true, FFTBands: 4, WaveSamples: 4}

	for _, state := range []string{"playing", "monitor"} {
		st := ipc.StatusInfo{State: state}
		ipc.AttachAudioSnapshot(&st, snap, req)
		if len(st.FFT) == 0 || len(st.Wave) == 0 || st.Bass != 0.7 || st.VisPhase != 1.25 {
			t.Fatalf("state=%q expected FFT/Wave attached, got %+v", state, st)
		}
	}

	paused := ipc.StatusInfo{State: "paused"}
	ipc.AttachAudioSnapshot(&paused, snap, req)
	if len(paused.FFT) != 0 || len(paused.Wave) != 0 {
		t.Fatalf("expected paused state to omit FFT/Wave, got %+v", paused)
	}
}
