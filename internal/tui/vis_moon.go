package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

type moonPalette struct {
	star      lipgloss.Style
	rim       lipgloss.Style
	rimBright lipgloss.Style
	earthDark lipgloss.Style
	earthMid  lipgloss.Style
	earthWarm lipgloss.Style
	earthGlow lipgloss.Style
	floorDark lipgloss.Style
	floorMid  lipgloss.Style
	floorLit  lipgloss.Style
	leftCoat  lipgloss.Style
	leftTrim  lipgloss.Style
	leftHair  lipgloss.Style
	rightCoat lipgloss.Style
	rightSuit lipgloss.Style
	rightHair lipgloss.Style
	rightNeck lipgloss.Style
}

func buildMoonPalette(name string, t Theme) moonPalette {
	mk := func(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	switch name {
	case "mono":
		return moonPalette{
			star:      mk("#71717a"),
			rim:       mk("#a1a1aa"),
			rimBright: mk("#f4f4f5"),
			earthDark: mk("#3f3f46"),
			earthMid:  mk("#71717a"),
			earthWarm: mk("#d4d4d8"),
			earthGlow: mk("#ffffff"),
			floorDark: mk("#3f3f46"),
			floorMid:  mk("#a1a1aa"),
			floorLit:  mk("#f4f4f5"),
			leftCoat:  mk("#e4e4e7"),
			leftTrim:  mk("#ffffff"),
			leftHair:  mk("#52525b"),
			rightCoat: mk("#d4d4d8"),
			rightSuit: mk("#52525b"),
			rightHair: mk("#f4f4f5"),
			rightNeck: mk("#a1a1aa"),
		}
	case "cyan":
		return moonPalette{
			star:      mk("#7dd3fc"),
			rim:       mk("#0284c7"),
			rimBright: mk("#bae6fd"),
			earthDark: mk("#0c4a6e"),
			earthMid:  mk("#0369a1"),
			earthWarm: mk("#38bdf8"),
			earthGlow: mk("#e0f2fe"),
			floorDark: mk("#1e293b"),
			floorMid:  mk("#64748b"),
			floorLit:  mk("#e0f2fe"),
			leftCoat:  mk("#bae6fd"),
			leftTrim:  mk("#f0f9ff"),
			leftHair:  mk("#334155"),
			rightCoat: mk("#e2e8f0"),
			rightSuit: mk("#334155"),
			rightHair: mk("#f0f9ff"),
			rightNeck: mk("#38bdf8"),
		}
	case "theme":
		return moonPalette{
			star:      mk(t.Muted),
			rim:       mk(t.Accent),
			rimBright: mk(t.Peak),
			earthDark: mk(t.Border),
			earthMid:  mk(t.Muted),
			earthWarm: mk(t.Mid),
			earthGlow: mk(t.Peak),
			floorDark: mk(t.Muted),
			floorMid:  mk(t.Fg),
			floorLit:  mk(t.Peak),
			leftCoat:  mk(t.High),
			leftTrim:  mk(t.Accent),
			leftHair:  mk(t.Border),
			rightCoat: mk(t.Fg),
			rightSuit: mk(t.Muted),
			rightHair: mk(t.Accent2),
			rightNeck: mk(t.Peak),
		}
	default: // "edgerunners"
		return moonPalette{
			star:      mk("#94a3b8"),
			rim:       mk("#0284c7"),
			rimBright: mk("#7dd3fc"),
			earthDark: mk("#4a3728"),
			earthMid:  mk("#8c6a3e"),
			earthWarm: mk("#eab308"),
			earthGlow: mk("#fef9c3"),
			floorDark: mk("#475569"),
			floorMid:  mk("#94a3b8"),
			floorLit:  mk("#f8fafc"),
			leftCoat:  mk("#facc15"),
			leftTrim:  mk("#bae6fd"),
			leftHair:  mk("#374151"),
			rightCoat: mk("#e2e8f0"),
			rightSuit: mk("#475569"),
			rightHair: mk("#ddd6fe"),
			rightNeck: mk("#fb7185"),
		}
	}
}

func moonRamp(charset string) []rune {
	switch charset {
	case "ascii":
		return []rune{' ', '.', ':', '-', '=', '+', '*', '#', '%', '@'}
	case "shade":
		return []rune{' ', '░', '▒', '▓', '█'}
	case "braille":
		return []rune{' ', '⠄', '⠆', '⠖', '⠶', '⠷', '⠿', '⡿', '⣿'}
	default: // "code"
		return []rune{' ', '.', ':', '/', ';', '$', '#', '@'}
	}
}

func pickRamp(ramp []rune, v float64) rune {
	c := clampUnit(v)
	idx := int(math.Round(c * float64(len(ramp)-1)))
	return ramp[idx]
}

// moonFigureHit classifies a normalized cell relative to the seated duo.
// Both figures remain permanently intact (no dissolution) with a clear glowing
// gap between them so Earth's central flare shines right through.
// Returns (hit, kind):
//
//	left:  1=coat, 2=trim, 3=hair
//	right: 4=coat, 5=suit, 6=hair, 7=neck
func moonFigureHit(dx, ny, groundY, figH, sepX float64) (bool, uint8) {
	ly := (groundY - ny) / figH // 0 at ground, 1 at top of head
	if ly < 0 || ly > 1.04 {
		return false, 0
	}

	// Left seated figure (yellow/amber jacket, wide high collar, spiky dark hair).
	lx := dx + sepX
	if math.Abs(lx) <= 0.145 {
		if ly >= 0.72 && ly <= 1.02 {
			hd := (lx*lx)/(0.044*0.044) + ((ly-0.84)*(ly-0.84))/(0.145*0.145)
			crest := lx > -0.015 && lx < 0.052 && ly > 0.87 && ly < 1.03 && math.Abs(lx-0.018) < (1.03-ly)*0.42
			if hd <= 1.0 || crest {
				return true, 3
			}
		}
		if ly >= 0.61 && ly < 0.74 && math.Abs(lx) <= 0.054 {
			return true, 1
		}
		if ly >= 0.02 && ly < 0.63 {
			// Rounded shoulders narrowing slightly at waist and resting wide at base.
			shoulderW := 0.072 + 0.014*math.Sin((ly-0.25)*math.Pi*1.4)
			if ly < 0.22 {
				shoulderW += (0.22 - ly) * 0.08
			}
			if ly > 0.50 {
				shoulderW -= (ly - 0.50) * 0.18
			}
			if math.Abs(lx) <= shoulderW {
				if ly >= 0.43 && ly <= 0.49 {
					return true, 2
				}
				return true, 1
			}
		}
		// Outstretched planted arms touching the lunar dust.
		if ly >= 0.0 && ly < 0.48 {
			armX := 0.074 + (0.46-ly)*0.115
			if math.Abs(math.Abs(lx)-armX) <= 0.021 {
				return true, 1
			}
		}
	}

	// Right seated figure (silver-lavender bob hair, pale jacket, dark suit, red neck accent).
	rx := dx - sepX
	if math.Abs(rx) <= 0.135 {
		if ly >= 0.70 && ly <= 0.99 {
			hd := (rx*rx)/(0.044*0.044) + ((ly-0.83)*(ly-0.83))/(0.145*0.145)
			if hd <= 1.0 {
				return true, 6
			}
		}
		if ly >= 0.62 && ly < 0.70 && math.Abs(rx) <= 0.018 {
			return true, 7
		}
		if ly >= 0.02 && ly < 0.62 {
			shoulderW := 0.064 + 0.012*math.Sin((ly-0.24)*math.Pi*1.4)
			if ly < 0.22 {
				shoulderW += (0.22 - ly) * 0.06
			}
			if ly > 0.50 {
				shoulderW -= (ly - 0.50) * 0.16
			}
			if math.Abs(rx) <= shoulderW {
				if ly >= 0.50 || math.Abs(rx) >= shoulderW*0.42 {
					return true, 4
				}
				return true, 5
			}
		}
		if ly >= 0.0 && ly < 0.46 {
			armX := 0.068 + (0.44-ly)*0.10
			if math.Abs(math.Abs(rx)-armX) <= 0.018 {
				return true, 4
			}
		}
	}
	return false, 0
}

func (v *Visualizer) renderMoon(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.Moon
	cfg.Normalize()

	pal := buildMoonPalette(cfg.Palette, t)
	ramp := moonRamp(cfg.Charset)

	// Clamp effective aspect slightly on ultra-wide compact bars so Earth spans wide
	// and both silhouettes stay crisp instead of shrinking to a tiny center dot.
	rawAspect := float64(w) / float64(max(1, h)*2)
	aspect := rawAspect
	sepX := 0.205
	groundY := 0.80
	figH := 0.41
	earthBottomY := groundY - 0.10
	earthR := 0.92 * cfg.EarthSize
	if h <= 12 {
		aspect = math.Min(rawAspect, 2.2)
		sepX = 0.24
		groundY = 0.77
		figH = 0.52
		earthBottomY = groundY - 0.11
		earthR = 1.05 * cfg.EarthSize
	}
	earthCY := earthBottomY - earthR

	drift := v.phase * 0.28 * cfg.Speed
	beat := (f.Bass*0.7 + f.RMS*0.3) * cfg.BeatPulse

	var out strings.Builder
	for row := 0; row < h; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		ny := float64(row) / float64(max(1, h-1))
		for col := 0; col < w; col++ {
			nx := float64(col) / float64(max(1, w-1))
			dx := (nx - 0.5) * aspect

			// 1. Both seated silhouettes (always intact, in foreground).
			if cfg.Figures {
				if hit, kind := moonFigureHit(dx, ny, groundY, figH, sepX); hit {
					ch := moonFigureGlyph(kind, cfg.Charset, row+col)
					var st lipgloss.Style
					switch kind {
					case 1:
						st = pal.leftCoat
					case 2:
						st = pal.leftTrim
					case 3:
						st = pal.leftHair
					case 4:
						st = pal.rightCoat
					case 5:
						st = pal.rightSuit
					case 6:
						st = pal.rightHair
					default:
						st = pal.rightNeck
					}
					out.WriteString(st.Render(string(ch)))
					continue
				}
			}

			// 2. Rocky lunar ground lit by Earth's central glow.
			if ny >= groundY {
				gy := (ny - groundY) / max(0.01, 1.0-groundY)
				rock := 0.5 + 0.25*math.Sin(dx*24.0+gy*9.0) + 0.25*math.Cos(dx*39.0-gy*17.0)
				glow := math.Exp(-dx * dx * 3.8)
				lum := clampUnit((0.18 + glow*0.80 + beat*0.14) * (0.55 + rock*0.55))
				ch := pickRamp(ramp, lum)
				if lum > 0.66 {
					out.WriteString(pal.floorLit.Render(string(ch)))
				} else if lum > 0.34 {
					out.WriteString(pal.floorMid.Render(string(ch)))
				} else {
					out.WriteString(pal.floorDark.Render(string(ch)))
				}
				continue
			}

			// 3. Curved Earth lower hemisphere with tight cyan atmospheric rim & golden core.
			dy := ny - earthCY
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist > earthR*0.955 && dist <= earthR*(1.032+beat*0.03) && ny > 0.03 {
				rimFalloff := 1.0 - math.Abs(dist-earthR)/(earthR*(0.045+beat*0.03))
				rimLum := clampUnit(rimFalloff*(0.85+beat*0.28) + f.Mid*0.10)
				if rimLum > 0.14 {
					ch := pickRamp(ramp, rimLum)
					if rimLum > 0.62 {
						out.WriteString(pal.rimBright.Render(string(ch)))
					} else {
						out.WriteString(pal.rim.Render(string(ch)))
					}
					continue
				}
			}

			if dist <= earthR*0.955 {
				// Rich continent/cloud bands swirling softly across Earth's bowl.
				swirl := math.Sin(dx*8.5+drift+math.Cos(ny*9.5)*0.9) * 0.45
				swirl += math.Cos(dx*17.0-drift*0.5+ny*15.0) * 0.32
				swirl += math.Sin((dx-ny)*25.0+drift*0.25) * 0.23
				clouds := clampUnit(0.46 + swirl*0.54)

				// Warm golden sunflare glowing right between the seated silhouettes.
				flareDX := dx
				flareDY := (ny - (earthBottomY - 0.19)) * 1.4
				flare := math.Exp(-(flareDX*flareDX + flareDY*flareDY) * (6.2 - min(2.4, beat*2.0)))

				topFade := clampUnit((ny + 0.22) * 1.32)
				edgeFade := clampUnit((earthR - dist) / (earthR * 0.12))
				lum := clampUnit((clouds*0.72 + flare*0.85 + beat*0.12) * topFade * (0.55 + edgeFade*0.45))
				if lum > 0.12 {
					ch := pickRamp(ramp, lum)
					switch {
					case flare > 0.48 && lum > 0.58:
						out.WriteString(pal.earthGlow.Render(string(ch)))
					case lum > 0.50:
						out.WriteString(pal.earthWarm.Render(string(ch)))
					case lum > 0.30:
						out.WriteString(pal.earthMid.Render(string(ch)))
					default:
						out.WriteString(pal.earthDark.Render(string(ch)))
					}
					continue
				}
			}

			// 4. Deep space stars (twinkling subtly with High/RMS).
			if cfg.Stars {
				hVal := math.Sin(float64(col*127+row*311)*0.17) * 43758.5453
				frac := hVal - math.Floor(hVal)
				if frac > 0.988-f.High*0.008 {
					twinkle := math.Sin(v.phase*0.9 + frac*90.0)
					if twinkle > 0.0 {
						ch := '.'
						if twinkle > 0.65 {
							ch = '*'
						}
						out.WriteString(pal.star.Render(string(ch)))
						continue
					}
				}
			}

			out.WriteByte(' ')
		}
	}
	return out.String()
}

func moonFigureGlyph(kind uint8, charset string, seed int) rune {
	switch charset {
	case "shade":
		if kind == 3 || kind == 5 {
			return '▓'
		}
		return '█'
	case "braille":
		return '⣿'
	case "ascii":
		switch kind {
		case 1, 4:
			return '#'
		case 2, 7:
			return '='
		default:
			return '@'
		}
	default: // "code"
		switch kind {
		case 1, 4:
			if seed%3 == 0 {
				return '$'
			}
			return '#'
		case 2, 7:
			return '='
		default:
			return '@'
		}
	}
}
