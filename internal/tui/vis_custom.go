package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

func initCustomVisualizers(vis *Visualizer, cfgMode string, startVis VisMode) (dir string, count int, mod time.Time) {
	d, err := config.CustomVisDir()
	if err != nil {
		return "", 0, time.Time{}
	}
	_ = config.WriteExampleVisualizer(d)
	if presets, err := config.LoadCustomVisualizers(d); err == nil {
		vis.CustomPresets = presets
	}
	cnt, mt := config.CustomVisFingerprint(d)
	if strings.HasPrefix(cfgMode, "custom:") && startVis == ParseVisMode(cfgMode) {
		vis.SetModeSlug(cfgMode)
	}
	return d, cnt, mt
}

func (a *App) hotReloadCustomVisualizers() {
	if a.customVisDir == "" || a.tickCount%60 != 0 {
		return
	}
	cnt, mod := config.CustomVisFingerprint(a.customVisDir)
	if cnt == a.customVisCount && mod.Equal(a.customVisModTime) {
		return
	}
	prevSlug := a.vis.ModeSlug()
	if presets, err := config.LoadCustomVisualizers(a.customVisDir); err == nil {
		a.vis.CustomPresets = presets
		a.customVisCount = cnt
		a.customVisModTime = mod
		if strings.HasPrefix(prevSlug, "custom:") {
			a.vis.SetModeSlug(prevSlug)
		}
	}
}

func rgbToLipgloss(c rgb) lipgloss.Color {
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b))
}

func customGradientStyles(height int, colors []string, t Theme) []lipgloss.Style {
	if height < 1 {
		height = 1
	}
	var stops []rgb
	for _, c := range colors {
		if parsed, ok := parseColorRGB(lipgloss.Color(strings.TrimSpace(c))); ok {
			stops = append(stops, parsed)
		}
	}
	if len(stops) == 0 {
		for _, c := range []lipgloss.Color{t.Low, t.Mid, t.High, t.Peak} {
			if parsed, ok := parseColorRGB(c); ok {
				stops = append(stops, parsed)
			}
		}
	}
	out := make([]lipgloss.Style, height)
	if len(stops) == 0 {
		base := lipgloss.NewStyle().Foreground(t.Accent)
		for i := range out {
			out[i] = base
		}
		return out
	}
	if len(stops) == 1 {
		base := lipgloss.NewStyle().Foreground(rgbToLipgloss(stops[0]))
		for i := range out {
			out[i] = base
		}
		return out
	}
	for i := 0; i < height; i++ {
		ratio := float64(i) / float64(max(1, height-1))
		pos := ratio * float64(len(stops)-1)
		lo := int(math.Floor(pos))
		hi := min(len(stops)-1, lo+1)
		col := lerpRGB(stops[lo], stops[hi], pos-float64(lo))
		out[i] = lipgloss.NewStyle().Foreground(rgbToLipgloss(col))
	}
	return out
}

func (v *Visualizer) renderCustom(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	switch cv.Style {
	case "braille", "wave":
		return v.renderCustomWave(cv, f, w, h, t)
	case "dots":
		return v.renderCustomDots(cv, f, w, h, t)
	case "ascii":
		return v.renderCustomASCII(cv, f, w, h, t)
	default:
		return v.renderCustomBars(cv, f, w, h, t)
	}
}

func (v *Visualizer) renderCustomASCII(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	ramp := []rune(" .:-=+*#%@")
	if custom := []rune(cv.Glyphs); len(custom) >= 2 {
		ramp = custom
	}
	styles := customGradientStyles(h, cv.Colors, t)
	boost := 1.0 + f.Bass*cv.BeatBoost*0.45
	mid := float64(h) / 2.0

	lines := make([]string, h)
	for row := 0; row < h; row++ {
		var b strings.Builder
		effRow := row
		if cv.Invert {
			effRow = h - 1 - row
		}
		for x := 0; x < w; x++ {
			level := 0.0
			if len(f.Bars) > 0 {
				idx := (x * len(f.Bars)) / max(1, w)
				level = clampUnit(f.Bars[min(idx, len(f.Bars)-1)] * boost)
			}
			// Add gentle wave interference only when audio is present (stays clean in silence).
			waveOffset := 0.0
			if level > 0.03 || f.RMS > 0.02 {
				waveOffset = math.Sin(float64(x)*0.18+v.phase*cv.Speed*1.6) * 0.14 * (0.25 + f.RMS)
			}
			var density float64
			if cv.Mirror {
				dist := math.Abs(float64(effRow)+0.5-mid) / max(0.5, mid)
				density = clampUnit((level+waveOffset)*1.15 - dist*0.95)
			} else {
				rowRatio := float64(h-1-effRow) / float64(max(1, h-1))
				density = clampUnit((level+waveOffset)*1.2 - rowRatio*0.9)
			}
			gIdx := clampInt(int(density*float64(len(ramp)-1)+0.5), 0, len(ramp)-1)
			if gIdx == 0 || density < 0.04 {
				b.WriteByte(' ')
				continue
			}
			cIdx := clampInt(int(density*float64(h-1)+0.5), 0, h-1)
			b.WriteString(styles[cIdx].Render(string(ramp[gIdx])))
		}
		lines[row] = b.String()
	}
	return strings.Join(lines, "\n")
}

func (v *Visualizer) renderCustomBars(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	step := cv.BarWidth + cv.Gap
	if step < 1 {
		step = 1
	}
	nBars := max(1, (w+cv.Gap)/step)
	levels := make([]float64, nBars)
	peaks := make([]float64, nBars)
	boost := 1.0 + f.Bass*cv.BeatBoost*0.4

	for i := 0; i < nBars; i++ {
		srcIdx := (i * max(1, len(f.Bars))) / nBars
		if len(f.Bars) > 0 {
			levels[i] = clampUnit(f.Bars[min(srcIdx, len(f.Bars)-1)] * boost)
		}
		if len(f.Peaks) > 0 {
			peaks[i] = clampUnit(f.Peaks[min(srcIdx, len(f.Peaks)-1)] * boost)
		}
	}

	ramp := []rune(" ▁▂▃▄▅▆▇█")
	if cv.Style == "blocks" {
		ramp = []rune(" ░▒▓█")
	}
	if custom := []rune(cv.Glyphs); len(custom) >= 2 {
		ramp = custom
	}
	styles := customGradientStyles(h, cv.Colors, t)
	gapStr := strings.Repeat(" ", cv.Gap)
	peakChar := strings.Repeat("▔", cv.BarWidth)
	if cv.Invert {
		peakChar = strings.Repeat("▁", cv.BarWidth)
	}
	isMirror := cv.Style == "mirror" || cv.Mirror
	mid := float64(h) / 2.0

	lines := make([]string, h)
	for row := 0; row < h; row++ {
		var b strings.Builder
		effRow := row
		if cv.Invert {
			effRow = h - 1 - row
		}
		colorIdx := h - 1 - effRow
		if isMirror {
			dist := math.Abs(float64(effRow)+0.5-mid) / max(0.5, mid)
			colorIdx = clampInt(int(dist*float64(h-1)+0.5), 0, h-1)
		}
		st := styles[colorIdx]

		for i := 0; i < nBars; i++ {
			if i > 0 {
				b.WriteString(gapStr)
			}
			var cell float64
			isPeak := false
			if isMirror {
				dist := math.Abs(float64(effRow)+0.5-mid) / max(0.5, mid)
				barSpan := levels[i]
				if barSpan >= dist {
					cell = clampUnit((barSpan - dist) * float64(h))
				}
			} else {
				barH := levels[i] * float64(h)
				rowBase := float64(h - 1 - effRow)
				cell = clampUnit(barH - rowBase)
				if cv.PeakCap && cell <= 0.01 {
					peakRow := h - 1 - clampInt(int(peaks[i]*float64(h-1)+0.5), 0, h-1)
					if effRow == peakRow && peaks[i] > 0.04 {
						isPeak = true
					}
				}
			}
			if isPeak {
				b.WriteString(styles[h-1].Render(peakChar))
				continue
			}
			gIdx := clampInt(int(cell*float64(len(ramp)-1)+0.5), 0, len(ramp)-1)
			if gIdx == 0 {
				b.WriteString(strings.Repeat(" ", cv.BarWidth))
			} else {
				b.WriteString(st.Render(strings.Repeat(string(ramp[gIdx]), cv.BarWidth)))
			}
		}
		lines[row] = b.String()
	}
	return strings.Join(lines, "\n")
}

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

	for row := 0; row < h; row++ {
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
	prevY := int(midY)
	for x := 0; x < pw; x++ {
		idx := (x * len(wave)) / max(1, pw)
		sample := clampFloat(wave[min(idx, len(wave)-1)], -1, 1)
		y := clampInt(int(midY-sample*amp), 0, ph-1)
		col := lerpRGB(cLow, cHigh, math.Abs(sample))
		if x == 0 {
			canvas.set(x, y, col, 1.0, true)
		} else {
			y0, y1 := prevY, y
			if y0 > y1 {
				y0, y1 = y1, y0
			}
			for yy := y0; yy <= y1; yy++ {
				canvas.set(x, yy, col, 1.0, true)
			}
		}
		if cv.Mirror {
			my := clampInt(ph-1-y, 0, ph-1)
			canvas.set(x, my, lerpRGB(cHigh, cLow, math.Abs(sample)), 0.7, true)
		}
		prevY = y
	}
	return canvas.renderBraille(0.1)
}
