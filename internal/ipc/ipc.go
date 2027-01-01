package ipc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultFFTBands    = 12
	MinFFTBands        = 4
	MaxFFTBands        = 64
	DefaultWaveSamples = 64
	MinWaveSamples     = 16
	MaxWaveSamples     = 128
)

type Request struct {
	Cmd         string `json:"cmd"`
	Arg         string `json:"arg,omitempty"`
	IncludeFFT  bool   `json:"include_fft,omitempty"`
	FFTBands    int    `json:"fft_bands,omitempty"`
	IncludeWave bool   `json:"include_wave,omitempty"`
	WaveSamples int    `json:"wave_samples,omitempty"`
}

// AudioSnapshot carries a single coherent audio visualizer frame over IPC.
type AudioSnapshot struct {
	Bars  []float64
	Wave  []float64
	Bass  float64
	Mid   float64
	High  float64
	RMS   float64
	Phase float64
}

type QueueItem struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist,omitempty"`
	SourceType string `json:"source_type,omitempty"`
	Duration   int    `json:"duration_sec,omitempty"`
}

type StatusInfo struct {
	State       string      `json:"state"`
	ID          string      `json:"id,omitempty"`
	Title       string      `json:"title"`
	Artist      string      `json:"artist"`
	SourceType  string      `json:"source_type"`
	PositionSec int         `json:"position_sec"`
	DurationSec int         `json:"duration_sec"`
	Volume      float64     `json:"volume"`
	Speed       float64     `json:"speed,omitempty"`
	Muted       bool        `json:"muted,omitempty"`
	Shuffle     bool        `json:"shuffle"`
	Repeat      string      `json:"repeat"`
	Favorite    bool        `json:"favorite,omitempty"`
	Lyric       string      `json:"lyric,omitempty"`
	ArtPath     string      `json:"art_path,omitempty"`
	EQEnabled   bool        `json:"eq_enabled,omitempty"`
	EQPreset    string      `json:"eq_preset,omitempty"`
	EQPresets   []string    `json:"eq_presets,omitempty"`
	VisMode     string      `json:"vis_mode,omitempty"`
	VisModes    []string    `json:"vis_modes,omitempty"`
	UpNext      []QueueItem `json:"up_next,omitempty"`
	FFT         []float64   `json:"fft,omitempty"`
	Wave        []float64   `json:"wave,omitempty"`
	Bass        float64     `json:"bass,omitempty"`
	Mid         float64     `json:"mid,omitempty"`
	High        float64     `json:"high,omitempty"`
	RMS         float64     `json:"rms,omitempty"`
	VisPhase    float64     `json:"vis_phase,omitempty"`
}

// ResampleFFT downsamples/averages analyzer spectrum bars into `bands`
// normalized values in [0, 1] rounded to 3 decimals for compact IPC payloads.
func ResampleFFT(src []float64, bands int) []float64 {
	if len(src) == 0 {
		return nil
	}
	if bands <= 0 {
		bands = DefaultFFTBands
	}
	if bands < MinFFTBands {
		bands = MinFFTBands
	}
	if bands > MaxFFTBands {
		bands = MaxFFTBands
	}
	out := make([]float64, bands)
	n := len(src)
	for i := 0; i < bands; i++ {
		start := i * n / bands
		end := (i + 1) * n / bands
		if end <= start {
			end = start + 1
		}
		if end > n {
			end = n
		}
		var peak float64
		for j := start; j < end; j++ {
			v := src[j]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if v > peak {
				peak = v
			}
		}
		if peak < 0 {
			peak = 0
		}
		if peak > 1 {
			peak = 1
		}
		out[i] = math.Round(peak*1000) / 1000
	}
	return out
}

// ResampleWave resamples a time-domain waveform in [-1, 1] into `samples`
// rounded to 3 decimals, preserving signal polarity for oscilloscope/wave rendering.
func ResampleWave(src []float64, samples int) []float64 {
	if len(src) == 0 {
		return nil
	}
	if samples <= 0 {
		samples = DefaultWaveSamples
	}
	if samples < MinWaveSamples {
		samples = MinWaveSamples
	}
	if samples > MaxWaveSamples {
		samples = MaxWaveSamples
	}
	out := make([]float64, samples)
	n := len(src)
	for i := 0; i < samples; i++ {
		var v float64
		if samples == 1 || n == 1 {
			v = src[0]
		} else {
			pos := float64(i) * float64(n-1) / float64(samples-1)
			lo := int(math.Floor(pos))
			hi := lo + 1
			if hi >= n {
				hi = n - 1
			}
			t := pos - float64(lo)
			a, b := src[lo], src[hi]
			if math.IsNaN(a) || math.IsInf(a, 0) {
				a = 0
			}
			if math.IsNaN(b) || math.IsInf(b, 0) {
				b = 0
			}
			v = a + (b-a)*t
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		if v < -1 {
			v = -1
		}
		if v > 1 {
			v = 1
		}
		out[i] = math.Round(v*1000) / 1000
	}
	return out
}

// AttachAudioSnapshot copies coherent FFT/Wave/energy metrics onto c when playback
// or system-audio monitor mode is active.
func AttachAudioSnapshot(c *StatusInfo, snap *AudioSnapshot, req Request) {
	if c == nil || snap == nil || (c.State != "playing" && c.State != "monitor") {
		return
	}
	if req.IncludeFFT && len(snap.Bars) > 0 {
		c.FFT = ResampleFFT(snap.Bars, req.FFTBands)
	}
	if req.IncludeWave && len(snap.Wave) > 0 {
		c.Wave = ResampleWave(snap.Wave, req.WaveSamples)
	}
	c.Bass = snap.Bass
	c.Mid = snap.Mid
	c.High = snap.High
	c.RMS = snap.RMS
	c.VisPhase = snap.Phase
}

func RoundUnit(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return math.Round(v*1000) / 1000
}

type Response struct {
	OK     bool        `json:"ok"`
	Error  string      `json:"error,omitempty"`
	Status *StatusInfo `json:"status,omitempty"`
}

type Handler func(req Request) Response

// StreamHandler handles long-lived NDJSON subscription requests (`cmd: "subscribe"`).
type StreamHandler func(req Request, send func(Response) error, done <-chan struct{})

func DefaultSocketPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "ciel.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("ciel-%d.sock", os.Getuid()))
}

type Server struct {
	path          string
	listener      net.Listener
	handler       Handler
	streamHandler StreamHandler
}

func StartServer(sockPath string, handler Handler) (*Server, error) {
	return StartServerWithStream(sockPath, handler, nil)
}

func StartServerWithStream(sockPath string, handler Handler, streamHandler StreamHandler) (*Server, error) {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	_ = os.Remove(sockPath)
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(sockPath, 0o600)

	s := &Server{path: sockPath, listener: ln, handler: handler, streamHandler: streamHandler}
	go s.serve()
	return s, nil
}

func (s *Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}
	var req Request
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{OK: false, Error: "invalid request"})
		return
	}
	req.Cmd = strings.ToLower(strings.TrimSpace(req.Cmd))
	if req.Cmd == "subscribe" && s.streamHandler != nil {
		_ = conn.SetDeadline(time.Time{})
		enc := json.NewEncoder(conn)
		done := make(chan struct{})
		defer close(done)
		s.streamHandler(req, func(r Response) error {
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			return enc.Encode(r)
		}, done)
		return
	}
	resp := Response{OK: false, Error: "no handler"}
	if s.handler != nil {
		resp = s.handler(req)
	}
	_ = json.NewEncoder(conn).Encode(resp)
}

func (s *Server) Close() {
	if s == nil {
		return
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.path != "" {
		_ = os.Remove(s.path)
	}
}

func Send(sockPath string, req Request) (Response, error) {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("connect to ciel (%s): %w", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	b, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return Response{}, err
	}

	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return Response{}, err
	}
	return resp, nil
}

// Subscribe opens a persistent NDJSON stream to the Ciel IPC socket and invokes
// onMsg for every pushed Response until done closes, onMsg returns false, or the connection ends.
func Subscribe(sockPath string, req Request, done <-chan struct{}, onMsg func(Response) bool) error {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	req.Cmd = "subscribe"
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		return fmt.Errorf("subscribe to ciel (%s): %w", sockPath, err)
	}
	defer conn.Close()

	go func() {
		<-done
		_ = conn.Close()
	}()

	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return err
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		select {
		case <-done:
			return nil
		default:
		}
		var resp Response
		if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
			continue
		}
		if !onMsg(resp) {
			return nil
		}
	}
	return scanner.Err()
}

// Probe returns true if a Ciel IPC server is currently listening and answers status.
func Probe(sockPath string) bool {
	if sockPath == "" {
		sockPath = DefaultSocketPath()
	}
	conn, err := net.DialTimeout("unix", sockPath, 250*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(400 * time.Millisecond))
	if _, err := conn.Write([]byte(`{"cmd":"status"}` + "\n")); err != nil {
		return false
	}
	var resp Response
	return json.NewDecoder(conn).Decode(&resp) == nil && resp.OK
}
