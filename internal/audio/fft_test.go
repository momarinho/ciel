package audio

import (
	"math"
	"testing"
)

func TestAnalyzerDetectsSineTone(t *testing.T) {
	a := NewAnalyzer()

	// Generate a pure 1000 Hz sine wave (falls squarely in the Mid band: 250-2500 Hz).
	samples := make([]float64, FFTSize)
	for i := range samples {
		samples[i] = 0.8 * math.Sin(2.0*math.Pi*1000.0*float64(i)/float64(SampleRate))
	}

	frame := a.Analyze(samples, 24)
	if len(frame.Bars) != 24 || len(frame.Peaks) != 24 {
		t.Fatalf("expected 24 bars/peaks, got %d/%d", len(frame.Bars), len(frame.Peaks))
	}
	if frame.Mid <= frame.Bass || frame.Mid <= frame.High {
		t.Fatalf("expected Mid energy to dominate for 1kHz tone: bass=%.3f mid=%.3f high=%.3f",
			frame.Bass, frame.Mid, frame.High)
	}
	if frame.RMS <= 0.5 {
		t.Fatalf("expected RMS > 0.5 for 0.8-amplitude sine, got %.3f", frame.RMS)
	}
}

func TestAnalyzerStereoSeparationAndMonstercat(t *testing.T) {
	a := NewAnalyzer()
	cfg := DefaultAnalyzerConfig()
	cfg.Monstercat = true
	a.SetConfig(cfg)

	left := make([]float64, FFTSize)
	right := make([]float64, FFTSize)
	for i := range left {
		// 200 Hz on left channel, 5000 Hz on right channel.
		left[i] = 0.8 * math.Sin(2.0*math.Pi*200.0*float64(i)/float64(SampleRate))
		right[i] = 0.8 * math.Sin(2.0*math.Pi*5000.0*float64(i)/float64(SampleRate))
	}

	frame := a.AnalyzeStereo(left, right, 24)
	if len(frame.BarsL) != 24 || len(frame.BarsR) != 24 {
		t.Fatalf("expected 24 stereo bars, got %d/%d", len(frame.BarsL), len(frame.BarsR))
	}
	if frame.BarsL[4] <= frame.BarsR[4] {
		t.Fatalf("expected left bass bar > right bass bar: L=%.3f R=%.3f", frame.BarsL[4], frame.BarsR[4])
	}
	if frame.BarsR[18] <= frame.BarsL[18] {
		t.Fatalf("expected right treble bar > left treble bar: L=%.3f R=%.3f", frame.BarsL[18], frame.BarsR[18])
	}

	// Verify Monstercat spreads an isolated spike into neighbors.
	spike := []float64{0, 0, 0, 0.9, 0, 0, 0}
	applyMonstercat(spike)
	if spike[2] <= 0 || spike[4] <= 0 {
		t.Fatalf("expected Monstercat to smooth neighbors around spike, got %v", spike)
	}
	if spike[2] >= spike[3] || spike[4] >= spike[3] {
		t.Fatalf("expected neighbors strictly below spike peak, got %v", spike)
	}
}

func TestSampleTapStereoSnapshot(t *testing.T) {
	tap := NewSampleTap(8)
	// Build 4 stereo s16le frames: L=16384 (~0.5), R=-16384 (~-0.5)
	pcm := make([]byte, 4*FrameBytes)
	for i := 0; i < 4; i++ {
		off := i * FrameBytes
		// 16384 = 0x4000 (LE: 0x00, 0x40)
		pcm[off], pcm[off+1] = 0x00, 0x40
		// -16384 = 0xC000 (LE: 0x00, 0xC0)
		pcm[off+2], pcm[off+3] = 0x00, 0xC0
	}
	tap.WritePCM(pcm)

	dstL := make([]float64, 4)
	dstR := make([]float64, 4)
	n := tap.SnapshotStereo(dstL, dstR)
	if n != 4 {
		t.Fatalf("expected 4 samples, got %d", n)
	}
	if dstL[3] <= 0.49 || dstR[3] >= -0.49 {
		t.Fatalf("expected L~0.5 R~-0.5, got L=%.3f R=%.3f", dstL[3], dstR[3])
	}

	mono := make([]float64, 4)
	tap.Snapshot(mono)
	if math.Abs(mono[3]) > 1e-6 {
		t.Fatalf("expected mono downmix near 0, got %.6f", mono[3])
	}
}
