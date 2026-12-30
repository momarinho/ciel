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
	case VisRooftop:
		return "Rooftop"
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
	Mode          VisMode
	Cava          config.VisualizerConfig
	Fullscreen    bool
	CustomPresets []config.CustomVisConfig
	CustomIdx     int // -1 when a built-in VisMode is active
	phase         float64
	stars         []star

	// Cached gradient styles for 60 FPS bar rendering.
	gradKey    string
	gradStyles []lipgloss.Style

	// Cached Kitty graphics Unicode-placeholder rendering.
	kittyFrame string
	kittyKey   string
	kittyTick  int
	kittySlot  uint32

	// MilkDrop-style decaying RGB trail buffer for Studio presets.
	trailW, trailH int
	trailBuf       []trailCell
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
		Mode:      mode,
		Cava:      config.DefaultVisualizer(),
		CustomIdx: -1,
		stars:     stars,
	}
}

func (v *Visualizer) ActiveCustom() *config.CustomVisConfig {
	if v.CustomIdx >= 0 && v.CustomIdx < len(v.CustomPresets) {
		return &v.CustomPresets[v.CustomIdx]
	}
	return nil
}

func (v *Visualizer) ModeLabel() string {
	if c := v.ActiveCustom(); c != nil {
		return c.Name
	}
	return v.Mode.String()
}

func (v *Visualizer) ModeSlug() string {
	if c := v.ActiveCustom(); c != nil {
		return "custom:" + c.Slug
	}
	return v.Mode.Slug()
}

func (v *Visualizer) SetModeSlug(slug string) {
	if strings.HasPrefix(slug, "custom:") {
		want := strings.TrimPrefix(slug, "custom:")
		for i, c := range v.CustomPresets {
			if c.Slug == want {
				v.CustomIdx = i
				return
			}
		}
	}
	v.CustomIdx = -1
	v.Mode = ParseVisMode(slug)
}

func (v *Visualizer) SetCavaConfig(cfg config.VisualizerConfig) {
	cfg.Normalize()
	v.Cava = cfg
	v.gradKey = ""
}

func (v *Visualizer) NextMode() {
	total := int(visModeCount) + len(v.CustomPresets)
	cur := int(v.Mode)
	if v.CustomIdx >= 0 && v.CustomIdx < len(v.CustomPresets) {
		cur = int(visModeCount) + v.CustomIdx
	}
	next := (cur + 1) % total
	if next < int(visModeCount) {
		v.CustomIdx = -1
		v.Mode = VisMode(next)
	} else {
		v.CustomIdx = next - int(visModeCount)
	}
}

func (v *Visualizer) Render(frame audio.Frame, width, height int, theme Theme) string {
	if width < 8 || height < 2 {
		return ""
	}
	// Subtle drift in silence; accelerates directly with audio loudness.
	v.phase += 0.008 + frame.RMS*0.22

	if c := v.ActiveCustom(); c != nil {
		return v.renderCustom(*c, frame, width, height, theme)
	}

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
	case VisRooftop:
		return v.renderRooftop(frame, width, height, theme)
	default:
		return v.renderArcEnCiel(frame, width, height, theme)
	}
}
