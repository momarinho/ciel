package tui

import (
	"fmt"
	"image"
	"math"
	"strings"
)

// bayer4x4 provides smooth ordered dithering for braille 2x4 subpixel rendering.
var bayer4x4 = [4][4]float64{
	{0.0 / 16.0, 8.0 / 16.0, 2.0 / 16.0, 10.0 / 16.0},
	{12.0 / 16.0, 4.0 / 16.0, 14.0 / 16.0, 6.0 / 16.0},
	{3.0 / 16.0, 11.0 / 16.0, 1.0 / 16.0, 9.0 / 16.0},
	{15.0 / 16.0, 7.0 / 16.0, 13.0 / 16.0, 5.0 / 16.0},
}

// pixelCanvas is a lightweight 2D RGB+luminance framebuffer encoded to
// 2x4 Braille subpixels or NRGBA images for Kitty Graphics.
type pixelCanvas struct {
	w, h int
	rgb  []rgb
	lum  []float64
	lit  []bool
}

func newPixelCanvas(w, h int) *pixelCanvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	n := w * h
	return &pixelCanvas{
		w:   w,
		h:   h,
		rgb: make([]rgb, n),
		lum: make([]float64, n),
		lit: make([]bool, n),
	}
}

func (c *pixelCanvas) fill(col rgb, lum float64, isLit bool) {
	for i := range c.rgb {
		c.rgb[i] = col
		c.lum[i] = lum
		c.lit[i] = isLit
	}
}

func (c *pixelCanvas) set(x, y int, col rgb, lum float64, isLit bool) {
	if x < 0 || x >= c.w || y < 0 || y >= c.h {
		return
	}
	idx := y*c.w + x
	c.rgb[idx] = col
	c.lum[idx] = lum
	c.lit[idx] = isLit
}

func (c *pixelCanvas) fillCircle(cx, cy, r float64, col rgb, lum float64, isLit bool) {
	if r <= 0 {
		return
	}
	x0 := max(0, int(math.Floor(cx-r)))
	x1 := min(c.w-1, int(math.Ceil(cx+r)))
	y0 := max(0, int(math.Floor(cy-r)))
	y1 := min(c.h-1, int(math.Ceil(cy+r)))
	r2 := r * r
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			if dx*dx+dy*dy <= r2 {
				c.set(x, y, col, lum, isLit)
			}
		}
	}
}

func (c *pixelCanvas) strokeCircle(cx, cy, r, halfW float64, col rgb, lum float64, isLit bool) {
	if r <= 0 || halfW <= 0 {
		return
	}
	outer := r + halfW
	inner := max(0, r-halfW)
	x0 := max(0, int(math.Floor(cx-outer)))
	x1 := min(c.w-1, int(math.Ceil(cx+outer)))
	y0 := max(0, int(math.Floor(cy-outer)))
	y1 := min(c.h-1, int(math.Ceil(cy+outer)))
	o2, i2 := outer*outer, inner*inner
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			d2 := dx*dx + dy*dy
			if d2 <= o2 && d2 >= i2 {
				c.set(x, y, col, lum, isLit)
			}
		}
	}
}

func distToSeg(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	denom := dx*dx + dy*dy
	if denom <= 1e-9 {
		return math.Hypot(px-ax, py-ay)
	}
	t := clampUnit(((px-ax)*dx + (py-ay)*dy) / denom)
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func (c *pixelCanvas) fillCapsule(ax, ay, bx, by, r float64, col rgb, lum float64, isLit bool) {
	if r <= 0 {
		return
	}
	x0 := max(0, int(math.Floor(min(ax, bx)-r)))
	x1 := min(c.w-1, int(math.Ceil(max(ax, bx)+r)))
	y0 := max(0, int(math.Floor(min(ay, by)-r)))
	y1 := min(c.h-1, int(math.Ceil(max(ay, by)+r)))
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			if distToSeg(px, py, ax, ay, bx, by) <= r {
				c.set(x, y, col, lum, isLit)
			}
		}
	}
}

func (c *pixelCanvas) strokeSeg(ax, ay, bx, by, halfW float64, col rgb, lum float64, isLit bool) {
	c.fillCapsule(ax, ay, bx, by, halfW, col, lum, isLit)
}

func pointInPoly(px, py float64, pts [][2]float64) bool {
	inside := false
	n := len(pts)
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := pts[i][0], pts[i][1]
		xj, yj := pts[j][0], pts[j][1]
		if ((yi > py) != (yj > py)) &&
			(px < (xj-xi)*(py-yi)/(yj-yi+1e-12)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func (c *pixelCanvas) fillPoly(pts [][2]float64, col rgb, lum float64, isLit bool) {
	if len(pts) < 3 {
		return
	}
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	x0 := max(0, int(math.Floor(minX)))
	x1 := min(c.w-1, int(math.Ceil(maxX)))
	y0 := max(0, int(math.Floor(minY)))
	y1 := min(c.h-1, int(math.Ceil(maxY)))
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			if pointInPoly(px, py, pts) {
				c.set(x, y, col, lum, isLit)
			}
		}
	}
}

func (c *pixelCanvas) strokePoly(pts [][2]float64, halfW float64, col rgb, lum float64, isLit bool) {
	n := len(pts)
	if n < 2 {
		return
	}
	for i := 0; i < n; i++ {
		a := pts[i]
		b := pts[(i+1)%n]
		c.fillCapsule(a[0], a[1], b[0], b[1], halfW, col, lum, isLit)
	}
}

func quantRGB(col rgb) rgb {
	return rgb{r: col.r & 0xfc, g: col.g & 0xfc, b: col.b & 0xfc}
}

// toNRGBA converts the pixelCanvas directly into an NRGBA image for Kitty Graphics.
func (c *pixelCanvas) toNRGBA(bg rgb) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	pix := img.Pix
	for i := 0; i < c.w*c.h; i++ {
		col := bg
		if c.lit[i] {
			col = c.rgb[i]
		}
		off := i * 4
		pix[off] = col.r
		pix[off+1] = col.g
		pix[off+2] = col.b
		pix[off+3] = 255
	}
	return img
}

// renderBraille encodes a (2w x 4h) canvas into w x h braille cells (2x4 subpixels).
func (c *pixelCanvas) renderBraille(ditherAmt float64) string {
	cols := c.w / 2
	rows := c.h / 4
	var out strings.Builder
	out.Grow(rows * cols * 6)

	for row := 0; row < rows; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		hasFG := false
		var lastFG rgb
		dirty := false

		for col := 0; col < cols; col++ {
			var mask uint8
			var sr, sg, sb, count int
			for dy := 0; dy < 4; dy++ {
				py := row*4 + dy
				for dx := 0; dx < 2; dx++ {
					px := col*2 + dx
					idx := py*c.w + px
					if !c.lit[idx] {
						continue
					}
					d := (bayer4x4[py%4][px%2*2+dx%2] - 0.5) * ditherAmt
					if c.lum[idx]+d > 0.34 {
						mask |= brailleBits[dy][dx]
						sr += int(c.rgb[idx].r)
						sg += int(c.rgb[idx].g)
						sb += int(c.rgb[idx].b)
						count++
					}
				}
			}
			if mask == 0 {
				if hasFG {
					out.WriteString("\x1b[0m")
					hasFG = false
				}
				out.WriteByte(' ')
				continue
			}
			avg := quantRGB(rgb{r: uint8(sr / count), g: uint8(sg / count), b: uint8(sb / count)})
			if !hasFG || avg != lastFG {
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", avg.r, avg.g, avg.b)
				lastFG = avg
				hasFG = true
				dirty = true
			}
			out.WriteRune(rune(0x2800 + int(mask)))
		}
		if dirty {
			out.WriteString("\x1b[0m")
		}
	}
	return out.String()
}
