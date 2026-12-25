package tui

import "math"

// bayerMatrix4x2 applies classic 4x2 ordered dithering to reduce banding in ASCII ramps.
var bayerMatrix4x2 = [4][2]float64{
	{0.0 / 8.0, 4.0 / 8.0},
	{6.0 / 8.0, 2.0 / 8.0},
	{1.0 / 8.0, 5.0 / 8.0},
	{7.0 / 8.0, 3.0 / 8.0},
}

func bayerOffset(row, col int, amount float64) float64 {
	return (bayerMatrix4x2[row%4][col%2] - 0.5) * amount
}

var (
	asciiRampDetailed = []rune(" .'`^\",:;Il!i><~+_-?][}{1)(|\\/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$")
	asciiRampInk      = []rune(" .:-=+*#%@")
	asciiRampCode     = []rune{' ', '.', ',', ':', ';', '-', '=', '+', 's', 'S', '$', '#', '@'}
	asciiRampShade    = []rune{' ', '░', '▒', '▓', '█'}
	asciiRampBraille  = []rune{' ', '⠄', '⠆', '⠖', '⠶', '⠷', '⠿', '⡿', '⣿'}
)

func selectASCIIRamp(charset string) []rune {
	switch charset {
	case "ascii":
		return asciiRampDetailed
	case "shade":
		return asciiRampShade
	case "braille":
		return asciiRampBraille
	default: // "code"
		return asciiRampCode
	}
}

func selectInkRamp(charset string) []rune {
	if charset == "ascii" {
		return asciiRampInk
	}
	return selectASCIIRamp(charset)
}

func sampleRamp(ramp []rune, lum float64) rune {
	c := clampUnit(lum)
	return ramp[int(math.Round(c*float64(len(ramp)-1)))]
}

// applySobelEdges replaces non-empty characters along strong luminance gradients
// with directional ASCII strokes ('|', '-', '/', '\') for crisp silhouettes.
// Empty background cells are left untouched so stars and rims never get dark boxes.
func applySobelEdges(lum []float64, chars []rune, w, h int, threshold float64) {
	if w < 3 || h < 3 || threshold <= 0 {
		return
	}
	for r := 1; r < h-1; r++ {
		for c := 1; c < w-1; c++ {
			idx := r*w + c
			if chars[idx] == ' ' {
				continue
			}
			gx := lum[idx+1] - lum[idx-1]
			gy := lum[idx+w] - lum[idx-w]
			mag := math.Hypot(gx, gy)
			if mag < threshold {
				continue
			}
			// atan2 angle mapped into [0, 180) selects stroke orthogonal to gradient.
			deg := math.Mod(math.Atan2(gy, gx)*180.0/math.Pi+180.0, 180.0)
			switch {
			case deg < 22.5 || deg >= 157.5:
				chars[idx] = '|'
			case deg < 67.5:
				chars[idx] = '/'
			case deg < 112.5:
				chars[idx] = '-'
			default:
				chars[idx] = '\\'
			}
		}
	}
}
