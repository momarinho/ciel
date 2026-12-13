package audio

import (
	"math"
	"math/cmplx"
)

const FFTSize = 1024

// Frame is a single 60 FPS snapshot of frequency and waveform data for the TUI.
type Frame struct {
	Bars  []float64 // Normalized [0, 1] logarithmic spectrum bars
	Peaks []float64 // Gravity-decaying peak caps [0, 1]
	Wave  []float64 // Time-domain waveform [-1, 1] for oscilloscope mode
	Bass  float64   // 40-250 Hz energy [0, 1]
	Mid   float64   // 250-2500 Hz energy [0, 1]
	High  float64   // 2500-16000 Hz energy [0, 1]
	RMS   float64   // Overall loudness [0, 1]
}

type Analyzer struct {
	window  []float64
	fftBuf  []complex128
	mags    []float64
	bars    []float64
	peaks   []float64
	peakVel []float64
}

func NewAnalyzer() *Analyzer {
	win := make([]float64, FFTSize)
	for i := range win {
		win[i] = 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(FFTSize-1)))
	}
	return &Analyzer{
		window: win,
		fftBuf: make([]complex128, FFTSize),
		mags:   make([]float64, FFTSize/2),
	}
}

// Analyze processes the latest mono PCM samples into smoothed spectrum bars and band energies.
func (a *Analyzer) Analyze(samples []float64, numBars int) Frame {
	if numBars < 4 {
		numBars = 4
	}
	if len(a.bars) != numBars {
		a.bars = make([]float64, numBars)
		a.peaks = make([]float64, numBars)
		a.peakVel = make([]float64, numBars)
	}

	// Copy tail samples into windowed FFT buffer and compute RMS.
	var sumSq float64
	offset := len(samples) - FFTSize
	for i := 0; i < FFTSize; i++ {
		var s float64
		if idx := offset + i; idx >= 0 && idx < len(samples) {
			s = samples[idx]
		}
		sumSq += s * s
		a.fftBuf[i] = complex(s*a.window[i], 0)
	}
	rms := clamp01(math.Sqrt(sumSq/float64(FFTSize)) * 2.5)

	fftInPlace(a.fftBuf)

	// Convert complex bins to normalized magnitudes (dB-scaled for visual balance).
	scale := 2.0 / float64(FFTSize)
	for i := 0; i < FFTSize/2; i++ {
		mag := cmplx.Abs(a.fftBuf[i]) * scale
		db := 20.0 * math.Log10(mag+1e-6)
		// Map -65 dB .. -5 dB -> 0 .. 1
		a.mags[i] = clamp01((db + 65.0) / 60.0)
	}

	// Logarithmic frequency binning from 40 Hz to 16 kHz.
	const minFreq = 40.0
	const maxFreq = 16000.0
	nyquist := float64(SampleRate) / 2.0
	halfN := float64(FFTSize / 2)

	for b := 0; b < numBars; b++ {
		f0 := minFreq * math.Pow(maxFreq/minFreq, float64(b)/float64(numBars))
		f1 := minFreq * math.Pow(maxFreq/minFreq, float64(b+1)/float64(numBars))

		lo := max(1, int(math.Floor(f0/nyquist*halfN)))
		hi := min(FFTSize/2-1, max(lo, int(math.Ceil(f1/nyquist*halfN))))

		var peak float64
		for k := lo; k <= hi; k++ {
			if a.mags[k] > peak {
				peak = a.mags[k]
			}
		}

		// Fast attack, smooth decay.
		if peak > a.bars[b] {
			a.bars[b] = a.bars[b]*0.35 + peak*0.65
		} else {
			a.bars[b] = a.bars[b]*0.82 + peak*0.18
		}

		// Gravity-based peak caps.
		if a.bars[b] >= a.peaks[b] {
			a.peaks[b] = a.bars[b]
			a.peakVel[b] = 0
		} else {
			a.peakVel[b] += 0.0025
			a.peaks[b] -= a.peakVel[b]
			if a.peaks[b] < a.bars[b] {
				a.peaks[b] = a.bars[b]
			}
		}
	}

	// Copy waveform slice for Podcast Scope.
	wave := make([]float64, min(256, len(samples)))
	if len(wave) > 0 {
		step := float64(len(samples)) / float64(len(wave))
		for i := range wave {
			wave[i] = samples[int(float64(i)*step)]
		}
	}

	barsCopy := make([]float64, numBars)
	peaksCopy := make([]float64, numBars)
	copy(barsCopy, a.bars)
	copy(peaksCopy, a.peaks)

	return Frame{
		Bars:  barsCopy,
		Peaks: peaksCopy,
		Wave:  wave,
		Bass:  a.bandAvg(40, 250),
		Mid:   a.bandAvg(250, 2500),
		High:  a.bandAvg(2500, 16000),
		RMS:   rms,
	}
}

func (a *Analyzer) bandAvg(f0, f1 float64) float64 {
	nyquist := float64(SampleRate) / 2.0
	halfN := float64(FFTSize / 2)
	lo := max(1, int(f0/nyquist*halfN))
	hi := min(FFTSize/2-1, max(lo, int(f1/nyquist*halfN)))

	var sum float64
	for i := lo; i <= hi; i++ {
		sum += a.mags[i]
	}
	return clamp01(sum / float64(hi-lo+1))
}

// fftInPlace performs an iterative radix-2 Cooley-Tukey FFT.
func fftInPlace(x []complex128) {
	n := len(x)
	// Bit-reversal permutation.
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}

	// Butterfly stages.
	for length := 2; length <= n; length <<= 1 {
		ang := -2.0 * math.Pi / float64(length)
		wlen := complex(math.Cos(ang), math.Sin(ang))
		half := length >> 1
		for i := 0; i < n; i += length {
			w := complex(1, 0)
			for j := 0; j < half; j++ {
				u := x[i+j]
				v := x[i+j+half] * w
				x[i+j] = u + v
				x[i+j+half] = u - v
				w *= wlen
			}
		}
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
