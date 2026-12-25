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
			ink: lerpRGB(muted, rgb{0, 0, 0}, 0.85), shadow: muted, mid: accent,
			paper: fg, hi: peak, fan: accent,
		}
	default: // "ink" — high-contrast black-and-white manga rooftop look
		return rooftopPalette{
			ink: rgb{10, 10, 12}, shadow: rgb{66, 66, 74}, mid: rgb{164, 164, 172},
			paper: rgb{234, 234, 238}, hi: rgb{255, 255, 255}, fan: rgb{208, 208, 216},
		}
	}
}

// resolveRooftopCharset picks native 1:1 Kitty Graphics on Ghostty/Kitty/WezTerm
// when charset is "auto", falling back cleanly on non-Kitty terminals.
func resolveRooftopCharset(charset string) string {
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
	case "micro-ascii":
		if supportsKittyGraphics() {
			return "micro-ascii"
		}
		return "ascii"
	default:
		return charset
	}
}

func kittyMicroDims(w, h int) (pw, ph int, pxAspect float64) {
	// Each micro-ASCII cell is 4x6 pixels; cell aspect is 4/6 so proportions stay exact.
	targetW := clampInt(w*8, 480, 960)
	targetH := max(48, targetW*2*h/max(1, w))
	pw = max(40, targetW/4)
	ph = max(12, targetH/6)
	return pw, ph, 4.0 / 6.0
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

// applyRooftopSkyClouds floats soft drifting white cloud wisps strictly inside
// dark open-sky pixels on the upper-left, never distorting the building, chimney, or door.
func applyRooftopSkyClouds(u, v, lum, phase, beat, speed float64) float64 {
	wallEdge := 0.545 + v*0.020
	if u < 0.0 || u >= wallEdge || v < 0.0 || v >= 0.45 || lum >= 0.22 {
		return lum
	}
	// Avoid covering the dark window inside the left building.
	if u < 0.14 && v > 0.34 {
		return lum
	}
	scroll := phase * (0.075 + beat*0.14) * speed
	su := u - scroll
	// Two gentle overlapping cloud drift bands for organic manga motion.
	w1 := math.Sin(su*24.0+v*9.0) * math.Cos(su*11.0-v*14.0+0.8)
	w2 := math.Sin(su*37.0-v*16.0+1.4) * 0.45
	val := w1 + w2
	thresh := 0.66 - beat*0.16
	if val > thresh {
		t := clampUnit((val - thresh) * 3.8)
		// Soft fade near the stairwell wall edge.
		edgeFade := clampUnit((wallEdge - u) * 16.0)
		return lum + (0.94-lum)*t*edgeFade
	}
	return lum
}

// applyRooftopArtFX overlays animated AC fan blades, a cigarette, and rising
// smoke curling smoothly upward from the figure's mouth into the dark doorway/awning.
func applyRooftopArtFX(u, v, lum, srcAspect, phase, beat, fanAngle float64, cfg config.RooftopConfig) float64 {
	if cfg.Figure {
		// Subtle cigarette stick angled slightly down from the mouth.
		if d := distToSeg(u, v, 0.768, 0.500, 0.782, 0.504); d < 0.0042 {
			if u > 0.779 {
				return 0.96 // glowing tip
			}
			return 0.88
		}
		// Rising sinuous smoke plume from the cigarette tip (v=0.496 -> 0.14).
		if v >= 0.14 && v <= 0.498 {
			t := (0.498 - v) / (0.498 - 0.14)
			sway := math.Sin(t*13.0-phase*2.4*cfg.Speed)*(0.007+t*0.020) +
				math.Sin(t*21.0-phase*3.8*cfg.Speed)*0.004*(0.4+t)
			plumeU := 0.782 + sway + t*0.014
			halfW := 0.0028 + t*0.011 + beat*0.0025
			du := math.Abs(u - plumeU)
			if du <= halfW {
				// Fade wisps softly as they rise and react to audio energy.
				alpha := (1.0 - du/halfW) * (1.0 - t*0.58) * clampUnit(0.75+beat*0.35)
				// Light smoke over dark awning/window, soft ink-grey over bright white door.
				target := 0.38
				if lum < 0.45 {
					target = 0.92
				}
				return lum*(1.0-alpha) + target*alpha
			}
		}
	}

	// Rotating blades inside both circular AC grilles (bounded strictly left of drink can).
	if u < 0.492 {
		acFans := [2][2]float64{{0.464, 0.592}, {0.464, 0.772}}
		const fanR = 0.068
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
	}
	return lum
}

// renderRooftopKittyImage renders a local anime reference frame at native 1:1 pixel
// resolution for Kitty Graphics (Ghostty/Kitty/WezTerm), preserving every fine ink line
// at normal terminal font zoom with subtle scanline texture, scrolling clouds, smoke, and AC fans.
func renderRooftopKittyImage(src *image.NRGBA, w, h int, pal rooftopPalette, cfg config.RooftopConfig, phase, beat, fanAngle float64) *image.NRGBA {
	imgW := clampInt(w*10, 640, 1120)
	imgH := clampInt(imgW*2*h/max(1, w), 140, 720)
	out := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))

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

			lum := sampleBilinearLum(srcPix, srcStride, iw, ih, u, v)
			lum = clampUnit((lum - 0.22) / 0.56)
			lum = lum * lum * (3.0 - 2.0*lum)
			if beat > 0.05 && lum > 0.55 {
				lum = clampUnit(lum + beat*0.05)
			}
			if cfg.Clouds {
				lum = applyRooftopSkyClouds(u, v, lum, phase, beat, cfg.Speed)
			}
			lum = applyRooftopArtFX(u, v, lum, srcAspect, phase, beat, fanAngle, cfg)

			if lum < 0.03 {
				continue
			}
			lum *= scanMul
			col := lerpRGB(pal.ink, pal.hi, lum)
			off := rowOff + px*4
			outPix[off] = col.r
			outPix[off+1] = col.g
			outPix[off+2] = col.b
			outPix[off+3] = 255
		}
	}
	return out
}

func renderRooftopFromImage(cv *pixelCanvas, src *image.NRGBA, pal rooftopPalette, cfg config.RooftopConfig, pxAspect, phase, beat, fanAngle float64, closeUp bool) {
	b := src.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw <= 0 || ih <= 0 {
		return
	}

	cropU0, cropU1, cropV0, cropV1 := 0.0, 1.0, 0.0, 1.0
	if closeUp {
		// Focus cleanly on Onizuka + cigarette smoke + AC unit + doorway in compact text modes.
		cropU0, cropU1 = 0.35, 0.98
		cropV0, cropV1 = 0.16, 0.99
	}
	cropW := cropU1 - cropU0
	cropH := cropV1 - cropV0
	srcAspect := float64(iw) / float64(ih)
	cropAspect := (cropW * float64(iw)) / (cropH * float64(ih))

	worldW := float64(cv.w) * pxAspect
	worldH := float64(cv.h)
	drawH := worldH
	drawW := drawH * cropAspect
	if drawW > worldW {
		drawW = worldW
		drawH = drawW / cropAspect
	}
	originX := (worldW - drawW) * 0.5
	originY := (worldH - drawH) * 0.5

	pix := src.Pix
	stride := src.Stride

	for py := 0; py < cv.h; py++ {
		nv0 := (float64(py) - originY) / drawH
		nv1 := (float64(py+1) - originY) / drawH
		nv := (nv0 + nv1) * 0.5
		if nv < 0 || nv >= 1 {
			continue
		}
		v0 := cropV0 + nv0*cropH
		v1 := cropV0 + nv1*cropH
		v := (v0 + v1) * 0.5
		sy0 := clampInt(int(v0*float64(ih)), 0, ih-1)
		sy1 := clampInt(int(v1*float64(ih)), sy0, ih-1)

		for px := 0; px < cv.w; px++ {
			nu0 := (float64(px)*pxAspect - originX) / drawW
			nu1 := (float64(px+1)*pxAspect - originX) / drawW
			nu := (nu0 + nu1) * 0.5
			if nu < 0 || nu >= 1 {
				continue
			}
			u0 := cropU0 + nu0*cropW
			u1 := cropU0 + nu1*cropW
			u := (u0 + u1) * 0.5

			sx0 := clampInt(int(u0*float64(iw)), 0, iw-1)
			sx1 := clampInt(int(u1*float64(iw)), sx0, iw-1)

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
			lum = clampUnit((lum - 0.18) / 0.72)
			if beat > 0.05 && lum > 0.4 {
				lum = clampUnit(lum + beat*0.08)
			}
			if cfg.Clouds {
				lum = applyRooftopSkyClouds(u, v, lum, phase, beat, cfg.Speed)
			}
			lum = applyRooftopArtFX(u, v, lum, srcAspect, phase, beat, fanAngle, cfg)

			if lum < 0.14 {
				continue
			}
			var col rgb
			switch {
			case lum > 0.78:
				col = lerpRGB(pal.paper, pal.hi, (lum-0.78)/0.22)
			case lum > 0.45:
				col = lerpRGB(pal.mid, pal.paper, (lum-0.45)/0.33)
			default:
				col = lerpRGB(pal.shadow, pal.mid, (lum-0.14)/0.31)
			}
			cv.set(px, py, col, lum, true)
		}
	}
}

func (v *Visualizer) renderRooftop(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Rooftop
	cfg.Normalize()
	effCharset := resolveRooftopCharset(cfg.Charset)

	pal := buildRooftopRGB(cfg.Palette, t)
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse
	// Continuous scrolling clouds accelerating gently with bass/RMS.
	cloudScroll := v.phase * (0.045 + beat*0.095) * cfg.Speed
	fanAngle := v.phase * (1.5 + beat*3.0) * cfg.Speed

	if artImg := loadCachedArtImage(cfg.ImagePath); artImg != nil {
		if effCharset == "kitty" {
			img := renderRooftopKittyImage(artImg, w, h, pal, cfg, v.phase, beat, fanAngle)
			key := fmt.Sprintf("rooftop-native|%dx%d|%s|%s", w, h, cfg.Palette, cfg.ImagePath)
			return renderKittyCached(v, img, w, h, key)
		}
		if effCharset == "micro-ascii" {
			pw, ph, pxAspect := kittyMicroDims(w, h)
			cv := newPixelCanvas(pw, ph)
			cv.fill(pal.ink, 0.0, false)
			renderRooftopFromImage(cv, artImg, pal, cfg, pxAspect, v.phase, beat, fanAngle, false)
			img := renderCanvasToMicroASCIIImage(cv, asciiRampInk, true, 0.42, 0.02, pal.ink, nil)
			key := fmt.Sprintf("rooftop-micro|%dx%d|%s|%s", w, h, cfg.Palette, cfg.ImagePath)
			return renderKittyCached(v, img, w, h, key)
		}
		pw, ph := w, h*2
		if effCharset == "braille" {
			pw, ph = w*2, h*4
		}
		cv := newPixelCanvas(pw, ph)
		cv.fill(pal.ink, 0.0, false)
		// Adaptive close-up on normal zoom (h < 36) keeps Onizuka + smoke legible in text modes.
		closeUp := h < 36
		renderRooftopFromImage(cv, artImg, pal, cfg, 1.0, v.phase, beat, fanAngle, closeUp)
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

	return v.renderRooftopProcedural(cfg, pal, effCharset, w, h, beat, cloudScroll, fanAngle)
}
