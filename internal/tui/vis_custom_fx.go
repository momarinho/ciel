package tui

import (
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

// prepareLayerFrame slices the FFT spectrum by FreqBand, optionally reverses
// frequency order horizontally, and scales amplitude by layer.Scale.
func prepareLayerFrame(f audio.Frame, layer config.VisLayerConfig) audio.Frame {
	scale := layer.Scale
	if scale <= 0 {
		scale = 1.0
	}
	band := layer.FreqBand
	if band == "" {
		band = "full"
	}

	sliceRange := func(src []float64) []float64 {
		n := len(src)
		if n == 0 {
			return nil
		}
		lo, hi := 0, n
		switch band {
		case "bass":
			hi = max(1, (n*28)/100)
		case "mid":
			lo = (n * 22) / 100
			hi = max(lo+1, (n*68)/100)
		case "high":
			lo = min(n-1, (n*60)/100)
		}
		sub := src[lo:hi]
		out := make([]float64, len(sub))
		for i := range sub {
			idx := i
			if layer.Reverse {
				idx = len(sub) - 1 - i
			}
			out[i] = clampUnit(sub[idx] * scale)
		}
		return out
	}

	waveOut := f.Wave
	if len(f.Wave) > 0 {
		waveOut = make([]float64, len(f.Wave))
		for i := range f.Wave {
			idx := i
			if layer.Reverse {
				idx = len(f.Wave) - 1 - i
			}
			waveOut[i] = clampFloat(f.Wave[idx]*scale, -1, 1)
		}
	}

	bars := sliceRange(f.Bars)
	peaks := sliceRange(f.Peaks)

	bassE := f.Bass
	switch band {
	case "mid":
		if len(bars) > 0 {
			sum := 0.0
			for _, v := range bars {
				sum += v
			}
			bassE = sum / float64(len(bars))
		}
	case "high":
		if len(bars) > 0 {
			sum := 0.0
			for _, v := range bars {
				sum += v
			}
			bassE = sum / float64(len(bars))
		}
	}

	return audio.Frame{
		Bars:  bars,
		Peaks: peaks,
		Wave:  waveOut,
		Bass:  clampUnit(bassE * scale),
		RMS:   clampUnit(f.RMS * scale),
	}
}

// applyLayerOpacity dims hex colors smoothly so background layers sit softly behind foreground layers.
func applyLayerOpacity(colors []string, opacity float64, t Theme) []string {
	if opacity <= 0 || opacity >= 0.99 {
		return colors
	}
	src := colors
	if len(src) == 0 {
		for _, c := range []lipgloss.Color{t.Low, t.Mid, t.High, t.Peak} {
			if p, ok := parseColorRGB(c); ok {
				src = append(src, string(rgbToLipgloss(p)))
			}
		}
	}
	out := make([]string, 0, len(src))
	for _, s := range src {
		p, ok := parseColorRGB(lipgloss.Color(s))
		if !ok {
			continue
		}
		dimmed := rgb{
			r: uint8(math.Round(float64(p.r) * opacity)),
			g: uint8(math.Round(float64(p.g) * opacity)),
			b: uint8(math.Round(float64(p.b) * opacity)),
		}
		out = append(out, string(rgbToLipgloss(dimmed)))
	}
	return out
}
