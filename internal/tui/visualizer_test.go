package tui

import (
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/audio"
)

func TestAllVisualizerModesRenderExactHeight(t *testing.T) {
	v := NewVisualizer(VisArcEnCiel)
	frame := audio.Frame{
		Bars:  make([]float64, 32),
		Peaks: make([]float64, 32),
		Wave:  make([]float64, 128),
		Bass:  0.6,
		Mid:   0.4,
		High:  0.3,
		RMS:   0.5,
	}
	for i := range frame.Bars {
		frame.Bars[i] = 0.5
		frame.Peaks[i] = 0.7
	}

	const width, height = 60, 8
	for i := 0; i < int(visModeCount); i++ {
		out := v.Render(frame, width, height, Themes[0])
		lines := strings.Split(out, "\n")
		if len(lines) != height {
			t.Fatalf("mode %s: expected %d lines, got %d", v.Mode, height, len(lines))
		}
		v.NextMode()
	}
}
