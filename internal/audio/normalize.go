package audio

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"sync"
)

type NormalizeConfig struct {
	Enabled  bool
	Mode     string  // track | album | rms
	PreampDB float64 // -12..+12 dB
	Limiter  bool
}

func DefaultNormalizeConfig() NormalizeConfig {
	return NormalizeConfig{
		Enabled:  false,
		Mode:     "track",
		PreampDB: 0.0,
		Limiter:  true,
	}
}

// Normalizer applies ReplayGain / preamp / gentle RMS auto-leveling with optional soft limiting.
type Normalizer struct {
	mu          sync.RWMutex
	cfg         NormalizeConfig
	replayGain  ReplayGain
	trackGainDB float64
	rmsEnv      float64
}

// ReplayGain carries optional per-track and per-album gain values.
type ReplayGain struct {
	TrackDB  float64
	AlbumDB  float64
	HasTrack bool
	HasAlbum bool
}

func NewNormalizer() *Normalizer {
	return &Normalizer{cfg: DefaultNormalizeConfig()}
}

func (n *Normalizer) SetConfig(cfg NormalizeConfig) {
	if cfg.PreampDB < -12 {
		cfg.PreampDB = -12
	}
	if cfg.PreampDB > 12 {
		cfg.PreampDB = 12
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Mode)) {
	case "track", "album", "rms":
		cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	default:
		cfg.Mode = "track"
	}
	n.mu.Lock()
	n.cfg = cfg
	n.mu.Unlock()
}

func (n *Normalizer) SetTrackGainDB(gainDB float64) {
	n.SetReplayGain(ReplayGain{TrackDB: gainDB, HasTrack: true})
}

// SetReplayGain stores the ReplayGain metadata for the current track.
func (n *Normalizer) SetReplayGain(g ReplayGain) {
	g.TrackDB = clampGainDB(g.TrackDB)
	g.AlbumDB = clampGainDB(g.AlbumDB)
	n.mu.Lock()
	n.replayGain = g
	n.trackGainDB = 0
	n.rmsEnv = 0
	n.mu.Unlock()
}

func clampGainDB(gainDB float64) float64 {
	if gainDB < -20 {
		gainDB = -20
	}
	if gainDB > 20 {
		gainDB = 20
	}
	return gainDB
}

func (n *Normalizer) ResetTrack() {
	n.mu.Lock()
	n.replayGain = ReplayGain{}
	n.trackGainDB = 0
	n.rmsEnv = 0
	n.mu.Unlock()
}

// ParseReplayGainDB parses strings such as "-6.50 dB" or "+2.1 dB".
func ParseReplayGainDB(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimSuffix(s, "db")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// ProcessPCM normalizes interleaved stereo s16le PCM bytes in-place.
func (n *Normalizer) ProcessPCM(pcm []byte) {
	if n == nil {
		return
	}
	frames := len(pcm) / FrameBytes
	if frames == 0 {
		return
	}

	n.mu.Lock()
	cfg := n.cfg
	rg := n.replayGain
	env := n.rmsEnv
	n.mu.Unlock()

	if !cfg.Enabled {
		return
	}

	gainDB := 0.0
	hasGain := false
	switch cfg.Mode {
	case "album":
		if rg.HasAlbum {
			gainDB, hasGain = rg.AlbumDB, true
		} else if rg.HasTrack {
			gainDB, hasGain = rg.TrackDB, true
		}
	case "track":
		if rg.HasTrack {
			gainDB, hasGain = rg.TrackDB, true
		}
	}
	gainLin := math.Pow(10, (cfg.PreampDB+gainDB)/20.0)

	// Gentle RMS AGC when in rms mode or no track ReplayGain tag is set.
	if cfg.Mode == "rms" || !hasGain {
		var sumSq float64
		for i := 0; i < frames; i++ {
			off := i * FrameBytes
			l := float64(int16(binary.LittleEndian.Uint16(pcm[off:off+2]))) / 32768.0
			r := float64(int16(binary.LittleEndian.Uint16(pcm[off+2:off+4]))) / 32768.0
			sumSq += (l*l + r*r) * 0.5
		}
		rms := math.Sqrt(sumSq / float64(frames))
		if rms > 0.005 {
			if env == 0 {
				env = rms
			} else {
				// Slow envelope smoothing so transients keep their punch.
				env = env*0.92 + rms*0.08
			}
			const targetRMS = 0.22 // ~ -13 dBFS comfortable level
			agc := targetRMS / env
			if agc < 0.25 {
				agc = 0.25
			}
			if agc > 2.5 {
				agc = 2.5
			}
			gainLin *= agc
		}
		n.mu.Lock()
		n.rmsEnv = env
		n.mu.Unlock()
	}

	for i := 0; i < frames; i++ {
		off := i * FrameBytes
		l := (float64(int16(binary.LittleEndian.Uint16(pcm[off:off+2]))) / 32768.0) * gainLin
		r := (float64(int16(binary.LittleEndian.Uint16(pcm[off+2:off+4]))) / 32768.0) * gainLin

		if cfg.Limiter {
			l = softLimit(l)
			r = softLimit(r)
		}
		binary.LittleEndian.PutUint16(pcm[off:off+2], uint16(clampInt16(l*32768.0)))
		binary.LittleEndian.PutUint16(pcm[off+2:off+4], uint16(clampInt16(r*32768.0)))
	}
}

// softLimit gently compresses peaks approaching full-scale instead of hard clipping.
func softLimit(x float64) float64 {
	if x > 0.85 {
		return 0.85 + 0.15*math.Tanh((x-0.85)/0.15)
	}
	if x < -0.85 {
		return -0.85 + 0.15*math.Tanh((x+0.85)/0.15)
	}
	return x
}

// mixCrossfadePCM blends outgoing PCM (fade-out) and incoming PCM (fade-in) in-place.
// t in [0, 1] represents progress through the crossfade (0 = all out, 1 = all in).
func mixCrossfadePCM(outPCM, inPCM []byte, t float64) {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	frames := min(len(outPCM), len(inPCM)) / FrameBytes
	// Equal-power fade curve keeps perceived loudness steady across the overlap.
	gainOut := math.Cos(t * math.Pi * 0.5)
	gainIn := math.Sin(t * math.Pi * 0.5)
	for i := 0; i < frames; i++ {
		off := i * FrameBytes
		l1 := float64(int16(binary.LittleEndian.Uint16(outPCM[off:off+2]))) / 32768.0
		r1 := float64(int16(binary.LittleEndian.Uint16(outPCM[off+2:off+4]))) / 32768.0
		l2 := float64(int16(binary.LittleEndian.Uint16(inPCM[off:off+2]))) / 32768.0
		r2 := float64(int16(binary.LittleEndian.Uint16(inPCM[off+2:off+4]))) / 32768.0

		l := softLimit(l1*gainOut + l2*gainIn)
		r := softLimit(r1*gainOut + r2*gainIn)
		binary.LittleEndian.PutUint16(outPCM[off:off+2], uint16(clampInt16(l*32768.0)))
		binary.LittleEndian.PutUint16(outPCM[off+2:off+4], uint16(clampInt16(r*32768.0)))
	}
}
