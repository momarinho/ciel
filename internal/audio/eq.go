package audio

import (
	"encoding/binary"
	"math"
	"sync"
)

const EQBandCount = 10

var EQBandFreqs = [EQBandCount]float64{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}
var EQBandLabels = [EQBandCount]string{"31", "62", "125", "250", "500", "1k", "2k", "4k", "8k", "16k"}

type EQPreset struct {
	Name  string
	Bands [EQBandCount]float64
}

var EQPresets = []EQPreset{
	{Name: "flat", Bands: [EQBandCount]float64{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	{Name: "lofi-warm", Bands: [EQBandCount]float64{2, 3, 2, 1, 0, -1, -2, -3, -4, -4}},
	{Name: "bass-boost", Bands: [EQBandCount]float64{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}},
	{Name: "vocal", Bands: [EQBandCount]float64{-2, -2, -1, 1, 3, 4, 3, 1, 0, -1}},
	{Name: "podcast", Bands: [EQBandCount]float64{-3, -3, -2, 1, 4, 5, 4, 2, 0, -2}},
	{Name: "rock", Bands: [EQBandCount]float64{4, 3, 1, -1, -2, -1, 1, 3, 4, 4}},
	{Name: "power-metal", Bands: [EQBandCount]float64{4, 3, 2, -1, -2, 1, 3, 4, 4, 3}},
	{Name: "metal", Bands: [EQBandCount]float64{5, 4, 2, -2, -3, -1, 2, 4, 4, 3}},
	{Name: "electronic", Bands: [EQBandCount]float64{5, 4, 2, 0, -1, 1, 2, 3, 4, 4}},
	{Name: "hip-hop", Bands: [EQBandCount]float64{6, 5, 3, 1, -1, -1, 1, 1, 2, 3}},
	{Name: "jazz", Bands: [EQBandCount]float64{3, 2, 1, 2, -1, -1, 0, 1, 2, 3}},
	{Name: "classical", Bands: [EQBandCount]float64{3, 2, 1, 0, 0, 0, -1, 1, 2, 3}},
	{Name: "acoustic", Bands: [EQBandCount]float64{3, 2, 1, 1, 2, 2, 3, 3, 2, 1}},
	{Name: "v-shape", Bands: [EQBandCount]float64{5, 4, 2, -1, -3, -3, -1, 2, 4, 5}},
	{Name: "late-night", Bands: [EQBandCount]float64{1, 2, 1, 0, -1, -1, -2, -3, -3, -4}},
}

func EQPresetBands(name string) ([EQBandCount]float64, bool) {
	for _, p := range EQPresets {
		if p.Name == name {
			return p.Bands, true
		}
	}
	return [EQBandCount]float64{}, false
}

type biquadCoeffs struct {
	b0, b1, b2 float64
	a1, a2     float64
}

type biquadState struct {
	z1, z2 float64
}

func (s *biquadState) process(x float64, c biquadCoeffs) float64 {
	// Transposed Direct Form II for numerical stability.
	y := c.b0*x + s.z1
	s.z1 = c.b1*x - c.a1*y + s.z2
	s.z2 = c.b2*x - c.a2*y
	return y
}

// Equalizer applies a 10-band real-time biquad filter bank to stereo s16le PCM.
type Equalizer struct {
	mu      sync.RWMutex
	enabled bool
	bands   [EQBandCount]float64
	coeffs  [EQBandCount]biquadCoeffs
	left    [EQBandCount]biquadState
	right   [EQBandCount]biquadState
}

func NewEqualizer() *Equalizer {
	eq := &Equalizer{}
	eq.recomputeLocked()
	return eq
}

func (e *Equalizer) Set(enabled bool, bands [EQBandCount]float64) {
	for i := range bands {
		if bands[i] < -12 {
			bands[i] = -12
		}
		if bands[i] > 12 {
			bands[i] = 12
		}
	}
	e.mu.Lock()
	e.enabled = enabled
	e.bands = bands
	e.recomputeLocked()
	e.mu.Unlock()
}

func (e *Equalizer) ResetState() {
	e.mu.Lock()
	e.left = [EQBandCount]biquadState{}
	e.right = [EQBandCount]biquadState{}
	e.mu.Unlock()
}

func (e *Equalizer) State() (bool, [EQBandCount]float64) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.enabled, e.bands
}

func (e *Equalizer) recomputeLocked() {
	for i, freq := range EQBandFreqs {
		gain := e.bands[i]
		switch i {
		case 0:
			e.coeffs[i] = lowShelfCoeffs(freq, gain, float64(SampleRate))
		case EQBandCount - 1:
			e.coeffs[i] = highShelfCoeffs(freq, gain, float64(SampleRate))
		default:
			e.coeffs[i] = peakingCoeffs(freq, 1.41, gain, float64(SampleRate))
		}
	}
}

// ProcessPCM filters interleaved stereo s16le PCM bytes in-place.
func (e *Equalizer) ProcessPCM(pcm []byte) {
	if e == nil {
		return
	}
	frames := len(pcm) / FrameBytes
	if frames == 0 {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.enabled {
		return
	}

	// Skip processing entirely when every band is effectively flat.
	allFlat := true
	for _, g := range e.bands {
		if math.Abs(g) > 1e-3 {
			allFlat = false
			break
		}
	}
	if allFlat {
		return
	}

	for i := 0; i < frames; i++ {
		off := i * FrameBytes
		l := float64(int16(binary.LittleEndian.Uint16(pcm[off:off+2]))) / 32768.0
		r := float64(int16(binary.LittleEndian.Uint16(pcm[off+2:off+4]))) / 32768.0

		for b := 0; b < EQBandCount; b++ {
			c := e.coeffs[b]
			l = e.left[b].process(l, c)
			r = e.right[b].process(r, c)
		}

		// Clamp cleanly to s16le bounds to prevent wraparound distortion.
		binary.LittleEndian.PutUint16(pcm[off:off+2], uint16(clampInt16(l*32768.0)))
		binary.LittleEndian.PutUint16(pcm[off+2:off+4], uint16(clampInt16(r*32768.0)))
	}
}

func clampInt16(v float64) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

func peakingCoeffs(freq, q, gainDB, sampleRate float64) biquadCoeffs {
	a := math.Pow(10, gainDB/40.0)
	w0 := 2.0 * math.Pi * freq / sampleRate
	cosW0 := math.Cos(w0)
	alpha := math.Sin(w0) / (2.0 * q)

	b0 := 1.0 + alpha*a
	b1 := -2.0 * cosW0
	b2 := 1.0 - alpha*a
	a0 := 1.0 + alpha/a
	a1 := -2.0 * cosW0
	a2 := 1.0 - alpha/a

	return biquadCoeffs{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

func lowShelfCoeffs(freq, gainDB, sampleRate float64) biquadCoeffs {
	a := math.Pow(10, gainDB/40.0)
	w0 := 2.0 * math.Pi * freq / sampleRate
	cosW0 := math.Cos(w0)
	sinW0 := math.Sin(w0)
	alpha := sinW0 / 2.0 * math.Sqrt(2.0)
	twoSqrtAAlpha := 2.0 * math.Sqrt(a) * alpha

	b0 := a * ((a + 1) - (a-1)*cosW0 + twoSqrtAAlpha)
	b1 := 2 * a * ((a - 1) - (a+1)*cosW0)
	b2 := a * ((a + 1) - (a-1)*cosW0 - twoSqrtAAlpha)
	a0 := (a + 1) + (a-1)*cosW0 + twoSqrtAAlpha
	a1 := -2 * ((a - 1) + (a+1)*cosW0)
	a2 := (a + 1) + (a-1)*cosW0 - twoSqrtAAlpha

	return biquadCoeffs{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

func highShelfCoeffs(freq, gainDB, sampleRate float64) biquadCoeffs {
	a := math.Pow(10, gainDB/40.0)
	w0 := 2.0 * math.Pi * freq / sampleRate
	cosW0 := math.Cos(w0)
	sinW0 := math.Sin(w0)
	alpha := sinW0 / 2.0 * math.Sqrt(2.0)
	twoSqrtAAlpha := 2.0 * math.Sqrt(a) * alpha

	b0 := a * ((a + 1) + (a-1)*cosW0 + twoSqrtAAlpha)
	b1 := -2 * a * ((a - 1) + (a+1)*cosW0)
	b2 := a * ((a + 1) + (a-1)*cosW0 - twoSqrtAAlpha)
	a0 := (a + 1) - (a-1)*cosW0 + twoSqrtAAlpha
	a1 := 2 * ((a - 1) - (a+1)*cosW0)
	a2 := (a + 1) - (a-1)*cosW0 - twoSqrtAAlpha

	return biquadCoeffs{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}
