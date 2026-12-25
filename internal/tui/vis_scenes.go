package tui

import (
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

// --- 4. Hyperspace (Customizable Audio-Reactive Starfield) ---
func (v *Visualizer) renderHyperspace(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Hyperspace
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	cx, cy := float64(c.pw)/2.0, float64(c.ph)/2.0
	speed := (0.0018 + (f.Bass*0.075+f.RMS*0.035)*cfg.BeatPulse) * cfg.Speed
	if speed < 0.001 {
		speed = 0.001
	}

	var cosA, sinA float64
	if cfg.Spin > 0 {
		angle := v.phase * 0.35 * cfg.Spin
		cosA = math.Cos(angle)
		sinA = math.Sin(angle)
	}

	count := min(cfg.Stars, len(v.stars))
	for i := 0; i < count; i++ {
		s := &v.stars[i]
		prevZ := s.z
		if cfg.Direction == "reverse" {
			s.z += speed
			if s.z >= 1.05 {
				s.z = 0.05
				prevZ = 0.05
			}
		} else {
			s.z -= speed
			if s.z <= 0.04 {
				s.z = 1.0
				prevZ = 1.0
			}
		}

		tailZ := prevZ
		if cfg.Trail != 1.0 {
			dz := prevZ - s.z
			tailZ = s.z + dz*cfg.Trail
			if tailZ < 0.04 {
				tailZ = 0.04
			}
			if tailZ > 1.2 {
				tailZ = 1.2
			}
		}

		sx, sy := s.x, s.y
		if cfg.Spin > 0 {
			sx = s.x*cosA - s.y*sinA
			sy = s.x*sinA + s.y*cosA
		}

		x0 := int(cx + (sx/tailZ)*cx*0.9)
		y0 := int(cy + (sy/tailZ)*cy*0.9)
		x1 := int(cx + (sx/s.z)*cx*0.9)
		y1 := int(cy + (sy/s.z)*cy*0.9)

		layer := uint8(1)
		if s.z < 0.35 {
			layer = 3
		} else if s.z < 0.65 {
			layer = 2
		}
		c.line(x0, y0, x1, y1, layer)
	}

	if cfg.CoreGlow {
		r := 1.0 + (f.Bass*3.0+f.RMS*1.5)*cfg.BeatPulse
		for dy := -int(r); dy <= int(r); dy++ {
			for dx := -int(r * 1.4); dx <= int(r*1.4); dx++ {
				dist := math.Sqrt(float64(dx*dx)/(1.4*1.4) + float64(dy*dy))
				if dist <= r {
					layer := uint8(2)
					if dist <= r*0.45 {
						layer = 3
					}
					c.set(int(cx)+dx, int(cy)+dy, layer)
				}
			}
		}
	}

	return c.render(hyperspacePalette(cfg.Palette, t))
}

func hyperspacePalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "cyan":
		return []lipgloss.Color{"#1e293b", "#0284c7", "#38bdf8", "#e0f2fe"}
	case "amber":
		return []lipgloss.Color{"#451a03", "#d97706", "#fbbf24", "#fef9c3"}
	case "crimson":
		return []lipgloss.Color{"#450a0a", "#dc2626", "#fb7185", "#ffe4e6"}
	case "mono":
		return []lipgloss.Color{"#3f3f46", "#71717a", "#d4d4d8", "#ffffff"}
	default:
		return []lipgloss.Color{t.Muted, t.Muted, t.Accent, t.Peak}
	}
}
