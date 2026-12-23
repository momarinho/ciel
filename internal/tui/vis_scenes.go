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

// --- 5. Driver's High (Customizable Night Highway Perspective Grid + Horizon EQ) ---
func (v *Visualizer) renderDriversHigh(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.DriversHigh
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	horizonY := max(2, min(ph-3, int(float64(ph)*cfg.Horizon)))
	cx := float64(pw) / 2.0

	// 1. Optional twinkling starfield above the horizon.
	if cfg.Stars {
		for i, s := range v.stars {
			if i%2 == 1 {
				continue
			}
			sy := int(math.Abs(s.y) * float64(max(1, horizonY-2)))
			sx := int((s.x*0.5 + 0.5) * float64(pw-1))
			twinkle := math.Sin(v.phase*0.8 + float64(i)*1.7)
			if twinkle > 0.45-f.High*0.55-f.RMS*0.25 {
				layer := uint8(1)
				if twinkle > 0.8-f.High*0.3 {
					layer = 3
				}
				c.set(sx, sy, layer)
			}
		}
	}

	// 2. Pulsing sun behind the horizon.
	if cfg.SunStyle != "off" {
		sunR := float64(horizonY) * (0.42 + (f.Bass*0.45+f.RMS*0.15)*cfg.BeatPulse)
		if sunR > float64(horizonY)*1.15 {
			sunR = float64(horizonY) * 1.15
		}
		for x := int(cx - sunR*1.4); x <= int(cx+sunR*1.4); x++ {
			dx := (float64(x) - cx) / 1.4
			if math.Abs(dx) > sunR {
				continue
			}
			dy := math.Sqrt(sunR*sunR - dx*dx)
			topY := horizonY - int(dy)
			for y := topY; y < horizonY; y++ {
				switch cfg.SunStyle {
				case "solid":
					c.set(x, y, 3)
				case "ring":
					dist := math.Sqrt(dx*dx + float64(horizonY-y)*float64(horizonY-y))
					if dist >= sunR-1.8 {
						c.set(x, y, 3)
					}
				default: // "striped"
					if y%2 == 0 {
						c.set(x, y, 3)
					}
				}
			}
		}
	}

	// 3. Horizon skyline (audio-reactive EQ bars or retro wireframe mountains).
	switch cfg.Skyline {
	case "eq":
		if len(f.Bars) > 0 {
			maxPeakH := float64(horizonY) * 0.88
			for x := 0; x < pw; x++ {
				distFromCenter := math.Abs(float64(x)-cx) / max(1.0, cx)
				idx := int(distFromCenter * float64(len(f.Bars)-1))
				if idx >= len(f.Bars) {
					idx = len(f.Bars) - 1
				}
				amp := f.Bars[idx] * (0.65 + 0.35*cfg.BeatPulse)
				barH := int(clampUnit(amp) * maxPeakH)
				for y := horizonY - barH; y < horizonY; y++ {
					layer := uint8(2)
					if y < horizonY-int(maxPeakH*0.6) {
						layer = 3
					}
					c.set(x, y, layer)
				}
			}
		}
	case "mountains":
		prevY := horizonY
		for x := 0; x < pw; x++ {
			nx := math.Abs(float64(x)-cx) / max(1.0, cx)
			ridge := (math.Sin(float64(x)*0.11+0.4)*0.5 + 0.5) * (0.3 + nx*0.7)
			if nx < 0.25 {
				ridge *= nx / 0.25
			}
			barVal := f.Bass
			if len(f.Bars) > 0 {
				idx := int(nx * float64(len(f.Bars)-1))
				if idx >= len(f.Bars) {
					idx = len(f.Bars) - 1
				}
				barVal = f.Bars[idx]
			}
			peakH := ridge * float64(horizonY) * (0.40 + barVal*0.60*cfg.BeatPulse)
			y := horizonY - int(peakH)
			if x > 0 {
				c.line(x-1, prevY, x, y, 2)
			} else {
				c.set(x, y, 2)
			}
			prevY = y
		}
	}

	// 4. Horizon line.
	c.line(0, horizonY, pw-1, horizonY, 2)

	// 5. Converging road rays.
	lanes := cfg.RoadLanes
	spread := 0.64 / float64(max(1, lanes))
	for i := -lanes; i <= lanes; i++ {
		endX := int(cx + float64(i)*float64(pw)*spread)
		c.line(int(cx), horizonY, endX, ph-1, 1)
	}

	// 6. Scrolling horizontal depth lines.
	density := cfg.GridDensity
	scroll := math.Mod(v.phase*0.5*cfg.Speed, 1.0)
	for i := 0; i < density; i++ {
		d := (float64(i) + scroll) / float64(density)
		y := horizonY + int(d*d*float64(ph-1-horizonY))
		c.line(0, y, pw-1, y, 2)
	}

	return c.render(driversHighPalette(cfg.Palette, t))
}

func driversHighPalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "outrun":
		return []lipgloss.Color{"#4f46e5", "#06b6d4", "#ec4899", "#fbbf24"}
	case "synth":
		return []lipgloss.Color{"#4c1d95", "#a855f7", "#f43f5e", "#fde047"}
	case "emerald":
		return []lipgloss.Color{"#14532d", "#10b981", "#34d399", "#fef08a"}
	case "mono":
		return []lipgloss.Color{"#52525b", "#a1a1aa", "#e4e4e7", "#ffffff"}
	default: // "theme"
		return []lipgloss.Color{t.Muted, t.Accent2, t.Accent, t.Peak}
	}
}
