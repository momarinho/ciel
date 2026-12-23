package tui

import (
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

// --- 2. Bebop (Customizable Audio-Reactive Jazz-Noir Braille Waves) ---
func (v *Visualizer) renderBebop(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Bebop
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	midY := float64(ph) / 2.0

	waves := []struct {
		energy float64
		freq   float64
		speed  float64
		layer  uint8
	}{
		{0.03 + f.Bass*0.92*cfg.BeatPulse, 0.045, 1.0, 1},
		{0.02 + f.Mid*0.85*cfg.BeatPulse, 0.085, 1.45, 2},
		{0.015 + f.High*0.80*cfg.BeatPulse, 0.135, 2.0, 3},
	}

	limit := min(cfg.WaveCount, len(waves))
	for wi, wv := range waves[:limit] {
		baseAmp := (float64(ph) * 0.42) * wv.energy * cfg.Amplitude
		prevY := -1
		prevMY := -1
		for x := 0; x < pw; x++ {
			nx := float64(x) / float64(max(1, pw-1))
			specMod := 1.0
			if len(f.Bars) > 0 {
				bIdx := int(nx * float64(len(f.Bars)-1))
				if wi == 1 {
					bIdx = len(f.Bars) - 1 - bIdx
				}
				specMod = 0.35 + f.Bars[bIdx]*1.15
			}
			waveMod := 0.0
			if len(f.Wave) > 1 {
				wIdx := int(nx * float64(len(f.Wave)-1))
				waveMod = f.Wave[wIdx] * float64(ph) * 0.38 * cfg.Amplitude
			}

			var offset float64
			switch cfg.Source {
			case "wave":
				offset = waveMod * (0.45 + 0.55*wv.energy)
				if offset == 0 {
					offset = math.Sin(float64(x)*wv.freq+v.phase*wv.speed*cfg.Speed) * baseAmp
				}
			case "blend":
				sine := math.Sin(float64(x)*wv.freq+v.phase*wv.speed*cfg.Speed) * baseAmp * specMod
				offset = sine*0.55 + waveMod*0.45
			default: // "spectrum"
				offset = math.Sin(float64(x)*wv.freq+v.phase*wv.speed*cfg.Speed) * baseAmp * specMod
			}

			y := int(midY + offset)
			my := int(midY - offset)

			switch cfg.Style {
			case "dotted":
				if x%2 == 0 {
					c.set(x, y, wv.layer)
					if cfg.Thickness {
						c.set(x, y+1, wv.layer)
					}
					if cfg.Mirror {
						c.set(x, my, wv.layer)
						if cfg.Thickness {
							c.set(x, my-1, wv.layer)
						}
					}
				}
			case "filled":
				lo, hi := int(midY), y
				if hi < lo {
					lo, hi = hi, lo
				}
				for yy := lo; yy <= hi; yy++ {
					if yy%2 == 0 || yy == y {
						c.set(x, yy, wv.layer)
					}
				}
				if cfg.Mirror {
					mlo, mhi := int(midY), my
					if mhi < mlo {
						mlo, mhi = mhi, mlo
					}
					for yy := mlo; yy <= mhi; yy++ {
						if yy%2 == 0 || yy == my {
							c.set(x, yy, wv.layer)
						}
					}
				}
			default: // "line"
				if prevY >= 0 {
					c.line(x-1, prevY, x, y, wv.layer)
					if cfg.Thickness {
						c.line(x-1, prevY+1, x, y+1, wv.layer)
					}
				} else {
					c.set(x, y, wv.layer)
				}
				if cfg.Mirror {
					if prevMY >= 0 {
						c.line(x-1, prevMY, x, my, wv.layer)
						if cfg.Thickness {
							c.line(x-1, prevMY-1, x, my-1, wv.layer)
						}
					} else {
						c.set(x, my, wv.layer)
					}
				}
			}
			prevY = y
			prevMY = my
		}
	}

	return c.render(bebopPalette(cfg.Palette, t))
}

func bebopPalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "noir":
		return []lipgloss.Color{t.Muted, "#56b6c2", "#e8a849", "#e05a47"}
	case "amber":
		return []lipgloss.Color{t.Muted, "#78350f", "#d97706", "#fbbf24"}
	case "ocean":
		return []lipgloss.Color{t.Muted, "#0369a1", "#06b6d4", "#67e8f9"}
	case "mono":
		return []lipgloss.Color{"#52525b", "#a1a1aa", "#e4e4e7", "#ffffff"}
	default:
		return []lipgloss.Color{t.Muted, t.Low, t.Mid, t.High}
	}
}

// --- 6. Podcast Scope (Customizable Phosphor Oscilloscope) ---
func (v *Visualizer) renderScope(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Scope
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	midY := float64(ph) / 2.0

	if cfg.Grid {
		for x := 0; x < pw; x += max(8, pw/8) {
			for y := 0; y < ph; y += 3 {
				c.set(x, y, 0)
			}
		}
		for y := 0; y < ph; y += max(4, ph/4) {
			for x := 0; x < pw; x += 4 {
				c.set(x, y, 0)
			}
		}
	}

	if cfg.Baseline {
		for x := 0; x < pw; x += 3 {
			c.set(x, int(midY), 1)
		}
	}

	drawTrace := func(samples []float64, centerY, scale float64, layer, thickLayer uint8) {
		if len(samples) <= 1 {
			return
		}
		data := samples
		if cfg.Smooth && len(samples) >= 3 {
			smoothed := make([]float64, len(samples))
			for i := range samples {
				lo := max(0, i-1)
				hi := min(len(samples)-1, i+1)
				smoothed[i] = (samples[lo] + samples[i] + samples[hi]) / 3.0
			}
			data = smoothed
		}
		prevY := -1
		prevMY := -1
		for x := 0; x < pw; x++ {
			idx := x * (len(data) - 1) / max(1, pw-1)
			offset := data[idx] * scale * cfg.Gain
			y := int(centerY - offset)
			my := int(centerY + offset)

			switch cfg.Style {
			case "dots":
				c.set(x, y, layer)
				if cfg.Thickness {
					c.set(x, y+1, thickLayer)
				}
			case "bars":
				lo, hi := int(centerY), y
				if hi < lo {
					lo, hi = hi, lo
				}
				if x%2 == 0 {
					c.line(x, lo, x, hi, layer)
					if cfg.Thickness && x+1 < pw {
						c.line(x+1, lo, x+1, hi, layer)
					}
				}
			case "mirror":
				if prevY >= 0 {
					c.line(x-1, prevY, x, y, layer)
					c.line(x-1, prevMY, x, my, thickLayer)
				} else {
					c.set(x, y, layer)
					c.set(x, my, thickLayer)
				}
				if cfg.Thickness {
					c.set(x, y+1, layer)
					c.set(x, my-1, thickLayer)
				}
			default: // "line"
				if prevY >= 0 {
					c.line(x-1, prevY, x, y, layer)
				} else {
					c.set(x, y, layer)
				}
				if cfg.Thickness {
					if prevY >= 0 {
						c.line(x-1, prevY+1, x, y+1, thickLayer)
					} else {
						c.set(x, y+1, thickLayer)
					}
				}
			}
			prevY = y
			prevMY = my
		}
	}

	if cfg.Stereo && len(f.WaveL) > 1 && len(f.WaveR) > 1 {
		drawTrace(f.WaveL, float64(ph)*0.30, float64(ph)*0.24, 2, 3)
		drawTrace(f.WaveR, float64(ph)*0.72, float64(ph)*0.24, 3, 2)
	} else {
		drawTrace(f.Wave, midY, float64(ph)*0.44, 2, 3)
	}

	return c.render(scopePalette(cfg.Palette, t))
}

func scopePalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "phosphor":
		return []lipgloss.Color{"#14532d", "#166534", "#4ade80", "#dcfce7"}
	case "amber":
		return []lipgloss.Color{"#451a03", "#92400e", "#fbbf24", "#fef3c7"}
	case "cyan":
		return []lipgloss.Color{"#083344", "#0e7490", "#22d3ee", "#ecfeff"}
	case "mono":
		return []lipgloss.Color{"#3f3f46", "#71717a", "#e4e4e7", "#ffffff"}
	default:
		return []lipgloss.Color{t.Muted, t.Border, t.Accent, t.Peak}
	}
}
