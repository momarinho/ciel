package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

// moonTone caches quantized RGB lipgloss styles so 60 FPS ASCII rendering stays fast.
type moonTone struct {
	styles map[uint32]lipgloss.Style
}

func (mt *moonTone) get(c rgb) lipgloss.Style {
	// Quantize each channel to multiples of 8 (32 levels/channel) for high cache hit rate.
	rq := c.r & 0xf8
	gq := c.g & 0xf8
	bq := c.b & 0xf8
	key := uint32(rq)<<16 | uint32(gq)<<8 | uint32(bq)
	if s, ok := mt.styles[key]; ok {
		return s
	}
	s := lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", rq, gq, bq)))
	mt.styles[key] = s
	return s
}

func moonMix(a, b rgb, t float64) rgb {
	return lerpRGB(a, b, clampUnit(t))
}

// Keep existing moonRamp/moonPickChar removed in favor of shared vis_ascii_fx.go.

// Smooth deterministic value noise + FBM for high-contrast swirling Earth clouds/continents.
func moonHash(ix, iy int) float64 {
	n := math.Sin(float64(ix)*127.1+float64(iy)*311.7) * 43758.5453123
	return n - math.Floor(n)
}

func moonNoise(x, y float64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)
	a := moonHash(ix, iy)
	b := moonHash(ix+1, iy)
	c := moonHash(ix, iy+1)
	d := moonHash(ix+1, iy+1)
	return a + (b-a)*ux + (c-a)*uy + (a-b-c+d)*ux*uy
}

func moonFBM(x, y float64) float64 {
	sum := 0.0
	amp := 0.52
	freq := 1.0
	for i := 0; i < 4; i++ {
		sum += amp * moonNoise(x*freq, y*freq)
		freq *= 2.07
		amp *= 0.5
	}
	return sum
}

type moonThemeRGB struct {
	star      rgb
	rimDark   rgb
	rimBright rgb
	earthDeep rgb
	earthMid  rgb
	earthWarm rgb
	earthHot  rgb
	floorDark rgb
	floorMid  rgb
	floorLit  rgb
	leftCoat  rgb
	leftHi    rgb
	leftTrim  rgb
	leftHair  rgb
	rightCoat rgb
	rightHi   rgb
	rightSuit rgb
	rightHair rgb
	rightNeck rgb
}

func buildMoonRGB(name string, t Theme) moonThemeRGB {
	col := func(c lipgloss.Color, fb rgb) rgb {
		if parsed, ok := parseColorRGB(c); ok {
			return parsed
		}
		return fb
	}
	switch name {
	case "mono":
		return moonThemeRGB{
			star: rgb{160, 165, 175}, rimDark: rgb{90, 90, 95}, rimBright: rgb{235, 235, 240},
			earthDeep: rgb{22, 22, 24}, earthMid: rgb{88, 88, 94}, earthWarm: rgb{175, 175, 182}, earthHot: rgb{255, 255, 255},
			floorDark: rgb{38, 38, 42}, floorMid: rgb{128, 128, 134}, floorLit: rgb{240, 240, 244},
			leftCoat: rgb{215, 215, 220}, leftHi: rgb{255, 255, 255}, leftTrim: rgb{160, 160, 165}, leftHair: rgb{70, 70, 75},
			rightCoat: rgb{200, 200, 206}, rightHi: rgb{245, 245, 248}, rightSuit: rgb{64, 64, 70}, rightHair: rgb{235, 235, 240}, rightNeck: rgb{150, 150, 155},
		}
	case "cyan":
		return moonThemeRGB{
			star: rgb{148, 210, 255}, rimDark: rgb{3, 105, 161}, rimBright: rgb{186, 230, 253},
			earthDeep: rgb{7, 25, 45}, earthMid: rgb{12, 74, 110}, earthWarm: rgb{56, 189, 248}, earthHot: rgb{224, 242, 254},
			floorDark: rgb{24, 38, 56}, floorMid: rgb{100, 128, 156}, floorLit: rgb{224, 242, 254},
			leftCoat: rgb{125, 211, 252}, leftHi: rgb{240, 249, 255}, leftTrim: rgb{56, 189, 248}, leftHair: rgb{51, 65, 85},
			rightCoat: rgb{203, 213, 225}, rightHi: rgb{248, 250, 252}, rightSuit: rgb{42, 58, 78}, rightHair: rgb{224, 242, 254}, rightNeck: rgb{56, 189, 248},
		}
	case "theme":
		low := col(t.Low, rgb{56, 189, 248})
		mid := col(t.Mid, rgb{168, 85, 247})
		high := col(t.High, rgb{250, 204, 21})
		peak := col(t.Peak, rgb{254, 249, 195})
		muted := col(t.Muted, rgb{92, 100, 115})
		fg := col(t.Fg, rgb{220, 230, 242})
		accent := col(t.Accent, rgb{56, 189, 248})
		accent2 := col(t.Accent2, rgb{192, 132, 252})
		return moonThemeRGB{
			star: muted, rimDark: low, rimBright: peak,
			earthDeep: moonMix(muted, rgb{0, 0, 0}, 0.65), earthMid: mid, earthWarm: high, earthHot: peak,
			floorDark: moonMix(muted, rgb{0, 0, 0}, 0.45), floorMid: fg, floorLit: peak,
			leftCoat: high, leftHi: peak, leftTrim: accent, leftHair: muted,
			rightCoat: fg, rightHi: peak, rightSuit: muted, rightHair: accent2, rightNeck: peak,
		}
	default: // "edgerunners"
		return moonThemeRGB{
			star: rgb{180, 195, 215}, rimDark: rgb{6, 95, 165}, rimBright: rgb{125, 218, 255},
			earthDeep: rgb{38, 28, 20}, earthMid: rgb{122, 88, 44}, earthWarm: rgb{234, 179, 8}, earthHot: rgb{255, 250, 210},
			floorDark: rgb{54, 58, 68}, floorMid: rgb{148, 154, 165}, floorLit: rgb{248, 246, 236},
			leftCoat: rgb{234, 195, 20}, leftHi: rgb{254, 243, 160}, leftTrim: rgb{170, 230, 255}, leftHair: rgb{48, 54, 68},
			rightCoat: rgb{214, 222, 236}, rightHi: rgb{250, 250, 255}, rightSuit: rgb{62, 70, 92}, rightHair: rgb{221, 210, 248}, rightNeck: rgb{244, 63, 94},
		}
	}
}

// moonFigureShade returns (hit, kind, shade[0..1], glyphHint) for the seated duo.
// Both silhouettes remain intact with subtle 3D rim lighting from Earth's central flare.
func moonFigureShade(dx, ny, groundY, figH, sepX float64) (bool, uint8, float64, rune) {
	ly := (groundY - ny) / figH
	if ly < 0 || ly > 1.05 {
		return false, 0, 0, ' '
	}

	// Left seated figure (yellow/amber jacket, wide high collar, dark hair).
	lx := dx + sepX
	if math.Abs(lx) <= 0.145 {
		if ly >= 0.72 && ly <= 1.03 {
			hd := (lx*lx)/(0.044*0.044) + ((ly-0.84)*(ly-0.84))/(0.148*0.148)
			crest := lx > -0.015 && lx < 0.055 && ly > 0.87 && ly < 1.04 && math.Abs(lx-0.018) < (1.04-ly)*0.45
			if hd <= 1.0 || crest {
				shade := clampUnit(0.35 + (lx+0.04)*4.5 + (ly-0.78)*1.8)
				return true, 3, shade, '@'
			}
		}
		if ly >= 0.60 && ly < 0.74 && math.Abs(lx) <= 0.055 {
			shade := clampUnit(0.55 + lx*6.5)
			return true, 1, shade, '|'
		}
		if ly >= 0.01 && ly < 0.63 {
			sw := 0.074 + 0.015*math.Sin((ly-0.25)*math.Pi*1.4)
			if ly < 0.22 {
				sw += (0.22 - ly) * 0.09
			}
			if ly > 0.50 {
				sw -= (ly - 0.50) * 0.18
			}
			if math.Abs(lx) <= sw {
				// Jacket fold texture + brighter right edge facing Earth's golden flare.
				fold := 0.5 + 0.5*math.Sin(lx*75.0+ly*8.0)
				rim := clampUnit((lx/max(0.01, sw))*0.55 + 0.45)
				shade := clampUnit(0.32 + rim*0.50 + fold*0.18)
				if ly >= 0.43 && ly <= 0.49 {
					return true, 2, shade, '='
				}
				glyph := '$'
				if fold < 0.35 {
					glyph = ';'
				} else if lx > sw*0.55 {
					glyph = '/'
				} else if lx < -sw*0.55 {
					glyph = '\\'
				}
				return true, 1, shade, glyph
			}
		}
		if ly >= 0.0 && ly < 0.48 {
			armX := 0.076 + (0.46-ly)*0.118
			if math.Abs(math.Abs(lx)-armX) <= 0.021 {
				g := '/'
				if lx > 0 {
					g = '\\'
				}
				return true, 1, 0.72, g
			}
		}
	}

	// Right seated figure (lavender-silver bob hair, white open jacket, dark suit, red neck).
	rx := dx - sepX
	if math.Abs(rx) <= 0.138 {
		if ly >= 0.69 && ly <= 1.00 {
			hd := (rx*rx)/(0.045*0.045) + ((ly-0.83)*(ly-0.83))/(0.148*0.148)
			if hd <= 1.0 {
				// Bright inner edge facing left toward Earth's flare.
				shade := clampUnit(0.42 + (0.04-rx)*6.0 + (ly-0.78)*1.5)
				return true, 6, shade, ':'
			}
		}
		if ly >= 0.61 && ly < 0.70 && math.Abs(rx) <= 0.018 {
			return true, 7, 0.95, ':'
		}
		if ly >= 0.01 && ly < 0.62 {
			sw := 0.066 + 0.013*math.Sin((ly-0.24)*math.Pi*1.4)
			if ly < 0.22 {
				sw += (0.22 - ly) * 0.07
			}
			if ly > 0.50 {
				sw -= (ly - 0.50) * 0.16
			}
			if math.Abs(rx) <= sw {
				rim := clampUnit((-rx/max(0.01, sw))*0.55 + 0.45)
				fold := 0.5 + 0.5*math.Sin(rx*80.0-ly*7.0)
				shade := clampUnit(0.32 + rim*0.48 + fold*0.20)
				if ly >= 0.50 || math.Abs(rx) >= sw*0.42 {
					g := '|'
					if rx < -sw*0.45 {
						g = '/'
					} else if rx > sw*0.45 {
						g = '\\'
					}
					return true, 4, shade, g
				}
				return true, 5, clampUnit(0.28 + rim*0.45), ';'
			}
		}
		if ly >= 0.0 && ly < 0.46 {
			armX := 0.070 + (0.44-ly)*0.102
			if math.Abs(math.Abs(rx)-armX) <= 0.019 {
				g := '/'
				if rx > 0 {
					g = '\\'
				}
				return true, 4, 0.76, g
			}
		}
	}
	return false, 0, 0, ' '
}

func (v *Visualizer) renderMoon(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Moon
	cfg.Normalize()

	pal := buildMoonRGB(cfg.Palette, t)
	ramp := selectASCIIRamp(cfg.Charset)
	mt := moonTone{styles: make(map[uint32]lipgloss.Style, 128)}

	// Keep TRUE circular cell aspect (≈2:1) everywhere so characters and Earth
	// NEVER get squashed into flat pancakes on wide terminals or compact boxes.
	cellAspect := 2.0
	unitY := float64(max(1, h-1))
	groundY := 0.79
	figH := 0.40
	sepX := 0.22
	earthBottomY := groundY - 0.13
	earthR := 0.90 * cfg.EarthSize
	earthCY := earthBottomY - earthR

	drift := v.phase * 0.22 * cfg.Speed
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse

	nCells := w * h
	lumBuf := make([]float64, nCells)
	rgbBuf := make([]rgb, nCells)
	charBuf := make([]rune, nCells)
	isFig := make([]bool, nCells)

	for row := 0; row < h; row++ {
		ny := float64(row) / unitY
		for col := 0; col < w; col++ {
			idx := row*w + col
			dx := (float64(col) - float64(w-1)*0.5) / (unitY * cellAspect)
			charBuf[idx] = ' '

			// 1. Both seated silhouettes (always intact, rim-lit, crisp foreground).
			if cfg.Figures {
				if hit, kind, shade, hint := moonFigureShade(dx, ny, groundY, figH, sepX); hit {
					var colRGB rgb
					switch kind {
					case 1:
						colRGB = moonMix(pal.leftCoat, pal.leftHi, shade*0.78+beat*0.16)
					case 2:
						colRGB = moonMix(pal.leftTrim, pal.leftHi, shade*0.52)
					case 3:
						colRGB = moonMix(pal.leftHair, pal.leftCoat, clampUnit(shade*0.45-0.12))
					case 4:
						colRGB = moonMix(pal.rightCoat, pal.rightHi, shade*0.74+beat*0.14)
					case 5:
						colRGB = moonMix(pal.rightSuit, pal.rightCoat, shade*0.48)
					case 6:
						colRGB = moonMix(pal.rightHair, pal.rightHi, shade*0.68)
					default:
						colRGB = pal.rightNeck
					}
					lum := clampUnit(0.30 + shade*0.70)
					lumBuf[idx] = lum
					rgbBuf[idx] = colRGB
					isFig[idx] = true
					if cfg.Charset == "ascii" {
						charBuf[idx] = sampleRamp(ramp, clampUnit(lum+bayerOffset(row, col, 0.05)))
					} else if cfg.Charset == "shade" || cfg.Charset == "braille" {
						charBuf[idx] = sampleRamp(ramp, clampUnit(0.45+shade*0.55))
					} else {
						charBuf[idx] = hint
					}
					continue
				}
			}

			// 2. Rocky lunar floor lit strongly below Earth's central glow.
			if ny >= groundY {
				gy := (ny - groundY) / max(0.01, 1.0-groundY)
				rock := moonFBM(dx*11.0, gy*6.0+1.7)
				detail := moonNoise(dx*34.0, gy*18.0)
				glow := math.Exp(-dx * dx * 3.4)
				crest := 0.0
				if row == int(math.Ceil(groundY*unitY)) {
					crest = 0.24
				}
				lum := clampUnit((0.12 + glow*0.86 + crest + beat*0.12) * (0.42 + rock*0.58) * (0.72 + detail*0.40))
				if lum < 0.06 {
					continue
				}
				dithered := clampUnit(lum + bayerOffset(row, col, 0.06))
				lumBuf[idx] = lum
				if lum > 0.62 {
					rgbBuf[idx] = moonMix(pal.floorMid, pal.floorLit, (lum-0.62)/0.38)
				} else {
					rgbBuf[idx] = moonMix(pal.floorDark, pal.floorMid, lum/0.62)
				}
				charBuf[idx] = sampleRamp(ramp, dithered)
				continue
			}

			// 3. Curved Earth lower hemisphere with tight cyan rim & high-contrast continents.
			dy := ny - earthCY
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist > earthR*0.955 && dist <= earthR*(1.032+beat*0.025) && ny > 0.02 {
				rimT := 1.0 - math.Abs(dist-earthR)/(earthR*(0.045+beat*0.025))
				rimLum := clampUnit(rimT*(0.85+beat*0.28) + f.Mid*0.08)
				if rimLum > 0.14 {
					dithered := clampUnit(rimLum + bayerOffset(row, col, 0.05))
					lumBuf[idx] = rimLum
					rgbBuf[idx] = moonMix(pal.rimDark, pal.rimBright, rimLum)
					charBuf[idx] = sampleRamp(ramp, dithered)
					continue
				}
			}

			if dist <= earthR*0.962 {
				wx := moonFBM(dx*3.8+drift*0.55, ny*4.2-drift*0.15)
				wy := moonFBM(dx*3.8+4.3-drift*0.35, ny*4.2+2.1)
				field := moonFBM(dx*5.2+wx*1.6+drift*0.45, ny*5.6+wy*1.4)
				clouds := math.Pow(clampUnit((field-0.31)*1.82), 1.65)

				fdy := (ny - (earthBottomY - 0.18)) * 1.55
				flare := math.Exp(-(dx*dx + fdy*fdy) * (9.2 - min(2.8, beat*2.2)))

				topFade := clampUnit((ny + 0.08) * 1.38)
				edgeFade := clampUnit((earthR - dist) / (earthR * 0.14))
				lum := clampUnit((clouds*0.86 + flare*0.85 + beat*0.10) * topFade * (0.48 + edgeFade*0.52))

				if lum > 0.08 {
					dithered := clampUnit(lum + bayerOffset(row, col, 0.055))
					lumBuf[idx] = lum
					switch {
					case flare > 0.46 && lum > 0.60:
						rgbBuf[idx] = moonMix(pal.earthWarm, pal.earthHot, (lum-0.55)/0.45)
					case lum > 0.44:
						rgbBuf[idx] = moonMix(pal.earthMid, pal.earthWarm, (lum-0.44)/0.56)
					default:
						rgbBuf[idx] = moonMix(pal.earthDeep, pal.earthMid, lum/0.44)
					}
					charBuf[idx] = sampleRamp(ramp, dithered)
					continue
				}
			}

			// 4. Deep space stars twinkling softly on High/RMS.
			// Keep lumBuf at 0 so single-pixel stars never trigger Sobel edges on neighbors.
			if cfg.Stars {
				frac := moonHash(col*3+17, row*5+31)
				if frac > 0.990-f.High*0.007 {
					twinkle := math.Sin(v.phase*0.9 + frac*95.0)
					if twinkle > 0.05 {
						ch := '.'
						if twinkle > 0.68 {
							ch = '*'
						}
						rgbBuf[idx] = moonMix(pal.floorDark, pal.star, twinkle)
						charBuf[idx] = ch
					}
				}
			}
		}
	}

	// Sharpen silhouettes, Earth limb, and horizon ridge with directional edge strokes.
	if cfg.Charset == "ascii" || cfg.Charset == "code" {
		applySobelEdges(lumBuf, charBuf, w, h, 0.48)
		// Restore explicit colored glyphs inside tiny figures if edge pass overwrote them with dark noise.
		for i, ch := range charBuf {
			if ch == ' ' && isFig[i] {
				charBuf[i] = ':'
			}
		}
	}

	var out strings.Builder
	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		for col := 0; col < w; col++ {
			idx := row*w + col
			ch := charBuf[idx]
			if ch == ' ' {
				out.WriteByte(' ')
				continue
			}
			out.WriteString(mt.get(rgbBuf[idx]).Render(string(ch)))
		}
	}
	return out.String()
}
