package audio

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	Stalled     bool
}

type Player struct {
	mu             sync.Mutex
	otoCtx         *oto.Context
	otoPlayer      *oto.Player
	ring           *RingBuffer
	tap            *SampleTap
	eq             *Equalizer
	norm           *Normalizer
	decoder        *Decoder
	monitor        *Monitor
	pauseMon       *Monitor
	pauseMonCancel context.CancelFunc
	autoMonitor    bool
	activeReader   *tapReader
	cancel         context.CancelFunc
	onTrackEnd     func()
	replayGain     ReplayGain

	// Gapless / crossfade pre-buffered next track state.
	crossfadeSec   int
	youtubeCookies string
	preloadSource  string
	preloadSpeed   float64
	preloadRing    *RingBuffer
	preloadDecoder *Decoder
	preloadCtx     context.Context
	preloadCancel  context.CancelFunc

	state      State
	source     string
	basePosSec float64
	bytesRead  atomic.Int64
	lastDataAt atomic.Int64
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
		eq:         NewEqualizer(),
		norm:       NewNormalizer(),
		speed:      1.0,
		volume:     1.0,
		onTrackEnd: onTrackEnd,
	}, nil
}

func (p *Player) Tap() *SampleTap {
	return p.tap
}

func (p *Player) SetEQ(enabled bool, bands [EQBandCount]float64) {
	if p.eq != nil {
		p.eq.Set(enabled, bands)
	}
}

func (p *Player) SetNormalize(cfg NormalizeConfig) {
	if p.norm != nil {
		p.norm.SetConfig(cfg)
	}
}

// SetReplayGain stores the gain metadata to be applied when a track starts.
func (p *Player) SetReplayGain(g ReplayGain) {
	p.mu.Lock()
	p.replayGain = g
	p.mu.Unlock()
}

func (p *Player) SetCrossfade(sec int) {
	if sec < 0 {
		sec = 0
	}
	if sec > 5 {
		sec = 5
	}
	p.mu.Lock()
	p.crossfadeSec = sec
	p.mu.Unlock()
}

// SetYouTubeCookies configures the browser profile passed to yt-dlp for
// YouTube playback and pre-buffering.
func (p *Player) SetYouTubeCookies(browser string) {
	p.mu.Lock()
	p.youtubeCookies = strings.TrimSpace(browser)
	p.mu.Unlock()
}

// Preload starts decoding the upcoming track into a bounded PCM buffer for gapless handoff.
func (p *Player) Preload(source string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if source == "" || source == p.source || p.state == StateMonitor {
		return nil
	}
	if p.preloadSource == source && p.preloadSpeed == p.speed && p.preloadRing != nil {
		return nil
	}

	p.clearPreloadLocked()

	ctx, cancel := context.WithCancel(context.Background())
	dec, err := StartDecoder(ctx, source, 0, p.speed, p.youtubeCookies)
	if err != nil {
		cancel()
		return err
	}
	ring := NewRingBuffer(BytesPerSecond * 3 / 2)

	p.preloadSource = source
	p.preloadSpeed = p.speed
	p.preloadRing = ring
	p.preloadDecoder = dec
	p.preloadCtx = ctx
	p.preloadCancel = cancel

	go pumpDecoder(dec, ring)
	return nil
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

func (p *Player) SetAutoMonitor(enabled bool) {
	p.mu.Lock()
	p.autoMonitor = enabled
	if !enabled {
		p.stopPauseMonitorLocked()
	}
	p.mu.Unlock()
}

func (p *Player) stopPauseMonitorLocked() {
	if p.pauseMonCancel != nil {
		p.pauseMonCancel()
		p.pauseMonCancel = nil
	}
	if p.pauseMon != nil {
		_ = p.pauseMon.Close()
		p.pauseMon = nil
	}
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
		if p.autoMonitor {
			ctx, cancel := context.WithCancel(context.Background())
			if mon, err := StartMonitor(ctx, p.tap); err == nil {
				p.pauseMonCancel = cancel
				p.pauseMon = mon
			} else {
				cancel()
			}
		}
	case StatePaused:
		p.stopPauseMonitorLocked()
		p.lastDataAt.Store(time.Now().UnixNano())
		if p.otoPlayer.Err() != nil || (p.ring != nil && p.ring.IsClosed() && !p.otoPlayer.IsPlaying()) {
			// Revive a dead/errored stream instead of calling Play() on an exhausted player.
			if p.source != "" {
				_ = p.startLocked(p.source, int(p.positionLocked()), p.speed)
			}
			return
		}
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
	stalled := false
	if p.ring != nil {
		fill = p.ring.FillRatio()
	}
	if p.state == StatePlaying && p.source != "" {
		if p.otoPlayer != nil && p.otoPlayer.Err() != nil {
			stalled = true
		} else if p.ring != nil && p.ring.IsClosed() && (p.otoPlayer == nil || !p.otoPlayer.IsPlaying()) {
			stalled = true
		} else if last := p.lastDataAt.Load(); last > 0 && fill == 0 && time.Since(time.Unix(0, last)) >= 10*time.Second {
			stalled = true
		}
	}
	return Status{
		State:       p.state,
		Source:      p.source,
		PositionSec: p.positionLocked(),
		Speed:       p.speed,
		Volume:      p.volume,
		BufferFill:  fill,
		Stalled:     stalled,
	}
}

func (p *Player) positionLocked() float64 {
	elapsed := (float64(p.bytesRead.Load()) / float64(BytesPerSecond)) * p.speed
	return p.basePosSec + elapsed
}

func (p *Player) startLocked(source string, startSec int, speed float64) error {
	var fadeOutRing *RingBuffer
	var fadeOutCancel context.CancelFunc
	var fadeOutDec *Decoder
	crossfadeBytes := 0
	if p.state == StatePlaying && p.ring != nil && p.crossfadeSec > 0 && startSec == 0 && p.source != "" && p.source != source {
		// Hand ownership of outgoing stream to fade-out mixer inside tapReader.
		fadeOutRing = p.ring
		fadeOutCancel = p.cancel
		fadeOutDec = p.decoder
		crossfadeBytes = p.crossfadeSec * BytesPerSecond
		p.ring = nil
		p.cancel = nil
		p.decoder = nil
	}

	p.stopActiveLocked()

	var (
		ctx    context.Context
		cancel context.CancelFunc
		dec    *Decoder
		ring   *RingBuffer
	)

	// Reuse gapless pre-buffered decoder when it matches the requested track.
	if startSec == 0 && p.preloadSource == source && p.preloadSpeed == speed && p.preloadRing != nil && p.preloadDecoder != nil {
		ctx = p.preloadCtx
		cancel = p.preloadCancel
		dec = p.preloadDecoder
		ring = p.preloadRing
		p.preloadSource = ""
		p.preloadSpeed = 0
		p.preloadRing = nil
		p.preloadDecoder = nil
		p.preloadCtx = nil
		p.preloadCancel = nil
	} else {
		p.clearPreloadLocked()
		var err error
		ctx, cancel = context.WithCancel(context.Background())
		dec, err = StartDecoder(ctx, source, startSec, speed, p.youtubeCookies)
		if err != nil {
			cancel()
			return err
		}
		// ~1.5 seconds of PCM buffer keeps playback smooth across brief I/O jitter.
		ring = NewRingBuffer(BytesPerSecond * 3 / 2)
		go pumpDecoder(dec, ring)
	}

	p.bytesRead.Store(0)
	p.lastDataAt.Store(time.Now().UnixNano())
	if p.eq != nil {
		p.eq.ResetState()
	}
	if p.norm != nil {
		p.norm.ResetTrack()
		p.norm.SetReplayGain(p.replayGain)
	}

	reader := &tapReader{
		src:            ring,
		tap:            p.tap,
		eq:             p.eq,
		norm:           p.norm,
		fadeOutSrc:     fadeOutRing,
		fadeOutCancel:  fadeOutCancel,
		fadeOutDec:     fadeOutDec,
		crossfadeTotal: crossfadeBytes,
		bytesRead:      &p.bytesRead,
		lastDataAt:     &p.lastDataAt,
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
	p.activeReader = reader
	p.otoPlayer = otoPlayer
	p.source = source
	p.basePosSec = float64(startSec)
	p.state = StatePlaying

	return nil
}

func pumpDecoder(dec *Decoder, ring *RingBuffer) {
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
}

func (p *Player) stopLocked() {
	p.clearPreloadLocked()
	p.stopActiveLocked()
}

func (p *Player) stopActiveLocked() {
	p.stopPauseMonitorLocked()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if p.ring != nil {
		p.ring.Close()
		p.ring = nil
	}
	if p.activeReader != nil {
		p.activeReader.closeFadeOut()
		p.activeReader = nil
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

func (p *Player) clearPreloadLocked() {
	if p.preloadCancel != nil {
		p.preloadCancel()
		p.preloadCancel = nil
	}
	if p.preloadRing != nil {
		p.preloadRing.Close()
		p.preloadRing = nil
	}
	if p.preloadDecoder != nil {
		_ = p.preloadDecoder.Close()
		p.preloadDecoder = nil
	}
	p.preloadSource = ""
	p.preloadSpeed = 0
	p.preloadCtx = nil
}

// tapReader feeds PCM to oto while applying crossfade, real-time EQ, normalization, byte counting, and visualizer tap.
type tapReader struct {
	mu             sync.Mutex
	src            io.Reader
	tap            *SampleTap
	eq             *Equalizer
	norm           *Normalizer
	fadeOutSrc     *RingBuffer
	fadeOutCancel  context.CancelFunc
	fadeOutDec     *Decoder
	crossfadeTotal int
	crossfadePos   int
	bytesRead      *atomic.Int64
	lastDataAt     *atomic.Int64
	onEOF          func()
	eofOnce        sync.Once
}

func (t *tapReader) closeFadeOut() {
	t.mu.Lock()
	cancel := t.fadeOutCancel
	src := t.fadeOutSrc
	dec := t.fadeOutDec
	t.fadeOutCancel = nil
	t.fadeOutSrc = nil
	t.fadeOutDec = nil
	t.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if src != nil {
		src.Close()
	}
	if dec != nil {
		go func() { _ = dec.Close() }()
	}
}

func (t *tapReader) Read(p []byte) (int, error) {
	n, err := t.src.Read(p)
	if n > 0 {
		t.mu.Lock()
		fo := t.fadeOutSrc
		total := t.crossfadeTotal
		pos := t.crossfadePos
		t.mu.Unlock()
		if fo != nil && total > 0 {
			outBuf := make([]byte, n)
			on, oErr := fo.Read(outBuf)
			if on > 0 {
				progress := float64(pos) / float64(total)
				mixCrossfadePCM(outBuf[:on], p[:on], progress)
				copy(p[:on], outBuf[:on])
				t.mu.Lock()
				t.crossfadePos += on
				done := t.crossfadePos >= total
				t.mu.Unlock()
				if done {
					t.closeFadeOut()
				}
			}
			if oErr != nil {
				t.closeFadeOut()
			}
		}
		if t.eq != nil {
			t.eq.ProcessPCM(p[:n])
		}
		if t.norm != nil {
			t.norm.ProcessPCM(p[:n])
		}
		t.bytesRead.Add(int64(n))
		if t.lastDataAt != nil {
			t.lastDataAt.Store(time.Now().UnixNano())
		}
		t.tap.WritePCM(p[:n])
	}
	if err == io.EOF {
		t.closeFadeOut()
		if t.bytesRead.Load() > 0 {
			t.eofOnce.Do(func() {
				if t.onEOF != nil {
					t.onEOF()
				}
			})
		}
	}
	return n, err
}
