package audio

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/oto/v3"
)

type State int

const (
	StateStopped State = iota
	StatePlaying
	StatePaused
	StateMonitor
)

func (s State) String() string {
	switch s {
	case StatePlaying:
		return "playing"
	case StatePaused:
		return "paused"
	case StateMonitor:
		return "monitor"
	default:
		return "stopped"
	}
}

type Status struct {
	State       State
	Source      string
	PositionSec float64
	Speed       float64
	Volume      float64
	BufferFill  float64
}

type Player struct {
	mu         sync.Mutex
	otoCtx     *oto.Context
	otoPlayer  *oto.Player
	ring       *RingBuffer
	tap        *SampleTap
	decoder    *Decoder
	monitor    *Monitor
	cancel     context.CancelFunc
	onTrackEnd func()

	state      State
	source     string
	basePosSec float64
	bytesRead  atomic.Int64
	speed      float64
	volume     float64
}

func NewPlayer(onTrackEnd func()) (*Player, error) {
	op := &oto.NewContextOptions{
		SampleRate:   SampleRate,
		ChannelCount: Channels,
		Format:       oto.FormatSignedInt16LE,
	}
	otoCtx, readyChan, err := oto.NewContext(op)
	if err != nil {
		return nil, fmt.Errorf("init oto audio context: %w", err)
	}
	<-readyChan

	return &Player{
		otoCtx:     otoCtx,
		tap:        NewSampleTap(2048),
		speed:      1.0,
		volume:     1.0,
		onTrackEnd: onTrackEnd,
	}, nil
}

func (p *Player) Tap() *SampleTap {
	return p.tap
}

func (p *Player) Play(source string, startSec int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startLocked(source, startSec, p.speed)
}

func (p *Player) Seek(posSec int) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.source == "" || p.state == StateMonitor {
		return nil
	}
	if posSec < 0 {
		posSec = 0
	}
	wasPaused := p.state == StatePaused
	if err := p.startLocked(p.source, posSec, p.speed); err != nil {
		return err
	}
	if wasPaused {
		p.otoPlayer.Pause()
		p.state = StatePaused
	}
	return nil
}

func (p *Player) SetSpeed(speed float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	speed = ClampSpeed(speed)
	p.speed = speed
	if p.source == "" || (p.state != StatePlaying && p.state != StatePaused) {
		return nil
	}

	pos := int(p.positionLocked())
	wasPaused := p.state == StatePaused
	if err := p.startLocked(p.source, pos, speed); err != nil {
		return err
	}
	if wasPaused {
		p.otoPlayer.Pause()
		p.state = StatePaused
	}
	return nil
}

func (p *Player) TogglePause() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.otoPlayer == nil {
		return
	}
	switch p.state {
	case StatePlaying:
		p.otoPlayer.Pause()
		p.state = StatePaused
		p.tap.Clear()
	case StatePaused:
		p.otoPlayer.Play()
		p.state = StatePlaying
	}
}

func (p *Player) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.mu.Lock()
	p.volume = v
	if p.otoPlayer != nil {
		p.otoPlayer.SetVolume(v)
	}
	p.mu.Unlock()
}

// StartSystemMonitor stops playback and routes system audio into the visualizer tap.
func (p *Player) StartSystemMonitor() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stopLocked()

	ctx, cancel := context.WithCancel(context.Background())
	mon, err := StartMonitor(ctx, p.tap)
	if err != nil {
		cancel()
		return err
	}

	p.cancel = cancel
	p.monitor = mon
	p.state = StateMonitor
	return nil
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()

	fill := 0.0
	if p.ring != nil {
		fill = p.ring.FillRatio()
	}
	return Status{
		State:       p.state,
		Source:      p.source,
		PositionSec: p.positionLocked(),
		Speed:       p.speed,
		Volume:      p.volume,
		BufferFill:  fill,
	}
}

func (p *Player) positionLocked() float64 {
	elapsed := (float64(p.bytesRead.Load()) / float64(BytesPerSecond)) * p.speed
	return p.basePosSec + elapsed
}

func (p *Player) startLocked(source string, startSec int, speed float64) error {
	p.stopLocked()

	ctx, cancel := context.WithCancel(context.Background())
	dec, err := StartDecoder(ctx, source, startSec, speed)
	if err != nil {
		cancel()
		return err
	}

	// ~1.5 seconds of PCM buffer keeps playback smooth across brief I/O jitter.
	ring := NewRingBuffer(BytesPerSecond * 3 / 2)
	p.bytesRead.Store(0)

	reader := &tapReader{
		src:       ring,
		tap:       p.tap,
		bytesRead: &p.bytesRead,
		onEOF: func() {
			if ctx.Err() == nil && p.onTrackEnd != nil {
				go p.onTrackEnd()
			}
		},
	}

	otoPlayer := p.otoCtx.NewPlayer(reader)
	otoPlayer.SetVolume(p.volume)
	otoPlayer.Play()

	p.cancel = cancel
	p.decoder = dec
	p.ring = ring
	p.otoPlayer = otoPlayer
	p.source = source
	p.basePosSec = float64(startSec)
	p.state = StatePlaying

	go func() {
		buf := make([]byte, 8192)
		for {
			n, err := dec.Stdout().Read(buf)
			if n > 0 {
				if _, wErr := ring.Write(buf[:n]); wErr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		ring.Close()
	}()

	return nil
}

func (p *Player) stopLocked() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if p.ring != nil {
		p.ring.Close()
		p.ring = nil
	}
	if p.otoPlayer != nil {
		_ = p.otoPlayer.Close()
		p.otoPlayer = nil
	}
	if p.decoder != nil {
		_ = p.decoder.Close()
		p.decoder = nil
	}
	if p.monitor != nil {
		_ = p.monitor.Close()
		p.monitor = nil
	}
	p.tap.Clear()
	p.state = StateStopped
}

// tapReader feeds PCM to oto while updating playback byte count and visualizer tap.
type tapReader struct {
	src       io.Reader
	tap       *SampleTap
	bytesRead *atomic.Int64
	onEOF     func()
	eofOnce   sync.Once
}

func (t *tapReader) Read(p []byte) (int, error) {
	n, err := t.src.Read(p)
	if n > 0 {
		t.bytesRead.Add(int64(n))
		t.tap.WritePCM(p[:n])
	}
	if err == io.EOF && t.bytesRead.Load() > 0 {
		t.eofOnce.Do(func() {
			if t.onEOF != nil {
				t.onEOF()
			}
		})
	}
	return n, err
}
