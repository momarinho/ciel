package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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

func TestVisStudioOpenRandomizeSaveAndRenderASCII(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	app := NewApp(Options{Config: config.Default(), Player: newMockPlayer()})
	app.width = 100
	app.height = 30
	app.frame = audio.Frame{Bars: []float64{0.3, 0.8, 0.5, 0.9}, Bass: 0.7, RMS: 0.5}

	// Press 'W' to open the embedded Visualizer Studio.
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'W'}})
	if app.overlay != OverlayVisStudio {
		t.Fatalf("expected OverlayVisStudio on 'W', got %v", app.overlay)
	}
	view := app.View()
	if !strings.Contains(view, "Visualizer Studio") || !strings.Contains(view, "Composition") {
		t.Fatalf("expected Studio view to render header & Composition panel, got:\n%s", view)
	}

	// Switch to Layer 1 tab ('2') and Layer 2 tab ('3'), then back to General ('1').
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	if app.studioTab != 1 {
		t.Fatalf("expected studioTab=1 on '2', got %d", app.studioTab)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	if app.studioTab != 2 {
		t.Fatalf("expected studioTab=2 on '3', got %d", app.studioTab)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})

	// Randomize ('r') and save ('s').
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	app.studioCfg.Name = "Studio ASCII"
	app.studioCfg.Layer1 = &config.VisLayerConfig{Style: "ascii", Glyphs: " .:-=+*#%@", BarWidth: 2, Gap: 1}
	app.studioCfg.Layer2 = &config.VisLayerConfig{Style: "none", BarWidth: 2, Gap: 1}
	app.studioCfg.Layout = "single"
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if app.overlay != OverlayNone {
		t.Fatalf("expected Studio to close after save")
	}
	if app.vis.ModeSlug() != "custom:studio-ascii" {
		t.Fatalf("expected saved studio preset active, got %q", app.vis.ModeSlug())
	}
	out := app.vis.Render(app.frame, 48, 8, Themes[2])
	if strings.TrimSpace(out) == "" {
		t.Fatalf("expected non-empty ASCII render from saved studio preset")
	}
}

func TestTwoSlotSplitAndOverlayLayouts(t *testing.T) {
	v := NewVisualizer(VisCava)
	frame := audio.Frame{Bars: []float64{0.3, 0.7, 0.9, 0.4, 0.6, 0.2}, Wave: []float64{0.1, 0.5, -0.4, 0.2}, Bass: 0.7, RMS: 0.5}
	for _, layout := range []string{"overlay", "split-v", "split-h"} {
		cfg := config.CustomVisConfig{
			Name:      "TwoSlot " + layout,
			Layout:    layout,
			Split:     40,
			Swap:      layout == "split-v",
			Divider:   layout != "overlay",
			Speed:     1.0,
			BeatBoost: 0.8,
			Layer1:    &config.VisLayerConfig{Style: "stars", FreqBand: "bass", Density: 1.4, Opacity: 0.7, Speed: 0.6, Colors: []string{"#05d9e8", "#7aa2f7"}, BarWidth: 2, Gap: 1},
			Layer2:    &config.VisLayerConfig{Style: "bars", FreqBand: "high", Reverse: true, Scale: 1.3, Mirror: true, Colors: []string{"#ff7edb", "#ff2a6d"}, BarWidth: 2, Gap: 1},
		}
		out := v.renderCustom(cfg, frame, 48, 8, Themes[2])
		if strings.TrimSpace(out) == "" || len(strings.Split(out, "\n")) != 8 {
			t.Fatalf("unexpected %s render output (rows=%d)", layout, len(strings.Split(out, "\n")))
		}
	}
}

func TestShaderCompileAndLayeredRender(t *testing.T) {
	expr, err := CompileShader("sin(dist(x,y)*8 - t*4) * (0.4 + bass) + bar/2")
	if err != nil {
		t.Fatalf("CompileShader valid expr failed: %v", err)
	}
	val := expr.eval(&ShaderEnv{X: 0.2, Y: -0.3, T: 1.0, Bass: 0.5, Bar: 0.8})
	if val == 0 {
		t.Fatalf("expected non-zero shader eval")
	}
	if _, err := CompileShader("sin(1 + "); err == nil {
		t.Fatalf("expected syntax error for unclosed paren")
	}

	// Render a 3-layer stack: stars + shader + bars.
	v := NewVisualizer(VisCava)
	frame := audio.Frame{Bars: []float64{0.3, 0.7, 0.9, 0.4, 0.6, 0.2}, Wave: []float64{0.1, 0.5, -0.4, 0.2}, Bass: 0.7, RMS: 0.5}
	cfg := config.CustomVisConfig{
		Name:      "Triple Stack",
		Style:     "shader",
		Shader:    "bar - abs(y)",
		Layers:    []string{"stars", "shader", "bars"},
		Colors:    []string{"#05d9e8", "#ff2a6d"},
		BarWidth:  2,
		Gap:       1,
		Speed:     1.0,
		BeatBoost: 0.8,
	}
	out := v.renderCustom(cfg, frame, 48, 8, Themes[2])
	if strings.TrimSpace(out) == "" || len(strings.Split(out, "\n")) != 8 {
		t.Fatalf("unexpected layered render output")
	}
}

func TestStudioV1ShaderNoiseBlendAndTrails(t *testing.T) {
	// Polar, beat, smoothstep, mix, and 2D value noise all parse and evaluate cleanly.
	expr, err := CompileShader("mix(smoothstep(0.1, 0.9, noise(x*2, y*2)), sin(angle*4 + r*6 - t), beat)")
	if err != nil {
		t.Fatalf("CompileShader v1 failed: %v", err)
	}
	_ = expr.eval(&ShaderEnv{X: 0.3, Y: -0.4, R: 0.5, Angle: -0.9, T: 1.2, Beat: 0.7})

	// Test add / xor cell blending.
	bg := formatRGBCell('░', rgb{100, 50, 200})
	fg := formatRGBCell('█', rgb{100, 200, 80})
	added := blendCellTokens(bg, fg, "add", rgb{0, 0, 0})
	if !strings.Contains(added, "200;250;255") {
		t.Fatalf("expected RGB sum clamped to 200;250;255 in add blend, got %q", added)
	}
	if xored := blendCellTokens(bg, fg, "xor", rgb{0, 0, 0}); xored != " " {
		t.Fatalf("expected xor of two non-empty cells to be blank space, got %q", xored)
	}

	// Test MilkDrop-style decaying trail buffer persists lit cells onto a blank frame.
	v := NewVisualizer(VisCava)
	lit := v.applyTrailFeedback(fg, 4, 2, 0.7, Themes[2])
	if !strings.Contains(lit, "█") {
		t.Fatalf("expected first frame to preserve lit glyph")
	}
	after := v.applyTrailFeedback("", 4, 2, 0.7, Themes[2])
	if !strings.Contains(after, "█") {
		t.Fatalf("expected decaying trail to persist glyph on blank frame, got %q", after)
	}
}
