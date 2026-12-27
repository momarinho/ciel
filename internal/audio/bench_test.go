package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func syntheticStereoWave(n int) ([]float64, []float64) {
	left := make([]float64, n)
	right := make([]float64, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(SampleRate)
		left[i] = 0.5*math.Sin(2*math.Pi*110*t) + 0.3*math.Sin(2*math.Pi*440*t) + 0.2*math.Sin(2*math.Pi*2000*t)
		right[i] = 0.5*math.Sin(2*math.Pi*220*t) + 0.3*math.Sin(2*math.Pi*880*t) + 0.2*math.Sin(2*math.Pi*4000*t)
	}
	return left, right
}

func syntheticStereoPCM(frames int) []byte {
	buf := make([]byte, frames*FrameBytes)
	for i := 0; i < frames; i++ {
		t := float64(i) / float64(SampleRate)
		l := int16(16000 * (0.6*math.Sin(2*math.Pi*180*t) + 0.4*math.Sin(2*math.Pi*3200*t)))
		r := int16(16000 * (0.6*math.Sin(2*math.Pi*240*t) + 0.4*math.Sin(2*math.Pi*4800*t)))
		off := i * FrameBytes
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(l))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(r))
	}
	return buf
}

func BenchmarkAnalyzeStereoFFT(b *testing.B) {
	analyzer := NewAnalyzer()
	analyzer.SetConfig(AnalyzerConfig{
		NoiseReduction: 0.77,
		Gravity:        1.0,
		Sensitivity:    1.0,
		Monstercat:     true,
	})
	left, right := syntheticStereoWave(FFTSize)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = analyzer.AnalyzeStereo(left, right, 48)
	}
}

func BenchmarkBiquadEQ10Band(b *testing.B) {
	eq := NewEqualizer()
	bands, _ := EQPresetBands("rock")
	eq.Set(true, bands)
	pcm := syntheticStereoPCM(1024) // 4096 bytes (~23.2 ms @ 44.1 kHz stereo s16le)
	b.SetBytes(int64(len(pcm)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eq.ProcessPCM(pcm)
	}
}

func BenchmarkRingBufferWriteRead(b *testing.B) {
	rb := NewRingBuffer(64 * 1024)
	src := make([]byte, 4096)
	dst := make([]byte, 4096)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := rb.Write(src); err != nil {
			b.Fatal(err)
		}
		if _, err := rb.Read(dst); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSampleTapWriteAndSnapshot(b *testing.B) {
	tap := NewSampleTap(FFTSize)
	pcm := syntheticStereoPCM(512)
	dstL := make([]float64, FFTSize)
	dstR := make([]float64, FFTSize)
	b.SetBytes(int64(len(pcm)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tap.WritePCM(pcm)
		_ = tap.SnapshotStereo(dstL, dstR)
	}
}
