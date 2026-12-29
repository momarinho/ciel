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

func (v *Visualizer) renderCustomLayer(layer config.VisLayerConfig, speed, beatBoost float64, f audio.Frame, w, h int, t Theme) string {
	if w < 1 || h < 1 || layer.Style == "none" {
		return ""
	}
	layer.Normalize(true)
	effFrame := prepareLayerFrame(f, layer)
	effColors := applyLayerOpacity(layer.Colors, layer.Opacity, t)
	effSpeed := speed * layer.Speed
	if effSpeed <= 0 {
		effSpeed = speed
	}
	sub := config.CustomVisConfig{
		Style:     layer.Style,
		Glyphs:    layer.Glyphs,
		Colors:    effColors,
		Shader:    layer.Shader,
		Mirror:    layer.Mirror,
		Invert:    layer.Invert,
		PeakCap:   layer.PeakCap,
		BarWidth:  layer.BarWidth,
		Gap:       layer.Gap,
		Speed:     effSpeed,
		BeatBoost: beatBoost,
		Density:   layer.Density,
	}
	return v.renderCustomSingle(sub, effFrame, w, h, t)
}

func (v *Visualizer) renderCustom(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	if w < 1 || h < 1 {
		return ""
	}
	// Preserve legacy multi-layer stacks (3+ layers) when no explicit Layer1/Layer2 exists.
	if cv.Layer1 == nil && cv.Layer2 == nil && len(cv.Layers) > 2 {
		return v.renderCustomLayered(cv, f, w, h, t)
	}
	l1, l2, layout := cv.EffectiveLayers()
	if cv.Swap && l2.Style != "none" {
		l1, l2 = l2, l1
	}
	if layout == "single" || l2.Style == "none" {
		return v.renderCustomLayer(l1, cv.Speed, cv.BeatBoost, f, w, h, t)
	}

	splitPct := cv.Split
	if splitPct < 20 || splitPct > 80 {
		splitPct = 50
	}

	switch layout {
	case "split-v":
		divW := 0
		if cv.Divider && w >= 12 {
			divW = 1
		}
		w1 := clampInt((w*splitPct)/100, 4, max(4, w-4-divW))
		w2 := max(1, w-w1-divW)
		leftRows := strings.Split(v.renderCustomLayer(l1, cv.Speed, cv.BeatBoost, f, w1, h, t), "\n")
		rightRows := strings.Split(v.renderCustomLayer(l2, cv.Speed, cv.BeatBoost, f, w2, h, t), "\n")
		seam := ""
		if divW == 1 {
			seam = lipgloss.NewStyle().Foreground(t.Border).Render("│")
		}
		out := make([]string, h)
		for r := 0; r < h; r++ {
			lr, rr := "", ""
			if r < len(leftRows) {
				lr = leftRows[r]
			}
			if r < len(rightRows) {
				rr = rightRows[r]
			}
			out[r] = strings.Join(parseStyledCells(lr, w1), "") + seam + strings.Join(parseStyledCells(rr, w2), "")
		}
		return strings.Join(out, "\n")

	case "split-h":
		divH := 0
		if cv.Divider && h >= 5 {
			divH = 1
		}
		h1 := clampInt((h*splitPct)/100, 1, max(1, h-1-divH))
		h2 := max(1, h-h1-divH)
		top := strings.Split(v.renderCustomLayer(l1, cv.Speed, cv.BeatBoost, f, w, h1, t), "\n")
		bot := strings.Split(v.renderCustomLayer(l2, cv.Speed, cv.BeatBoost, f, w, h2, t), "\n")
		out := make([]string, 0, h)
		for r := 0; r < h1; r++ {
			if r < len(top) {
				out = append(out, top[r])
			} else {
				out = append(out, strings.Repeat(" ", w))
			}
		}
		if divH == 1 {
			out = append(out, lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("─", w)))
		}
		for r := 0; r < h2; r++ {
			if r < len(bot) {
				out = append(out, bot[r])
			} else {
				out = append(out, strings.Repeat(" ", w))
			}
		}
		return strings.Join(out[:h], "\n")

	default: // "overlay" — L2 drawn transparently over L1
		base := make([][]string, h)
		for r := 0; r < h; r++ {
			base[r] = make([]string, w)
			for c := 0; c < w; c++ {
				base[r][c] = " "
			}
		}
		for _, layer := range []config.VisLayerConfig{l1, l2} {
			rows := strings.Split(v.renderCustomLayer(layer, cv.Speed, cv.BeatBoost, f, w, h, t), "\n")
			for r := 0; r < h && r < len(rows); r++ {
				cells := parseStyledCells(rows[r], w)
				for c := 0; c < w && c < len(cells); c++ {
					if cells[c] != " " && cells[c] != "" {
						base[r][c] = cells[c]
					}
				}
			}
		}
		out := make([]string, h)
		for r := 0; r < h; r++ {
			out[r] = strings.Join(base[r], "")
		}
		return strings.Join(out, "\n")
	}
}

func (v *Visualizer) renderCustomSingle(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	switch cv.Style {
	case "braille", "wave":
		return v.renderCustomWave(cv, f, w, h, t)
	case "dots":
		return v.renderCustomDots(cv, f, w, h, t)
	case "ascii":
		return v.renderCustomASCII(cv, f, w, h, t)
	case "shader":
		return v.renderCustomShader(cv, f, w, h, t)
	case "stars":
		return v.renderCustomStars(cv, f, w, h, t)
	default:
		return v.renderCustomBars(cv, f, w, h, t)
	}
}

func (v *Visualizer) renderCustomStars(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	styles := customGradientStyles(h, cv.Colors, t)
	grid := make([][]string, h)
	for r := range grid {
		grid[r] = make([]string, w)
		for c := range grid[r] {
			grid[r][c] = " "
		}
	}
	glyphs := []string{".", "·", "*", "+"}
	speedMul := 0.3 + f.RMS*cv.BeatBoost*1.4
	density := cv.Density
	if density <= 0 {
		density = 1.0
	}
	maxStars := clampInt(int(float64(w*h/6+24)*density), 8, len(v.stars))
	for i, s := range v.stars {
		if i >= maxStars {
			break
		}
		z := s.z - math.Mod(v.phase*cv.Speed*0.08*speedMul+float64(i)*0.017, 1.0)
		if z < 0.05 {
			z += 1.0
		}
		sx := int((s.x/z*0.5 + 0.5) * float64(w-1))
		sy := int((s.y/z*0.5 + 0.5) * float64(h-1))
		if sx < 0 || sx >= w || sy < 0 || sy >= h {
			continue
		}
		depth := clampUnit(1.0 - z)
		g := glyphs[clampInt(int(depth*float64(len(glyphs)-1)+0.5), 0, len(glyphs)-1)]
		cIdx := clampInt(int(depth*float64(h-1)+0.5), 0, h-1)
		grid[sy][sx] = styles[cIdx].Render(g)
	}
	lines := make([]string, h)
	for r := 0; r < h; r++ {
		lines[r] = strings.Join(grid[r], "")
	}
	return strings.Join(lines, "\n")
}

// parseStyledCells decomposes one ANSI-styled line into per-column rendered tokens.
func parseStyledCells(line string, width int) []string {
	cells := make([]string, width)
	for i := range cells {
		cells[i] = " "
	}
	col := 0
	var esc strings.Builder
	inEsc := false
	for _, r := range line {
		if col >= width {
			break
		}
		if r == '\x1b' {
			inEsc = true
			esc.Reset()
			esc.WriteRune(r)
			continue
		}
		if inEsc {
			esc.WriteRune(r)
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
				if r == 'm' && esc.String() == "\x1b[0m" {
					esc.Reset()
				}
			}
			continue
		}
		if r == ' ' {
			cells[col] = " "
		} else if esc.Len() > 0 {
			cells[col] = esc.String() + string(r) + "\x1b[0m"
		} else {
			cells[col] = string(r)
		}
		col++
	}
	return cells
}

func (v *Visualizer) renderCustomLayered(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	base := make([][]string, h)
	for r := 0; r < h; r++ {
		base[r] = make([]string, w)
		for c := 0; c < w; c++ {
			base[r][c] = " "
		}
	}
	for _, layerStyle := range cv.Layers {
		lCfg := cv
		lCfg.Layers = nil
		lCfg.Style = layerStyle
		rendered := v.renderCustomSingle(lCfg, f, w, h, t)
		rows := strings.Split(rendered, "\n")
		for r := 0; r < h && r < len(rows); r++ {
			cells := parseStyledCells(rows[r], w)
			for c := 0; c < w && c < len(cells); c++ {
				if cells[c] != " " && cells[c] != "" {
					base[r][c] = cells[c]
				}
			}
		}
	}
	out := make([]string, h)
	for r := 0; r < h; r++ {
		out[r] = strings.Join(base[r], "")
	}
	return strings.Join(out, "\n")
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
			waveDensity := cv.Density
			if waveDensity <= 0 {
				waveDensity = 1.0
			}
			waveOffset := 0.0
			if level > 0.03 || f.RMS > 0.02 {
				waveOffset = math.Sin(float64(x)*0.18*waveDensity+v.phase*cv.Speed*1.6) * 0.14 * (0.25 + f.RMS)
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
	isBlocksRamp := string(ramp) == " ▁▂▃▄▅▆▇█"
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
		if cv.Invert && !isMirror {
			effRow = h - 1 - row
		}
		inverted := cv.Invert && !isMirror
		colorIdx := h - 1 - effRow
		rowDist := 0.0
		if isMirror {
			inverted = float64(row)+0.5 > mid
			rowDist = math.Abs(float64(row)+0.5-mid) - 0.5
			if rowDist < 0 {
				rowDist = 0
			}
			colorIdx = clampInt(int((rowDist/max(0.5, mid))*float64(h-1)+0.5), 0, h-1)
		}
		st := styles[colorIdx]

		for i := 0; i < nBars; i++ {
			if i > 0 {
				b.WriteString(gapStr)
			}
			var cell float64
			isPeak := false
			if isMirror {
				cell = clampUnit(levels[i]*mid - rowDist)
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
			} else if inverted && isBlocksRamp && gIdx < len(ramp)-1 {
				comp := ramp[len(ramp)-1-gIdx]
				b.WriteString(st.Reverse(true).Render(strings.Repeat(string(comp), cv.BarWidth)))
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
	density := cv.Density
	if density <= 0 {
		density = 1.0
	}
	prevY := int(midY)
	for x := 0; x < pw; x++ {
		idx := int(float64(x)*density*float64(len(wave))/float64(max(1, pw))) % max(1, len(wave))
		sample := clampFloat(wave[idx], -1, 1)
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
