package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

type VisMode int

const (
	VisArcEnCiel VisMode = iota
	VisBebop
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

func ParseVisMode(name string) VisMode {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bebop":
		return VisBebop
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
	phase float64
	stars []star
}

func NewVisualizer(mode VisMode) *Visualizer {
	stars := make([]star, 72)
	for i := range stars {
		// Deterministic pseudo-random spread across [-1, 1] x [-1, 1].
		fi := float64(i + 1)
		stars[i] = star{
			x: math.Sin(fi*12.9898) * 0.95,
			y: math.Cos(fi*78.233) * 0.95,
			z: math.Mod(fi*0.137, 1.0) + 0.05,
		}
	}
	return &Visualizer{Mode: mode, stars: stars}
}

func (v *Visualizer) NextMode() {
	v.Mode = (v.Mode + 1) % visModeCount
}

func (v *Visualizer) Render(frame audio.Frame, width, height int, theme Theme) string {
	if width < 8 || height < 2 {
		return ""
	}
	v.phase += 0.08 + frame.RMS*0.12

	switch v.Mode {
	case VisBebop:
		return v.renderBebop(frame, width, height, theme)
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

// --- 1. Arc-en-Ciel (Prism Braille Waves) ---
func (v *Visualizer) renderArcEnCiel(f audio.Frame, w, h int, t Theme) string {
	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	midY := float64(ph) / 2.0

	waves := []struct {
		energy float64
		freq   float64
		speed  float64
		layer  uint8
	}{
		{0.20 + f.Bass*0.75, 0.045, 1.0, 1},
		{0.15 + f.Mid*0.65, 0.085, 1.45, 2},
		{0.12 + f.High*0.55, 0.135, 2.0, 3},
	}

	for _, wv := range waves {
		amp := (float64(ph) * 0.42) * wv.energy
		prevY := -1
		for x := 0; x < pw; x++ {
			y := int(midY + math.Sin(float64(x)*wv.freq+v.phase*wv.speed)*amp)
			if prevY >= 0 {
				c.line(x-1, prevY, x, y, wv.layer)
			} else {
				c.set(x, y, wv.layer)
			}
			prevY = y
		}
	}

	palette := []lipgloss.Color{t.Muted, t.Low, t.Mid, t.High}
	return c.render(palette)
}

// --- 2. Bebop (Jazz-Noir Half-Block Bars + Peak Caps) ---
func (v *Visualizer) renderBebop(f audio.Frame, w, h int, t Theme) string {
	bars := f.Bars
	peaks := f.Peaks
	if len(bars) == 0 {
		return strings.Repeat(strings.Repeat(" ", w)+"\n", h-1) + strings.Repeat(" ", w)
	}

	lowStyle := lipgloss.NewStyle().Foreground(t.Low)
	midStyle := lipgloss.NewStyle().Foreground(t.Mid)
	highStyle := lipgloss.NewStyle().Foreground(t.High)
	peakStyle := lipgloss.NewStyle().Foreground(t.Peak)

	var out strings.Builder
	subRows := float64(h * 2)

	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		rowBottom := float64((h - 1 - row) * 2)
		ratio := float64(h-1-row) / float64(max(1, h-1))

		style := lowStyle
		if ratio > 0.72 {
			style = highStyle
		} else if ratio > 0.38 {
			style = midStyle
		}

		for col := 0; col < w; col++ {
			// Leave a 1-char gap every 3 columns for crisp bar separation.
			if col%3 == 2 {
				out.WriteByte(' ')
				continue
			}
			idx := col * len(bars) / w
			val := bars[idx] * subRows
			pk := 0.0
			if idx < len(peaks) {
				pk = peaks[idx] * subRows
			}

			switch {
			case pk >= rowBottom && pk < rowBottom+2 && val < rowBottom+1:
				out.WriteString(peakStyle.Render("▔"))
			case val >= rowBottom+2:
				out.WriteString(style.Render("█"))
			case val >= rowBottom+1:
				out.WriteString(style.Render("▄"))
			default:
				out.WriteByte(' ')
			}
		}
	}
	return out.String()
}

// --- 3. Hyperspace (Audio-Reactive Starfield) ---
func (v *Visualizer) renderHyperspace(f audio.Frame, w, h int, t Theme) string {
	c := newBrailleCanvas(w, h)
	cx, cy := float64(c.pw)/2.0, float64(c.ph)/2.0
	speed := 0.015 + f.Bass*0.085

	for i := range v.stars {
		s := &v.stars[i]
		prevZ := s.z
		s.z -= speed
		if s.z <= 0.04 {
			s.z = 1.0
			prevZ = 1.0
		}

		x0 := int(cx + (s.x/prevZ)*cx*0.9)
		y0 := int(cy + (s.y/prevZ)*cy*0.9)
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

	palette := []lipgloss.Color{t.Muted, t.Muted, t.Accent, t.Peak}
	return c.render(palette)
}

// --- 4. Driver's High (Night Highway Perspective Grid + Pulsing Horizon) ---
func (v *Visualizer) renderDriversHigh(f audio.Frame, w, h int, t Theme) string {
	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	horizonY := ph / 3
	cx := float64(pw) / 2.0

	// Horizon line & pulsing sun arc.
	c.line(0, horizonY, pw-1, horizonY, 2)
	sunR := float64(horizonY) * (0.55 + f.Bass*0.40)
	for x := int(cx - sunR*1.4); x <= int(cx+sunR*1.4); x++ {
		dx := (float64(x) - cx) / 1.4
		if math.Abs(dx) <= sunR {
			dy := math.Sqrt(sunR*sunR - dx*dx)
			topY := horizonY - int(dy)
			for y := topY; y < horizonY; y++ {
				if y%2 == 0 {
					c.set(x, y, 3)
				}
			}
		}
	}

	// Converging road rays.
	for i := -4; i <= 4; i++ {
		endX := int(cx + float64(i)*float64(pw)*0.16)
		c.line(int(cx), horizonY, endX, ph-1, 1)
	}

	// Scrolling horizontal depth lines.
	scroll := math.Mod(v.phase*0.5, 1.0)
	for i := 0; i < 6; i++ {
		d := (float64(i) + scroll) / 6.0
		y := horizonY + int(d*d*float64(ph-1-horizonY))
		c.line(0, y, pw-1, y, 2)
	}

	palette := []lipgloss.Color{t.Muted, t.Accent2, t.Accent, t.Peak}
	return c.render(palette)
}

// --- 5. Podcast Scope (Minimal Phosphor Oscilloscope) ---
func (v *Visualizer) renderScope(f audio.Frame, w, h int, t Theme) string {
	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	midY := float64(ph) / 2.0

	// Subtle center hairline.
	for x := 0; x < pw; x += 3 {
		c.set(x, int(midY), 1)
	}

	if len(f.Wave) > 1 {
		prevY := -1
		for x := 0; x < pw; x++ {
			idx := x * (len(f.Wave) - 1) / max(1, pw-1)
			y := int(midY - f.Wave[idx]*float64(ph)*0.44)
			if prevY >= 0 {
				c.line(x-1, prevY, x, y, 2)
			} else {
				c.set(x, y, 2)
			}
			prevY = y
		}
	}

	palette := []lipgloss.Color{t.Muted, t.Border, t.Accent, t.Peak}
	return c.render(palette)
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
