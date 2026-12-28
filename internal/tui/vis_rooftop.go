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
			paper: rgb{246, 204, 126}, hi: rgb{255, 246, 214},
		}
	case "cyan":
		return rooftopPalette{
			ink: rgb{6, 12, 20}, shadow: rgb{30, 56, 82}, mid: rgb{74, 154, 200},
			paper: rgb{186, 230, 250}, hi: rgb{240, 250, 255},
		}
	case "theme":
		muted := col(t.Muted, rgb{92, 100, 115})
		fg := col(t.Fg, rgb{225, 230, 238})
		accent := col(t.Accent, rgb{56, 189, 248})
		peak := col(t.Peak, rgb{255, 255, 255})
		return rooftopPalette{
			ink: lerpRGB(muted, rgb{0, 0, 0}, 0.85), shadow: muted, mid: accent,
			paper: fg, hi: peak,
		}
	default: // "ink" — high-contrast black-and-white manga rooftop look
		return rooftopPalette{
			ink: rgb{10, 10, 12}, shadow: rgb{66, 66, 74}, mid: rgb{164, 164, 172},
			paper: rgb{234, 234, 238}, hi: rgb{255, 255, 255},
		}
	}
}

// resolveRooftopCharset picks native 1:1 Kitty Graphics on Ghostty/Kitty/WezTerm
// when charset is "auto", falling back to 2x4 braille elsewhere.
func resolveRooftopCharset(charset string) string {
	if charset == "auto" && supportsKittyGraphics() {
		return "kitty"
	}
	return "braille"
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

// swayCloudUV gently breathes/sways the ORIGINAL anime clouds inside the open sky
// region only, with a smooth envelope that fades to zero at building/wall edges.
func swayCloudUV(u, v, phase, beat, speed float64) (float64, float64) {
	if u <= 0.0 || u >= 0.54 {
		return u, v
	}
	skyBot := 0.36
	if u < 0.19 {
		skyBot = 0.27
	}
	if v <= 0.0 || v >= skyBot {
		return u, v
	}
	envU := math.Sin((u / 0.54) * math.Pi)
	envV := clampUnit((skyBot - v) / 0.08)
	env := envU * envV
	amp := (0.004 + beat*0.011) * env
	du := math.Sin(v*18.0-phase*1.5*speed)*amp + math.Cos(u*9.0+phase*0.9*speed)*amp*0.35
	dv := math.Cos(u*14.0+phase*1.2*speed) * amp * 0.45
	return clampUnit(u + du), clampUnit(v + dv)
}

// applyRooftopSmoke overlays a subtle cigarette and rising sinuous smoke plume
// curling from the tip slightly left of the figure's eyes/forehead.
func applyRooftopSmoke(u, v, lum, phase, beat float64, cfg config.RooftopConfig) float64 {
	if !cfg.Figure {
		return lum
	}
	// Small cigarette stick angled slightly outward from the mouth.
	if d := distToSeg(u, v, 0.764, 0.504, 0.779, 0.506); d < 0.0038 {
		if u < 0.767 {
			return 0.96 // glowing tip
		}
		return 0.88
	}
	// Rising sinuous smoke wisp curling upward cleanly left of forehead (v=0.498 -> 0.14).
	if v >= 0.14 && v <= 0.498 {
		t := (0.498 - v) / (0.498 - 0.14)
		sway := math.Sin(t*13.0-phase*2.4*cfg.Speed)*(0.006+t*0.019) +
			math.Sin(t*21.0-phase*3.8*cfg.Speed)*0.004*(0.4+t)
		plumeU := 0.764 + sway - t*0.016
		halfW := 0.0026 + t*0.0105 + beat*0.0022
		du := math.Abs(u - plumeU)
		if du <= halfW {
			alpha := (1.0 - du/halfW) * (1.0 - t*0.56) * clampUnit(0.76+beat*0.32)
			target := 0.36
			if lum < 0.45 {
				target = 0.92
			}
			return lum*(1.0-alpha) + target*alpha
		}
	}
	return lum
}

// rooftopViewport computes the draw rect for the GTO rooftop scene.
// In fullscreen it fits the entire scene cleanly; outside fullscreen it zooms
// into the focal area (Onizuka + cigarette smoke + AC unit) to fill more width.
func rooftopViewport(canvasW, canvasH, imgW, imgH int, fullscreen bool) (drawW, drawH, originX, originY float64) {
	srcAspect := float64(imgW) / float64(imgH)
	cw, ch := float64(canvasW), float64(canvasH)

	if fullscreen {
		drawH = ch
		drawW = drawH * srcAspect
		if drawW > cw {
			drawW = cw
			drawH = drawW / srcAspect
		}
		return drawW, drawH, (cw - drawW) * 0.5, (ch - drawH) * 0.5
	}

	// Non-fullscreen focal zoom centered on Onizuka, smoke & AC unit.
	const (
		focusU  = 0.68
		focusV  = 0.56
		maxZoom = 2.35
	)
	fitH := ch
	drawW = cw
	if maxW := fitH * srcAspect * maxZoom; drawW > maxW {
		drawW = maxW
	}
	drawH = drawW / srcAspect
	if drawH < ch {
		drawH = ch
		drawW = drawH * srcAspect
	}

	originX = clampFloat(cw*0.5-focusU*drawW, cw-drawW, 0)
	originY = clampFloat(ch*0.5-focusV*drawH, ch-drawH, 0)
	return drawW, drawH, originX, originY
}

// renderRooftopKittyImage renders the local anime frame at native 1:1 resolution
// for Kitty Graphics with subtle audio-reactive cloud sway and cigarette smoke.
func renderRooftopKittyImage(src *image.NRGBA, w, h int, pal rooftopPalette, cfg config.RooftopConfig, phase, beat float64, fullscreen bool) *image.NRGBA {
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
	drawW, drawH, originX, originY := rooftopViewport(imgW, imgH, iw, ih, fullscreen)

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

			su, sv := u, v
			if cfg.Clouds {
				su, sv = swayCloudUV(u, v, phase, beat, cfg.Speed)
			}
			lum := sampleBilinearLum(srcPix, srcStride, iw, ih, su, sv)
			lum = clampUnit((lum - 0.22) / 0.56)
			lum = lum * lum * (3.0 - 2.0*lum)
			if beat > 0.05 && lum > 0.55 {
				lum = clampUnit(lum + beat*0.05)
			}
			lum = applyRooftopSmoke(u, v, lum, phase, beat, cfg)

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

func renderRooftopFromImage(cv *pixelCanvas, src *image.NRGBA, pal rooftopPalette, cfg config.RooftopConfig, phase, beat float64, fullscreen bool) {
	b := src.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw <= 0 || ih <= 0 {
		return
	}

	drawW, drawH, originX, originY := rooftopViewport(cv.w, cv.h, iw, ih, fullscreen)

	pix := src.Pix
	stride := src.Stride

	for py := 0; py < cv.h; py++ {
		v0 := (float64(py) - originY) / drawH
		v1 := (float64(py+1) - originY) / drawH
		v := (v0 + v1) * 0.5
		if v < 0 || v >= 1 {
			continue
		}

		for px := 0; px < cv.w; px++ {
			u0 := (float64(px) - originX) / drawW
			u1 := (float64(px+1) - originX) / drawW
			u := (u0 + u1) * 0.5
			if u < 0 || u >= 1 {
				continue
			}

			du, dv := 0.0, 0.0
			if cfg.Clouds {
				su, sv := swayCloudUV(u, v, phase, beat, cfg.Speed)
				du = su - u
				dv = sv - v
			}
			sx0 := clampInt(int((u0+du)*float64(iw)), 0, iw-1)
			sx1 := clampInt(int((u1+du)*float64(iw)), sx0, iw-1)
			sy0 := clampInt(int((v0+dv)*float64(ih)), 0, ih-1)
			sy1 := clampInt(int((v1+dv)*float64(ih)), sy0, ih-1)

			// Ink-preserving min-pooling keeps thin manga outlines alive in braille.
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
			lum = applyRooftopSmoke(u, v, lum, phase, beat, cfg)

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

	if artImg := loadCachedArtImage(cfg.ImagePath); artImg != nil {
		if effCharset == "kitty" {
			img := renderRooftopKittyImage(artImg, w, h, pal, cfg, v.phase, beat, v.Fullscreen)
			key := fmt.Sprintf("rooftop-native|%dx%d|%t|%s|%s", w, h, v.Fullscreen, cfg.Palette, cfg.ImagePath)
			return renderKittyCached(v, img, w, h, key)
		}
		cv := newPixelCanvas(w*2, h*4)
		cv.fill(pal.ink, 0.0, false)
		renderRooftopFromImage(cv, artImg, pal, cfg, v.phase, beat, v.Fullscreen)
		return cv.renderBraille(0.14)
	}

	return v.renderRooftopProcedural(cfg, pal, effCharset, w, h, beat)
}
