package tui

import (
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

// --- 5. Driver's High (Customizable Night Highway Perspective Grid + Horizon EQ) ---
func driversHighSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := clampUnit((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func sampleSmoothBar(bars []float64, t float64) float64 {
	n := len(bars)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return clampUnit(bars[0])
	}
	pos := clampUnit(t) * float64(n-1)
	i0 := int(math.Floor(pos))
	i1 := min(n-1, i0+1)
	frac := pos - float64(i0)
	center := bars[i0]*(1.0-frac) + bars[i1]*frac
	left := bars[max(0, i0-1)]
	right := bars[min(n-1, i1+1)]
	return clampUnit(0.25*left + 0.5*center + 0.25*right)
}

func (v *Visualizer) renderDriversHigh(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.DriversHigh
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph
	horizonY := max(4, min(ph-4, int(math.Round(float64(ph)*cfg.Horizon))))
	if ph <= 8 {
		horizonY = ph / 2
	}
	cx := float64(pw) / 2.0
	groundH := max(1, ph-1-horizonY)

	// 1. Twinkling starfield above the horizon.
	if cfg.Stars {
		skyH := max(1, horizonY-2)
		for i, s := range v.stars {
			if i%2 == 1 {
				continue
			}
			sy := int(math.Abs(s.y) * float64(skyH))
			sx := int((s.x*0.5 + 0.5) * float64(pw-1))
			twinkle := math.Sin(v.phase*0.8 + float64(i)*1.7)
			if twinkle > 0.38-f.High*0.50-f.RMS*0.22 {
				layer := uint8(0)
				if twinkle > 0.72-f.High*0.25 {
					layer = 1
				}
				if twinkle > 0.90-f.High*0.30 && f.High > 0.2 {
					layer = 2
				}
				c.set(sx, sy, layer)
			}
		}
	}

	// 2. True circular retro sun behind the horizon (1:1 in 2x4 braille subpixels).
	maxR := math.Min(float64(horizonY)*0.82, float64(pw)*0.19)
	beatBoost := clampUnit((f.Bass*0.42 + f.RMS*0.18) * cfg.BeatPulse)
	sunR := maxR * (0.78 + 0.22*beatBoost)
	minR := math.Min(4.0, float64(horizonY)*0.6)
	if sunR < minR {
		sunR = minR
	}
	if horizonY > 4 && sunR > float64(horizonY)-1.5 {
		sunR = float64(horizonY) - 1.5
	}
	if cfg.SunStyle != "off" {
		sunCY := float64(horizonY) - sunR*0.14
		sunTop := sunCY - sunR
		sunSpan := math.Max(1.0, float64(horizonY)-sunTop)
		xMin := max(0, int(math.Floor(cx-sunR-1)))
		xMax := min(pw-1, int(math.Ceil(cx+sunR+1)))
		yMin := max(0, int(math.Floor(sunTop)))
		ringThick := math.Max(2.0, math.Min(4.5, sunR*0.14))

		for x := xMin; x <= xMax; x++ {
			dx := float64(x) - cx
			for y := yMin; y < horizonY; y++ {
				dy := float64(y) - sunCY
				dist := math.Hypot(dx, dy)
				if dist > sunR {
					continue
				}
				vNorm := clampUnit((float64(y) - sunTop) / sunSpan)
				switch cfg.SunStyle {
				case "solid":
					c.clear(x, y)
					layer := uint8(3)
					if dist > sunR*0.80 {
						layer = 2
					}
					c.setForce(x, y, layer)
				case "ring":
					if dist < sunR-ringThick {
						c.clear(x, y)
						if vNorm > 0.72 && dist >= sunR-ringThick*1.6 && y%2 == 0 {
							c.setForce(x, y, 1)
						}
						continue
					}
					layer := uint8(2)
					if dist >= sunR-ringThick*0.55 {
						layer = 3
					}
					c.setForce(x, y, layer)
				default: // "striped"
					c.clear(x, y)
					if vNorm < 0.42 {
						c.setForce(x, y, 3)
						continue
					}
					slicePos := (vNorm - 0.42) / 0.58
					bands := math.Max(4.0, math.Min(7.0, sunR*0.24))
					phase := math.Mod(slicePos*bands-v.phase*0.16*cfg.Speed, 1.0)
					if phase < 0 {
						phase += 1.0
					}
					gapFrac := 0.14 + 0.46*slicePos*slicePos
					if phase >= gapFrac {
						layer := uint8(3)
						if vNorm >= 0.68 {
							layer = 2
						}
						c.setForce(x, y, layer)
					}
				}
			}
		}
	}

	// 3. Occluding horizon skyline (smooth synthwave mountains or discrete EQ towers).
	switch cfg.Skyline {
	case "eq":
		if len(f.Bars) > 0 {
			maxPeakH := float64(horizonY) * 0.88
			barPitch := max(3, pw/max(14, min(40, w/2)))
			barW := barPitch - 1
			for startX := 0; startX < pw; startX += barPitch {
				endX := min(pw-1, startX+barW-1)
				midX := float64(startX+endX) * 0.5
				distFromCenter := math.Abs(midX-cx) / math.Max(1.0, cx)
				amp := sampleSmoothBar(f.Bars, distFromCenter) * (0.65 + 0.35*cfg.BeatPulse)
				barH := int(math.Round(clampUnit(amp) * maxPeakH))
				if barH < 1 {
					continue
				}
				topY := max(0, horizonY-barH)
				for x := startX; x <= endX; x++ {
					for y := topY; y < horizonY; y++ {
						c.clear(x, y)
					}
				}
				for x := startX; x <= endX; x++ {
					for y := topY; y < horizonY; y++ {
						frac := float64(horizonY-y) / math.Max(1.0, maxPeakH)
						layer := uint8(1)
						if y == topY || frac >= 0.66 {
							layer = 3
						} else if frac >= 0.33 {
							layer = 2
						}
						c.setForce(x, y, layer)
					}
				}
			}
		}
	case "mountains":
		ridgeY := make([]int, pw)
		barVals := make([]float64, pw)
		maxPeak := math.Max(0, float64(horizonY)-2)
		for x := 0; x < pw; x++ {
			nx := math.Abs(float64(x)-cx) / math.Max(1.0, cx)
			valley := driversHighSmoothstep(0.14, 0.42, nx)
			u := float64(x) / float64(max(1, pw))
			p1 := math.Pow(1.0-math.Abs(math.Sin(u*math.Pi*4.1+0.55)), 1.65)
			p2 := math.Pow(1.0-math.Abs(math.Sin(u*math.Pi*8.3-0.85)), 1.8) * 0.45
			p3 := (0.5 + 0.5*math.Sin(u*math.Pi*2.4+1.2)) * 0.22
			baseRidge := clampUnit(p1*0.64+p2*0.28+p3*0.18) * (0.06 + 0.94*valley)

			barVal := clampUnit(f.Bass)
			if len(f.Bars) > 0 {
				barVal = clampUnit(sampleSmoothBar(f.Bars, nx)*0.50 + f.Bass*0.30 + f.Mid*0.20)
			}
			barVals[x] = barVal
			peakH := baseRidge * float64(horizonY) * (0.54 + barVal*0.38*cfg.BeatPulse)
			if peakH > maxPeak {
				peakH = maxPeak
			}
			if peakH < 0 {
				peakH = 0
			}
			ridgeY[x] = horizonY - int(math.Round(peakH))
		}

		// Occlude stars and lower sun flanks behind the mountain body.
		for x := 0; x < pw; x++ {
			for y := ridgeY[x]; y < horizonY; y++ {
				c.clear(x, y)
			}
		}

		// Subtle angled wireframe facets from major peaks down to the horizon.
		lastPeakX := -14
		for x := 4; x < pw-4; x++ {
			if ridgeY[x] >= horizonY-8 || x-lastPeakX < 14 {
				continue
			}
			isLocalMin := true
			for k := -4; k <= 4; k++ {
				if k != 0 && ridgeY[x+k] < ridgeY[x] {
					isLocalMin = false
					break
				}
			}
			if !isLocalMin {
				continue
			}
			lastPeakX = x
			pkY := ridgeY[x]
			span := max(6, (horizonY-pkY)/2)
			for _, dir := range []int{-1, 1} {
				steps := horizonY - pkY
				if steps <= 0 {
					continue
				}
				slope := float64(span) / float64(steps)
				for dy := 1; dy < steps; dy++ {
					fx := x + dir*int(math.Round(float64(dy)*slope*0.75))
					fy := pkY + dy
					if fx >= 0 && fx < pw && fy >= ridgeY[fx] && fy < horizonY {
						c.set(fx, fy, 0)
					}
				}
			}
		}

		// Crisp ridge crest outline.
		crestHigh := int(float64(horizonY) * 0.68)
		for x := 0; x < pw; x++ {
			ridgeLayer := uint8(2)
			if horizonY-ridgeY[x] > crestHigh && barVals[x] > 0.45 {
				ridgeLayer = 3
			}
			if x > 0 {
				c.lineForce(x-1, ridgeY[x-1], x, ridgeY[x], ridgeLayer)
			} else {
				c.setForce(x, ridgeY[x], ridgeLayer)
			}
			if ridgeY[x]+1 < horizonY {
				c.set(x, ridgeY[x]+1, 1)
			}
		}
	}

	// 4. Full-width synthwave perspective grid + distinct central highway.
	roadBottomHalfW := math.Min(float64(pw)*0.35, float64(pw)*(0.11+float64(cfg.RoadLanes)*0.025))
	roadTopHalfW := math.Max(2.0, float64(pw)*0.012)
	roadHalfAt := func(y int) float64 {
		t := clampUnit(float64(y-horizonY) / float64(groundH))
		return roadTopHalfW + (roadBottomHalfW-roadTopHalfW)*math.Pow(t, 1.04)
	}

	// 4a. Side perspective floor rays (outside the highway, starting below the vanishing point).
	// Use generous spacing so rays stay crisp and separated in both fullscreen and compact heights.
	raySpacing := math.Max(float64(pw)*0.16, float64(pw)/float64(max(4, min(7, cfg.GridDensity))))
	maxRays := 8
	if groundH < 48 {
		raySpacing = math.Max(raySpacing, float64(pw)*0.24)
		maxRays = 3
	}
	yStart := horizonY + max(2, groundH/20)
	for k := 1; k <= maxRays; k++ {
		bottomOff := roadBottomHalfW + float64(k)*raySpacing
		if roadTopHalfW+(bottomOff-roadTopHalfW)*0.22 > cx+2 {
			break
		}
		for _, sign := range []float64{-1.0, 1.0} {
			prevValid := false
			prevX, prevY := 0, 0
			for y := yStart; y < ph; y++ {
				t := float64(y-horizonY) / float64(groundH)
				x := int(math.Round(cx + sign*(roadTopHalfW+(bottomOff-roadTopHalfW)*t)))
				half := roadHalfAt(y)
				outside := (sign < 0 && float64(x) < cx-half-1) || (sign > 0 && float64(x) > cx+half+1)
				if !outside || x < 0 || x >= pw {
					prevValid = false
					continue
				}
				layer := uint8(0)
				if t >= 0.42 {
					layer = 1
				}
				if prevValid {
					c.line(prevX, prevY, x, y, layer)
				} else {
					c.set(x, y, layer)
				}
				prevX, prevY = x, y
				prevValid = true
			}
		}
	}

	// Scrolling horizontal depth lines outside the highway.
	density := cfg.GridDensity
	scroll := math.Mod(v.phase*0.50*cfg.Speed, 1.0)
	if scroll < 0 {
		scroll += 1.0
	}
	lastY := horizonY + 1
	for i := 0; i < density; i++ {
		d := (float64(i) + scroll) / float64(density)
		y := horizonY + int(math.Round(d*d*float64(groundH)))
		if y <= lastY+1 || y >= ph {
			continue
		}
		lastY = y
		layer := uint8(0)
		if d >= 0.70 {
			layer = 2
		} else if d >= 0.34 {
			layer = 1
		}
		half := roadHalfAt(y)
		roadL := int(math.Floor(cx - half))
		roadR := int(math.Ceil(cx + half))
		for x := 0; x < roadL && x < pw; x++ {
			c.set(x, y, layer)
		}
		for x := max(0, roadR+1); x < pw; x++ {
			c.set(x, y, layer)
		}
	}

	// 4b. Central highway: subtle sun reflection shimmer, dashed lane dividers, and bold shoulders.
	if cfg.SunStyle != "off" && groundH >= 12 {
		glintLayer := uint8(1)
		if f.Bass*cfg.BeatPulse > 0.55 {
			glintLayer = 2
		}
		for y := horizonY + 2; y < ph; y += 2 {
			t := float64(y-horizonY) / float64(groundH)
			if t < 0.07 || t > 0.26 {
				continue
			}
			half := roadHalfAt(y)
			glintHalf := half * 0.55 * (1.0 - (t-0.07)/0.21)
			pulse := 0.75 + 0.25*math.Sin(v.phase*1.6+float64(y)*0.9)
			gw := int(math.Round(glintHalf * pulse))
			for dx := -gw; dx <= gw; dx++ {
				if (dx+y)%2 == 0 {
					c.set(int(math.Round(cx))+dx, y, glintLayer)
				}
			}
		}
	}

	var innerFracs []float64
	if cfg.RoadLanes >= 7 {
		innerFracs = []float64{-0.67, -0.33, 0.33, 0.67}
	} else if cfg.RoadLanes >= 4 {
		innerFracs = []float64{-0.5, 0.5}
	}

	for y := horizonY + 3; y < ph; y++ {
		t := float64(y-horizonY) / float64(groundH)
		z := 1.0 / math.Max(0.06, t)
		dashPhase := math.Mod(z*0.85-v.phase*1.15*cfg.Speed, 1.0)
		if dashPhase < 0 {
			dashPhase += 1.0
		}
		half := roadHalfAt(y)
		if dashPhase < 0.46 {
			cxInt := int(math.Round(cx))
			c.setForce(cxInt, y, 3)
			if t > 0.55 {
				c.setForce(cxInt-1, y, 3)
			}
		}
		if dashPhase < 0.42 && t > 0.14 {
			laneLayer := uint8(1)
			if t >= 0.45 {
				laneLayer = 2
			}
			for _, frac := range innerFracs {
				lx := int(math.Round(cx + half*frac))
				c.setForce(lx, y, laneLayer)
			}
		}
	}

	prevLX, prevRX := int(math.Round(cx-roadTopHalfW)), int(math.Round(cx+roadTopHalfW))
	for y := horizonY + 1; y < ph; y++ {
		t := float64(y-horizonY) / float64(groundH)
		half := roadHalfAt(y)
		lx := int(math.Round(cx - half))
		rx := int(math.Round(cx + half))
		railLayer := uint8(2)
		if t >= 0.32 {
			railLayer = 3
		}
		if y == horizonY+1 {
			c.setForce(lx, y, railLayer)
			c.setForce(rx, y, railLayer)
		} else {
			c.lineForce(prevLX, y-1, lx, y, railLayer)
			c.lineForce(prevRX, y-1, rx, y, railLayer)
		}
		if t >= 0.45 {
			c.set(lx-1, y, 2)
			c.set(rx+1, y, 2)
		}
		prevLX, prevRX = lx, rx
	}

	// 5. Crisp horizon line (highlighted beneath the sun).
	for x := 0; x < pw; x++ {
		layer := uint8(2)
		if cfg.SunStyle != "off" && math.Abs(float64(x)-cx) <= sunR*0.95 {
			layer = 3
		}
		c.setForce(x, horizonY, layer)
	}

	return c.render(driversHighPalette(cfg.Palette, t))
}

func driversHighPalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "outrun":
		return []lipgloss.Color{"#4f46e5", "#06b6d4", "#ec4899", "#fbbf24"}
	case "synth":
		return []lipgloss.Color{"#4c1d95", "#a855f7", "#f43f5e", "#fde047"}
	case "emerald":
		return []lipgloss.Color{"#14532d", "#10b981", "#34d399", "#fef08a"}
	case "mono":
		return []lipgloss.Color{"#52525b", "#a1a1aa", "#e4e4e7", "#ffffff"}
	default: // "theme"
		return []lipgloss.Color{t.Muted, t.Low, t.Accent, t.Peak}
	}
}
