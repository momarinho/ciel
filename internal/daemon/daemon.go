package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/ipc"
	"github.com/momarinho/ciel/internal/tui"
)

// Options configures a headless Ciel daemon instance.
type Options struct {
	SocketPath string
	AppOptions tui.Options
	Events     chan tea.Msg
	TickRate   time.Duration
}

// Run starts the headless Ciel engine, IPC server (with NDJSON subscribe), and
// processes player/MPRIS/IPC events until ctx is cancelled or a `shutdown` command arrives.
func Run(ctx context.Context, opts Options) error {
	sockPath := opts.SocketPath
	if sockPath == "" {
		sockPath = ipc.DefaultSocketPath()
	}
	if ipc.Probe(sockPath) {
		return fmt.Errorf("ciel daemon is already running on %s", sockPath)
	}

	events := opts.Events
	if events == nil {
		events = make(chan tea.Msg, 64)
	}
	tickRate := opts.TickRate
	if tickRate <= 0 {
		tickRate = 65 * time.Millisecond
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var lastStatus atomic.Pointer[ipc.StatusInfo]
	var lastAudio atomic.Pointer[ipc.AudioSnapshot]
	var lastFFTReq atomic.Int64
	var activeSubs atomic.Int64

	initStatus := ipc.StatusInfo{
		State:   "stopped",
		Volume:  opts.AppOptions.Config.Player.Volume,
		Shuffle: opts.AppOptions.Config.Player.Shuffle,
		Repeat:  opts.AppOptions.Config.Player.Repeat,
	}
	lastStatus.Store(&initStatus)

	notifyMu := sync.Mutex{}
	notifyChans := make(map[chan struct{}]struct{})
	broadcast := func() {
		notifyMu.Lock()
		for ch := range notifyChans {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		notifyMu.Unlock()
	}

	buildStatus := func(req ipc.Request) *ipc.StatusInfo {
		base := lastStatus.Load()
		if base == nil {
			return nil
		}
		c := *base
		if req.IncludeFFT || req.IncludeWave {
			lastFFTReq.Store(time.Now().UnixNano())
			attachAudioSnapshot(&c, lastAudio.Load(), req)
		}
		return &c
	}

	opts.AppOptions.Events = events
	opts.AppOptions.OnStatus = func(info ipc.StatusInfo) {
		cp := info
		lastStatus.Store(&cp)
		broadcast()
	}
	opts.AppOptions.HasFFTSubscriber = func() bool {
		if activeSubs.Load() > 0 {
			return true
		}
		ts := lastFFTReq.Load()
		return ts > 0 && time.Since(time.Unix(0, ts)) < 3*time.Second
	}
	opts.AppOptions.OnAudio = func(snap ipc.AudioSnapshot) {
		cp := snap
		if len(snap.Bars) > 0 {
			cp.Bars = append([]float64(nil), snap.Bars...)
		}
		if len(snap.Wave) > 0 {
			cp.Wave = append([]float64(nil), snap.Wave...)
		}
		lastAudio.Store(&cp)
		broadcast()
	}

	app := tui.NewApp(opts.AppOptions)
	// Give headless visualizer a sensible width so analyzer bar counts stay crisp.
	_, _ = app.Update(tea.WindowSizeMsg{Width: 96, Height: 24})
	app.PublishIPCStatus()

	emit := func(msg tea.Msg) {
		select {
		case events <- msg:
		case <-runCtx.Done():
		default:
		}
	}

	ipcSrv, err := ipc.StartServerWithStream(
		sockPath,
		func(req ipc.Request) ipc.Response {
			switch req.Cmd {
			case "status":
				return ipc.Response{OK: true, Status: buildStatus(req)}
			case "shutdown":
				cancel()
				return ipc.Response{OK: true, Status: buildStatus(ipc.Request{Cmd: "status"})}
			default:
				emit(tui.IPCCommandMsg{Req: req})
				return ipc.Response{OK: true, Status: buildStatus(req)}
			}
		},
		func(req ipc.Request, send func(ipc.Response) error, done <-chan struct{}) {
			activeSubs.Add(1)
			defer activeSubs.Add(-1)

			sig := make(chan struct{}, 1)
			notifyMu.Lock()
			notifyChans[sig] = struct{}{}
			notifyMu.Unlock()
			defer func() {
				notifyMu.Lock()
				delete(notifyChans, sig)
				notifyMu.Unlock()
			}()

			// Push initial snapshot immediately.
			if err := send(ipc.Response{OK: true, Status: buildStatus(req)}); err != nil {
				return
			}
			for {
				select {
				case <-done:
					return
				case <-runCtx.Done():
					return
				case <-sig:
					if err := send(ipc.Response{OK: true, Status: buildStatus(req)}); err != nil {
						return
					}
				}
			}
		},
	)
	if err != nil {
		return fmt.Errorf("start daemon ipc: %w", err)
	}
	defer ipcSrv.Close()

	var execCmd func(cmd tea.Cmd)
	execCmd = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			msg := cmd()
			if msg == nil {
				return
			}
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					execCmd(sub)
				}
				return
			}
			if _, isQuit := msg.(tea.QuitMsg); isQuit {
				cancel()
				return
			}
			emit(msg)
		}()
	}

	execCmd(app.Init())

	ticker := time.NewTicker(tickRate)
	defer ticker.Stop()

	for {
		select {
		case <-runCtx.Done():
			app.Shutdown()
			return nil
		case <-ticker.C:
			app.StepHeadless()
		case msg := <-events:
			if msg == nil {
				continue
			}
			if _, isQuit := msg.(tea.QuitMsg); isQuit {
				app.Shutdown()
				return nil
			}
			_, cmd := app.Update(msg)
			execCmd(cmd)
		}
	}
}

// SpawnBackground launches `ciel daemon` detached in the background and waits
// briefly until its Unix socket responds to `status`.
func SpawnBackground(sockPath string) error {
	if sockPath == "" {
		sockPath = ipc.DefaultSocketPath()
	}
	if ipc.Probe(sockPath) {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve ciel executable: %w", err)
	}

	logPath := ""
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		logPath = filepath.Join(state, "ciel", "daemon.log")
	} else if home, err := os.UserHomeDir(); err == nil {
		logPath = filepath.Join(home, ".local", "state", "ciel", "daemon.log")
	}
	var logFile *os.File
	if logPath != "" {
		_ = os.MkdirAll(filepath.Dir(logPath), 0o700)
		logFile, _ = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}

	cmd := exec.Command(exe, "daemon")
	cmd.Stdin = nil
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		defer logFile.Close()
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("spawn ciel daemon: %w", err)
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ipc.Probe(sockPath) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for ciel daemon on %s", sockPath)
}

func attachAudioSnapshot(c *ipc.StatusInfo, snap *ipc.AudioSnapshot, req ipc.Request) {
	if snap == nil || (c.State != "playing" && c.State != "monitor") {
		return
	}
	if req.IncludeFFT && len(snap.Bars) > 0 {
		c.FFT = ipc.ResampleFFT(snap.Bars, req.FFTBands)
	}
	if req.IncludeWave && len(snap.Wave) > 0 {
		c.Wave = ipc.ResampleWave(snap.Wave, req.WaveSamples)
	}
	c.Bass = snap.Bass
	c.Mid = snap.Mid
	c.High = snap.High
	c.RMS = snap.RMS
	c.VisPhase = snap.Phase
}
