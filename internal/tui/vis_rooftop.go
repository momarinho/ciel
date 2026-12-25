package tui

import (
	"fmt"
	"image"
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

type rooftopPalette struct {
	ink    rgb
	shadow rgb
	mid    rgb
	paper  rgb
	hi     rgb
	fan    rgb
}

func buildRooftopRGB(name string, t Theme) rooftopPalette {
	col := func(c lipgloss.Color, fb rgb) rgb {
		if parsed, ok := parseColorRGB(c); ok {
			return parsed
		}
		return fb
	}
	switch name {
	case "amber":
		return rooftopPalette{
			ink: rgb{16, 10, 6}, shadow: rgb{78, 44, 18}, mid: rgb{176, 108, 44},
			paper: rgb{246, 204, 126}, hi: rgb{255, 246, 214}, fan: rgb{251, 191, 36},
		}
	case "cyan":
		return rooftopPalette{
			ink: rgb{6, 12, 20}, shadow: rgb{30, 56, 82}, mid: rgb{74, 154, 200},
			paper: rgb{186, 230, 250}, hi: rgb{240, 250, 255}, fan: rgb{56, 189, 248},
		}
	case "theme":
		muted := col(t.Muted, rgb{92, 100, 115})
		fg := col(t.Fg, rgb{225, 230, 238})
		accent := col(t.Accent, rgb{56, 189, 248})
		peak := col(t.Peak, rgb{255, 255, 255})
		return rooftopPalette{
			ink: moonMix(muted, rgb{0, 0, 0}, 0.85), shadow: muted, mid: accent,
			paper: fg, hi: peak, fan: accent,
		}
	default: // "ink" — high-contrast black-and-white manga rooftop look
		return rooftopPalette{
			ink: rgb{10, 10, 12}, shadow: rgb{66, 66, 74}, mid: rgb{164, 164, 172},
			paper: rgb{234, 234, 238}, hi: rgb{255, 255, 255}, fan: rgb{208, 208, 216},
		}
	}
}

// resolveSceneCharset picks ultra-sharp micro-ASCII via Kitty Graphics on
// Ghostty/Kitty/WezTerm when charset is "auto", and falls back to 2x4 braille elsewhere.
func resolveSceneCharset(charset string, _ int) string {
	switch charset {
	case "auto":
		if supportsKittyGraphics() {
			return "kitty"
		}
		return "braille"
	case "kitty":
		if supportsKittyGraphics() {
			return "kitty"
		}
		return "braille"
	default:
		return charset
	}
}

func kittyMicroDims(w, h int) (pw, ph int, pxAspect float64) {
	// Each micro-ASCII cell is 4x6 pixels; cell aspect is 4/6 so circles stay perfectly round.
	targetW := clampInt(w*8, 480, 960)
	targetH := max(48, targetW*2*h/max(1, w))
	pw = max(40, targetW/4)
	ph = max(12, targetH/6)
	return pw, ph, 4.0 / 6.0
}

func rooftopCanvasDims(charset string, w, h int) (pw, ph int, pxAspect float64) {
	switch resolveSceneCharset(charset, h) {
	case "kitty":
		return kittyMicroDims(w, h)
	case "braille":
		return w * 2, h * 4, 1.0
	case "hd":
		return w, h * 2, 1.0
	default:
		// Terminal ASCII cells are roughly half as wide as they are tall.
		return w, h, 0.5
	}
}

func sampleBilinearLum(pix []uint8, stride, iw, ih int, u, v float64) float64 {
	fx := clampFloat(u*float64(iw-1), 0, float64(iw-1))
	fy := clampFloat(v*float64(ih-1), 0, float64(ih-1))
	x0 := int(fx)
	y0 := int(fy)
	x1 := min(iw-1, x0+1)
	y1 := min(ih-1, y0+1)
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	at := func(x, y int) float64 {
		off := y*stride + x*4
		return (0.299*float64(pix[off]) + 0.587*float64(pix[off+1]) + 0.114*float64(pix[off+2])) / 255.0
	}
	top := at(x0, y0)*(1-tx) + at(x1, y0)*tx
	bot := at(x0, y1)*(1-tx) + at(x1, y1)*tx
	return top*(1-ty) + bot*ty
}

// renderRooftopKittyImage renders a local anime reference frame at native 1:1 pixel
// resolution for Kitty Graphics (Ghostty/Kitty/WezTerm), preserving every fine ink line
// at normal terminal font zoom with subtle scanline texture, drifting clouds, and spinning AC fans.
func renderRooftopKittyImage(src *image.NRGBA, w, h int, pal rooftopPalette, cfg config.RooftopConfig, beat, drift, fanAngle float64) *image.NRGBA {
	imgW := clampInt(w*10, 640, 1120)
	imgH := clampInt(imgW*2*h/max(1, w), 140, 720)
	out := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))

	// Fill dark background once.
	outPix := out.Pix
	for i := 0; i < len(outPix); i += 4 {
		outPix[i] = pal.ink.r
		outPix[i+1] = pal.ink.g
		outPix[i+2] = pal.ink.b
		outPix[i+3] = 255
	}

	b := src.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw <= 0 || ih <= 0 {
		return out
	}
	srcAspect := float64(iw) / float64(ih)
	canvasAspect := float64(imgW) / float64(imgH)
	compactT := clampUnit((canvasAspect - 2.1) / 1.3)

	// Fit image at exact aspect ratio; gentle zoom keeps entire character + AC + clouds crisp.
	zoom := 1.0 + compactT*0.08
	drawH := float64(imgH) * zoom
	drawW := drawH * srcAspect
	if compactT < 0.01 && drawW > float64(imgW) {
		drawW = float64(imgW)
		drawH = drawW / srcAspect
	}
	originX := (float64(imgW) - drawW) * 0.5
	originY := (float64(imgH)-drawH)*0.5*(1.0-compactT) + (-drawH*0.04)*compactT

	srcPix := src.Pix
	srcStride := src.Stride
	outStride := out.Stride

	acFans := [2][2]float64{{0.468, 0.595}, {0.470, 0.775}}
	fanR := 0.072

	for py := 0; py < imgH; py++ {
		v := (float64(py) + 0.5 - originY) / drawH
		if v < 0 || v >= 1 {
			continue
		}
		scanMul := 1.0
		if py%3 == 0 {
			scanMul = 0.94
		}
		rowOff := py * outStride
		for px := 0; px < imgW; px++ {
			u := (float64(px) + 0.5 - originX) / drawW
			if u < 0 || u >= 1 {
				continue
			}

			su := u
			if cfg.Clouds && u > 0.04 && u < 0.54 && v > 0.02 && v < 0.44 {
				su = clampUnit(u + drift*0.65*math.Sin(v*11.0+1.2))
			}

			lum := sampleBilinearLum(srcPix, srcStride, iw, ih, su, v)
			// Crisp manga high-contrast ink curve (pure black vs crisp bright paper).
			lum = clampUnit((lum - 0.22) / 0.56)
			lum = lum * lum * (3.0 - 2.0*lum)
			if beat > 0.05 && lum > 0.55 {
				lum = clampUnit(lum + beat*0.05)
			}

			// Rotating blades overlaid subtly inside both AC circular fan grilles.
			for fi, fc := range acFans {
				fdx := (u - fc[0]) * srcAspect
				fdy := v - fc[1]
				dist := math.Hypot(fdx, fdy)
				if dist < fanR*0.92 && dist > fanR*0.16 && lum > 0.25 {
					ang := math.Atan2(fdy, fdx) + fanAngle*float64(1+fi%2)
					if math.Abs(math.Sin(ang*1.5)) > 0.86 {
						lum *= 0.18
					}
				}
			}

			if lum < 0.03 {
				continue
			}
			lum *= scanMul
			col := moonMix(pal.ink, pal.hi, lum)
			off := rowOff + px*4
			outPix[off] = col.r
			outPix[off+1] = col.g
			outPix[off+2] = col.b
			outPix[off+3] = 255
		}
	}
	return out
}

func renderRooftopFromImage(cv *pixelCanvas, src *image.NRGBA, pal rooftopPalette, cfg config.RooftopConfig, pxAspect, beat, drift, fanAngle float64) {
	b := src.Bounds()
	srcW := float64(b.Dx())
	srcH := float64(b.Dy())
	if srcW <= 0 || srcH <= 0 {
		return
	}
	imgAspect := srcW / srcH

	worldW := float64(cv.w) * pxAspect
	worldH := float64(cv.h)
	canvasAspect := worldW / max(1.0, worldH)
	compactT := clampUnit((canvasAspect - 2.1) / 1.3)

	// Fit image preserving exact aspect ratio; apply gentle subject-centered zoom in wide compact strips.
	zoom := 1.0 + compactT*0.12
	drawH := worldH * zoom
	drawW := drawH * imgAspect
	if compactT < 0.01 && drawW > worldW {
		drawW = worldW
		drawH = drawW / imgAspect
	}
	originX := (worldW - drawW) * 0.5
	originY := (worldH-drawH)*0.5*(1.0-compactT) + (-drawH*0.07)*compactT

	pix := src.Pix
	stride := src.Stride
	iw, ih := b.Dx(), b.Dy()

	// Subtle AC fan centers calibrated to the cropped 550x404 manga rooftop frame.
	acFans := [2][2]float64{{0.468, 0.595}, {0.470, 0.775}}
	fanR := 0.072

	for py := 0; py < cv.h; py++ {
		v0 := (float64(py) - originY) / drawH
		v1 := (float64(py+1) - originY) / drawH
		v := (v0 + v1) * 0.5
		if v < 0 || v >= 1 {
			continue
		}
		sy0 := clampInt(int(v0*float64(ih)), 0, ih-1)
		sy1 := clampInt(int(v1*float64(ih)), sy0, ih-1)
		for px := 0; px < cv.w; px++ {
			u0 := (float64(px)*pxAspect - originX) / drawW
			u1 := (float64(px+1)*pxAspect - originX) / drawW
			u := (u0 + u1) * 0.5
			if u < 0 || u >= 1 {
				continue
			}

			// Optional subtle cloud drift inside the upper-left open sky region.
			shift := 0.0
			if cfg.Clouds && u > 0.04 && u < 0.54 && v > 0.02 && v < 0.44 {
				shift = drift * 0.65 * math.Sin(v*11.0+1.2)
			}
			sx0 := clampInt(int((u0+shift)*float64(iw)), 0, iw-1)
			sx1 := clampInt(int((u1+shift)*float64(iw)), sx0, iw-1)

			// Ink-preserving min-pooling keeps thin manga outlines alive in text modes.
			minLum := 1.0
			sumLum := 0.0
			count := 0
			for sy := sy0; sy <= sy1; sy++ {
				for sx := sx0; sx <= sx1; sx++ {
					off := sy*stride + sx*4
					l := (0.299*float64(pix[off]) + 0.587*float64(pix[off+1]) + 0.114*float64(pix[off+2])) / 255.0
					if l < minLum {
						minLum = l
					}
					sumLum += l
					count++
				}
			}
			avgLum := sumLum / float64(max(1, count))
			lum := minLum*0.62 + avgLum*0.38

			// High-contrast manga ink curve with subtle bass pulse.
			lum = clampUnit((lum - 0.18) / 0.72)
			if beat > 0.05 && lum > 0.4 {
				lum = clampUnit(lum + beat*0.08)
			}

			// Overlay subtle rotating dark blades inside both circular AC grilles.
			for fi, fc := range acFans {
				fdx := (u - fc[0]) * imgAspect
				fdy := v - fc[1]
				dist := math.Hypot(fdx, fdy)
				if dist < fanR*0.92 && dist > fanR*0.16 && lum > 0.25 {
					ang := math.Atan2(fdy, fdx) + fanAngle*float64(1+fi%2)
					if math.Abs(math.Sin(ang*1.5)) > 0.86 {
						lum *= 0.22
					}
				}
			}

			if lum < 0.14 {
				continue
			}
			var col rgb
			switch {
			case lum > 0.78:
				col = moonMix(pal.paper, pal.hi, (lum-0.78)/0.22)
			case lum > 0.45:
				col = moonMix(pal.mid, pal.paper, (lum-0.45)/0.33)
			default:
				col = moonMix(pal.shadow, pal.mid, (lum-0.14)/0.31)
			}
			cv.set(px, py, col, lum, true)
		}
	}
}

func (v *Visualizer) renderRooftop(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Rooftop
	cfg.Normalize()
	effCharset := resolveSceneCharset(cfg.Charset, h)

	pal := buildRooftopRGB(cfg.Palette, t)
	drift := math.Sin(v.phase*0.18*cfg.Speed) * 0.014
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse
	fanAngle := v.phase * (1.5 + beat*3.0) * cfg.Speed

	// If user configured a local reference image (e.g. ~/.config/ciel/art/gto-rooftop.png),
	// render it at native 1:1 resolution in Kitty Graphics or ink-preserving min-pooling in text modes.
	if artImg := loadCachedArtImage(cfg.ImagePath); artImg != nil {
		if effCharset == "kitty" {
			img := renderRooftopKittyImage(artImg, w, h, pal, cfg, beat, drift, fanAngle)
			key := fmt.Sprintf("rooftop-native|%dx%d|%s|%s", w, h, cfg.Palette, cfg.ImagePath)
			return renderKittyCached(v, img, w, h, key)
		}
		pw, ph := w, h*2
		if effCharset == "braille" {
			pw, ph = w*2, h*4
		}
		cv := newPixelCanvas(pw, ph)
		cv.fill(pal.ink, 0.0, false)
		renderRooftopFromImage(cv, artImg, pal, cfg, 1.0, beat, drift, fanAngle)
		switch effCharset {
		case "hd":
			return cv.renderHalfBlock()
		case "braille":
			return cv.renderBraille(0.14)
		default:
			ramp := selectInkRamp(effCharset)
			useSobel := effCharset == "ascii" || effCharset == "code"
			return cv.downsample2Y().renderASCII(ramp, useSobel, 0.42, 0.0, nil, nil)
		}
	}

	var pw, ph int
	pxAspect := 1.0
	switch effCharset {
	case "kitty":
		pw, ph, pxAspect = kittyMicroDims(w, h)
	case "braille":
		pw, ph = w*2, h*4
	default:
		// Always draw on square pixels; ascii/code/shade downsample 2x vertically for anti-aliasing.
		pw, ph = w, h*2
	}
	cv := newPixelCanvas(pw, ph)
	// Pitch-black night/ink sky background.
	cv.fill(pal.ink, 0.0, false)

	// Responsive camera framing: full composition in fullscreen, closer panoramic crop in compact strips.
	worldW := float64(pw) * pxAspect
	worldH := float64(ph)
	aspect := worldW / max(1.0, worldH)
	compactT := clampUnit((aspect - 2.1) / 1.3)

	sceneAspect := 1.42
	zoom := 1.0 + compactT*0.48
	viewH := worldH * zoom
	viewW := viewH * sceneAspect
	if compactT < 0.01 && viewW > worldW {
		viewW = worldW
		viewH = viewW / sceneAspect
	} else if viewW > worldW*1.08 {
		viewW = worldW * 1.08
		viewH = viewW / sceneAspect
	}
	originX := (worldW - viewW) * 0.5
	originY := (worldH-viewH)*0.5*(1.0-compactT) + (-viewH*0.27)*compactT

	sx := func(u float64) float64 { return (originX + u*viewW) / pxAspect }
	sy := func(vv float64) float64 { return originY + vv*viewH }
	sr := func(r float64) float64 { return r * viewH }
	inkW := max(0.55, viewH*0.0080)
	if viewH < 44 {
		inkW = max(0.38, viewH*0.0062)
	}

	poly := func(pts [][2]float64) [][2]float64 {
		out := make([][2]float64, len(pts))
		for i, p := range pts {
			out[i] = [2]float64{sx(p[0]), sy(p[1])}
		}
		return out
	}

	// 1. Billowing high-contrast white manga cumulus clouds.
	if cfg.Clouds {
		pulse := 1.0 + beat*0.06
		// Large central billowing cloud cluster.
		centerPuffs := [][3]float64{
			{0.34 + drift, 0.14, 0.095},
			{0.44 + drift*0.8, 0.16, 0.105},
			{0.51 + drift*0.6, 0.22, 0.085},
			{0.39 + drift, 0.25, 0.095},
			{0.29 + drift, 0.22, 0.070},
			{0.22 + drift, 0.08, 0.068},
			{0.43 + drift*0.9, 0.30, 0.078},
			{0.16 + drift*0.7, 0.16, 0.065},
			{0.35 + drift, 0.06, 0.055},
		}
		for _, p := range centerPuffs {
			cv.fillCircle(sx(p[0]), sy(p[1]), sr(p[2]*pulse), pal.hi, 0.96, true)
		}
		// Dramatic left cloud silhouette & cutouts (extended for widescreen compact strips).
		leftPuffs := [][3]float64{
			{-0.30 + drift*0.4, 0.24, 0.11},
			{-0.20 + drift*0.4, 0.16, 0.095},
			{-0.04 + drift*0.5, 0.10, 0.11},
			{0.07 + drift*0.5, 0.06, 0.085},
			{0.02 + drift*0.5, 0.22, 0.095},
			{-0.09 + drift*0.5, 0.26, 0.105},
			{0.14 + drift*0.6, 0.29, 0.075},
		}
		for _, p := range leftPuffs {
			cv.fillCircle(sx(p[0]), sy(p[1]), sr(p[2]*pulse), pal.hi, 0.95, true)
		}
		// Stark black ink cutouts carving dynamic manga cloud edges.
		cv.fillPoly(poly([][2]float64{
			{0.06, 0.12}, {0.17, 0.06}, {0.12, 0.24}, {0.03, 0.20},
		}), pal.ink, 0.0, false)
		cv.fillCircle(sx(0.24+drift), sy(0.32), sr(0.062), pal.ink, 0.0, false)
		cv.fillCircle(sx(0.29+drift), sy(0.37), sr(0.048), pal.ink, 0.0, false)
		// Lower bright cloud bank right behind the railing and AC unit.
		lowPuffs := [][3]float64{
			{0.25 + drift*0.4, 0.50, 0.065},
			{0.33 + drift*0.4, 0.47, 0.085},
			{0.40 + drift*0.4, 0.52, 0.078},
			{0.30 + drift*0.4, 0.57, 0.072},
		}
		for _, p := range lowPuffs {
			cv.fillCircle(sx(p[0]), sy(p[1]), sr(p[2]*pulse), pal.paper, 0.90, true)
		}
	}

	// 2. Left neighboring building with tall rooftop tower and dark framed window.
	leftTower := poly([][2]float64{
		{0.095, 0.31}, {0.185, 0.345}, {0.185, 0.55}, {0.095, 0.55},
	})
	cv.fillPoly(leftTower, pal.paper, 0.88, true)
	cv.strokePoly(leftTower, inkW*0.95, pal.ink, 0.0, false)

	leftWall := poly([][2]float64{
		{-0.85, 0.28}, {0.04, 0.44}, {0.205, 0.53}, {0.205, 0.86}, {-0.85, 0.86},
	})
	cv.fillPoly(leftWall, pal.hi, 0.94, true)
	cv.strokePoly(leftWall, inkW, pal.ink, 0.0, false)

	// Dark angled windows on left building with crisp mullions.
	win := poly([][2]float64{
		{0.005, 0.48}, {0.115, 0.505}, {0.115, 0.625}, {0.005, 0.61},
	})
	cv.fillPoly(win, pal.ink, 0.0, false)
	cv.strokePoly(win, inkW*0.8, pal.ink, 0.0, false)
	cv.strokeSeg(sx(0.06), sy(0.493), sx(0.06), sy(0.618), inkW*0.75, pal.paper, 0.85, true)

	winFar := poly([][2]float64{
		{-0.30, 0.41}, {-0.14, 0.445}, {-0.14, 0.57}, {-0.30, 0.55},
	})
	cv.fillPoly(winFar, pal.ink, 0.0, false)
	cv.strokePoly(winFar, inkW*0.75, pal.ink, 0.0, false)
	cv.strokeSeg(sx(-0.22), sy(0.428), sx(-0.22), sy(0.56), inkW*0.7, pal.paper, 0.85, true)

	// 3. Rooftop floor (bright sunlit concrete).
	floorPoly := poly([][2]float64{
		{-0.85, 0.64}, {0.22, 0.72}, {0.425, 0.855}, {1.85, 0.855}, {1.85, 1.35}, {-0.85, 1.35},
	})
	cv.fillPoly(floorPoly, pal.hi, 0.96, true)

	// 4. Curved fisheye rooftop railing sweeping down to the AC unit (extended left for widescreen).
	const railStartU = -0.45
	const railSpanU = 0.875
	railPts := make([][2]float64, 0, 15)
	railBot := make([][2]float64, 0, 15)
	for i := 0; i <= 14; i++ {
		tt := float64(i) / 14.0
		u := railStartU + tt*railSpanU
		topV := 0.46 + tt*0.28 + tt*tt*0.09
		botV := topV + 0.15 - tt*0.04
		railPts = append(railPts, [2]float64{u, topV})
		railBot = append(railBot, [2]float64{u, botV})
	}
	for i := 0; i < len(railPts)-1; i++ {
		a, b := railPts[i], railPts[i+1]
		c, d := railBot[i], railBot[i+1]
		cv.strokeSeg(sx(a[0]), sy(a[1]), sx(b[0]), sy(b[1]), inkW*1.15, pal.ink, 0.0, false)
		cv.strokeSeg(sx(c[0]), sy(c[1]), sx(d[0]), sy(d[1]), inkW*1.0, pal.ink, 0.0, false)
	}
	// Vertical railing bars.
	for i := 0; i <= 26; i++ {
		tt := float64(i) / 26.0
		u := railStartU + tt*railSpanU
		topV := 0.46 + tt*0.28 + tt*tt*0.09
		botV := topV + 0.15 - tt*0.04
		cv.strokeSeg(sx(u), sy(topV), sx(u), sy(botV), inkW*0.65, pal.ink, 0.0, false)
	}
	// Dark baseboard shadow under railing.
	cv.strokeSeg(sx(railStartU), sy(0.64), sx(0.425), sy(0.87), inkW*1.3, pal.ink, 0.0, false)

	// 5. Central double AC compressor unit with two large circular spinning fans.
	acPoly := poly([][2]float64{
		{0.42, 0.48}, {0.575, 0.44}, {0.585, 0.875}, {0.42, 0.87},
	})
	cv.fillPoly(acPoly, pal.paper, 0.90, true)
	cv.strokePoly(acPoly, inkW*1.1, pal.ink, 0.0, false)

	// Two stacked circular fan grilles.
	fanCenters := [2][2]float64{{0.495, 0.585}, {0.497, 0.755}}
	fanR := sr(0.072)
	for fi, fc := range fanCenters {
		fx, fy := sx(fc[0]), sy(fc[1])
		// Subtle grey recess inside fan cavity.
		cv.fillCircle(fx, fy, fanR, pal.mid, 0.58, true)
		// Rotating 3 fan blades in dark ink.
		for bi := 0; bi < 3; bi++ {
			ang := fanAngle*float64(1+fi%2) + float64(bi)*(2.0*math.Pi/3.0)
			bx := fx + math.Cos(ang)*fanR*0.86
			by := fy + math.Sin(ang)*fanR*0.86
			cv.fillCapsule(fx, fy, bx, by, fanR*0.20, pal.ink, 0.0, false)
		}
		cv.fillCircle(fx, fy, fanR*0.16, pal.hi, 0.92, true)
		// Protective vertical louver bars across the grille.
		for gi := -2; gi <= 2; gi++ {
			off := float64(gi) * fanR * 0.34
			span := math.Sqrt(max(0, fanR*fanR-off*off))
			cv.strokeSeg(fx+off, fy-span, fx+off, fy+span, inkW*0.42, pal.ink, 0.0, false)
		}
		cv.strokeCircle(fx, fy, fanR, inkW*0.95, pal.ink, 0.0, false)
	}

	// 6. Right stairwell wall, steel door, dark window & dramatic black awning.
	rightWall := poly([][2]float64{
		{0.575, -0.15}, {1.85, -0.15}, {1.85, 0.87}, {0.585, 0.87},
	})
	cv.fillPoly(rightWall, pal.hi, 0.96, true)
	cv.strokeSeg(sx(0.575), sy(-0.08), sx(0.585), sy(0.87), inkW*1.1, pal.ink, 0.0, false)

	// Subtle architectural concrete seam on far-right wall for widescreen balance.
	cv.strokeSeg(sx(1.18), sy(-0.08), sx(1.22), sy(0.73), inkW*0.65, pal.ink, 0.0, false)

	// Diagonal floor/wall corner line on far right.
	cv.strokeSeg(sx(0.87), sy(0.83), sx(1.80), sy(0.54), inkW*1.0, pal.ink, 0.0, false)

	// Recessed steel door panel.
	doorPoly := poly([][2]float64{
		{0.665, 0.18}, {0.855, 0.15}, {0.925, 0.85}, {0.695, 0.87},
	})
	cv.fillPoly(doorPoly, pal.paper, 0.92, true)
	cv.strokePoly(doorPoly, inkW*0.95, pal.ink, 0.0, false)

	// Stark black overhanging awning casting shadow across top of door.
	awningPoly := poly([][2]float64{
		{0.585, 0.08}, {0.755, -0.01}, {0.915, 0.11}, {0.745, 0.255},
	})
	cv.fillPoly(awningPoly, pal.ink, 0.0, false)
	cv.strokeSeg(sx(0.575), sy(0.065), sx(0.755), sy(-0.01), inkW*1.3, pal.hi, 0.96, true)

	// Small dark upper door window peeking under the awning.
	doorWin := poly([][2]float64{
		{0.715, 0.225}, {0.828, 0.20}, {0.835, 0.345}, {0.728, 0.375},
	})
	cv.fillPoly(doorWin, pal.ink, 0.0, false)
	cv.strokePoly(doorWin, inkW*0.7, pal.paper, 0.90, true)

	// Lever door handle on left side.
	cv.fillCircle(sx(0.695), sy(0.49), sr(0.008), pal.ink, 0.0, false)
	cv.strokeSeg(sx(0.695), sy(0.515), sx(0.742), sy(0.505), inkW*0.85, pal.ink, 0.0, false)

	// 7. Foreground seated manga silhouette (Onizuka leaning casually on the door).
	if cfg.Figure {
		// Small shift keeps both circular AC fans cleanly unobstructed.
		const fu = 0.045
		// Dramatic black cast shadow spilling behind right knee & across door/floor.
		cv.fillPoly(poly([][2]float64{
			{0.835 + fu, 0.56}, {0.935 + fu, 0.85}, {0.995 + fu, 0.91}, {0.82 + fu, 0.985}, {0.76 + fu, 0.82},
		}), pal.ink, 0.0, false)
		// Ground contact shadow underneath left leg.
		cv.fillPoly(poly([][2]float64{
			{0.48 + fu, 0.945}, {0.76 + fu, 0.92}, {0.86 + fu, 0.98}, {0.42 + fu, 0.995},
		}), pal.ink, 0.0, false)

		// Left bent leg (thigh from hip to raised knee, shin down to sandal).
		lThigh := poly([][2]float64{
			{0.555 + fu, 0.63}, {0.615 + fu, 0.62}, {0.735 + fu, 0.77}, {0.685 + fu, 0.83},
		})
		cv.fillPoly(lThigh, pal.hi, 0.97, true)
		cv.strokePoly(lThigh, inkW*0.9, pal.ink, 0.0, false)
		// Shadow fold beneath left thigh.
		cv.fillPoly(poly([][2]float64{
			{0.57 + fu, 0.69}, {0.69 + fu, 0.82}, {0.675 + fu, 0.87}, {0.55 + fu, 0.75},
		}), pal.ink, 0.0, false)

		lShin := poly([][2]float64{
			{0.545 + fu, 0.64}, {0.615 + fu, 0.66}, {0.525 + fu, 0.925}, {0.47 + fu, 0.905},
		})
		cv.fillPoly(lShin, pal.hi, 0.97, true)
		cv.strokePoly(lShin, inkW*0.9, pal.ink, 0.0, false)
		// Deep manga ink along outer edge of left shin.
		cv.strokeSeg(sx(0.548+fu), sy(0.65), sx(0.472+fu), sy(0.905), inkW*1.3, pal.ink, 0.0, false)

		// Left sandal pointing left.
		lFoot := poly([][2]float64{
			{0.395 + fu, 0.945}, {0.475 + fu, 0.90}, {0.525 + fu, 0.935}, {0.45 + fu, 0.985},
		})
		cv.fillPoly(lFoot, pal.paper, 0.90, true)
		cv.strokePoly(lFoot, inkW*0.85, pal.ink, 0.0, false)

		// Open white short-sleeve shirt torso leaning against door.
		torso := poly([][2]float64{
			{0.73 + fu, 0.56}, {0.825 + fu, 0.58}, {0.815 + fu, 0.80}, {0.69 + fu, 0.79}, {0.68 + fu, 0.65},
		})
		cv.fillPoly(torso, pal.hi, 0.98, true)
		cv.strokePoly(torso, inkW*0.9, pal.ink, 0.0, false)
		// Open shirt lapels & dark inner shadow stripe.
		cv.fillPoly(poly([][2]float64{
			{0.74 + fu, 0.61}, {0.775 + fu, 0.615}, {0.755 + fu, 0.765}, {0.725 + fu, 0.76},
		}), pal.ink, 0.0, false)
		// Left short sleeve.
		sleeve := poly([][2]float64{
			{0.68 + fu, 0.585}, {0.745 + fu, 0.57}, {0.72 + fu, 0.665}, {0.655 + fu, 0.64},
		})
		cv.fillPoly(sleeve, pal.hi, 0.97, true)
		cv.strokePoly(sleeve, inkW*0.85, pal.ink, 0.0, false)

		// Left forearm resting on left knee holding a white drink can.
		cv.fillCapsule(sx(0.675+fu), sy(0.62), sx(0.565+fu), sy(0.62), sr(0.024)+inkW*0.8, pal.ink, 0.0, false)
		cv.fillCapsule(sx(0.675+fu), sy(0.62), sx(0.565+fu), sy(0.62), sr(0.020), pal.hi, 0.97, true)
		canPoly := poly([][2]float64{
			{0.525 + fu, 0.66}, {0.565 + fu, 0.67}, {0.548 + fu, 0.765}, {0.508 + fu, 0.755},
		})
		cv.fillPoly(canPoly, pal.hi, 0.99, true)
		cv.strokePoly(canPoly, inkW*0.8, pal.ink, 0.0, false)

		// High bent right leg in bold foreground silhouette.
		rThigh := poly([][2]float64{
			{0.765 + fu, 0.80}, {0.825 + fu, 0.57}, {0.88 + fu, 0.59}, {0.835 + fu, 0.86},
		})
		cv.fillPoly(rThigh, pal.hi, 0.97, true)
		cv.strokePoly(rThigh, inkW*0.9, pal.ink, 0.0, false)

		rShin := poly([][2]float64{
			{0.81 + fu, 0.57}, {0.868 + fu, 0.56}, {0.84 + fu, 0.93}, {0.755 + fu, 0.92},
		})
		cv.fillPoly(rShin, pal.hi, 0.97, true)
		cv.strokePoly(rShin, inkW*0.9, pal.ink, 0.0, false)
		// Bold shadow along right edge of right knee.
		cv.strokeSeg(sx(0.868+fu), sy(0.565), sx(0.84+fu), sy(0.925), inkW*1.5, pal.ink, 0.0, false)

		// Right sandal at lower right.
		rFoot := poly([][2]float64{
			{0.745 + fu, 0.925}, {0.835 + fu, 0.925}, {0.85 + fu, 0.99}, {0.755 + fu, 0.99},
		})
		cv.fillPoly(rFoot, pal.paper, 0.90, true)
		cv.strokePoly(rFoot, inkW*0.85, pal.ink, 0.0, false)

		// Right arm draped loosely over right knee.
		cv.fillCapsule(sx(0.815+fu), sy(0.535), sx(0.865+fu), sy(0.505), sr(0.018)+inkW*0.7, pal.ink, 0.0, false)
		cv.fillCapsule(sx(0.815+fu), sy(0.535), sx(0.865+fu), sy(0.505), sr(0.015), pal.hi, 0.97, true)

		// Head tilted upward toward the clouds with stark ink jaw shadow.
		cv.fillCircle(sx(0.79+fu), sy(0.515), sr(0.045)+inkW*0.8, pal.ink, 0.0, false)
		cv.fillCircle(sx(0.79+fu), sy(0.515), sr(0.042), pal.hi, 0.98, true)
		// Jaw & neck deep shadow block.
		cv.fillPoly(poly([][2]float64{
			{0.775 + fu, 0.535}, {0.832 + fu, 0.52}, {0.835 + fu, 0.59}, {0.768 + fu, 0.595},
		}), pal.ink, 0.0, false)
		// Minimal upward nose/brow line.
		cv.strokeSeg(sx(0.765+fu), sy(0.495), sx(0.785+fu), sy(0.49), inkW*0.6, pal.ink, 0.0, false)
	}

	switch effCharset {
	case "kitty":
		img := renderCanvasToMicroASCIIImage(cv, asciiRampInk, true, 0.42, 0.02, pal.ink, nil)
		key := fmt.Sprintf("rooftop-proc|%dx%d|%s", w, h, cfg.Palette)
		return renderKittyCached(v, img, w, h, key)
	case "hd":
		return cv.renderHalfBlock()
	case "braille":
		return cv.renderBraille(0.14)
	default:
		ramp := selectInkRamp(effCharset)
		useSobel := effCharset == "ascii" || effCharset == "code"
		return cv.downsample2Y().renderASCII(ramp, useSobel, 0.45, 0.0, nil, nil)
	}
}
