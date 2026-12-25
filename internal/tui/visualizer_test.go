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
	if visModeCount != 8 {
		t.Fatalf("expected 8 visualizer modes, got %d", visModeCount)
	}
	if ParseVisMode("rooftop") != VisRooftop {
		t.Fatalf("expected ParseVisMode('rooftop') == VisRooftop")
	}
	if ParseVisMode("moon") != VisMoon {
		t.Fatalf("expected ParseVisMode('moon') == VisMoon")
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

	// Ensure ANSI 'default' theme preserves native ANSI stops instead of fake hardcoded hex.
	ansiStyles := v.getGradientStyles(4, Themes[0], []string{"2", "6", "3", "1"})
	if fg := ansiStyles[0].GetForeground(); fg != Themes[0].Low {
		t.Fatalf("expected native ANSI foreground %q, got %q", Themes[0].Low, fg)
	}
}

func TestDriversHighCustomizationsRenderExactHeight(t *testing.T) {
	v := NewVisualizer(VisDriversHigh)
	frame := audio.Frame{
		Bars: make([]float64, 24),
		Bass: 0.7,
		Mid:  0.5,
		High: 0.4,
		RMS:  0.55,
	}
	for i := range frame.Bars {
		frame.Bars[i] = float64(i%6+1) / 6.0
	}

	const w, h = 64, 9
	for _, sun := range []string{"striped", "solid", "ring", "off"} {
		for _, sky := range []string{"eq", "mountains", "off"} {
			for _, pal := range []string{"theme", "outrun", "synth", "emerald", "mono"} {
				cfg := config.DefaultVisualizer()
				cfg.DriversHigh.SunStyle = sun
				cfg.DriversHigh.Skyline = sky
				cfg.DriversHigh.Palette = pal
				cfg.DriversHigh.Stars = true
				cfg.DriversHigh.Horizon = 0.4
				cfg.DriversHigh.Speed = 1.6
				cfg.DriversHigh.GridDensity = 8
				cfg.DriversHigh.RoadLanes = 6
				cfg.DriversHigh.BeatPulse = 1.4
				v.SetCavaConfig(cfg)

				out := v.Render(frame, w, h, ThemeByName("ciel-dark"))
				lines := strings.Split(out, "\n")
				if len(lines) != h {
					t.Fatalf("sun=%s sky=%s pal=%s: expected %d lines, got %d", sun, sky, pal, h, len(lines))
				}
			}
		}
	}
}

func TestAllOtherVisualizerCustomizationsRenderExactHeight(t *testing.T) {
	frame := audio.Frame{
		Bars:  []float64{0.3, 0.6, 0.8, 0.5, 0.4, 0.7, 0.2, 0.9},
		Peaks: []float64{0.5, 0.7, 0.9, 0.6, 0.5, 0.8, 0.4, 1.0},
		Wave:  make([]float64, 64),
		Bass:  0.6,
		Mid:   0.5,
		High:  0.4,
		RMS:   0.5,
	}
	for i := range frame.Wave {
		frame.Wave[i] = float64(i%8-4) / 4.0
	}
	th := ThemeByName("ciel-dark")
	const w, h = 60, 8

	// Arc-en-Ciel (flagship customizable prism bars)
	v := NewVisualizer(VisArcEnCiel)
	for _, style := range []string{"shade", "cava", "led", "dot"} {
		for _, orient := range []string{"bottom", "top", "center", "stereo-mirror"} {
			cfg := config.DefaultVisualizer()
			cfg.ArcEnCiel.BarWidth = 2
			cfg.ArcEnCiel.BarSpacing = 1
			cfg.ArcEnCiel.BarStyle = style
			cfg.ArcEnCiel.Orientation = orient
			cfg.ArcEnCiel.Mirror = true // legacy mirror=true must not hijack explicit orientation="bottom"
			cfg.ArcEnCiel.Reverse = (style == "led")
			cfg.ArcEnCiel.SmoothGradient = (orient != "top")
			cfg.ArcEnCiel.PeakChar = "━"
			cfg.ArcEnCiel.Palette = "prism"
			v.SetCavaConfig(cfg)
			if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
				t.Fatalf("arc-en-ciel style=%s orient=%s: got %d lines, want %d", style, orient, len(lines), h)
			}
		}
	}

	// Bebop (Braille waves)
	v = NewVisualizer(VisBebop)
	for _, st := range []string{"line", "filled", "dotted"} {
		for _, src := range []string{"spectrum", "wave", "blend"} {
			cfg := config.DefaultVisualizer()
			cfg.Bebop.Style = st
			cfg.Bebop.Source = src
			cfg.Bebop.Thickness = (st == "line")
			cfg.Bebop.BeatPulse = 1.4
			cfg.Bebop.Mirror = (src == "blend")
			cfg.Bebop.WaveCount = 3
			cfg.Bebop.Palette = "amber"
			v.SetCavaConfig(cfg)
			if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
				t.Fatalf("bebop style=%s src=%s: got %d lines, want %d", st, src, len(lines), h)
			}
		}
	}

	// Hyperspace
	v = NewVisualizer(VisHyperspace)
	for _, dir := range []string{"forward", "reverse"} {
		cfg := config.DefaultVisualizer()
		cfg.Hyperspace.Stars = 140
		cfg.Hyperspace.Trail = 2.0
		cfg.Hyperspace.Spin = 1.2
		cfg.Hyperspace.CoreGlow = true
		cfg.Hyperspace.Direction = dir
		cfg.Hyperspace.Palette = "cyan"
		v.SetCavaConfig(cfg)
		if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
			t.Fatalf("hyperspace dir=%s: got %d lines, want %d", dir, len(lines), h)
		}
	}

	// Podcast Scope
	frame.WaveL = frame.Wave
	frame.WaveR = frame.Wave
	v = NewVisualizer(VisPodcastScope)
	for _, st := range []string{"line", "mirror", "bars", "dots"} {
		for _, stereo := range []bool{false, true} {
			cfg := config.DefaultVisualizer()
			cfg.Scope.Style = st
			cfg.Scope.Thickness = true
			cfg.Scope.Baseline = false
			cfg.Scope.Grid = true
			cfg.Scope.Smooth = true
			cfg.Scope.Stereo = stereo
			cfg.Scope.Palette = "phosphor"
			v.SetCavaConfig(cfg)
			if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
				t.Fatalf("scope style=%s stereo=%v: got %d lines, want %d", st, stereo, len(lines), h)
			}
		}
	}

	// The Moon
	v = NewVisualizer(VisMoon)
	for _, cs := range []string{"auto", "kitty", "braille", "hd", "ascii", "code", "shade"} {
		for _, pal := range []string{"edgerunners", "theme", "cyan", "mono"} {
			cfg := config.DefaultVisualizer()
			cfg.Moon.Charset = cs
			cfg.Moon.Palette = pal
			cfg.Moon.Figures = true
			cfg.Moon.Stars = true
			cfg.Moon.EarthSize = 1.1
			cfg.Moon.BeatPulse = 1.2
			v.SetCavaConfig(cfg)
			if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
				t.Fatalf("moon charset=%s palette=%s: got %d lines, want %d", cs, pal, len(lines), h)
			}
		}
	}

	// GTO Rooftop
	v = NewVisualizer(VisRooftop)
	for _, cs := range []string{"auto", "kitty", "braille", "hd", "ascii", "code", "shade"} {
		for _, pal := range []string{"ink", "amber", "cyan", "theme"} {
			cfg := config.DefaultVisualizer()
			cfg.Rooftop.Charset = cs
			cfg.Rooftop.Palette = pal
			cfg.Rooftop.Clouds = true
			cfg.Rooftop.Figure = true
			cfg.Rooftop.BeatPulse = 1.2
			v.SetCavaConfig(cfg)
			if lines := strings.Split(v.Render(frame, w, h, th), "\n"); len(lines) != h {
				t.Fatalf("rooftop charset=%s palette=%s: got %d lines, want %d", cs, pal, len(lines), h)
			}
		}
	}

	// Verify exact line counts across wide compact dropdown strip and fullscreen.
	for _, mode := range []VisMode{VisMoon, VisRooftop} {
		v = NewVisualizer(mode)
		cfg := config.DefaultVisualizer()
		v.SetCavaConfig(cfg)
		for _, dims := range [][2]int{{116, 14}, {120, 30}} {
			if lines := strings.Split(v.Render(frame, dims[0], dims[1], th), "\n"); len(lines) != dims[1] {
				t.Fatalf("mode=%s dims=%dx%d: got %d lines, want %d", mode, dims[0], dims[1], len(lines), dims[1])
			}
		}
	}
}

func TestAudioReactivityIdleVsActive(t *testing.T) {
	silent := audio.Frame{Bars: make([]float64, 24), Peaks: make([]float64, 24), Wave: make([]float64, 64)}
	active := audio.Frame{
		Bars:  make([]float64, 24),
		Peaks: make([]float64, 24),
		Wave:  make([]float64, 64),
		Bass:  0.85,
		Mid:   0.65,
		High:  0.55,
		RMS:   0.70,
	}
	for i := range active.Bars {
		active.Bars[i] = 0.75
		active.Peaks[i] = 0.9
	}

	vIdle := NewVisualizer(VisBebop)
	vActive := NewVisualizer(VisBebop)
	vIdle.Render(silent, 60, 8, ThemeByName("ciel-dark"))
	vActive.Render(active, 60, 8, ThemeByName("ciel-dark"))
	if vIdle.phase <= 0 || vActive.phase <= vIdle.phase*5 {
		t.Fatalf("expected subtle idle drift and much faster active phase: idle=%v active=%v", vIdle.phase, vActive.phase)
	}

	// Arc-en-Ciel renders empty space in silence and visible bars with audio.
	vBar := NewVisualizer(VisArcEnCiel)
	idleBar := vBar.Render(silent, 40, 6, ThemeByName("ciel-dark"))
	activeBar := vBar.Render(active, 40, 6, ThemeByName("ciel-dark"))
	if strings.TrimSpace(idleBar) != "" || strings.TrimSpace(activeBar) == "" {
		t.Fatalf("expected Arc-en-Ciel bars to stay blank in silence and light up on audio")
	}

	// Hyperspace moves significantly faster with bass/RMS than in silence.
	hsIdle := NewVisualizer(VisHyperspace)
	hsActive := NewVisualizer(VisHyperspace)
	z0 := hsIdle.stars[0].z
	hsIdle.Render(silent, 40, 6, ThemeByName("ciel-dark"))
	hsActive.Render(active, 40, 6, ThemeByName("ciel-dark"))
	dIdle := z0 - hsIdle.stars[0].z
	dActive := z0 - hsActive.stars[0].z
	if dIdle <= 0 || dActive <= dIdle*10 {
		t.Fatalf("expected subtle Hyperspace drift vs strong beat acceleration: dIdle=%v dActive=%v", dIdle, dActive)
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
