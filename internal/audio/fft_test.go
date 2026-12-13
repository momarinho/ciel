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
