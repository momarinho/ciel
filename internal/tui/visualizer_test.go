package tui

import (
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

func TestAllVisualizerModesRenderExactHeight(t *testing.T) {
	v := NewVisualizer(VisArcEnCiel)
	frame := audio.Frame{
		Bars:   make([]float64, 32),
		Peaks:  make([]float64, 32),
		BarsL:  make([]float64, 32),
		BarsR:  make([]float64, 32),
		PeaksL: make([]float64, 32),
		PeaksR: make([]float64, 32),
		Wave:   make([]float64, 128),
		Bass:   0.6,
		Mid:    0.4,
		High:   0.3,
		RMS:    0.5,
	}
	for i := range frame.Bars {
		frame.Bars[i] = 0.5
		frame.Peaks[i] = 0.7
		frame.BarsL[i] = 0.45
		frame.BarsR[i] = 0.65
		frame.PeaksL[i] = 0.7
		frame.PeaksR[i] = 0.85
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
	if visModeCount != 6 {
		t.Fatalf("expected 6 visualizer modes, got %d", visModeCount)
	}
	if ParseVisMode("cava") != VisCava {
		t.Fatalf("expected ParseVisMode('cava') == VisCava")
	}
}

func TestCavaStylesOrientationsAndGradients(t *testing.T) {
	v := NewVisualizer(VisCava)
	frame := audio.Frame{
		Bars:   make([]float64, 24),
		Peaks:  make([]float64, 24),
		BarsL:  make([]float64, 24),
		BarsR:  make([]float64, 24),
		PeaksL: make([]float64, 24),
		PeaksR: make([]float64, 24),
		RMS:    0.5,
	}
	for i := range frame.Bars {
		val := float64(i%8+1) / 8.0
		frame.Bars[i] = val
		frame.Peaks[i] = min(1.0, val+0.15)
		frame.BarsL[i] = val
		frame.BarsR[i] = 1.0 - val*0.5
		frame.PeaksL[i] = min(1.0, val+0.15)
		frame.PeaksR[i] = 1.0
	}

	styles := []string{"cava", "led", "block", "dot"}
	orients := []string{"bottom", "top", "center", "stereo-mirror"}
	const w, h = 60, 7

	for _, st := range styles {
		for _, or := range orients {
			cfg := config.DefaultVisualizer()
			cfg.BarStyle = st
			cfg.Orientation = or
			cfg.BarWidth = 2
			cfg.BarSpacing = 1
			cfg.Reverse = (st == "led")
			if or == "stereo-mirror" {
				cfg.Gradient = []string{"#00ff00", "#ffff00", "#ff0000"}
			}
			v.SetCavaConfig(cfg)

			out := v.Render(frame, w, h, ThemeByName("ciel-dark"))
			lines := strings.Split(out, "\n")
			if len(lines) != h {
				t.Fatalf("style=%s orient=%s: expected %d lines, got %d", st, or, h, len(lines))
			}
		}
	}

	// Ensure theme gradient interpolation produces cached styles for height h.
	cfg := config.DefaultVisualizer()
	v.SetCavaConfig(cfg)
	gs := v.getGradientStyles(h, ThemeByName("ciel-dark"), nil)
	if len(gs) != h {
		t.Fatalf("expected %d gradient styles, got %d", h, len(gs))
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
