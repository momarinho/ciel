package ipc

import (
	"path/filepath"
	"testing"
)

func TestIPCServerAndClient(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ciel.sock")
	srv, err := StartServer(sock, func(req Request) Response {
		if req.Cmd == "status" {
			return Response{
				OK: true,
				Status: &StatusInfo{
					State:       "playing",
					Title:       "Midnight Tape",
					Artist:      "Beats",
					Volume:      0.8,
					PositionSec: 42,
					DurationSec: 180,
				},
			}
		}
		if req.Cmd == "next" {
			return Response{OK: true}
		}
		return Response{OK: false, Error: "unknown command"}
	})
	if err != nil {
		t.Fatalf("StartServer: %v", err)
	}
	defer srv.Close()

	resp, err := Send(sock, Request{Cmd: "status"})
	if err != nil || !resp.OK || resp.Status == nil || resp.Status.Title != "Midnight Tape" {
		t.Fatalf("unexpected status response: resp=%+v err=%v", resp, err)
	}

	if resp, err = Send(sock, Request{Cmd: "next"}); err != nil || !resp.OK {
		t.Fatalf("unexpected next response: resp=%+v err=%v", resp, err)
	}

	if resp, err = Send(sock, Request{Cmd: "bogus"}); err != nil || resp.OK {
		t.Fatalf("expected error for bogus cmd: resp=%+v err=%v", resp, err)
	}
}
