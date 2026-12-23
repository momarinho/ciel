package audio

import (
	"math"
	"math/cmplx"
)

const FFTSize = 1024

// Frame is a single 60 FPS snapshot of frequency and waveform data for the TUI.
type Frame struct {
	Bars   []float64 // Normalized [0, 1] mono logarithmic spectrum bars
	Peaks  []float64 // Gravity-decaying mono peak caps [0, 1]
	BarsL  []float64 // Normalized [0, 1] left-channel spectrum bars
	BarsR  []float64 // Normalized [0, 1] right-channel spectrum bars
	PeaksL []float64 // Gravity-decaying left-channel peak caps [0, 1]
	PeaksR []float64 // Gravity-decaying right-channel peak caps [0, 1]
	Wave   []float64 // Time-domain mono waveform [-1, 1] for oscilloscope mode
	WaveL  []float64 // Time-domain left-channel waveform [-1, 1]
	WaveR  []float64 // Time-domain right-channel waveform [-1, 1]
	Bass   float64   // 40-250 Hz energy [0, 1]
	Mid    float64   // 250-2500 Hz energy [0, 1]
	High   float64   // 2500-16000 Hz energy [0, 1]
	RMS    float64   // Overall loudness [0, 1]
}

// AnalyzerConfig tunes cava-style smoothing and dynamics.
type AnalyzerConfig struct {
	NoiseReduction float64 // 0.0..0.95 temporal smoothing (default 0.77)
	Gravity        float64 // 0.2..3.0 fall speed multiplier (default 1.0)
	Sensitivity    float64 // 0.2..3.0 gain multiplier (default 1.0)
	Monstercat     bool    // Neighbor-cascading peak smoothing (default true)
}

func DefaultAnalyzerConfig() AnalyzerConfig {
	return AnalyzerConfig{
		NoiseReduction: 0.77,
		Gravity:        1.0,
		Sensitivity:    1.0,
		Monstercat:     true,
	}
}

func normalizeAnalyzerConfig(cfg AnalyzerConfig) AnalyzerConfig {
	if cfg.NoiseReduction < 0 {
		cfg.NoiseReduction = 0
	}
	if cfg.NoiseReduction > 0.95 {
		cfg.NoiseReduction = 0.95
	}
	if cfg.Gravity < 0.2 {
		cfg.Gravity = 0.2
	}
	if cfg.Gravity > 3.0 {
		cfg.Gravity = 3.0
	}
	if cfg.Sensitivity < 0.2 {
		cfg.Sensitivity = 0.2
	}
	if cfg.Sensitivity > 3.0 {
		cfg.Sensitivity = 3.0
	}
	return cfg
}

type channelState struct {
	mags    []float64
	rawBars []float64
	bars    []float64
	peaks   []float64
	peakVel []float64
}

func newChannelState() channelState {
	return channelState{mags: make([]float64, FFTSize/2)}
}

func (cs *channelState) resize(numBars int) {
	if len(cs.bars) != numBars {
		cs.rawBars = make([]float64, numBars)
		cs.bars = make([]float64, numBars)
		cs.peaks = make([]float64, numBars)
		cs.peakVel = make([]float64, numBars)
	}
}

type Analyzer struct {
	cfg    AnalyzerConfig
	window []float64
	fftBuf []complex128
	left   channelState
	right  channelState
}

func NewAnalyzer() *Analyzer {
	win := make([]float64, FFTSize)
	for i := range win {
		win[i] = 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(FFTSize-1)))
	}
	return &Analyzer{
		cfg:    DefaultAnalyzerConfig(),
		window: win,
		fftBuf: make([]complex128, FFTSize),
		left:   newChannelState(),
		right:  newChannelState(),
	}
}

func (a *Analyzer) SetConfig(cfg AnalyzerConfig) {
	a.cfg = normalizeAnalyzerConfig(cfg)
}

func (a *Analyzer) Config() AnalyzerConfig {
	return a.cfg
}

// Analyze processes mono PCM samples into smoothed spectrum bars and band energies.
func (a *Analyzer) Analyze(samples []float64, numBars int) Frame {
	return a.AnalyzeStereo(samples, samples, numBars)
}

// AnalyzeStereo processes left and right PCM channels into smoothed stereo spectrum bars.
func (a *Analyzer) AnalyzeStereo(left, right []float64, numBars int) Frame {
	if numBars < 4 {
		numBars = 4
	}
	a.left.resize(numBars)
	a.right.resize(numBars)

	rmsL := a.computeMagnitudes(left, a.left.mags)
	rmsR := a.computeMagnitudes(right, a.right.mags)
	rms := clamp01((rmsL + rmsR) * 0.5)

	a.processChannel(&a.left, numBars)
	a.processChannel(&a.right, numBars)

	barsL := make([]float64, numBars)
	barsR := make([]float64, numBars)
	peaksL := make([]float64, numBars)
	peaksR := make([]float64, numBars)
	bars := make([]float64, numBars)
	peaks := make([]float64, numBars)

	copy(barsL, a.left.bars)
	copy(barsR, a.right.bars)
	copy(peaksL, a.left.peaks)
	copy(peaksR, a.right.peaks)

	for i := 0; i < numBars; i++ {
		bars[i] = (barsL[i] + barsR[i]) * 0.5
		peaks[i] = (peaksL[i] + peaksR[i]) * 0.5
	}

	// Copy mono and stereo waveform slices for oscilloscope modes.
	waveLen := min(256, min(len(left), len(right)))
	if waveLen == 0 {
		waveLen = min(256, max(len(left), len(right)))
	}
	wave := make([]float64, waveLen)
	waveL := make([]float64, waveLen)
	waveR := make([]float64, waveLen)
	if waveLen > 0 {
		srcLen := max(len(left), len(right))
		step := float64(srcLen) / float64(waveLen)
		for i := range wave {
			idx := int(float64(i) * step)
			var l, r float64
			if idx < len(left) {
				l = left[idx]
			}
			if idx < len(right) {
				r = right[idx]
			}
			waveL[i] = l
			waveR[i] = r
			wave[i] = (l + r) * 0.5
		}
	}

	bass := (bandAvg(a.left.mags, 40, 250) + bandAvg(a.right.mags, 40, 250)) * 0.5
	mid := (bandAvg(a.left.mags, 250, 2500) + bandAvg(a.right.mags, 250, 2500)) * 0.5
	high := (bandAvg(a.left.mags, 2500, 16000) + bandAvg(a.right.mags, 2500, 16000)) * 0.5

	return Frame{
		Bars:   bars,
		Peaks:  peaks,
		BarsL:  barsL,
		BarsR:  barsR,
		PeaksL: peaksL,
		PeaksR: peaksR,
		Wave:   wave,
		WaveL:  waveL,
		WaveR:  waveR,
		Bass:   clamp01(bass),
		Mid:    clamp01(mid),
		High:   clamp01(high),
		RMS:    rms,
	}
}

func (a *Analyzer) computeMagnitudes(samples []float64, mags []float64) float64 {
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
		mags[i] = clamp01((db + 65.0) / 60.0)
	}
	return rms
}

func (a *Analyzer) processChannel(cs *channelState, numBars int) {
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
			if cs.mags[k] > peak {
				peak = cs.mags[k]
			}
		}
		cs.rawBars[b] = clamp01(peak * a.cfg.Sensitivity)
	}

	if a.cfg.Monstercat {
		applyMonstercat(cs.rawBars)
	}

	// Cava-style integral smoothing / noise reduction and gravity fall.
	nr := a.cfg.NoiseReduction
	decayFactor := clamp01(nr)
	fallStep := 0.018 * a.cfg.Gravity
	peakGrav := 0.0025 * a.cfg.Gravity

	for b := 0; b < numBars; b++ {
		target := cs.rawBars[b]
		prev := cs.bars[b]

		if target > prev {
			attack := 1.0 - decayFactor*0.45
			cs.bars[b] = prev*(1.0-attack) + target*attack
		} else {
			// Blend smooth integral decay with gravity-controlled drop.
			smoothed := prev*decayFactor + target*(1.0-decayFactor)
			if smoothed < prev-fallStep {
				smoothed = prev - fallStep
			}
			if smoothed < target {
				smoothed = target
			}
			cs.bars[b] = clamp01(smoothed)
		}

		// Gravity-based peak caps.
		if cs.bars[b] >= cs.peaks[b] {
			cs.peaks[b] = cs.bars[b]
			cs.peakVel[b] = 0
		} else {
			cs.peakVel[b] += peakGrav
			cs.peaks[b] -= cs.peakVel[b]
			if cs.peaks[b] < cs.bars[b] {
				cs.peaks[b] = cs.bars[b]
			}
		}
	}
}

// applyMonstercat smooths sharp spikes into neighboring bars using exponential falloff.
func applyMonstercat(bars []float64) {
	n := len(bars)
	if n < 2 {
		return
	}
	const k = 1.5
	// Left-to-right pass
	for i := 1; i < n; i++ {
		m := bars[i-1] / k
		if m > bars[i] {
			bars[i] = m
		}
	}
	// Right-to-left pass
	for i := n - 2; i >= 0; i-- {
		m := bars[i+1] / k
		if m > bars[i] {
			bars[i] = m
		}
	}
}

func bandAvg(mags []float64, f0, f1 float64) float64 {
	nyquist := float64(SampleRate) / 2.0
	halfN := float64(FFTSize / 2)
	lo := max(1, int(f0/nyquist*halfN))
	hi := min(FFTSize/2-1, max(lo, int(f1/nyquist*halfN)))

	var sum float64
	for i := lo; i <= hi; i++ {
		sum += mags[i]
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
