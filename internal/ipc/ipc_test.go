package ipc

import (
	"math"
	"path/filepath"
	"testing"
)

func TestIPCServerAndClient(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "ciel.sock")
	srv, err := StartServer(sock, func(req Request) Response {
		if req.Cmd == "status" {
			st := &StatusInfo{
				State:       "playing",
				ID:          "track-1",
				Title:       "Midnight Tape",
				Artist:      "Beats",
				Volume:      0.8,
				Speed:       1.25,
				Favorite:    true,
				PositionSec: 42,
				DurationSec: 180,
				EQEnabled:   true,
				EQPreset:    "lofi-warm",
				EQPresets:   []string{"flat", "lofi-warm"},
				UpNext:      []QueueItem{{ID: "track-2", Title: "Neon Dawn", Artist: "Synth"}},
			}
			if req.IncludeFFT {
				st.FFT = ResampleFFT([]float64{0.2, 0.9, 0.4, 0.1, 0.6, 0.3}, req.FFTBands)
			}
			return Response{OK: true, Status: st}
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
	if len(resp.Status.FFT) != 0 {
		t.Fatalf("expected omitted FFT when include_fft=false, got %v", resp.Status.FFT)
	}
	if !resp.Status.Favorite || resp.Status.EQPreset != "lofi-warm" || len(resp.Status.UpNext) != 1 {
		t.Fatalf("missing extended status fields: %+v", resp.Status)
	}

	fftResp, err := Send(sock, Request{Cmd: "status", IncludeFFT: true, FFTBands: 4})
	if err != nil || !fftResp.OK || len(fftResp.Status.FFT) != 4 {
		t.Fatalf("expected 4 FFT bands: resp=%+v err=%v", fftResp, err)
	}

	if resp, err = Send(sock, Request{Cmd: "next"}); err != nil || !resp.OK {
		t.Fatalf("unexpected next response: resp=%+v err=%v", resp, err)
	}

	if resp, err = Send(sock, Request{Cmd: "bogus"}); err != nil || resp.OK {
		t.Fatalf("expected error for bogus cmd: resp=%+v err=%v", resp, err)
	}
}

func TestResampleFFT(t *testing.T) {
	if got := ResampleFFT(nil, 8); got != nil {
		t.Fatalf("expected nil for empty input, got %v", got)
	}

	got := ResampleFFT([]float64{-0.5, math.NaN(), 0.2567, 1.8, math.Inf(1), 0.5}, 4)
	if len(got) != 4 {
		t.Fatalf("expected 4 bands, got %d", len(got))
	}
	if got[0] != 0 || got[1] != 0.257 || got[2] != 1 || got[3] != 0.5 {
		t.Fatalf("unexpected resampled values: %v", got)
	}

	if len(ResampleFFT([]float64{0.1, 0.2}, 1)) != MinFFTBands {
		t.Fatalf("expected min clamp %d", MinFFTBands)
	}
	if len(ResampleFFT([]float64{0.1, 0.2}, 999)) != MaxFFTBands {
		t.Fatalf("expected max clamp %d", MaxFFTBands)
	}
	if len(ResampleFFT([]float64{0.1, 0.2}, 0)) != DefaultFFTBands {
		t.Fatalf("expected default %d", DefaultFFTBands)
	}
}

func TestResampleWave(t *testing.T) {
	if got := ResampleWave(nil, 32); got != nil {
		t.Fatalf("expected nil for empty wave, got %v", got)
	}
	got := ResampleWave([]float64{-1.5, 0.0, 0.5, math.NaN(), 1.7}, 16)
	if len(got) != MinWaveSamples {
		t.Fatalf("expected %d samples, got %d", MinWaveSamples, len(got))
	}
	if got[0] != -1 || got[len(got)-1] != 1 {
		t.Fatalf("expected polarity preserved and clamped to [-1, 1], got first=%v last=%v", got[0], got[len(got)-1])
	}
	if len(ResampleWave([]float64{0.1, -0.1}, 2)) != MinWaveSamples {
		t.Fatalf("expected min wave clamp %d", MinWaveSamples)
	}
	if len(ResampleWave([]float64{0.1, -0.1}, 999)) != MaxWaveSamples {
		t.Fatalf("expected max wave clamp %d", MaxWaveSamples)
	}
	if len(ResampleWave([]float64{0.1, -0.1}, 0)) != DefaultWaveSamples {
		t.Fatalf("expected default wave samples %d", DefaultWaveSamples)
	}
}
