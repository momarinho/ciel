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
