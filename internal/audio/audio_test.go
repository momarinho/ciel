package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestRingBufferConcurrentReadWrite(t *testing.T) {
	rb := NewRingBuffer(4096)
	payload := bytes.Repeat([]byte("ciel-pcm"), 2048) // 16KB > 4KB capacity

	go func() {
		if _, err := rb.Write(payload); err != nil {
			t.Errorf("Write failed: %v", err)
		}
		rb.Close()
	}()

	got, err := io.ReadAll(rb)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %d bytes, want %d", len(got), len(payload))
	}
}

func TestSampleTapSnapshotOrder(t *testing.T) {
	tap := NewSampleTap(4)

	// Write 6 frames: [0, 1, 2, 3, 4, 5] * 1000 so the circular buffer wraps.
	pcm := make([]byte, 6*FrameBytes)
	for i := 0; i < 6; i++ {
		val := uint16(int16(i * 1000))
		binary.LittleEndian.PutUint16(pcm[i*4:i*4+2], val)
		binary.LittleEndian.PutUint16(pcm[i*4+2:i*4+4], val)
	}
	tap.WritePCM(pcm)

	got := make([]float64, 4)
	n := tap.Snapshot(got)
	if n != 4 {
		t.Fatalf("expected 4 samples, got %d", n)
	}

	// Expect the last 4 frames: 2000, 3000, 4000, 5000 normalized by 32768.
	for i, wantRaw := range []float64{2000, 3000, 4000, 5000} {
		want := wantRaw / 32768.0
		if math.Abs(got[i]-want) > 1e-6 {
			t.Fatalf("sample[%d] = %f, want %f", i, got[i], want)
		}
	}
}

func TestBuildFFmpegArgs(t *testing.T) {
	args := buildFFmpegArgs("track.flac", 95, 1.5)
	if !slices.Contains(args, "-ss") || !slices.Contains(args, "95") {
		t.Fatalf("expected -ss 95 in args: %v", args)
	}
	if !slices.Contains(args, "atempo=1.50") {
		t.Fatalf("expected atempo=1.50 in args: %v", args)
	}

	normal := buildFFmpegArgs("track.flac", 0, 1.0)
	if slices.Contains(normal, "-af") || slices.Contains(normal, "-ss") || slices.Contains(normal, "-reconnect") {
		t.Fatalf("unexpected -af, -ss, or -reconnect for default local playback: %v", normal)
	}

	httpArgs := buildFFmpegArgs("https://stream.example.com/lofi.mp3", 0, 1.0)
	for _, flag := range []string{"-timeout", "-reconnect", "-reconnect_streamed", "-reconnect_on_network_error", "-reconnect_max_retries", "-reconnect_delay_max", "-reconnect_delay_total_max"} {
		if !slices.Contains(httpArgs, flag) {
			t.Fatalf("expected %s flag for HTTP stream: %v", flag, httpArgs)
		}
	}
}

func TestDecoderCleanCancellation(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}

	ctx, cancel := context.WithCancel(context.Background())
	// Decode an infinite silent PCM stream via lavfi anullsrc.
	cmd := exec.Command("ffmpeg",
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo",
		"-f", "s16le", "-acodec", "pcm_s16le", "pipe:1",
	)
	cmd.SysProcAttr = nil
	_ = cmd

	// Use StartDecoder with a short synthetic test if ffmpeg supports lavfi.
	dec, err := StartDecoder(ctx, "/dev/zero", 0, 1.0, "")
	if err != nil {
		t.Fatalf("StartDecoder: %v", err)
	}

	cancel()
	done := make(chan struct{})
	go func() {
		_ = dec.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("decoder did not exit promptly after context cancel")
	}
}

func TestBuildFFmpegPipeArgs(t *testing.T) {
	args := buildFFmpegPipeArgs(30, 1.25)
	if !slices.Contains(args, "pipe:0") || !slices.Contains(args, "-ss") || !slices.Contains(args, "30") {
		t.Fatalf("expected pipe:0 and -ss 30 in pipe args: %v", args)
	}
	if !slices.Contains(args, "atempo=1.25") {
		t.Fatalf("expected atempo=1.25 in pipe args: %v", args)
	}
}

func TestBuildYouTubeArgsCookies(t *testing.T) {
	plain := buildYouTubeArgs("https://youtu.be/abc", "")
	if slices.Contains(plain, "--cookies-from-browser") {
		t.Fatalf("unexpected cookies flag without configured browser: %v", plain)
	}

	withCookies := buildYouTubeArgs("https://youtu.be/abc", " firefox ")
	idx := slices.Index(withCookies, "--cookies-from-browser")
	if idx < 0 || idx+1 >= len(withCookies) || withCookies[idx+1] != "firefox" {
		t.Fatalf("expected --cookies-from-browser firefox, got %v", withCookies)
	}
}

func TestTapReaderZeroBytesNoTrackEnd(t *testing.T) {
	var called atomic.Bool
	var bytesRead atomic.Int64
	tr := &tapReader{
		src:       bytes.NewReader(nil),
		tap:       NewSampleTap(64),
		bytesRead: &bytesRead,
		onEOF:     func() { called.Store(true) },
	}
	buf := make([]byte, 16)
	_, err := tr.Read(buf)
	if err != io.EOF {
		t.Fatalf("expected io.EOF, got %v", err)
	}
	if called.Load() {
		t.Fatalf("onEOF should not fire when 0 bytes were read")
	}
}
