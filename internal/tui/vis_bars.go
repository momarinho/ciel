package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

var (
	cavaBlocksUp = [9]rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	cavaDotUp    = [5]rune{' ', '⣀', '⣤', '⣶', '⣿'}
	cavaDotDown  = [5]rune{' ', '⠉', '⠛', '⠿', '⣿'}
)

// CavaBarCount returns the number of spectrum bars that fit in width for the given config.
func CavaBarCount(width int, cfg config.VisualizerConfig) int {
	cfg.Normalize()
	step := cfg.BarWidth + cfg.BarSpacing
	maxFit := (width + cfg.BarSpacing) / step
	if maxFit < 4 {
		maxFit = 4
	}
	if cfg.Bars > 0 {
		if cfg.Bars < maxFit {
			return max(4, cfg.Bars)
		}
		return maxFit
	}
	return maxFit
}

// --- 1. Arc-en-Ciel (Flagship Customizable Prism Bars) ---
func (v *Visualizer) renderArcEnCiel(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.ArcEnCiel
	cfg.Normalize()

	step := cfg.BarWidth + cfg.BarSpacing
	numBars := max(1, (w+cfg.BarSpacing)/step)
	usedW := numBars*cfg.BarWidth + (numBars-1)*cfg.BarSpacing
	leftPad := strings.Repeat(" ", max(0, (w-usedW)/2))
	rightPad := strings.Repeat(" ", max(0, w-usedW-(w-usedW)/2))
	spaceStr := strings.Repeat(" ", cfg.BarSpacing)
	emptyStr := strings.Repeat(" ", cfg.BarWidth)

	orient := cfg.Orientation

	bars, peaks := selectSpectrumBars(f, numBars, orient, cfg.Reverse)
	if len(bars) == 0 {
		return strings.Repeat(strings.Repeat(" ", w)+"\n", h-1) + strings.Repeat(" ", w)
	}

	pal := arcEnCielPalette(cfg.Palette, t)
	lowStyle := lipgloss.NewStyle().Foreground(pal[0])
	midStyle := lipgloss.NewStyle().Foreground(pal[1])
	highStyle := lipgloss.NewStyle().Foreground(pal[2])
	peakStyle := lipgloss.NewStyle().Foreground(pal[3])

	peakRune := "▔"
	if r := []rune(cfg.PeakChar); len(r) > 0 {
		peakRune = string(r[0])
	}
	peakStr := strings.Repeat(peakRune, cfg.BarWidth)

	isCenter := orient == "center"
	isTop := orient == "top"
	gradH := h
	if isCenter {
		gradH = max(1, (h+1)/2)
	}
	var smoothStyles []lipgloss.Style
	if cfg.SmoothGradient {
		stops := []string{string(pal[0]), string(pal[1]), string(pal[2]), string(pal[3])}
		smoothStyles = v.getGradientStyles(gradH, t, stops)
	}

	var out strings.Builder
	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(leftPad)

		var rowLevel float64
		var inverted bool
		var ratio float64
		if isCenter {
			mid := float64(h) / 2.0
			if float64(row+1) <= mid || (h%2 == 1 && row == h/2) {
				dist := h/2 - row
				if h%2 == 0 {
					dist = h/2 - 1 - row
				}
				rowLevel = float64(max(0, dist))
				inverted = false
			} else {
				dist := row - h/2
				rowLevel = float64(max(0, dist))
				inverted = true
			}
			ratio = rowLevel / max(1.0, float64(gradH-1))
		} else if isTop {
			rowLevel = float64(row)
			inverted = true
			ratio = rowLevel / float64(max(1, h-1))
		} else {
			rowLevel = float64(h - 1 - row)
			inverted = false
			ratio = rowLevel / float64(max(1, h-1))
		}

		style := lowStyle
		if cfg.SmoothGradient && len(smoothStyles) > 0 {
			style = smoothStyles[min(len(smoothStyles)-1, int(rowLevel))]
		} else if ratio > 0.72 {
			style = highStyle
		} else if ratio > 0.38 {
			style = midStyle
		}

		halfH := float64(h)
		if isCenter {
			halfH = float64(max(1, h/2))
			if h%2 == 1 && row == h/2 {
				halfH = float64(h/2 + 1)
			}
		}

		for i := 0; i < numBars; i++ {
			if i > 0 && cfg.BarSpacing > 0 {
				out.WriteString(spaceStr)
			}
			valRows := clampUnit(bars[i]) * halfH
			pkRows := clampUnit(peaks[i]) * halfH
			cellFrac := valRows - rowLevel

			if cfg.PeakHold && !isCenter && pkRows > 0.05 && pkRows > rowLevel && pkRows <= rowLevel+1.0 && cellFrac < 0.25 {
				out.WriteString(peakStyle.Render(peakStr))
				continue
			}
			if cellFrac <= 0 {
				out.WriteString(emptyStr)
				continue
			}
			if cellFrac > 1 {
				cellFrac = 1
			}
			if cfg.BarStyle == "shade" {
				// Fade each bar continuously from solid baseline (█) through halftone (▓▒) to airy crest (░).
				tipDist := valRows - rowLevel
				out.WriteString(renderShadeCell(tipDist/max(1.0, halfH*0.85), cfg.BarWidth, style))
				continue
			}
			out.WriteString(renderCavaCell(cellFrac, cfg.BarWidth, cfg.BarStyle, inverted, style))
		}
		out.WriteString(rightPad)
	}
	return out.String()
}

func arcEnCielPalette(name string, t Theme) [4]lipgloss.Color {
	switch name {
	case "prism":
		return [4]lipgloss.Color{"#38bdf8", "#a855f7", "#fb7185", "#fde047"}
	case "ocean":
		return [4]lipgloss.Color{"#0284c7", "#2dd4bf", "#bae6fd", "#f0f9ff"}
	case "sunset":
		return [4]lipgloss.Color{"#f97316", "#ec4899", "#fde047", "#fffbeb"}
	case "mono":
		return [4]lipgloss.Color{"#52525b", "#a1a1aa", "#e4e4e7", "#ffffff"}
	default:
		return [4]lipgloss.Color{t.Low, t.Mid, t.High, t.Peak}
	}
}

// --- 3. Cava (Customizable 8-Level / LED / Block / Dot Stereo Spectrum) ---
func (v *Visualizer) renderCava(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava
	cfg.Normalize()

	numBars := CavaBarCount(w, cfg)
	usedW := numBars*cfg.BarWidth + (numBars-1)*cfg.BarSpacing
	if usedW > w {
		numBars = max(1, (w+cfg.BarSpacing)/(cfg.BarWidth+cfg.BarSpacing))
		usedW = numBars*cfg.BarWidth + (numBars-1)*cfg.BarSpacing
	}
	leftPad := max(0, (w-usedW)/2)
	rightPad := max(0, w-usedW-leftPad)

	bars, peaks := selectSpectrumBars(f, numBars, cfg.Orientation, cfg.Reverse)
	if len(bars) == 0 {
		return strings.Repeat(strings.Repeat(" ", w)+"\n", h-1) + strings.Repeat(" ", w)
	}

	peakStyle := lipgloss.NewStyle().Foreground(t.Peak)
	if len(cfg.Gradient) >= 2 {
		if last := strings.TrimSpace(cfg.Gradient[len(cfg.Gradient)-1]); last != "" {
			peakStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(last))
		}
	}

	peakRune := "▔"
	if r := []rune(cfg.PeakChar); len(r) > 0 {
		peakRune = string(r[0])
	}
	peakStr := strings.Repeat(peakRune, cfg.BarWidth)
	emptyStr := strings.Repeat(" ", cfg.BarWidth)
	spaceStr := strings.Repeat(" ", cfg.BarSpacing)
	leftPadStr := strings.Repeat(" ", leftPad)
	rightPadStr := strings.Repeat(" ", rightPad)

	isCenter := cfg.Orientation == "center"
	isTop := cfg.Orientation == "top"
	gradH := h
	if isCenter {
		gradH = max(1, (h+1)/2)
	}
	rowStyles := v.getGradientStyles(gradH, t, cfg.Gradient)

	var out strings.Builder
	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(leftPadStr)

		var rowLevel float64
		var inverted bool
		var style lipgloss.Style

		if isCenter {
			mid := float64(h) / 2.0
			if float64(row+1) <= mid || (h%2 == 1 && row == h/2) {
				dist := h/2 - row
				if h%2 == 0 {
					dist = h/2 - 1 - row
				}
				rowLevel = float64(max(0, dist))
				inverted = false
			} else {
				dist := row - h/2
				rowLevel = float64(max(0, dist))
				inverted = true
			}
			style = rowStyles[min(len(rowStyles)-1, int(rowLevel))]
		} else if isTop {
			rowLevel = float64(row)
			inverted = true
			style = rowStyles[min(len(rowStyles)-1, row)]
		} else {
			rowLevel = float64(h - 1 - row)
			inverted = false
			style = rowStyles[min(len(rowStyles)-1, h-1-row)]
		}

		halfH := float64(h)
		if isCenter {
			halfH = float64(max(1, h/2))
			if h%2 == 1 && row == h/2 {
				halfH = float64(h/2 + 1)
			}
		}

		for i := 0; i < numBars; i++ {
			if i > 0 && cfg.BarSpacing > 0 {
				out.WriteString(spaceStr)
			}
			valRows := clampUnit(bars[i]) * halfH
			pkRows := clampUnit(peaks[i]) * halfH
			cellFrac := valRows - rowLevel

			if cfg.PeakHold && !isCenter && pkRows > 0.05 && pkRows > rowLevel && pkRows <= rowLevel+1.0 && cellFrac < 0.25 {
				out.WriteString(peakStyle.Render(peakStr))
				continue
			}
			if cellFrac <= 0 {
				out.WriteString(emptyStr)
				continue
			}
			if cellFrac > 1 {
				cellFrac = 1
			}
			out.WriteString(renderCavaCell(cellFrac, cfg.BarWidth, cfg.BarStyle, inverted, style))
		}
		out.WriteString(rightPadStr)
	}
	return out.String()
}

func renderShadeCell(density float64, barWidth int, style lipgloss.Style) string {
	d := clampUnit(density)
	var ch string
	switch {
	case d < 0.22:
		ch = "░"
	case d < 0.45:
		ch = "▒"
	case d < 0.72:
		ch = "▓"
	default:
		ch = "█"
	}
	return style.Render(strings.Repeat(ch, barWidth))
}

func renderCavaCell(frac float64, barWidth int, barStyle string, inverted bool, style lipgloss.Style) string {
	switch barStyle {
	case "led":
		if frac < 0.15 {
			return strings.Repeat(" ", barWidth)
		}
		return style.Render(strings.Repeat("▆", barWidth))

	case "block":
		if frac >= 0.65 {
			return style.Render(strings.Repeat("█", barWidth))
		}
		if frac >= 0.2 {
			if inverted {
				return style.Render(strings.Repeat("▀", barWidth))
			}
			return style.Render(strings.Repeat("▄", barWidth))
		}
		return strings.Repeat(" ", barWidth)

	case "dot":
		lvl := int(math.Round(frac * 4.0))
		if lvl <= 0 {
			return strings.Repeat(" ", barWidth)
		}
		if lvl > 4 {
			lvl = 4
		}
		ch := cavaDotUp[lvl]
		if inverted {
			ch = cavaDotDown[lvl]
		}
		return style.Render(strings.Repeat(string(ch), barWidth))

	default: // "cava" 8-level unicode blocks
		lvl := int(math.Round(frac * 8.0))
		if lvl <= 0 {
			return strings.Repeat(" ", barWidth)
		}
		if lvl > 8 {
			lvl = 8
		}
		if !inverted || lvl == 8 {
			return style.Render(strings.Repeat(string(cavaBlocksUp[lvl]), barWidth))
		}
		comp := cavaBlocksUp[8-lvl]
		return style.Reverse(true).Render(strings.Repeat(string(comp), barWidth))
	}
}

func selectSpectrumBars(f audio.Frame, numBars int, orientation string, reverse bool) ([]float64, []float64) {
	monoBars := f.Bars
	monoPeaks := f.Peaks
	if len(monoBars) == 0 {
		return nil, nil
	}

	bars := make([]float64, numBars)
	peaks := make([]float64, numBars)

	if orientation == "stereo-mirror" && len(f.BarsL) > 0 && len(f.BarsR) > 0 {
		half := numBars / 2
		for i := 0; i < numBars; i++ {
			if i < half {
				pos := i
				if reverse {
					pos = half - 1 - i
				}
				srcIdx := pos * len(f.BarsL) / max(1, half)
				bars[i] = f.BarsL[srcIdx]
				if srcIdx < len(f.PeaksL) {
					peaks[i] = f.PeaksL[srcIdx]
				}
			} else {
				ri := i - half
				rightLen := numBars - half
				pos := rightLen - 1 - ri
				if reverse {
					pos = ri
				}
				srcIdx := pos * len(f.BarsR) / max(1, rightLen)
				bars[i] = f.BarsR[srcIdx]
				if srcIdx < len(f.PeaksR) {
					peaks[i] = f.PeaksR[srcIdx]
				}
			}
		}
		return bars, peaks
	}

	for i := 0; i < numBars; i++ {
		idx := i
		if reverse {
			idx = numBars - 1 - i
		}
		srcIdx := idx * len(monoBars) / numBars
		bars[i] = monoBars[srcIdx]
		if srcIdx < len(monoPeaks) {
			peaks[i] = monoPeaks[srcIdx]
		}
	}
	return bars, peaks
}
