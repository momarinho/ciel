package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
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
			ink: rgb{28, 16, 8}, shadow: rgb{86, 48, 22}, mid: rgb{186, 114, 48},
			paper: rgb{248, 204, 126}, hi: rgb{255, 246, 214}, fan: rgb{251, 191, 36},
		}
	case "cyan":
		return rooftopPalette{
			ink: rgb{12, 22, 34}, shadow: rgb{38, 68, 96}, mid: rgb{78, 158, 204},
			paper: rgb{182, 228, 248}, hi: rgb{240, 249, 255}, fan: rgb{56, 189, 248},
		}
	case "theme":
		muted := col(t.Muted, rgb{92, 100, 115})
		fg := col(t.Fg, rgb{225, 230, 238})
		accent := col(t.Accent, rgb{56, 189, 248})
		peak := col(t.Peak, rgb{255, 255, 255})
		return rooftopPalette{
			ink: moonMix(muted, rgb{0, 0, 0}, 0.72), shadow: muted, mid: accent,
			paper: fg, hi: peak, fan: accent,
		}
	default: // "ink" — high-contrast black-and-white manga rooftop look
		return rooftopPalette{
			ink: rgb{36, 36, 40}, shadow: rgb{96, 96, 104}, mid: rgb{168, 168, 176},
			paper: rgb{230, 230, 234}, hi: rgb{255, 255, 255}, fan: rgb{240, 240, 246},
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

// rooftopFigureCode classifies each cell around the seated rooftop silhouette:
// 0 = miss, 1 = sunlit bright (shirt/face/pants/can), 2 = mid shadow fold,
// 3 = crisp black ink outline / deep cast shadow (rendered empty or stark ink).
func rooftopFigureCode(dx, ny float64) (int, float64) {
	// Shift slightly right so the figure leans cleanly on the door without covering the AC fans.
	dx -= 0.08
	if dx < -0.02 || dx > 0.90 || ny < 0.34 || ny > 0.99 {
		return 0, 0
	}

	// Head tilted calmly upward toward the sky.
	hdx := dx - 0.38
	hdy := (ny - 0.43) * 1.05
	hd := math.Hypot(hdx, hdy)
	if hd <= 0.068 {
		if hd > 0.056 {
			return 3, 0.0 // bold ink contour around head
		}
		if ny < 0.435 {
			return 1, 0.96 // sunlit hair/forehead looking up
		}
		if hdx > 0.014 {
			return 3, 0.0 // jaw & neck shadow block
		}
		return 1, 0.80
	}

	// Neck & open short-sleeve shirt torso leaning against the steel door.
	if ny >= 0.485 && ny <= 0.72 {
		cx := 0.37 + (ny-0.485)*0.05
		hw := 0.115 + (ny-0.485)*0.11
		adx := math.Abs(dx - cx)
		if adx <= hw+0.018 {
			if adx > hw || ny < 0.50 {
				return 3, 0.0 // bold ink outline separating white shirt from white door
			}
			// Dark shadow down the right side of torso & open collar stripe.
			if dx-cx > hw*0.36 {
				return 3, 0.0
			}
			if math.Abs(dx-cx) < 0.026 && ny < 0.65 {
				return 3, 0.0 // open shirt shadow / inner dark tee
			}
			if dx-cx > hw*0.18 {
				return 2, 0.52
			}
			return 1, 0.94
		}
	}

	// Left raised knee / thigh + shin reaching toward lower-left sandal.
	dLThigh := distToSeg(dx, ny, 0.27, 0.68, 0.13, 0.60)
	dLShin := distToSeg(dx, ny, 0.13, 0.60, 0.05, 0.92)
	dLFoot := distToSeg(dx, ny, 0.05, 0.92, -0.01, 0.94)
	dLeft := math.Min(dLThigh, math.Min(dLShin, dLFoot))
	if dLeft <= 0.062 {
		if dLeft > 0.044 {
			return 3, 0.0
		}
		if dLShin <= 0.044 && dx < 0.095 {
			return 2, 0.50
		}
		return 1, 0.92
	}

	// Right raised bent knee leaning sharply right + heavy ink shadow underneath.
	dRThigh := distToSeg(dx, ny, 0.43, 0.70, 0.52, 0.56)
	dRShin := distToSeg(dx, ny, 0.52, 0.56, 0.57, 0.92)
	dRight := math.Min(dRThigh, dRShin)
	if dRight <= 0.068 {
		if dRight > 0.048 {
			return 3, 0.0
		}
		if dx > 0.53 {
			return 3, 0.0 // deep manga shadow side of right leg
		}
		return 1, 0.88
	}

	// Relaxed arm draped over left knee holding a bright drink can.
	dArm := distToSeg(dx, ny, 0.29, 0.54, 0.16, 0.61)
	if dArm <= 0.036 {
		if dArm > 0.024 {
			return 3, 0.0
		}
		return 1, 0.93
	}
	if dx >= 0.115 && dx <= 0.162 && ny >= 0.625 && ny <= 0.755 {
		if dx < 0.124 || dx > 0.153 || ny < 0.635 || ny > 0.745 {
			return 3, 0.0
		}
		return 1, 0.98 // crisp sunlit can
	}

	// Stark black cast shadow sweeping rightward across the door and floor.
	if dx >= 0.53 && dx <= 0.80 && ny >= 0.60 && ny <= 0.96 && (dx-0.53) < (ny-0.58)*0.68 {
		return 3, 0.0
	}
	return 0, 0
}

func (v *Visualizer) renderRooftop(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Rooftop
	cfg.Normalize()

	pal := buildRooftopRGB(cfg.Palette, t)
	ramp := selectInkRamp(cfg.Charset)
	mt := moonTone{styles: make(map[uint32]lipgloss.Style, 64)}

	unitY := float64(max(1, h-1))
	cellAspect := 2.0
	drift := v.phase * 0.25 * cfg.Speed
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse
	fanAngle := v.phase * (1.2 + beat*2.8) * cfg.Speed

	nCells := w * h
	lumBuf := make([]float64, nCells)
	rgbBuf := make([]rgb, nCells)
	charBuf := make([]rune, nCells)
	protect := make([]bool, nCells)

	setCell := func(idx int, lum float64, c rgb, ch rune, lock bool) {
		lumBuf[idx] = lum
		rgbBuf[idx] = c
		charBuf[idx] = ch
		protect[idx] = lock
	}

	// Smooth glyph for bright flat architectural walls (keeps manga ink look crisp).
	wallChar := sampleRamp(ramp, 0.82)
	if cfg.Charset == "shade" {
		wallChar = '▓'
	} else if cfg.Charset == "braille" {
		wallChar = '⠿'
	} else if cfg.Charset == "ascii" {
		wallChar = '%'
	}
	midWallChar := sampleRamp(ramp, 0.52)
	if cfg.Charset == "ascii" {
		midWallChar = ':'
	}

	for row := 0; row < h; row++ {
		ny := float64(row) / unitY
		for col := 0; col < w; col++ {
			idx := row*w + col
			dx := (float64(col) - float64(w-1)*0.5) / (unitY * cellAspect)
			charBuf[idx] = ' '

			// 1. Seated manga figure leaning against the rooftop door.
			if cfg.Figure {
				code, flum := rooftopFigureCode(dx, ny)
				if code == 3 {
					// Stark black ink contour / cast shadow: leave empty so foreground pops!
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				} else if code == 1 {
					c := pal.hi
					if flum < 0.85 {
						c = pal.paper
					}
					ch := sampleRamp(ramp, flum)
					if cfg.Charset == "ascii" && flum >= 0.90 {
						ch = '@'
					}
					setCell(idx, flum, c, ch, true)
					continue
				} else if code == 2 {
					setCell(idx, flum, pal.shadow, sampleRamp(ramp, 0.42), true)
					continue
				}
			}

			floorLine := 0.88 - math.Max(0, -dx)*0.03

			// 2. Right building wall, steel door frame & stark overhanging awning.
			if dx >= 0.14 && ny <= floorLine {
				// Angled black overhanging roof slab casting deep shadow above door.
				awnBot := 0.25 + (dx-0.14)*0.14
				awnTop := 0.02 + (dx-0.14)*0.08
				if dx >= 0.16 && dx <= 0.78 && ny >= awnTop && ny <= awnBot {
					// Bright sunlit concrete rim on top/left edges of awning slab.
					if math.Abs(ny-awnTop) < 0.028 || math.Abs(dx-0.16) < 0.018 {
						setCell(idx, 0.92, pal.hi, wallChar, true)
						continue
					}
					// Deep black shadow underneath awning (clean negative space).
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				}
				// Narrow side perspective wall separating AC unit from door face.
				if dx < 0.24 {
					if math.Abs(dx-0.14) < 0.012 {
						setCell(idx, 0.0, pal.ink, ' ', true)
						continue
					}
					setCell(idx, 0.50, pal.mid, midWallChar, false)
					continue
				}
				// Recessed steel door panel.
				if dx >= 0.29 && dx <= 0.63 && ny >= 0.24 && ny <= floorLine {
					// Small dark door window near top.
					if dx >= 0.35 && dx <= 0.56 && ny >= 0.29 && ny <= 0.45 {
						if math.Abs(dx-0.35) < 0.014 || math.Abs(dx-0.56) < 0.014 ||
							math.Abs(ny-0.29) < 0.022 || math.Abs(ny-0.45) < 0.022 {
							setCell(idx, 0.85, pal.hi, wallChar, true)
							continue
						}
						setCell(idx, 0.0, pal.ink, ' ', true)
						continue
					}
					// Simple lever handle on left side of door.
					if dx >= 0.31 && dx <= 0.36 && math.Abs(ny-0.555) < 0.022 {
						setCell(idx, 0.0, pal.ink, 'o', true)
						continue
					}
					// Bold dark ink door frame lines.
					if math.Abs(dx-0.29) < 0.013 || math.Abs(dx-0.63) < 0.013 || math.Abs(ny-0.24) < 0.024 {
						setCell(idx, 0.0, pal.ink, ' ', true)
						continue
					}
					setCell(idx, 0.80, pal.paper, wallChar, false)
					continue
				}
				setCell(idx, 0.82, pal.paper, wallChar, false)
				continue
			}

			// 3. Double AC compressor unit in center with two crisp spinning fans.
			if dx >= -0.16 && dx <= 0.10 && ny >= 0.41 && ny <= floorLine {
				if math.Abs(dx+0.16) < 0.013 || math.Abs(dx-0.10) < 0.013 || math.Abs(ny-0.41) < 0.026 {
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				}
				fanCenters := [2]float64{0.55, 0.77}
				inFan := false
				for fi, fcy := range fanCenters {
					fdx := dx - (-0.03)
					fdy := (ny - fcy) * 0.96
					r := math.Hypot(fdx, fdy)
					if r <= 0.088 {
						inFan = true
						ang := math.Atan2(fdy, fdx) + fanAngle*float64(1+fi%2)
						blade := math.Abs(math.Sin(ang * 1.5)) // 3 crisp spinning blades
						outerRing := math.Abs(r-0.084) < 0.012
						innerRing := math.Abs(r-0.048) < 0.008
						if outerRing {
							setCell(idx, 0.78, pal.hi, '#', true)
						} else if r < 0.018 {
							setCell(idx, 0.90, pal.hi, '@', true)
						} else if blade > 0.70 {
							setCell(idx, 0.82, pal.fan, '*', true)
						} else if innerRing {
							setCell(idx, 0.45, pal.shadow, '+', true)
						} else {
							// Dark recess inside fan housing so blades read sharply.
							setCell(idx, 0.0, pal.ink, ' ', true)
						}
						break
					}
				}
				if !inFan {
					setCell(idx, 0.76, pal.paper, wallChar, true)
				}
				continue
			}
			// Keep a crisp ink gap between clouds and the top of the AC unit.
			if dx >= -0.17 && dx <= 0.11 && ny >= 0.385 && ny < 0.41 {
				continue
			}

			// 4. Rooftop concrete floor with subtle cast shadow & perspective gradient.
			if ny >= floorLine {
				// Ink shadow strip along base of AC unit and left wall.
				if ny < floorLine+0.026 && dx >= -0.88 && dx <= 0.14 {
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				}
				grad := clampUnit(0.84 - (ny-floorLine)*1.6 + bayerOffset(row, col, 0.03))
				c := moonMix(pal.mid, pal.paper, grad)
				setCell(idx, grad, c, sampleRamp(ramp, grad), false)
				continue
			}

			// 5. Left building block + curved fisheye railing.
			if dx <= -0.58 && ny >= 0.40 && ny <= floorLine {
				// Dark framed window on left building.
				if dx >= -0.78 && dx <= -0.64 && ny >= 0.48 && ny <= 0.62 {
					if math.Abs(dx+0.78) < 0.014 || math.Abs(dx+0.64) < 0.014 ||
						math.Abs(ny-0.48) < 0.024 || math.Abs(ny-0.62) < 0.024 {
						setCell(idx, 0.90, pal.hi, wallChar, true)
						continue
					}
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				}
				if math.Abs(dx+0.58) < 0.012 || math.Abs(ny-0.40) < 0.024 {
					setCell(idx, 0.0, pal.ink, ' ', true)
					continue
				}
				setCell(idx, 0.80, pal.paper, wallChar, false)
				continue
			}
			// Perspective curved railing sloping toward center AC unit.
			railT := clampUnit((dx + 0.58) / 0.42)
			railTop := 0.54 + railT*0.14 + railT*(1.0-railT)*0.08
			if dx > -0.58 && dx < -0.16 && ny >= railTop && ny <= floorLine {
				isTopRail := math.Abs(ny-railTop) < 0.028
				isMidRail := math.Abs(ny-(railTop+0.12)) < 0.020
				isPost := math.Mod(math.Abs((dx+0.58)*16.0), 1.0) < 0.22
				if isTopRail || isMidRail {
					setCell(idx, 0.86, pal.hi, '=', true)
					continue
				}
				if isPost {
					setCell(idx, 0.78, pal.paper, '|', true)
					continue
				}
				// Open sky/space between railing bars!
				continue
			}

			// 6. High-contrast billowing white manga clouds on pitch-black sky!
			if cfg.Clouds && ny < 0.62 {
				wx := moonFBM(dx*2.4+drift*0.35, ny*3.2)
				cloud := moonFBM(dx*2.9+wx*1.3-drift*0.20, ny*3.4-0.55)
				thresh := 0.50 - beat*0.09
				if cloud > thresh && dx < 0.16 {
					tCloud := clampUnit((cloud - thresh) * 3.0)
					lum := clampUnit(0.58 + tCloud*0.42 + beat*0.10)
					c := moonMix(pal.mid, pal.hi, clampUnit(tCloud*1.25))
					d := clampUnit(lum + bayerOffset(row, col, 0.02))
					setCell(idx, lum, c, sampleRamp(ramp, d), false)
					continue
				}
			}
		}
	}

	// Crisp directional strokes on unprotected contour transitions.
	if cfg.Charset == "ascii" || cfg.Charset == "code" {
		edgeChars := make([]rune, nCells)
		copy(edgeChars, charBuf)
		applySobelEdges(lumBuf, edgeChars, w, h, 0.52)
		for i := 0; i < nCells; i++ {
			if !protect[i] {
				charBuf[i] = edgeChars[i]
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
