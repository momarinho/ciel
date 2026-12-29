package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

func (v *Visualizer) renderCustomDots(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	styles := customGradientStyles(h, cv.Colors, t)
	lines := make([]string, h)
	dot := '●'
	if custom := []rune(cv.Glyphs); len(custom) >= 2 {
		dot = custom[len(custom)-1]
	}
	step := max(1, cv.BarWidth+cv.Gap)
	mid := float64(h) / 2.0
	boost := 1.0 + f.Bass*cv.BeatBoost*0.4

	rowGap := max(1, cv.RowGap)
	for row := 0; row < h; row++ {
		if rowGap > 1 && row%rowGap != 0 {
			lines[row] = strings.Repeat(" ", w)
			continue
		}
		var b strings.Builder
		effRow := row
		if cv.Invert {
			effRow = h - 1 - row
		}
		thresh := float64(h-1-effRow) / float64(max(1, h-1))
		colorIdx := h - 1 - effRow
		if cv.Mirror {
			thresh = math.Abs(float64(effRow)+0.5-mid) / max(0.5, mid)
			colorIdx = clampInt(int(thresh*float64(h-1)+0.5), 0, h-1)
		}
		st := styles[colorIdx]
		for x := 0; x < w; x++ {
			if x%step >= cv.BarWidth {
				b.WriteByte(' ')
				continue
			}
			level := 0.0
			if len(f.Bars) > 0 {
				idx := (x * len(f.Bars)) / max(1, w)
				level = clampUnit(f.Bars[min(idx, len(f.Bars)-1)] * boost)
			}
			if level >= thresh && level > 0.05 {
				b.WriteString(st.Render(string(dot)))
			} else {
				b.WriteByte(' ')
			}
		}
		lines[row] = b.String()
	}
	return strings.Join(lines, "\n")
}

func (v *Visualizer) renderCustomWave(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	pw, ph := w*2, h*4
	canvas := newPixelCanvas(pw, ph)
	stops := make([]rgb, 0, len(cv.Colors))
	for _, c := range cv.Colors {
		if parsed, ok := parseColorRGB(lipgloss.Color(strings.TrimSpace(c))); ok {
			stops = append(stops, parsed)
		}
	}
	cLow := rgb{56, 189, 248}
	cHigh := rgb{251, 191, 36}
	if p, ok := parseColorRGB(t.Accent); ok {
		cLow = p
	}
	if p, ok := parseColorRGB(t.Peak); ok {
		cHigh = p
	}
	if len(stops) >= 2 {
		cLow = stops[0]
		cHigh = stops[len(stops)-1]
	} else if len(stops) == 1 {
		cLow = stops[0]
		cHigh = stops[0]
	}

	wave := f.Wave
	if len(wave) == 0 {
		wave = make([]float64, max(16, pw))
		for i := range wave {
			wave[i] = math.Sin(float64(i)*0.09+v.phase*cv.Speed) * 0.12
		}
	}
	midY := float64(ph) * 0.5
	amp := float64(ph) * 0.42 * (1.0 + f.Bass*cv.BeatBoost*0.3)
	density := cv.Density
	if density <= 0 {
		density = 1.0
	}
	thickness := max(1, cv.Thickness)
	if cv.ShowAxis {
		axisCol := rgb{90, 100, 120}
		if p, ok := parseColorRGB(t.Border); ok {
			axisCol = p
		}
		ay := clampInt(int(midY), 0, ph-1)
		for x := 0; x < pw; x += 2 {
			canvas.set(x, ay, axisCol, 0.35, true)
		}
	}
	prevY := int(midY)
	for x := 0; x < pw; x++ {
		idx := int(float64(x)*density*float64(len(wave))/float64(max(1, pw))) % max(1, len(wave))
		sample := clampFloat(wave[idx], -1, 1)
		y := clampInt(int(midY-sample*amp), 0, ph-1)
		col := lerpRGB(cLow, cHigh, math.Abs(sample))
		drawSpan := func(px, ya, yb int, c rgb, lum float64) {
			if ya > yb {
				ya, yb = yb, ya
			}
			for yy := ya; yy <= yb; yy++ {
				canvas.set(px, yy, c, lum, true)
			}
		}
		if cv.FillArea {
			drawSpan(x, int(midY), y, lerpRGB(cLow, col, 0.55), 0.72)
		}
		if x == 0 {
			drawSpan(x, clampInt(y-thickness/2, 0, ph-1), clampInt(y+(thickness-1)/2, 0, ph-1), col, 1.0)
		} else {
			y0, y1 := prevY, y
			if y0 > y1 {
				y0, y1 = y1, y0
			}
			drawSpan(x, clampInt(y0-thickness/2, 0, ph-1), clampInt(y1+(thickness-1)/2, 0, ph-1), col, 1.0)
		}
		if cv.Mirror {
			my := clampInt(ph-1-y, 0, ph-1)
			drawSpan(x, clampInt(my-thickness/2, 0, ph-1), clampInt(my+(thickness-1)/2, 0, ph-1), lerpRGB(cHigh, cLow, math.Abs(sample)), 0.7)
		}
		prevY = y
	}
	return canvas.renderBraille(0.1)
}
