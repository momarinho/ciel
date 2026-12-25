package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type rgb struct {
	r, g, b uint8
}

func parseColorRGB(c lipgloss.Color) (rgb, bool) {
	s := strings.TrimSpace(string(c))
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
		// Preserve native ANSI terminal colors rather than converting them to fake hex RGB.
		raw := make([]lipgloss.Color, 0, len(custom))
		for _, s := range custom {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				raw = append(raw, lipgloss.Color(trimmed))
			}
		}
		if len(raw) < 2 {
			raw = []lipgloss.Color{t.Low, t.Mid, t.High, t.Peak}
		}
		for i := 0; i < height; i++ {
			ratio := float64(i) / float64(max(1, height-1))
			idx := int(math.Round(ratio * float64(len(raw)-1)))
			styles[i] = lipgloss.NewStyle().Foreground(raw[idx])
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

func (c *brailleCanvas) setForce(px, py int, layer uint8) {
	if px < 0 || px >= c.pw || py < 0 || py >= c.ph {
		return
	}
	idx := (py/4)*c.w + (px / 2)
	c.bits[idx] |= brailleBits[py%4][px%2]
	c.layers[idx] = layer
}

func (c *brailleCanvas) clear(px, py int) {
	if px < 0 || px >= c.pw || py < 0 || py >= c.ph {
		return
	}
	idx := (py/4)*c.w + (px / 2)
	c.bits[idx] &^= brailleBits[py%4][px%2]
	if c.bits[idx] == 0 {
		c.layers[idx] = 0
	}
}

// clearQuad clears every subpixel inside a 2D convex quad via scanline edge intersections.
func (c *brailleCanvas) clearQuad(x0, y0, x1, y1, x2, y2, x3, y3 float64) {
	ys := [4]float64{y0, y1, y2, y3}
	xs := [4]float64{x0, x1, x2, x3}
	minYF, maxYF := ys[0], ys[0]
	for i := 1; i < 4; i++ {
		if ys[i] < minYF {
			minYF = ys[i]
		}
		if ys[i] > maxYF {
			maxYF = ys[i]
		}
	}
	minY := max(0, int(math.Floor(minYF)))
	maxY := min(c.ph-1, int(math.Ceil(maxYF)))
	if minY > maxY {
		return
	}
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		found := false
		var minX, maxX float64
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			yi, yj := ys[i], ys[j]
			if (yi <= py && yj > py) || (yj <= py && yi > py) {
				t := (py - yi) / (yj - yi)
				ix := xs[i] + t*(xs[j]-xs[i])
				if !found {
					minX, maxX = ix, ix
					found = true
				} else {
					if ix < minX {
						minX = ix
					}
					if ix > maxX {
						maxX = ix
					}
				}
			}
		}
		if !found {
			continue
		}
		startX := max(0, int(math.Ceil(minX-0.5)))
		endX := min(c.pw-1, int(math.Floor(maxX-0.5)))
		for x := startX; x <= endX; x++ {
			c.clear(x, y)
		}
	}
}

func (c *brailleCanvas) line(x0, y0, x1, y1 int, layer uint8) {
	c.lineWith(x0, y0, x1, y1, layer, false)
}

func (c *brailleCanvas) lineForce(x0, y0, x1, y1 int, layer uint8) {
	c.lineWith(x0, y0, x1, y1, layer, true)
}

func (c *brailleCanvas) lineWith(x0, y0, x1, y1 int, layer uint8, force bool) {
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
		if force {
			c.setForce(x0, y0, layer)
		} else {
			c.set(x0, y0, layer)
		}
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
