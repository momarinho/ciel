package tui

import (
	"fmt"
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

func moonMix(a, b rgb, t float64) rgb {
	return lerpRGB(a, b, clampUnit(t))
}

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
	star       rgb
	rimDark    rgb
	rimBright  rgb
	earthDeep  rgb
	earthMid   rgb
	earthCloud rgb
	earthWarm  rgb
	earthHot   rgb
	floorDark  rgb
	floorMid   rgb
	floorLit   rgb
	leftCoat   rgb
	leftHi     rgb
	leftTrim   rgb
	leftHair   rgb
	rightCoat  rgb
	rightHi    rgb
	rightSuit  rgb
	rightHair  rgb
	rightNeck  rgb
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
			star: rgb{165, 170, 180}, rimDark: rgb{90, 90, 95}, rimBright: rgb{238, 238, 242},
			earthDeep: rgb{24, 24, 28}, earthMid: rgb{88, 88, 96}, earthCloud: rgb{222, 224, 230}, earthWarm: rgb{200, 200, 206}, earthHot: rgb{255, 255, 255},
			floorDark: rgb{38, 38, 42}, floorMid: rgb{132, 132, 138}, floorLit: rgb{242, 242, 246},
			leftCoat: rgb{215, 215, 220}, leftHi: rgb{255, 255, 255}, leftTrim: rgb{162, 162, 168}, leftHair: rgb{70, 70, 76},
			rightCoat: rgb{200, 200, 206}, rightHi: rgb{248, 248, 250}, rightSuit: rgb{66, 66, 72}, rightHair: rgb{235, 235, 240}, rightNeck: rgb{150, 150, 155},
		}
	case "cyan":
		return moonThemeRGB{
			star: rgb{148, 210, 255}, rimDark: rgb{3, 105, 161}, rimBright: rgb{186, 230, 253},
			earthDeep: rgb{7, 25, 48}, earthMid: rgb{14, 82, 128}, earthCloud: rgb{210, 238, 255}, earthWarm: rgb{56, 189, 248}, earthHot: rgb{232, 246, 255},
			floorDark: rgb{24, 38, 56}, floorMid: rgb{104, 132, 160}, floorLit: rgb{224, 242, 254},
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
			earthDeep: moonMix(muted, rgb{0, 0, 0}, 0.65), earthMid: mid, earthCloud: fg, earthWarm: high, earthHot: peak,
			floorDark: moonMix(muted, rgb{0, 0, 0}, 0.45), floorMid: fg, floorLit: peak,
			leftCoat: high, leftHi: peak, leftTrim: accent, leftHair: muted,
			rightCoat: fg, rightHi: peak, rightSuit: muted, rightHair: accent2, rightNeck: peak,
		}
	default: // "edgerunners"
		return moonThemeRGB{
			star: rgb{190, 206, 226}, rimDark: rgb{6, 102, 178}, rimBright: rgb{132, 224, 255},
			earthDeep: rgb{10, 28, 62}, earthMid: rgb{28, 98, 168}, earthCloud: rgb{218, 236, 252}, earthWarm: rgb{242, 184, 34}, earthHot: rgb{255, 250, 214},
			floorDark: rgb{54, 58, 70}, floorMid: rgb{154, 160, 172}, floorLit: rgb{248, 246, 238},
			leftCoat: rgb{238, 198, 22}, leftHi: rgb{254, 244, 166}, leftTrim: rgb{172, 232, 255}, leftHair: rgb{46, 52, 68},
			rightCoat: rgb{218, 226, 240}, rightHi: rgb{252, 252, 255}, rightSuit: rgb{62, 70, 94}, rightHair: rgb{224, 212, 250}, rightNeck: rgb{244, 63, 94},
		}
	}
}

// moonFigureShade returns (hit, kind, shade[0..1], glyphHint) for the closer, more detailed seated duo.
func moonFigureShade(dx, ny, groundY, figH, sepX float64) (bool, uint8, float64, rune) {
	ly := (groundY - ny) / figH
	if ly < 0 || ly > 1.06 {
		return false, 0, 0, ' '
	}

	// Left seated figure (yellow/amber jacket, wide high collar, spiky dark hair).
	lx := dx + sepX
	if math.Abs(lx) <= 0.165 {
		if ly >= 0.72 && ly <= 1.05 {
			hd := (lx*lx)/(0.048*0.048) + ((ly-0.84)*(ly-0.84))/(0.152*0.152)
			crest := lx > -0.022 && lx < 0.062 && ly > 0.87 && ly < 1.06 && math.Abs(lx-0.020) < (1.06-ly)*0.48
			if hd <= 1.0 || crest {
				shade := clampUnit(0.36 + (lx+0.048)*4.5 + (ly-0.78)*1.8)
				return true, 3, shade, '@'
			}
		}
		if ly >= 0.60 && ly < 0.75 && math.Abs(lx) <= 0.060 {
			shade := clampUnit(0.55 + lx*6.5)
			return true, 1, shade, '|'
		}
		if ly >= 0.01 && ly < 0.64 {
			sw := 0.082 + 0.016*math.Sin((ly-0.25)*math.Pi*1.4)
			if ly < 0.22 {
				sw += (0.22 - ly) * 0.10
			}
			if ly > 0.50 {
				sw -= (ly - 0.50) * 0.18
			}
			if math.Abs(lx) <= sw {
				fold := 0.5 + 0.5*math.Sin(lx*75.0+ly*8.0)
				rim := clampUnit((lx/max(0.01, sw))*0.55 + 0.45)
				shade := clampUnit(0.34 + rim*0.50 + fold*0.16)
				if ly >= 0.43 && ly <= 0.495 {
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
		if ly >= 0.0 && ly < 0.50 {
			armX := 0.084 + (0.48-ly)*0.122
			if math.Abs(math.Abs(lx)-armX) <= 0.024 {
				g := '/'
				if lx > 0 {
					g = '\\'
				}
				return true, 1, 0.74, g
			}
		}
	}

	// Right seated figure (lavender-silver bob hair, white open jacket, dark suit, red neck accent).
	rx := dx - sepX
	if math.Abs(rx) <= 0.155 {
		if ly >= 0.69 && ly <= 1.02 {
			hd := (rx*rx)/(0.049*0.049) + ((ly-0.83)*(ly-0.83))/(0.152*0.152)
			if hd <= 1.0 {
				shade := clampUnit(0.44 + (0.048-rx)*6.0 + (ly-0.78)*1.5)
				return true, 6, shade, ':'
			}
		}
		if ly >= 0.61 && ly < 0.70 && math.Abs(rx) <= 0.020 {
			return true, 7, 0.96, ':'
		}
		if ly >= 0.01 && ly < 0.63 {
			sw := 0.074 + 0.014*math.Sin((ly-0.24)*math.Pi*1.4)
			if ly < 0.22 {
				sw += (0.22 - ly) * 0.08
			}
			if ly > 0.50 {
				sw -= (ly - 0.50) * 0.16
			}
			if math.Abs(rx) <= sw {
				rim := clampUnit((-rx/max(0.01, sw))*0.55 + 0.45)
				fold := 0.5 + 0.5*math.Sin(rx*80.0-ly*7.0)
				shade := clampUnit(0.34 + rim*0.48 + fold*0.18)
				if ly >= 0.50 || math.Abs(rx) >= sw*0.42 {
					g := '|'
					if rx < -sw*0.45 {
						g = '/'
					} else if rx > sw*0.45 {
						g = '\\'
					}
					return true, 4, shade, g
				}
				return true, 5, clampUnit(0.30 + rim*0.45), ';'
			}
		}
		if ly >= 0.0 && ly < 0.48 {
			armX := 0.078 + (0.46-ly)*0.106
			if math.Abs(math.Abs(rx)-armX) <= 0.022 {
				g := '/'
				if rx > 0 {
					g = '\\'
				}
				return true, 4, 0.78, g
			}
		}
	}
	return false, 0, 0, ' '
}

func (v *Visualizer) renderMoon(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Moon
	cfg.Normalize()
	effCharset := resolveSceneCharset(cfg.Charset, h)

	pal := buildMoonRGB(cfg.Palette, t)
	pw, ph, pxAspect := rooftopCanvasDims(effCharset, w, h)
	cv := newPixelCanvas(pw, ph)

	var starMask []bool
	var glyphOverride []rune
	if effCharset == "kitty" || effCharset == "ascii" || effCharset == "code" || effCharset == "shade" {
		starMask = make([]bool, pw*ph)
	}
	if effCharset == "ascii" || effCharset == "code" || effCharset == "shade" {
		glyphOverride = make([]rune, pw*ph)
	}

	// Responsive camera framing: slightly closer Earth & silhouettes in wide compact strips.
	aspect := (float64(pw) * pxAspect) / max(1.0, float64(ph))
	compactT := clampUnit((aspect - 2.1) / 1.3)
	unitY := float64(max(1, ph-1))
	groundY := 0.80 + compactT*0.05
	figH := 0.50 + compactT*0.14
	sepX := 0.24 + compactT*0.04
	earthBottomY := groundY - (0.14 + compactT*0.03)
	earthR := (1.02 + compactT*0.26) * cfg.EarthSize
	earthCY := earthBottomY - earthR

	drift := v.phase * 0.22 * cfg.Speed
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse

	for py := 0; py < ph; py++ {
		ny := float64(py) / unitY
		for px := 0; px < pw; px++ {
			idx := py*pw + px
			dx := ((float64(px) - float64(pw-1)*0.5) * pxAspect) / unitY

			// 1. Both seated silhouettes (larger, rim-lit, crisp foreground).
			if cfg.Figures {
				if hit, kind, shade, hint := moonFigureShade(dx, ny, groundY, figH, sepX); hit {
					var colRGB rgb
					switch kind {
					case 1:
						colRGB = moonMix(pal.leftCoat, pal.leftHi, shade*0.78+beat*0.16)
					case 2:
						colRGB = moonMix(pal.leftTrim, pal.leftHi, shade*0.54)
					case 3:
						colRGB = moonMix(pal.leftHair, pal.leftCoat, clampUnit(shade*0.48-0.10))
					case 4:
						colRGB = moonMix(pal.rightCoat, pal.rightHi, shade*0.76+beat*0.14)
					case 5:
						colRGB = moonMix(pal.rightSuit, pal.rightCoat, shade*0.50)
					case 6:
						colRGB = moonMix(pal.rightHair, pal.rightHi, shade*0.70)
					default:
						colRGB = pal.rightNeck
					}
					lum := clampUnit(0.32 + shade*0.68)
					cv.set(px, py, colRGB, lum, true)
					if glyphOverride != nil && effCharset == "code" {
						glyphOverride[idx] = hint
					}
					continue
				}
			}

			// 2. Detailed rocky lunar floor illuminated strongly beneath Earth's flare.
			crestY := groundY + (moonNoise(dx*7.5, 2.3)-0.5)*0.022
			if ny >= crestY {
				gy := (ny - crestY) / max(0.01, 1.0-crestY)
				rock := moonFBM(dx*12.0, gy*6.5+1.7)
				detail := moonNoise(dx*38.0, gy*22.0)
				glow := math.Exp(-dx * dx * 3.0)
				crest := 0.0
				if ny < crestY+1.5/unitY {
					crest = 0.26
				}
				lum := clampUnit((0.14 + glow*0.86 + crest + beat*0.12) * (0.42 + rock*0.58) * (0.72 + detail*0.38))
				if lum < 0.06 {
					continue
				}
				var colRGB rgb
				if lum > 0.62 {
					colRGB = moonMix(pal.floorMid, pal.floorLit, (lum-0.62)/0.38)
				} else {
					colRGB = moonMix(pal.floorDark, pal.floorMid, lum/0.62)
				}
				cv.set(px, py, colRGB, lum, true)
				continue
			}

			// 3. Curved Earth lower hemisphere with crisp cyan atmospheric rim & rich swirling clouds.
			dy := ny - earthCY
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist > earthR*0.955 && dist <= earthR*(1.032+beat*0.025) && ny > 0.01 {
				rimT := 1.0 - math.Abs(dist-earthR)/(earthR*(0.045+beat*0.025))
				rimLum := clampUnit(rimT*(0.88+beat*0.26) + f.Mid*0.08)
				if rimLum > 0.14 {
					cv.set(px, py, moonMix(pal.rimDark, pal.rimBright, rimLum), rimLum, true)
					continue
				}
			}

			if dist <= earthR*0.962 {
				wx := moonFBM(dx*4.0+drift*0.55, ny*4.4-drift*0.15)
				wy := moonFBM(dx*4.0+4.3-drift*0.35, ny*4.4+2.1)
				field := moonFBM(dx*5.6+wx*1.65+drift*0.45, ny*6.0+wy*1.45)
				clouds := math.Pow(clampUnit((field-0.34)*1.95), 1.35)

				fdy := (ny - (earthBottomY - 0.14)) * 1.65
				flare := math.Exp(-(dx*dx + fdy*fdy) * (9.5 - min(2.4, beat*1.8)))

				// Solid 3D spherical shading: deep blue oceans on top, brighter toward lower horizon.
				topFade := clampUnit(0.28 + ny*1.05)
				edgeFade := clampUnit((earthR - dist) / (earthR * 0.16))
				sphereLit := topFade * (0.58 + edgeFade*0.42)

				// Ocean base -> white swirling clouds -> golden solar flare along lower arc.
				colRGB := moonMix(pal.earthDeep, pal.earthMid, sphereLit)
				cloudAmt := clampUnit(clouds * (0.35 + sphereLit*0.75))
				colRGB = moonMix(colRGB, pal.earthCloud, cloudAmt*0.86)
				if flare > 0.12 {
					warmT := clampUnit((flare - 0.12) * 1.15)
					flareCol := moonMix(pal.earthWarm, pal.earthHot, clampUnit((flare-0.48)*1.9))
					colRGB = moonMix(colRGB, flareCol, warmT*0.92)
				}
				// Minimum luminance >= 0.24 keeps Earth solid (never hollow) while always occluding stars.
				lum := clampUnit(0.24 + sphereLit*0.26 + cloudAmt*0.46 + flare*0.48 + beat*0.08)
				cv.set(px, py, colRGB, lum, true)
				continue
			}

			// 4. Deep space stars twinkling softly on High/RMS.
			if cfg.Stars {
				frac := moonHash(px*3+17, py*5+31)
				starGate := 0.990
				if effCharset == "kitty" {
					starGate = 0.996
				} else if effCharset == "hd" {
					starGate = 0.993
				} else if effCharset == "braille" {
					starGate = 0.996
				}
				if frac > starGate-f.High*0.005 {
					twinkle := math.Sin(v.phase*0.9 + frac*95.0)
					if twinkle > 0.08 {
						cv.set(px, py, moonMix(pal.floorDark, pal.star, twinkle), twinkle*0.92, true)
						if starMask != nil {
							starMask[idx] = true
						}
						if glyphOverride != nil {
							if twinkle > 0.68 {
								glyphOverride[idx] = '*'
							} else {
								glyphOverride[idx] = '.'
							}
						}
					}
				}
			}
		}
	}

	switch effCharset {
	case "kitty":
		img := renderCanvasToMicroASCIIImage(cv, asciiRampInk, true, 0.45, 0.04, rgb{8, 10, 16}, starMask)
		key := fmt.Sprintf("moon|%dx%d|%s", w, h, cfg.Palette)
		return renderKittyCached(v, img, w, h, key)
	case "hd":
		return cv.renderHalfBlock()
	case "braille":
		return cv.renderBraille(0.16)
	default:
		ramp := selectASCIIRamp(effCharset)
		useSobel := effCharset == "ascii" || effCharset == "code"
		return cv.renderASCII(ramp, useSobel, 0.48, 0.055, starMask, glyphOverride)
	}
}
