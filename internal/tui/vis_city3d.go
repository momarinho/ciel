package tui

import (
	"math"
	"sort"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

type vec3 struct {
	x, y, z float64
}

type cityCamera struct {
	x, y, z float64
	fov     float64
	cx, cy  float64
	cosY    float64
	sinY    float64
	cosP    float64
	sinP    float64
	cosR    float64
	sinR    float64
}

func newCityCamera(pw, ph int, x, y, z, yaw, pitch, roll float64) cityCamera {
	return cityCamera{
		x:    x,
		y:    y,
		z:    z,
		fov:  math.Min(float64(pw)*0.56, float64(ph)*1.18),
		cx:   float64(pw) * 0.5,
		cy:   float64(ph) * 0.42,
		cosY: math.Cos(yaw),
		sinY: math.Sin(yaw),
		cosP: math.Cos(pitch),
		sinP: math.Sin(pitch),
		cosR: math.Cos(roll),
		sinR: math.Sin(roll),
	}
}

func (cam cityCamera) transform(p vec3) vec3 {
	rx := p.x - cam.x
	ry := p.y - cam.y
	rz := p.z - cam.z

	// Yaw around Y.
	x1 := rx*cam.cosY - rz*cam.sinY
	z1 := rx*cam.sinY + rz*cam.cosY

	// Pitch around X.
	y2 := ry*cam.cosP - z1*cam.sinP
	z2 := ry*cam.sinP + z1*cam.cosP

	// Roll around Z.
	x3 := x1*cam.cosR - y2*cam.sinR
	y3 := x1*cam.sinR + y2*cam.cosR

	return vec3{x: x3, y: y3, z: z2}
}

func (cam cityCamera) project(p vec3) (float64, float64, bool) {
	t := cam.transform(p)
	if t.z <= 0.75 {
		return 0, 0, false
	}
	invZ := cam.fov / t.z
	return cam.cx + t.x*invZ, cam.cy - t.y*invZ, true
}

func (cam cityCamera) drawLine3D(c *brailleCanvas, a, b vec3, layer uint8, force bool) {
	const nearZ = 0.85
	ta := cam.transform(a)
	tb := cam.transform(b)
	if ta.z < nearZ && tb.z < nearZ {
		return
	}
	if ta.z < nearZ {
		frac := (nearZ - ta.z) / (tb.z - ta.z)
		ta = vec3{
			x: ta.x + (tb.x-ta.x)*frac,
			y: ta.y + (tb.y-ta.y)*frac,
			z: nearZ,
		}
	} else if tb.z < nearZ {
		frac := (nearZ - tb.z) / (ta.z - tb.z)
		tb = vec3{
			x: tb.x + (ta.x-tb.x)*frac,
			y: tb.y + (ta.y-tb.y)*frac,
			z: nearZ,
		}
	}
	x0 := int(math.Round(cam.cx + ta.x*(cam.fov/ta.z)))
	y0 := int(math.Round(cam.cy - ta.y*(cam.fov/ta.z)))
	x1 := int(math.Round(cam.cx + tb.x*(cam.fov/tb.z)))
	y1 := int(math.Round(cam.cy - tb.y*(cam.fov/tb.z)))
	if force {
		c.lineForce(x0, y0, x1, y1, layer)
	} else {
		c.line(x0, y0, x1, y1, layer)
	}
}

func cityHash(col, row int) float64 {
	v := math.Sin(float64(col)*127.1+float64(row)*311.7) * 43758.5453123
	return v - math.Floor(v)
}

func (v *Visualizer) renderArcEnCiel(f audio.Frame, w, h int, t Theme) string {
	cfg := v.Cava.ArcEnCiel
	cfg.Normalize()

	c := newBrailleCanvas(w, h)
	pw, ph := c.pw, c.ph

	var camX, camY, pitch, roll, yaw float64
	switch cfg.Camera {
	case "cruise":
		camX = math.Sin(v.phase*0.22) * 1.6
		camY = 5.6 + f.RMS*0.45*cfg.BeatPulse
		pitch = -0.26
		roll = math.Sin(v.phase*0.18) * 0.03
	case "orbit":
		camX = math.Sin(v.phase*0.34) * 3.2
		camY = 4.3 + math.Cos(v.phase*0.22)*0.9
		pitch = -0.18
		roll = math.Cos(v.phase*0.34) * 0.07
		yaw = -camX * 0.045
	default: // "canyon"
		camX = math.Sin(v.phase*0.28) * 0.55
		camY = 2.7 + f.Bass*0.35*cfg.BeatPulse
		pitch = -0.09
		roll = -math.Cos(v.phase*0.28) * 0.045
	}
	if ph < 60 {
		camY += 0.85
		pitch -= 0.07
	}
	cam := newCityCamera(pw, ph, camX, camY, 0, yaw, pitch, roll)

	// 1. Starry night sky above the horizon.
	if cfg.Stars {
		skyH := max(1, int(float64(ph)*0.48))
		for i, s := range v.stars {
			if i%2 == 1 {
				continue
			}
			sx := int((s.x*0.5 + 0.5) * float64(pw-1))
			sy := int(math.Abs(s.y) * float64(skyH))
			twinkle := math.Sin(v.phase*0.7 + float64(i)*1.9)
			if twinkle > 0.35-f.High*0.45-f.RMS*0.2 {
				layer := uint8(0)
				if twinkle > 0.78-f.High*0.25 {
					layer = 1
				}
				c.set(sx, sy, layer)
			}
		}
	}

	blockPitch := 3.2
	depthRows := cfg.Density + 4
	halfCols := max(3, cfg.Density/2+2)
	zFar := float64(depthRows) * blockPitch
	scrollZ := v.phase * 1.55 * cfg.Speed
	baseRow := int(math.Floor(scrollZ / blockPitch))
	zOffset := scrollZ - float64(baseRow)*blockPitch

	// 2. 3D perspective street ground grid.
	if cfg.Grid {
		minX := (float64(-halfCols) - 0.5) * blockPitch
		maxX := (float64(halfCols) + 0.5) * blockPitch
		for r := 1; r <= depthRows; r++ {
			z := float64(r)*blockPitch - zOffset
			if z < 0.9 {
				continue
			}
			layer := uint8(0)
			if z < zFar*0.48 {
				layer = 1
			}
			cam.drawLine3D(c, vec3{x: minX, y: 0, z: z}, vec3{x: maxX, y: 0, z: z}, layer, false)
		}
		for col := -halfCols; col <= halfCols+1; col++ {
			x := (float64(col) - 0.5) * blockPitch
			for r := 0; r < depthRows; r++ {
				z0 := math.Max(0.9, float64(r)*blockPitch-zOffset)
				z1 := float64(r+1)*blockPitch - zOffset
				if z1 <= z0 {
					continue
				}
				layer := uint8(0)
				if z0 < zFar*0.42 {
					layer = 1
				}
				cam.drawLine3D(c, vec3{x: x, y: 0, z: z0}, vec3{x: x, y: 0, z: z1}, layer, false)
			}
		}

		if cfg.Camera == "canyon" {
			dashPeriod := 2.4
			dashScroll := math.Mod(scrollZ, dashPeriod)
			for z := 1.0 + (dashPeriod - dashScroll); z < zFar; z += dashPeriod {
				zEnd := math.Min(zFar, z+1.0)
				layer := uint8(1)
				if z < zFar*0.45 {
					layer = 2
				}
				cam.drawLine3D(c, vec3{x: 0, y: 0, z: z}, vec3{x: 0, y: 0, z: zEnd}, layer, false)
			}
		}
	}

	// 3. Back-to-front audio-reactive 3D skyscrapers with occlusion.
	cols := make([]int, 0, halfCols*2+1)
	for col := -halfCols; col <= halfCols; col++ {
		if cfg.Camera == "canyon" && col == 0 {
			continue
		}
		cols = append(cols, col)
	}
	sort.Slice(cols, func(i, j int) bool {
		di := math.Abs(float64(cols[i])*blockPitch - camX)
		dj := math.Abs(float64(cols[j])*blockPitch - camX)
		return di > dj
	})

	isNeon := cfg.Style == "neon"
	isGlass := cfg.Style == "glass"
	maxDist := math.Max(1.0, float64(halfCols)*blockPitch)

	for r := depthRows; r >= 1; r-- {
		gridRow := baseRow + r
		zCenter := float64(r)*blockPitch - zOffset
		for _, col := range cols {
			h0 := cityHash(col, gridRow)
			h1 := cityHash(col+17, gridRow+31)
			wFrac := 0.58 + h0*0.18
			dFrac := 0.56 + h1*0.18
			baseH := 1.1 + h0*2.7

			xCenter := float64(col) * blockPitch
			x0 := xCenter - blockPitch*wFrac*0.5
			x1 := xCenter + blockPitch*wFrac*0.5
			z0 := zCenter - blockPitch*dFrac*0.5
			z1 := zCenter + blockPitch*dFrac*0.5
			minFrontZ := 0.85
			if ph < 60 {
				minFrontZ = 1.9
			}
			if z0 <= minFrontZ {
				continue
			}

			bandT := clampUnit(math.Abs(xCenter-camX) / maxDist)
			amp := clampUnit(f.Bass*0.6 + f.RMS*0.4)
			if len(f.Bars) > 0 {
				amp = sampleSmoothBar(f.Bars, bandT)
			}
			idleWave := 0.08 * math.Sin(v.phase*0.8+h0*6.2831853)
			towerH := baseH*(0.55+0.45*cfg.Height) + amp*5.4*cfg.Height*(0.45+0.55*cfg.BeatPulse) + idleWave
			if towerH < 0.45 {
				towerH = 0.45
			}

			// Project all 8 corners of the skyscraper box.
			fblX, fblY, ok0 := cam.project(vec3{x0, 0, z0})
			fbrX, fbrY, ok1 := cam.project(vec3{x1, 0, z0})
			ftlX, ftlY, ok2 := cam.project(vec3{x0, towerH, z0})
			ftrX, ftrY, ok3 := cam.project(vec3{x1, towerH, z0})
			if !ok0 || !ok1 || !ok2 || !ok3 {
				continue
			}

			minPX := min(fblX, fbrX, ftlX, ftrX)
			maxPX := max(fblX, fbrX, ftlX, ftrX)
			minPY := min(fblY, fbrY, ftlY, ftrY)
			maxPY := max(fblY, fbrY, ftlY, ftrY)
			if maxPX < -8 || minPX >= float64(pw+8) || maxPY < -8 || minPY >= float64(ph+8) {
				continue
			}

			bblX, bblY, ok4 := cam.project(vec3{x0, 0, z1})
			bbrX, bbrY, ok5 := cam.project(vec3{x1, 0, z1})
			btlX, btlY, ok6 := cam.project(vec3{x0, towerH, z1})
			btrX, btrY, ok7 := cam.project(vec3{x1, towerH, z1})
			hasBack := ok4 && ok5 && ok6 && ok7

			// Hidden-surface occlusion: clear visible side, roof, and front quads.
			showLeft := camX < x0
			showRight := camX > x1
			showRoof := camY > towerH

			if hasBack {
				if showLeft {
					c.clearQuad(bblX, bblY, fblX, fblY, ftlX, ftlY, btlX, btlY)
				} else if showRight {
					c.clearQuad(fbrX, fbrY, bbrX, bbrY, btrX, btrY, ftrX, ftrY)
				}
				if showRoof {
					c.clearQuad(ftlX, ftlY, ftrX, ftrY, btrX, btrY, btlX, btlY)
				}
			}
			c.clearQuad(fblX, fblY, fbrX, fbrY, ftrX, ftrY, ftlX, ftlY)

			// Depth-based brightness layers.
			edgeLayer := uint8(2)
			if z0 > zFar*0.68 {
				edgeLayer = 0
			} else if z0 > zFar*0.36 {
				edgeLayer = 1
			}
			roofLayer := min(uint8(3), edgeLayer+1)
			if amp*cfg.BeatPulse > 0.58 || towerH > 5.0*cfg.Height {
				roofLayer = 3
			}

			frontEdge := edgeLayer
			if isNeon && edgeLayer >= 1 {
				frontEdge = min(uint8(3), edgeLayer+1)
			}

			// Draw visible side face edges.
			if hasBack {
				if showLeft {
					c.lineForce(int(math.Round(bblX)), int(math.Round(bblY)), int(math.Round(fblX)), int(math.Round(fblY)), edgeLayer)
					c.lineForce(int(math.Round(bblX)), int(math.Round(bblY)), int(math.Round(btlX)), int(math.Round(btlY)), edgeLayer)
					c.lineForce(int(math.Round(btlX)), int(math.Round(btlY)), int(math.Round(ftlX)), int(math.Round(ftlY)), roofLayer)
				} else if showRight {
					c.lineForce(int(math.Round(fbrX)), int(math.Round(fbrY)), int(math.Round(bbrX)), int(math.Round(bbrY)), edgeLayer)
					c.lineForce(int(math.Round(bbrX)), int(math.Round(bbrY)), int(math.Round(btrX)), int(math.Round(btrY)), edgeLayer)
					c.lineForce(int(math.Round(ftrX)), int(math.Round(ftrY)), int(math.Round(btrX)), int(math.Round(btrY)), roofLayer)
				}
				if showRoof {
					c.lineForce(int(math.Round(btlX)), int(math.Round(btlY)), int(math.Round(btrX)), int(math.Round(btrY)), roofLayer)
					c.lineForce(int(math.Round(ftlX)), int(math.Round(ftlY)), int(math.Round(btlX)), int(math.Round(btlY)), roofLayer)
					c.lineForce(int(math.Round(ftrX)), int(math.Round(ftrY)), int(math.Round(btrX)), int(math.Round(btrY)), roofLayer)
				}
			}

			// Draw front face outline.
			c.lineForce(int(math.Round(fblX)), int(math.Round(fblY)), int(math.Round(fbrX)), int(math.Round(fbrY)), frontEdge)
			c.lineForce(int(math.Round(fblX)), int(math.Round(fblY)), int(math.Round(ftlX)), int(math.Round(ftlY)), frontEdge)
			c.lineForce(int(math.Round(fbrX)), int(math.Round(fbrY)), int(math.Round(ftrX)), int(math.Round(ftrY)), frontEdge)
			roofTopLayer := roofLayer
			if isNeon {
				roofTopLayer = 3
			}
			c.lineForce(int(math.Round(ftlX)), int(math.Round(ftlY)), int(math.Round(ftrX)), int(math.Round(ftrY)), roofTopLayer)

			// Glass style: delicate interior mullions and floor ribs.
			frontW := math.Abs(fbrX - fblX)
			frontH := math.Abs(fblY - ftlY)
			if isGlass && frontW >= 10 && frontH >= 10 {
				mullLayer := uint8(0)
				if z0 < zFar*0.32 {
					mullLayer = 1
				}
				colsDiv := 2
				if frontW >= 24 {
					colsDiv = 3
				}
				for d := 1; d < colsDiv; d++ {
					ft := float64(d) / float64(colsDiv)
					mx := x0 + (x1-x0)*ft
					cam.drawLine3D(c, vec3{mx, 0, z0}, vec3{mx, towerH, z0}, mullLayer, false)
				}
				rowsDiv := 2
				if frontH >= 28 {
					rowsDiv = 3
				}
				for d := 1; d < rowsDiv; d++ {
					ft := float64(d) / float64(rowsDiv)
					my := towerH * ft
					cam.drawLine3D(c, vec3{x0, my, z0}, vec3{x1, my, z0}, mullLayer, false)
				}
			}

			// Rooftop antenna spires for neon/tall wireframe skyscrapers.
			if h0 > 0.72 && (isNeon || (!isGlass && towerH > 3.2*cfg.Height)) {
				spireH := (0.65 + h1*0.85) * (0.75 + amp*0.8*cfg.BeatPulse)
				midX := (x0 + x1) * 0.5
				midZ := (z0 + z1) * 0.5
				sx0, sy0, sOk0 := cam.project(vec3{midX, towerH, midZ})
				sx1, sy1, sOk1 := cam.project(vec3{midX, towerH + spireH, midZ})
				if sOk0 && sOk1 {
					spireLayer := roofLayer
					if isNeon {
						spireLayer = 3
					}
					c.lineForce(int(math.Round(sx0)), int(math.Round(sy0)), int(math.Round(sx1)), int(math.Round(sy1)), spireLayer)
					c.setForce(int(math.Round(sx1)), int(math.Round(sy1)), 3)
				}
			}
		}
	}

	return c.render(arcEnCielPalette(cfg.Palette, t))
}

func arcEnCielPalette(name string, t Theme) []lipgloss.Color {
	switch name {
	case "prism":
		return []lipgloss.Color{"#312e81", "#38bdf8", "#c084fc", "#fde047"}
	case "cyber":
		return []lipgloss.Color{"#1e293b", "#06b6d4", "#ec4899", "#f8fafc"}
	case "emerald":
		return []lipgloss.Color{"#064e3b", "#10b981", "#34d399", "#ecfdf5"}
	case "amber":
		return []lipgloss.Color{"#451a03", "#d97706", "#fbbf24", "#fef9c3"}
	case "mono":
		return []lipgloss.Color{"#3f3f46", "#71717a", "#d4d4d8", "#ffffff"}
	default: // "theme"
		return []lipgloss.Color{t.Muted, t.Low, t.Accent, t.Peak}
	}
}
