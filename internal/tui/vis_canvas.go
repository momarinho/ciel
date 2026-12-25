package tui

import (
	"fmt"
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

// pixelCanvas is a lightweight 2D RGB+luminance framebuffer encoded to:
//   - hd:      half-block '▀' truecolor (w x 2h pixels)
//   - braille: true 2x4 subpixels per cell (2w x 4h pixels)
//   - ascii:   dithered glyph ramp + optional Sobel edge strokes (w x h pixels)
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

// downsample2Y averages vertical pixel pairs (w x 2h) into (w x h) so ASCII/code/shade
// modes keep exact square-pixel geometry with 2x vertical anti-aliasing.
func (c *pixelCanvas) downsample2Y() *pixelCanvas {
	outH := max(1, c.h/2)
	out := newPixelCanvas(c.w, outH)
	for row := 0; row < outH; row++ {
		for col := 0; col < c.w; col++ {
			ti := (row*2)*c.w + col
			bi := (row*2+1)*c.w + col
			tLit, bLit := c.lit[ti], c.lit[bi]
			switch {
			case !tLit && !bLit:
				continue
			case tLit && bLit:
				out.set(col, row, rgb{
					r: uint8((int(c.rgb[ti].r) + int(c.rgb[bi].r)) / 2),
					g: uint8((int(c.rgb[ti].g) + int(c.rgb[bi].g)) / 2),
					b: uint8((int(c.rgb[ti].b) + int(c.rgb[bi].b)) / 2),
				}, (c.lum[ti]+c.lum[bi])*0.5, true)
			case tLit:
				out.set(col, row, c.rgb[ti], c.lum[ti]*0.5, true)
			default:
				out.set(col, row, c.rgb[bi], c.lum[bi]*0.5, true)
			}
		}
	}
	return out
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

// renderHalfBlock encodes a (w x 2h) canvas into h terminal rows using '▀'
// with truecolor FG/BG run-length encoding and clean ANSI resets per line.
func (c *pixelCanvas) renderHalfBlock() string {
	rows := c.h / 2
	var out strings.Builder
	out.Grow(rows * c.w * 8)

	for row := 0; row < rows; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		hasFG, hasBG := false, false
		var lastFG, lastBG rgb
		dirty := false

		for col := 0; col < c.w; col++ {
			ti := (row*2)*c.w + col
			bi := (row*2+1)*c.w + col
			tLit, bLit := c.lit[ti], c.lit[bi]
			tc, bc := quantRGB(c.rgb[ti]), quantRGB(c.rgb[bi])

			switch {
			case !tLit && !bLit:
				if hasFG || hasBG {
					out.WriteString("\x1b[0m")
					hasFG, hasBG = false, false
				}
				out.WriteByte(' ')
			case tLit && bLit && tc == bc:
				if hasBG {
					out.WriteString("\x1b[49m")
					hasBG = false
				}
				if !hasFG || tc != lastFG {
					fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", tc.r, tc.g, tc.b)
					lastFG = tc
					hasFG = true
					dirty = true
				}
				out.WriteRune('█')
			case tLit && !bLit:
				if hasBG {
					out.WriteString("\x1b[49m")
					hasBG = false
				}
				if !hasFG || tc != lastFG {
					fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", tc.r, tc.g, tc.b)
					lastFG = tc
					hasFG = true
					dirty = true
				}
				out.WriteRune('▀')
			case !tLit && bLit:
				if hasBG {
					out.WriteString("\x1b[49m")
					hasBG = false
				}
				if !hasFG || bc != lastFG {
					fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", bc.r, bc.g, bc.b)
					lastFG = bc
					hasFG = true
					dirty = true
				}
				out.WriteRune('▄')
			default:
				if !hasFG || tc != lastFG {
					fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", tc.r, tc.g, tc.b)
					lastFG = tc
					hasFG = true
					dirty = true
				}
				if !hasBG || bc != lastBG {
					fmt.Fprintf(&out, "\x1b[48;2;%d;%d;%dm", bc.r, bc.g, bc.b)
					lastBG = bc
					hasBG = true
					dirty = true
				}
				out.WriteRune('▀')
			}
		}
		if dirty {
			out.WriteString("\x1b[0m")
		}
	}
	return out.String()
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

// renderASCII encodes a (w x h) canvas using a luminance ramp + optional Sobel edges.
// Pixels flagged in starMask keep their glyph and never trigger Sobel edges.
func (c *pixelCanvas) renderASCII(ramp []rune, useSobel bool, sobelThresh, ditherAmt float64, starMask []bool, glyphOverride []rune) string {
	n := c.w * c.h
	chars := make([]rune, n)
	lumCopy := make([]float64, n)
	for i := 0; i < n; i++ {
		if glyphOverride != nil && glyphOverride[i] != 0 {
			chars[i] = glyphOverride[i]
			continue
		}
		if !c.lit[i] {
			chars[i] = ' '
			continue
		}
		if starMask == nil || !starMask[i] {
			lumCopy[i] = c.lum[i]
		}
		row, col := i/c.w, i%c.w
		d := bayerOffset(row, col, ditherAmt)
		chars[i] = sampleRamp(ramp, clampUnit(c.lum[i]+d))
	}
	if useSobel {
		applySobelEdges(lumCopy, chars, c.w, c.h, sobelThresh)
		if glyphOverride != nil {
			for i, g := range glyphOverride {
				if g != 0 {
					chars[i] = g
				}
			}
		}
	}

	var out strings.Builder
	out.Grow(c.h * c.w * 6)
	for row := 0; row < c.h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		hasFG := false
		var lastFG rgb
		dirty := false

		for col := 0; col < c.w; col++ {
			idx := row*c.w + col
			ch := chars[idx]
			if ch == ' ' {
				if hasFG {
					out.WriteString("\x1b[0m")
					hasFG = false
				}
				out.WriteByte(' ')
				continue
			}
			colRGB := quantRGB(c.rgb[idx])
			if !hasFG || colRGB != lastFG {
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm", colRGB.r, colRGB.g, colRGB.b)
				lastFG = colRGB
				hasFG = true
				dirty = true
			}
			out.WriteRune(ch)
		}
		if dirty {
			out.WriteString("\x1b[0m")
		}
	}
	return out.String()
}
