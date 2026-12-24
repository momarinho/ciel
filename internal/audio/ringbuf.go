package audio

import (
	"encoding/binary"
	"io"
	"sync"
)

const (
	SampleRate     = 44100
	Channels       = 2
	BytesPerSample = 2 // signed 16-bit little-endian (s16le)
	FrameBytes     = Channels * BytesPerSample
	BytesPerSecond = SampleRate * FrameBytes // 176,400 bytes/sec
)

// RingBuffer is a bounded, thread-safe PCM byte stream between ffmpeg and oto.
type RingBuffer struct {
	buf      []byte
	head     int
	tail     int
	count    int
	closed   bool
	mu       sync.Mutex
	notEmpty *sync.Cond
	notFull  *sync.Cond
}

func NewRingBuffer(capacity int) *RingBuffer {
	if capacity < FrameBytes*256 {
		capacity = FrameBytes * 256
	}
	rb := &RingBuffer{buf: make([]byte, capacity)}
	rb.notEmpty = sync.NewCond(&rb.mu)
	rb.notFull = sync.NewCond(&rb.mu)
	return rb
}

func (r *RingBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	written := 0
	for written < len(p) {
		for r.count == len(r.buf) && !r.closed {
			r.notFull.Wait()
		}
		if r.closed {
			return written, io.ErrClosedPipe
		}

		space := len(r.buf) - r.count
		n := min(len(p)-written, space)

		first := min(n, len(r.buf)-r.tail)
		copy(r.buf[r.tail:r.tail+first], p[written:written+first])
		if n > first {
			copy(r.buf[0:n-first], p[written+first:written+n])
		}

		r.tail = (r.tail + n) % len(r.buf)
		r.count += n
		written += n
		r.notEmpty.Signal()
	}
	return written, nil
}

func (r *RingBuffer) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for r.count == 0 && !r.closed {
		r.notEmpty.Wait()
	}
	if r.count == 0 && r.closed {
		return 0, io.EOF
	}

	n := min(len(p), r.count)
	first := min(n, len(r.buf)-r.head)
	copy(p[:first], r.buf[r.head:r.head+first])
	if n > first {
		copy(p[first:n], r.buf[0:n-first])
	}

	r.head = (r.head + n) % len(r.buf)
	r.count -= n
	r.notFull.Signal()
	return n, nil
}

// Close marks EOF and unblocks any waiting readers or writers.
func (r *RingBuffer) Close() {
	r.mu.Lock()
	r.closed = true
	r.notEmpty.Broadcast()
	r.notFull.Broadcast()
	r.mu.Unlock()
}

func (r *RingBuffer) FillRatio() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) == 0 {
		return 0
	}
	return float64(r.count) / float64(len(r.buf))
}

func (r *RingBuffer) IsClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// SampleTap stores the latest stereo PCM samples in [-1, 1] for non-blocking FFT reads.
type SampleTap struct {
	mu    sync.Mutex
	left  []float64
	right []float64
	pos   int
}

func NewSampleTap(size int) *SampleTap {
	if size <= 0 {
		size = 2048
	}
	return &SampleTap{
		left:  make([]float64, size),
		right: make([]float64, size),
	}
}

// WritePCM stores normalized stereo s16le samples in [-1, 1].
func (t *SampleTap) WritePCM(pcm []byte) {
	frames := len(pcm) / FrameBytes
	if frames == 0 {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	n := len(t.left)
	for i := 0; i < frames; i++ {
		off := i * FrameBytes
		left := int16(binary.LittleEndian.Uint16(pcm[off : off+2]))
		right := int16(binary.LittleEndian.Uint16(pcm[off+2 : off+4]))

		t.left[t.pos] = float64(left) / 32768.0
		t.right[t.pos] = float64(right) / 32768.0
		t.pos = (t.pos + 1) % n
	}
}

// Snapshot copies the most recent mono-downmixed samples in chronological order into dst.
func (t *SampleTap) Snapshot(dst []float64) int {
	t.mu.Lock()
	defer t.mu.Unlock()

	bufLen := len(t.left)
	n := min(len(dst), bufLen)
	start := (t.pos - n + bufLen) % bufLen

	for i := 0; i < n; i++ {
		idx := (start + i) % bufLen
		dst[i] = (t.left[idx] + t.right[idx]) * 0.5
	}
	return n
}

// SnapshotStereo copies the most recent left and right channel samples in chronological order.
func (t *SampleTap) SnapshotStereo(dstL, dstR []float64) int {
	t.mu.Lock()
	defer t.mu.Unlock()

	bufLen := len(t.left)
	n := min(min(len(dstL), len(dstR)), bufLen)
	start := (t.pos - n + bufLen) % bufLen

	first := min(n, bufLen-start)
	copy(dstL[:first], t.left[start:start+first])
	copy(dstR[:first], t.right[start:start+first])
	if n > first {
		copy(dstL[first:n], t.left[0:n-first])
		copy(dstR[first:n], t.right[0:n-first])
	}
	return n
}

func (t *SampleTap) Clear() {
	t.mu.Lock()
	clear(t.left)
	clear(t.right)
	t.pos = 0
	t.mu.Unlock()
}
