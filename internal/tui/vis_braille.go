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
