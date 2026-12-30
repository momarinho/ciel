package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

type trailCell struct {
	ch    rune
	col   rgb
	hasFG bool
	life  float64
}

func extractCellInfo(tok string, fallback rgb) (ch rune, col rgb, hasFG bool) {
	if tok == "" || tok == " " {
		return ' ', fallback, false
	}
	col = fallback
	if idx := strings.Index(tok, "\x1b[38;2;"); idx >= 0 {
		rest := tok[idx+7:]
		if mIdx := strings.IndexByte(rest, 'm'); mIdx > 0 {
			parts := strings.Split(rest[:mIdx], ";")
			if len(parts) >= 3 {
				rv, e1 := strconv.Atoi(parts[0])
				gv, e2 := strconv.Atoi(parts[1])
				bv, e3 := strconv.Atoi(parts[2])
				if e1 == nil && e2 == nil && e3 == nil {
					col = rgb{uint8(clampInt(rv, 0, 255)), uint8(clampInt(gv, 0, 255)), uint8(clampInt(bv, 0, 255))}
					hasFG = true
				}
			}
		}
	}
	// Find the last visible rune outside ANSI escapes.
	inEsc := false
	ch = ' '
	for _, r := range tok {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		ch = r
	}
	return ch, col, hasFG
}

func formatRGBCell(ch rune, col rgb) string {
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%c\x1b[0m", col.r, col.g, col.b, ch)
}

// blendCellTokens merges a background and foreground styled cell using over | add | xor.
func blendCellTokens(bgTok, fgTok, mode string, fallback rgb) string {
	bgEmpty := bgTok == "" || bgTok == " "
	fgEmpty := fgTok == "" || fgTok == " "
	switch mode {
	case "xor":
		if !bgEmpty && !fgEmpty {
			return " "
		}
		if !fgEmpty {
			return fgTok
		}
		return bgTok
	case "add":
		if bgEmpty {
			return fgTok
		}
		if fgEmpty {
			return bgTok
		}
		_, bc, _ := extractCellInfo(bgTok, fallback)
		fcRune, fc, _ := extractCellInfo(fgTok, fallback)
		sum := rgb{
			r: uint8(min(255, int(bc.r)+int(fc.r))),
			g: uint8(min(255, int(bc.g)+int(fc.g))),
			b: uint8(min(255, int(bc.b)+int(fc.b))),
		}
		return formatRGBCell(fcRune, sum)
	default: // "over"
		if !fgEmpty {
			return fgTok
		}
		return bgTok
	}
}

// applyTrailFeedback blends the current frame onto the Visualizer's decaying RGB trail buffer.
func (v *Visualizer) applyTrailFeedback(rendered string, w, h int, trail float64, t Theme) string {
	if trail <= 0.01 || w < 1 || h < 1 {
		v.trailBuf = nil
		return rendered
	}
	if v.trailW != w || v.trailH != h || len(v.trailBuf) != w*h {
		v.trailW = w
		v.trailH = h
		v.trailBuf = make([]trailCell, w*h)
	}
	fallback := rgb{160, 200, 255}
	if p, ok := parseColorRGB(t.Accent); ok {
		fallback = p
	}
	rows := strings.Split(rendered, "\n")
	out := make([]string, h)
	for r := 0; r < h; r++ {
		line := ""
		if r < len(rows) {
			line = rows[r]
		}
		cells := parseStyledCells(line, w)
		var b strings.Builder
		for c := 0; c < w; c++ {
			idx := r*w + c
			prev := &v.trailBuf[idx]
			tok := ""
			if c < len(cells) {
				tok = cells[c]
			}
			if tok != "" && tok != " " {
				ch, col, hasFG := extractCellInfo(tok, fallback)
				prev.ch = ch
				prev.col = col
				prev.hasFG = hasFG
				prev.life = 1.0
				b.WriteString(tok)
				continue
			}
			prev.life *= trail
			if prev.life < 0.14 || prev.ch == 0 || prev.ch == ' ' {
				prev.life = 0
				prev.ch = ' '
				b.WriteByte(' ')
				continue
			}
			faded := rgb{
				r: uint8(math.Round(float64(prev.col.r) * prev.life)),
				g: uint8(math.Round(float64(prev.col.g) * prev.life)),
				b: uint8(math.Round(float64(prev.col.b) * prev.life)),
			}
			b.WriteString(formatRGBCell(prev.ch, faded))
		}
		out[r] = b.String()
	}
	return strings.Join(out, "\n")
}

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
