package tui

import (
	"fmt"
	"math"
	"strconv"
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

	// Cached gradient styles for 60 FPS Cava rendering.
	gradKey    string
	gradStyles []lipgloss.Style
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
	default:
		return v.renderArcEnCiel(frame, width, height, theme)
	}
}

// --- 1. Arc-en-Ciel (Customizable Prism Half-Block Bars + Peak Caps) ---
func (v *Visualizer) renderArcEnCiel(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.ArcEnCiel
	cfg.Normalize()

	bars := f.Bars
	peaks := f.Peaks
	if len(bars) == 0 {
		return strings.Repeat(strings.Repeat(" ", w)+"\n", h-1) + strings.Repeat(" ", w)
	}

	pal := arcEnCielPalette(cfg.Palette, t)
	lowStyle := lipgloss.NewStyle().Foreground(pal[0])
	midStyle := lipgloss.NewStyle().Foreground(pal[1])
	highStyle := lipgloss.NewStyle().Foreground(pal[2])
	peakStyle := lipgloss.NewStyle().Foreground(pal[3])

	step := cfg.BarWidth + cfg.BarSpacing
	numBars := max(1, (w+cfg.BarSpacing)/step)
	usedW := numBars*cfg.BarWidth + (numBars-1)*cfg.BarSpacing
	leftPad := strings.Repeat(" ", max(0, (w-usedW)/2))
	rightPad := strings.Repeat(" ", max(0, w-usedW-(w-usedW)/2))
	spaceStr := strings.Repeat(" ", cfg.BarSpacing)
	emptyStr := strings.Repeat(" ", cfg.BarWidth)
	peakStr := strings.Repeat("▔", cfg.BarWidth)

	var out strings.Builder
	subRows := float64(h * 2)
	if cfg.Mirror {
		subRows = float64(max(1, h))
	}

	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(leftPad)

		var rowBottom, ratio float64
		var inverted bool
		if cfg.Mirror {
			mid := float64(h) / 2.0
			if float64(row+1) <= mid || (h%2 == 1 && row == h/2) {
				dist := h/2 - row
				if h%2 == 0 {
					dist = h/2 - 1 - row
				}
				rowBottom = float64(max(0, dist) * 2)
				inverted = false
			} else {
				dist := row - h/2
				rowBottom = float64(max(0, dist) * 2)
				inverted = true
			}
			ratio = rowBottom / max(1.0, float64(h))
		} else {
			rowBottom = float64((h - 1 - row) * 2)
			ratio = float64(h-1-row) / float64(max(1, h-1))
		}

		style := lowStyle
		if ratio > 0.72 {
			style = highStyle
		} else if ratio > 0.38 {
			style = midStyle
		}

		for i := 0; i < numBars; i++ {
			if i > 0 && cfg.BarSpacing > 0 {
				out.WriteString(spaceStr)
			}
			idx := i * len(bars) / numBars
			val := bars[idx] * subRows
			pk := 0.0
			if idx < len(peaks) {
				pk = peaks[idx] * subRows
			}

			switch {
			case cfg.PeakHold && !cfg.Mirror && pk > 0.05 && pk >= rowBottom && pk < rowBottom+2 && val < rowBottom+1:
				out.WriteString(peakStyle.Render(peakStr))
			case val >= rowBottom+2:
				out.WriteString(style.Render(strings.Repeat("█", cfg.BarWidth)))
			case val >= rowBottom+1:
				if inverted {
					out.WriteString(style.Render(strings.Repeat("▀", cfg.BarWidth)))
				} else {
					out.WriteString(style.Render(strings.Repeat("▄", cfg.BarWidth)))
				}
			default:
				out.WriteString(emptyStr)
			}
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
		{0.03 + f.Bass*0.92, 0.045, 1.0, 1},
		{0.02 + f.Mid*0.85, 0.085, 1.45, 2},
		{0.015 + f.High*0.80, 0.135, 2.0, 3},
	}

	limit := min(cfg.WaveCount, len(waves))
	for wi, wv := range waves[:limit] {
		baseAmp := (float64(ph) * 0.42) * wv.energy * cfg.Amplitude
		prevY := -1
		prevMY := -1
		for x := 0; x < pw; x++ {
			// Blend live spectrum envelope so the wave follows the active track contour.
			specMod := 1.0
			if len(f.Bars) > 0 {
				nx := float64(x) / float64(max(1, pw-1))
				bIdx := int(nx * float64(len(f.Bars)-1))
				if wi == 1 {
					bIdx = len(f.Bars) - 1 - bIdx
				}
				specMod = 0.35 + f.Bars[bIdx]*1.15
			}
			offset := math.Sin(float64(x)*wv.freq+v.phase*wv.speed*cfg.Speed) * baseAmp * specMod
			y := int(midY + offset)
			my := int(midY - offset)

			switch cfg.Style {
			case "dotted":
				if x%2 == 0 {
					c.set(x, y, wv.layer)
					if cfg.Mirror {
						c.set(x, my, wv.layer)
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
				} else {
					c.set(x, y, wv.layer)
				}
				if cfg.Mirror {
					if prevMY >= 0 {
						c.line(x-1, prevMY, x, my, wv.layer)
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

// --- 3. Cava (Customizable 8-Level / LED / Block / Dot Stereo Spectrum) ---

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

	bars, peaks := selectCavaBars(f, numBars, cfg)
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

		var rowLevel float64 // distance in rows from baseline (0 = baseline row)
		var inverted bool
		var style lipgloss.Style

		if isCenter {
			mid := float64(h) / 2.0
			rowBottom := float64(row + 1)
			if rowBottom <= mid || (h%2 == 1 && row == h/2) {
				// Upper half grows upward from center.
				dist := h/2 - row
				if h%2 == 0 {
					dist = h/2 - 1 - row
				}
				rowLevel = float64(max(0, dist))
				inverted = false
			} else {
				// Lower half grows downward from center.
				dist := row - h/2
				rowLevel = float64(max(0, dist))
				inverted = true
			}
			sIdx := min(len(rowStyles)-1, int(rowLevel))
			style = rowStyles[sIdx]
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

			if cfg.PeakHold && !isCenter && pkRows > rowLevel && pkRows <= rowLevel+1.0 && cellFrac < 0.25 {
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
		// Render inverted top-down 8-level bar using reverse video on the complementary lower block.
		comp := cavaBlocksUp[8-lvl]
		return style.Reverse(true).Render(strings.Repeat(string(comp), barWidth))
	}
}

func selectCavaBars(f audio.Frame, numBars int, cfg config.VisualizerConfig) ([]float64, []float64) {
	monoBars := f.Bars
	monoPeaks := f.Peaks
	if len(monoBars) == 0 {
		return nil, nil
	}

	bars := make([]float64, numBars)
	peaks := make([]float64, numBars)

	if cfg.Orientation == "stereo-mirror" && len(f.BarsL) > 0 && len(f.BarsR) > 0 {
		half := numBars / 2
		for i := 0; i < numBars; i++ {
			if i < half {
				// Left half: L channel.
				pos := i
				if !cfg.Reverse {
					// Default: bass at edges, treble at center.
					pos = i
				} else {
					// Reversed: bass at center, treble at edges.
					pos = half - 1 - i
				}
				srcIdx := pos * len(f.BarsL) / max(1, half)
				bars[i] = f.BarsL[srcIdx]
				if srcIdx < len(f.PeaksL) {
					peaks[i] = f.PeaksL[srcIdx]
				}
			} else {
				// Right half: R channel mirrored.
				ri := i - half
				rightLen := numBars - half
				pos := rightLen - 1 - ri
				if cfg.Reverse {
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
		if cfg.Reverse {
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

type rgb struct {
	r, g, b uint8
}

var ansi16RGB = map[string]rgb{
	"0":  {0x1e, 0x1e, 0x1e},
	"1":  {0xe0, 0x55, 0x55},
	"2":  {0x50, 0xc8, 0x78},
	"3":  {0xf0, 0xc6, 0x74},
	"4":  {0x5f, 0x87, 0xff},
	"5":  {0xbb, 0x86, 0xfc},
	"6":  {0x56, 0xc6, 0xd8},
	"7":  {0xd8, 0xd8, 0xd8},
	"8":  {0x6c, 0x6c, 0x6c},
	"9":  {0xff, 0x6e, 0x6e},
	"10": {0x69, 0xff, 0x94},
	"11": {0xff, 0xff, 0xa5},
	"12": {0x80, 0xb8, 0xff},
	"13": {0xd6, 0xac, 0xff},
	"14": {0xa4, 0xff, 0xff},
	"15": {0xff, 0xff, 0xff},
}

func parseColorRGB(c lipgloss.Color) (rgb, bool) {
	s := strings.TrimSpace(string(c))
	if col, ok := ansi16RGB[s]; ok {
		return col, true
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return rgb{}, false
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{
		r: uint8((val >> 16) & 0xFF),
		g: uint8((val >> 8) & 0xFF),
		b: uint8(val & 0xFF),
	}, true
}

func lerpRGB(a, b rgb, t float64) rgb {
	t = clampUnit(t)
	return rgb{
		r: uint8(math.Round(float64(a.r) + (float64(b.r)-float64(a.r))*t)),
		g: uint8(math.Round(float64(a.g) + (float64(b.g)-float64(a.g))*t)),
		b: uint8(math.Round(float64(a.b) + (float64(b.b)-float64(a.b))*t)),
	}
}

func (v *Visualizer) getGradientStyles(height int, t Theme, custom []string) []lipgloss.Style {
	if height < 1 {
		height = 1
	}
	key := fmt.Sprintf("%d|%s|%s", height, t.Name, strings.Join(custom, ","))
	if v.gradKey == key && len(v.gradStyles) == height {
		return v.gradStyles
	}

	var stops []rgb
	for _, s := range custom {
		if c, ok := parseColorRGB(lipgloss.Color(s)); ok {
			stops = append(stops, c)
		}
	}
	if len(stops) < 2 {
		stops = nil
		for _, tc := range []lipgloss.Color{t.Low, t.Mid, t.High, t.Peak} {
			if c, ok := parseColorRGB(tc); ok {
				stops = append(stops, c)
			}
		}
	}

	styles := make([]lipgloss.Style, height)
	if len(stops) < 2 {
		fallback := []lipgloss.Color{t.Low, t.Mid, t.High, t.Peak}
		for i := 0; i < height; i++ {
			ratio := float64(i) / float64(max(1, height-1))
			idx := int(math.Round(ratio * float64(len(fallback)-1)))
			styles[i] = lipgloss.NewStyle().Foreground(fallback[idx])
		}
	} else {
		for i := 0; i < height; i++ {
			pos := float64(i) / float64(max(1, height-1))
			segPos := pos * float64(len(stops)-1)
			idx := int(math.Floor(segPos))
			if idx >= len(stops)-1 {
				idx = len(stops) - 2
			}
			localT := segPos - float64(idx)
			col := lerpRGB(stops[idx], stops[idx+1], localT)
			styles[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", col.r, col.g, col.b)))
		}
	}

	v.gradKey = key
	v.gradStyles = styles
	return styles
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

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

		// Extend trail deterministically along radial depth.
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

		x0 := int(cx + (s.x/tailZ)*cx*0.9)
		y0 := int(cy + (s.y/tailZ)*cy*0.9)
		x1 := int(cx + (s.x/s.z)*cx*0.9)
		y1 := int(cy + (s.y/s.z)*cy*0.9)

		layer := uint8(1)
		if s.z < 0.35 {
			layer = 3
		} else if s.z < 0.65 {
			layer = 2
		}
		c.line(x0, y0, x1, y1, layer)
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
				// Symmetric from center outward so bass hits the middle like a cityscape.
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

	palette := driversHighPalette(cfg.Palette, t)
	return c.render(palette)
}

func driversHighPalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "outrun":
		return []lipgloss.Color{
			lipgloss.Color("#4f46e5"),
			lipgloss.Color("#06b6d4"),
			lipgloss.Color("#ec4899"),
			lipgloss.Color("#fbbf24"),
		}
	case "synth":
		return []lipgloss.Color{
			lipgloss.Color("#4c1d95"),
			lipgloss.Color("#a855f7"),
			lipgloss.Color("#f43f5e"),
			lipgloss.Color("#fde047"),
		}
	case "emerald":
		return []lipgloss.Color{
			lipgloss.Color("#14532d"),
			lipgloss.Color("#10b981"),
			lipgloss.Color("#34d399"),
			lipgloss.Color("#fef08a"),
		}
	case "mono":
		return []lipgloss.Color{
			lipgloss.Color("#52525b"),
			lipgloss.Color("#a1a1aa"),
			lipgloss.Color("#e4e4e7"),
			lipgloss.Color("#ffffff"),
		}
	default: // "theme"
		return []lipgloss.Color{t.Muted, t.Accent2, t.Accent, t.Peak}
	}
}

// --- 6. Podcast Scope (Customizable Phosphor Oscilloscope) ---
func (v *Visualizer) renderScope(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Scope
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	midY := float64(ph) / 2.0

	if cfg.Baseline {
		for x := 0; x < pw; x += 3 {
			c.set(x, int(midY), 1)
		}
	}

	if len(f.Wave) > 1 {
		prevY := -1
		prevMY := -1
		for x := 0; x < pw; x++ {
			idx := x * (len(f.Wave) - 1) / max(1, pw-1)
			offset := f.Wave[idx] * float64(ph) * 0.44 * cfg.Gain
			y := int(midY - offset)
			my := int(midY + offset)

			switch cfg.Style {
			case "dots":
				c.set(x, y, 2)
				if cfg.Thickness {
					c.set(x, y+1, 3)
				}
			case "bars":
				lo, hi := int(midY), y
				if hi < lo {
					lo, hi = hi, lo
				}
				if x%2 == 0 {
					c.line(x, lo, x, hi, 2)
					if cfg.Thickness && x+1 < pw {
						c.line(x+1, lo, x+1, hi, 2)
					}
				}
			case "mirror":
				if prevY >= 0 {
					c.line(x-1, prevY, x, y, 2)
					c.line(x-1, prevMY, x, my, 3)
				} else {
					c.set(x, y, 2)
					c.set(x, my, 3)
				}
				if cfg.Thickness {
					c.set(x, y+1, 2)
					c.set(x, my-1, 3)
				}
			default: // "line"
				if prevY >= 0 {
					c.line(x-1, prevY, x, y, 2)
				} else {
					c.set(x, y, 2)
				}
				if cfg.Thickness {
					if prevY >= 0 {
						c.line(x-1, prevY+1, x, y+1, 3)
					} else {
						c.set(x, y+1, 3)
					}
				}
			}
			prevY = y
			prevMY = my
		}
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

// --- Braille 2x4 Sub-Pixel Canvas ---

type brailleCanvas struct {
	w, h   int
	pw, ph int
	bits   []uint8
	layers []uint8
}

var brailleBits = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

func newBrailleCanvas(w, h int) *brailleCanvas {
	return &brailleCanvas{
		w:      w,
		h:      h,
		pw:     w * 2,
		ph:     h * 4,
		bits:   make([]uint8, w*h),
		layers: make([]uint8, w*h),
	}
}

func (c *brailleCanvas) set(px, py int, layer uint8) {
	if px < 0 || px >= c.pw || py < 0 || py >= c.ph {
		return
	}
	idx := (py/4)*c.w + (px / 2)
	c.bits[idx] |= brailleBits[py%4][px%2]
	if layer > c.layers[idx] {
		c.layers[idx] = layer
	}
}

func (c *brailleCanvas) line(x0, y0, x1, y1 int, layer uint8) {
	dx := absInt(x1 - x0)
	dy := -absInt(y1 - y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		c.set(x0, y0, layer)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *brailleCanvas) render(palette []lipgloss.Color) string {
	styles := make([]lipgloss.Style, len(palette))
	for i, col := range palette {
		styles[i] = lipgloss.NewStyle().Foreground(col)
	}

	var out strings.Builder
	for row := 0; row < c.h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		for col := 0; col < c.w; col++ {
			idx := row*c.w + col
			b := c.bits[idx]
			if b == 0 {
				out.WriteByte(' ')
				continue
			}
			ch := string(rune(0x2800 + int(b)))
			layer := int(c.layers[idx])
			if layer >= len(styles) {
				layer = len(styles) - 1
			}
			out.WriteString(styles[layer].Render(ch))
		}
	}
	return out.String()
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
