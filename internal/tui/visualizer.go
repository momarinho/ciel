package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

type VisMode int

const (
	VisArcEnCiel VisMode = iota
	VisBebop
	VisCava
	VisHyperspace
	VisDriversHigh
	VisPodcastScope
	VisMoon
	VisRooftop
	visModeCount
)

func (m VisMode) String() string {
	switch m {
	case VisArcEnCiel:
		return "Arc-en-Ciel"
	case VisBebop:
		return "Bebop"
	case VisCava:
		return "Cava"
	case VisHyperspace:
		return "Hyperspace"
	case VisDriversHigh:
		return "Driver's High"
	case VisPodcastScope:
		return "Podcast Scope"
	case VisMoon:
		return "The Moon"
	case VisRooftop:
		return "GTO Rooftop"
	default:
		return "Arc-en-Ciel"
	}
}

func (m VisMode) Slug() string {
	switch m {
	case VisArcEnCiel:
		return "arc-en-ciel"
	case VisBebop:
		return "bebop"
	case VisCava:
		return "cava"
	case VisHyperspace:
		return "hyperspace"
	case VisDriversHigh:
		return "drivers-high"
	case VisPodcastScope:
		return "scope"
	case VisMoon:
		return "moon"
	case VisRooftop:
		return "rooftop"
	default:
		return "arc-en-ciel"
	}
}

func ParseVisMode(name string) VisMode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bebop":
		return VisBebop
	case "cava":
		return VisCava
	case "hyperspace":
		return VisHyperspace
	case "drivers-high", "driver's high":
		return VisDriversHigh
	case "scope", "podcast", "podcast-scope":
		return VisPodcastScope
	case "moon", "the-moon", "the moon":
		return VisMoon
	case "rooftop", "gto", "gto-rooftop", "gto rooftop":
		return VisRooftop
	default:
		return VisArcEnCiel
	}
}

type star struct {
	x, y, z float64
}

type Visualizer struct {
	Mode  VisMode
	Cava  config.VisualizerConfig
	phase float64
	stars []star

	// Cached gradient styles for 60 FPS bar rendering.
	gradKey    string
	gradStyles []lipgloss.Style

	// Cached Kitty graphics Unicode-placeholder rendering.
	kittyFrame string
	kittyKey   string
	kittyTick  int
	kittySlot  uint32
}

func NewVisualizer(mode VisMode) *Visualizer {
	stars := make([]star, 160)
	for i := range stars {
		// Deterministic pseudo-random spread across [-1, 1] x [-1, 1].
		fi := float64(i + 1)
		stars[i] = star{
			x: math.Sin(fi*12.9898) * 0.95,
			y: math.Cos(fi*78.233) * 0.95,
			z: math.Mod(fi*0.137, 1.0) + 0.05,
		}
	}
	return &Visualizer{
		Mode:  mode,
		Cava:  config.DefaultVisualizer(),
		stars: stars,
	}
}

func (v *Visualizer) SetCavaConfig(cfg config.VisualizerConfig) {
	cfg.Normalize()
	v.Cava = cfg
	v.gradKey = ""
}

func (v *Visualizer) NextMode() {
	v.Mode = (v.Mode + 1) % visModeCount
}

func (v *Visualizer) Render(frame audio.Frame, width, height int, theme Theme) string {
	if width < 8 || height < 2 {
		return ""
	}
	// Subtle drift in silence; accelerates directly with audio loudness.
	v.phase += 0.008 + frame.RMS*0.22

	switch v.Mode {
	case VisBebop:
		return v.renderBebop(frame, width, height, theme)
	case VisCava:
		return v.renderCava(frame, width, height, theme)
	case VisHyperspace:
		return v.renderHyperspace(frame, width, height, theme)
	case VisDriversHigh:
		return v.renderDriversHigh(frame, width, height, theme)
	case VisPodcastScope:
		return v.renderScope(frame, width, height, theme)
	case VisMoon:
		return v.renderMoon(frame, width, height, theme)
	case VisRooftop:
		return v.renderRooftop(frame, width, height, theme)
	default:
		return v.renderArcEnCiel(frame, width, height, theme)
	}
}
