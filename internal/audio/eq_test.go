package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func makeStereoSinePCM(freq float64, amp float64, frames int) []byte {
	pcm := make([]byte, frames*FrameBytes)
	for i := 0; i < frames; i++ {
		s := int16(amp * 32767.0 * math.Sin(2.0*math.Pi*freq*float64(i)/float64(SampleRate)))
		off := i * FrameBytes
		binary.LittleEndian.PutUint16(pcm[off:off+2], uint16(s))
		binary.LittleEndian.PutUint16(pcm[off+2:off+4], uint16(s))
	}
	return pcm
}

func pcmRMS(pcm []byte) float64 {
	frames := len(pcm) / FrameBytes
	if frames == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < frames; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i*FrameBytes:i*FrameBytes+2]))) / 32768.0
		sum += v * v
	}
	return math.Sqrt(sum / float64(frames))
}

func TestEqualizerBoostAndCut(t *testing.T) {
	eq := NewEqualizer()

	// 1 kHz tone should be boosted when 1k band (index 5) is +9 dB and cut when -9 dB.
	orig := makeStereoSinePCM(1000, 0.25, 2048)
	origRMS := pcmRMS(orig)

	boosted := append([]byte(nil), orig...)
	var boostBands [EQBandCount]float64
	boostBands[5] = 9
	eq.Set(true, boostBands)
	eq.ProcessPCM(boosted)
	boostRMS := pcmRMS(boosted)
	if boostRMS <= origRMS*1.5 {
		t.Fatalf("expected +9dB at 1kHz to boost RMS: orig=%.4f boost=%.4f", origRMS, boostRMS)
	}

	eq.ResetState()
	cut := append([]byte(nil), orig...)
	var cutBands [EQBandCount]float64
	cutBands[5] = -9
	eq.Set(true, cutBands)
	eq.ProcessPCM(cut)
	cutRMS := pcmRMS(cut)
	if cutRMS >= origRMS*0.7 {
		t.Fatalf("expected -9dB at 1kHz to cut RMS: orig=%.4f cut=%.4f", origRMS, cutRMS)
	}

	// Disabled EQ must be a strict no-op.
	eq.Set(false, boostBands)
	bypass := append([]byte(nil), orig...)
	eq.ProcessPCM(bypass)
	if pcmRMS(bypass) != origRMS {
		t.Fatalf("expected disabled EQ to leave PCM unchanged")
	}

	// Presets sanity check.
	if _, ok := EQPresetBands("lofi-warm"); !ok {
		t.Fatalf("expected lofi-warm preset to exist")
	}
}
