package tui

import (
	"fmt"
	"math"

	"github.com/momarinho/ciel/internal/config"
)

// renderRooftopProcedural draws the GTO rooftop silhouette scene procedurally
// when no local image_path is configured.
func (v *Visualizer) renderRooftopProcedural(cfg config.RooftopConfig, pal rooftopPalette, effCharset string, w, h int, beat, cloudScroll, fanAngle float64) string {
	var pw, ph int
	pxAspect := 1.0
	switch effCharset {
	case "kitty", "micro-ascii":
		pw, ph, pxAspect = kittyMicroDims(w, h)
	case "braille":
		pw, ph = w*2, h*4
	default:
		pw, ph = w, h*2
	}
	cv := newPixelCanvas(pw, ph)
	cv.fill(pal.ink, 0.0, false)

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

	// Continuous horizontal wrap across sky for scrolling procedural clouds.
	wrapU := func(u float64) float64 {
		shifted := math.Mod(u+0.45+cloudScroll*0.8, 1.05)
		if shifted < 0 {
			shifted += 1.05
		}
		return shifted - 0.45
	}

	// 1. Billowing white manga cumulus clouds drifting across the sky.
	if cfg.Clouds {
		pulse := 1.0 + beat*0.06
		puffs := [][3]float64{
			{0.34, 0.14, 0.095}, {0.44, 0.16, 0.105}, {0.51, 0.22, 0.085},
			{0.39, 0.25, 0.095}, {0.29, 0.22, 0.070}, {0.22, 0.08, 0.068},
			{-0.30, 0.24, 0.11}, {-0.20, 0.16, 0.095}, {-0.04, 0.10, 0.11},
			{0.07, 0.06, 0.085}, {0.02, 0.22, 0.095}, {0.14, 0.29, 0.075},
		}
		for _, p := range puffs {
			cv.fillCircle(sx(wrapU(p[0])), sy(p[1]), sr(p[2]*pulse), pal.hi, 0.96, true)
		}
		lowPuffs := [][3]float64{
			{0.25, 0.50, 0.065}, {0.33, 0.47, 0.085}, {0.40, 0.52, 0.078}, {0.30, 0.57, 0.072},
		}
		for _, p := range lowPuffs {
			cv.fillCircle(sx(wrapU(p[0])), sy(p[1]), sr(p[2]*pulse), pal.paper, 0.90, true)
		}
	}

	// 2. Left neighboring building with tower and dark framed windows.
	leftTower := poly([][2]float64{{0.095, 0.31}, {0.185, 0.345}, {0.185, 0.55}, {0.095, 0.55}})
	cv.fillPoly(leftTower, pal.paper, 0.88, true)
	cv.strokePoly(leftTower, inkW*0.95, pal.ink, 0.0, false)

	leftWall := poly([][2]float64{{-0.85, 0.28}, {0.04, 0.44}, {0.205, 0.53}, {0.205, 0.86}, {-0.85, 0.86}})
	cv.fillPoly(leftWall, pal.hi, 0.94, true)
	cv.strokePoly(leftWall, inkW, pal.ink, 0.0, false)

	for _, wPts := range [][][2]float64{
		{{0.005, 0.48}, {0.115, 0.505}, {0.115, 0.625}, {0.005, 0.61}},
		{{-0.30, 0.41}, {-0.14, 0.445}, {-0.14, 0.57}, {-0.30, 0.55}},
	} {
		wp := poly(wPts)
		cv.fillPoly(wp, pal.ink, 0.0, false)
		cv.strokePoly(wp, inkW*0.8, pal.ink, 0.0, false)
	}

	// 3. Rooftop floor.
	cv.fillPoly(poly([][2]float64{
		{-0.85, 0.64}, {0.22, 0.72}, {0.425, 0.855}, {1.85, 0.855}, {1.85, 1.35}, {-0.85, 1.35},
	}), pal.hi, 0.96, true)

	// 4. Curved fisheye rooftop railing sweeping down to the AC unit.
	const railStartU = -0.45
	const railSpanU = 0.875
	railPts := make([][2]float64, 15)
	railBot := make([][2]float64, 15)
	for i := 0; i <= 14; i++ {
		tt := float64(i) / 14.0
		u := railStartU + tt*railSpanU
		topV := 0.46 + tt*0.28 + tt*tt*0.09
		railPts[i] = [2]float64{u, topV}
		railBot[i] = [2]float64{u, topV + 0.15 - tt*0.04}
	}
	for i := 0; i < len(railPts)-1; i++ {
		cv.strokeSeg(sx(railPts[i][0]), sy(railPts[i][1]), sx(railPts[i+1][0]), sy(railPts[i+1][1]), inkW*1.15, pal.ink, 0.0, false)
		cv.strokeSeg(sx(railBot[i][0]), sy(railBot[i][1]), sx(railBot[i+1][0]), sy(railBot[i+1][1]), inkW*1.0, pal.ink, 0.0, false)
	}
	for i := 0; i <= 26; i++ {
		tt := float64(i) / 26.0
		u := railStartU + tt*railSpanU
		topV := 0.46 + tt*0.28 + tt*tt*0.09
		cv.strokeSeg(sx(u), sy(topV), sx(u), sy(topV+0.15-tt*0.04), inkW*0.65, pal.ink, 0.0, false)
	}

	// 5. Central double AC compressor unit with two spinning fans.
	acPoly := poly([][2]float64{{0.42, 0.48}, {0.575, 0.44}, {0.585, 0.875}, {0.42, 0.87}})
	cv.fillPoly(acPoly, pal.paper, 0.90, true)
	cv.strokePoly(acPoly, inkW*1.1, pal.ink, 0.0, false)

	fanR := sr(0.072)
	for fi, fc := range [2][2]float64{{0.495, 0.585}, {0.497, 0.755}} {
		fx, fy := sx(fc[0]), sy(fc[1])
		cv.fillCircle(fx, fy, fanR, pal.mid, 0.58, true)
		for bi := 0; bi < 3; bi++ {
			ang := fanAngle*float64(1+fi%2) + float64(bi)*(2.0*math.Pi/3.0)
			cv.fillCapsule(fx, fy, fx+math.Cos(ang)*fanR*0.86, fy+math.Sin(ang)*fanR*0.86, fanR*0.20, pal.ink, 0.0, false)
		}
		cv.fillCircle(fx, fy, fanR*0.16, pal.hi, 0.92, true)
		cv.strokeCircle(fx, fy, fanR, inkW*0.95, pal.ink, 0.0, false)
	}

	// 6. Right stairwell wall, steel door, dark window & black awning.
	cv.fillPoly(poly([][2]float64{{0.575, -0.15}, {1.85, -0.15}, {1.85, 0.87}, {0.585, 0.87}}), pal.hi, 0.96, true)
	cv.strokeSeg(sx(0.575), sy(-0.08), sx(0.585), sy(0.87), inkW*1.1, pal.ink, 0.0, false)
	cv.strokeSeg(sx(0.87), sy(0.83), sx(1.80), sy(0.54), inkW*1.0, pal.ink, 0.0, false)

	doorPoly := poly([][2]float64{{0.665, 0.18}, {0.855, 0.15}, {0.925, 0.85}, {0.695, 0.87}})
	cv.fillPoly(doorPoly, pal.paper, 0.92, true)
	cv.strokePoly(doorPoly, inkW*0.95, pal.ink, 0.0, false)

	cv.fillPoly(poly([][2]float64{{0.585, 0.08}, {0.755, -0.01}, {0.915, 0.11}, {0.745, 0.255}}), pal.ink, 0.0, false)
	doorWin := poly([][2]float64{{0.715, 0.225}, {0.828, 0.20}, {0.835, 0.345}, {0.728, 0.375}})
	cv.fillPoly(doorWin, pal.ink, 0.0, false)
	cv.strokePoly(doorWin, inkW*0.7, pal.paper, 0.90, true)

	// 7. Foreground seated silhouette with animated cigarette smoke.
	if cfg.Figure {
		const fu = 0.045
		cv.fillPoly(poly([][2]float64{{0.835 + fu, 0.56}, {0.935 + fu, 0.85}, {0.995 + fu, 0.91}, {0.82 + fu, 0.985}, {0.76 + fu, 0.82}}), pal.ink, 0.0, false)
		cv.fillPoly(poly([][2]float64{{0.48 + fu, 0.945}, {0.76 + fu, 0.92}, {0.86 + fu, 0.98}, {0.42 + fu, 0.995}}), pal.ink, 0.0, false)

		for _, lp := range [][][2]float64{
			{{0.555 + fu, 0.63}, {0.615 + fu, 0.62}, {0.735 + fu, 0.77}, {0.685 + fu, 0.83}},
			{{0.545 + fu, 0.64}, {0.615 + fu, 0.66}, {0.525 + fu, 0.925}, {0.47 + fu, 0.905}},
			{{0.73 + fu, 0.56}, {0.825 + fu, 0.58}, {0.815 + fu, 0.80}, {0.69 + fu, 0.79}, {0.68 + fu, 0.65}},
			{{0.765 + fu, 0.80}, {0.825 + fu, 0.57}, {0.88 + fu, 0.59}, {0.835 + fu, 0.86}},
			{{0.81 + fu, 0.57}, {0.868 + fu, 0.56}, {0.84 + fu, 0.93}, {0.755 + fu, 0.92}},
		} {
			pp := poly(lp)
			cv.fillPoly(pp, pal.hi, 0.97, true)
			cv.strokePoly(pp, inkW*0.9, pal.ink, 0.0, false)
		}
		cv.fillCapsule(sx(0.675+fu), sy(0.62), sx(0.565+fu), sy(0.62), sr(0.020), pal.hi, 0.97, true)
		cv.fillCircle(sx(0.79+fu), sy(0.515), sr(0.045)+inkW*0.8, pal.ink, 0.0, false)
		cv.fillCircle(sx(0.79+fu), sy(0.515), sr(0.042), pal.hi, 0.98, true)
		cv.fillPoly(poly([][2]float64{{0.775 + fu, 0.535}, {0.832 + fu, 0.52}, {0.835 + fu, 0.59}, {0.768 + fu, 0.595}}), pal.ink, 0.0, false)

		// Rising smoke wisp from cigarette.
		for i := 0; i < 16; i++ {
			t0 := float64(i) / 16.0
			t1 := float64(i+1) / 16.0
			u0 := 0.765 + fu + math.Sin(t0*11.0-v.phase*2.4*cfg.Speed)*(0.008+t0*0.02)
			u1 := 0.765 + fu + math.Sin(t1*11.0-v.phase*2.4*cfg.Speed)*(0.008+t1*0.02)
			v0 := 0.495 - t0*0.30
			v1 := 0.495 - t1*0.30
			cv.strokeSeg(sx(u0), sy(v0), sx(u1), sy(v1), inkW*0.7, pal.shadow, 0.52, true)
		}
	}

	switch effCharset {
	case "kitty", "micro-ascii":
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
