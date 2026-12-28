package tui

import (
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

func TestCustomVisualizerRenderAndCycling(t *testing.T) {
	v := NewVisualizer(VisCava)
	v.CustomPresets = []config.CustomVisConfig{
		{Name: "Test Mirror", Slug: "test-mirror", Style: "mirror", BarWidth: 2, Gap: 1, Colors: []string{"#05d9e8", "#ff2a6d"}, BeatBoost: 0.5, Speed: 1},
		{Name: "Test Wave", Slug: "test-wave", Style: "wave", Mirror: true, Speed: 1},
		{Name: "Test Dots", Slug: "test-dots", Style: "dots", BarWidth: 1, Gap: 1, Speed: 1},
	}

	v.SetModeSlug("custom:test-mirror")
	if v.ModeLabel() != "Test Mirror" || v.ModeSlug() != "custom:test-mirror" {
		t.Fatalf("unexpected active custom mode: label=%q slug=%q", v.ModeLabel(), v.ModeSlug())
	}

	frame := audio.Frame{
		Bars:  []float64{0.2, 0.5, 0.9, 0.4, 0.7, 0.3},
		Peaks: []float64{0.4, 0.7, 1.0, 0.5, 0.8, 0.5},
		Wave:  []float64{-0.5, 0.0, 0.5, 0.8, -0.3, 0.2},
		Bass:  0.6,
		RMS:   0.4,
	}

	for _, slug := range []string{"custom:test-mirror", "custom:test-wave", "custom:test-dots"} {
		v.SetModeSlug(slug)
		out := v.Render(frame, 48, 8, Themes[2])
		if strings.TrimSpace(out) == "" {
			t.Fatalf("expected non-empty render for %s", slug)
		}
		if got := len(strings.Split(out, "\n")); got != 8 {
			t.Fatalf("expected 8 rows for %s, got %d", slug, got)
		}
	}

	// NextMode wraps cleanly from the last custom visualizer back to built-in index 0.
	v.SetModeSlug("custom:test-dots")
	v.NextMode()
	if v.CustomIdx != -1 || v.Mode != VisArcEnCiel {
		t.Fatalf("expected wrap to VisArcEnCiel, got customIdx=%d mode=%v", v.CustomIdx, v.Mode)
	}
}
