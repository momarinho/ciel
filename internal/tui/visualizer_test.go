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

func TestBuiltinThemesCountAndUniqueness(t *testing.T) {
	if len(Themes) != 23 {
		t.Fatalf("expected 23 built-in themes, got %d", len(Themes))
	}
	if Themes[0].Name != "default" {
		t.Fatalf("expected first theme to be 'default', got %q", Themes[0].Name)
	}
	seen := make(map[string]bool, len(Themes))
	for _, th := range Themes {
		if seen[th.Name] {
			t.Fatalf("duplicate theme name: %q", th.Name)
		}
		seen[th.Name] = true
	}
	if got := NextTheme(Themes[len(Themes)-1].Name); got.Name != "default" {
		t.Fatalf("expected NextTheme to wrap to 'default', got %q", got.Name)
	}
}
