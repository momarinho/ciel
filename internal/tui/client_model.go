package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/ipc"
)

// RemoteStatusMsg delivers a live status + audio frame pushed from a Ciel daemon.
type RemoteStatusMsg struct {
	Status ipc.StatusInfo
	Err    error
}

// ClientModel is a lightweight Bubble Tea client that attaches to a running
// Ciel daemon over Unix socket ($XDG_RUNTIME_DIR/ciel.sock). Closing with `q`
// detaches without stopping playback; `Q` shuts down the daemon.
type ClientModel struct {
	sockPath     string
	app          *App
	status       ipc.StatusInfo
	updates      chan RemoteStatusMsg
	done         chan struct{}
	closed       bool
	errText      string
	attached     bool
	mini         bool
	SwitchToFull bool
}

// LastStatus returns the most recent status snapshot received from the daemon.
func (c *ClientModel) LastStatus() ipc.StatusInfo { return c.status }

// NewClientModel creates a TUI client bound to sockPath. It never opens audio
// hardware, SQLite, or MPRIS, allowing unlimited simultaneous clients.
func NewClientModel(sockPath string, cfg config.Config, themesDir string, startMini bool) *ClientModel {
	if sockPath == "" {
		sockPath = ipc.DefaultSocketPath()
	}
	app := NewApp(Options{
		Config:    cfg,
		ThemesDir: themesDir,
		StartMini: startMini,
	})
	app.remoteClient = true
	// Attach remote audio-status bridge so renderMini reads live daemon state.
	cm := &ClientModel{
		sockPath: sockPath,
		app:      app,
		updates:  make(chan RemoteStatusMsg, 16),
		done:     make(chan struct{}),
		mini:     startMini,
	}
	app.opts.Player = &remotePlayerView{cm: cm}
	return cm
}

type remotePlayerView struct {
	cm *ClientModel
}

func (r *remotePlayerView) Tap() *audio.SampleTap                  { return nil }
func (r *remotePlayerView) Play(string, int) error                 { return nil }
func (r *remotePlayerView) Seek(int) error                         { return nil }
func (r *remotePlayerView) SetSpeed(float64) error                 { return nil }
func (r *remotePlayerView) TogglePause()                           {}
func (r *remotePlayerView) SetVolume(float64)                      {}
func (r *remotePlayerView) SetEQ(bool, [audio.EQBandCount]float64) {}
func (r *remotePlayerView) SetNormalize(audio.NormalizeConfig)     {}
func (r *remotePlayerView) SetReplayGain(audio.ReplayGain)         {}
func (r *remotePlayerView) SetCrossfade(int)                       {}
func (r *remotePlayerView) Preload(string) error                   { return nil }
func (r *remotePlayerView) StartSystemMonitor() error              { return nil }
func (r *remotePlayerView) Stop()                                  {}
func (r *remotePlayerView) Status() audio.Status {
	st := r.cm.status
	ps := audio.StateStopped
	switch st.State {
	case "playing":
		ps = audio.StatePlaying
	case "paused":
		ps = audio.StatePaused
	case "monitor":
		ps = audio.StateMonitor
	}
	speed := st.Speed
	if speed <= 0 {
		speed = 1.0
	}
	return audio.Status{
		State:       ps,
		PositionSec: float64(st.PositionSec),
		Volume:      st.Volume,
		Speed:       speed,
	}
}

func (c *ClientModel) Init() tea.Cmd {
	go c.subscribeLoop()
	return c.waitUpdate()
}

func (c *ClientModel) subscribeLoop() {
	req := ipc.Request{
		IncludeFFT:  true,
		FFTBands:    32,
		IncludeWave: true,
		WaveSamples: 96,
	}
	for {
		select {
		case <-c.done:
			return
		default:
		}
		err := ipc.Subscribe(c.sockPath, req, c.done, func(r ipc.Response) bool {
			if r.OK && r.Status != nil {
				select {
				case c.updates <- RemoteStatusMsg{Status: *r.Status}:
				default:
				}
			}
			return true
		})
		select {
		case <-c.done:
			return
		default:
		}
		if err != nil {
			select {
			case c.updates <- RemoteStatusMsg{Err: err}:
			default:
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (c *ClientModel) waitUpdate() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-c.done:
			return nil
		case msg := <-c.updates:
			return msg
		}
	}
}

func (c *ClientModel) close() {
	if !c.closed {
		c.closed = true
		close(c.done)
	}
}

func (c *ClientModel) sendCmd(cmd, arg string) tea.Cmd {
	sock := c.sockPath
	return func() tea.Msg {
		resp, err := ipc.Send(sock, ipc.Request{Cmd: cmd, Arg: arg})
		if err != nil {
			return RemoteStatusMsg{Err: err}
		}
		if resp.Status != nil {
			return RemoteStatusMsg{Status: *resp.Status}
		}
		return nil
	}
}

func (c *ClientModel) applyStatus(st ipc.StatusInfo) {
	c.attached = true
	c.errText = ""
	c.status = st
	c.app.muted = st.Muted
	c.app.shuffle = st.Shuffle
	if st.Repeat == "" {
		st.Repeat = "off"
	}
	c.app.repeat = st.Repeat
	c.app.eqModal.Enabled = st.EQEnabled
	c.app.eqModal.Preset = st.EQPreset
	if st.VisMode != "" {
		c.app.vis.SetMiniModeSlug(st.VisMode)
	}
	if st.VisPhase > 0 {
		c.app.vis.phase = st.VisPhase
	}
	c.app.cfg.Player.Volume = st.Volume
	if st.Title != "" || st.ID != "" {
		c.app.playingItem = &db.MediaItem{
			ID:          st.ID,
			Title:       st.Title,
			Artist:      st.Artist,
			SourceType:  st.SourceType,
			DurationSec: st.DurationSec,
			IsFavorite:  st.Favorite,
		}
	} else {
		c.app.playingItem = nil
	}

	// Build mirror queue so upcomingTracks() shows daemon's Up Next list seamlessly.
	items := make([]db.MediaItem, 0, len(st.UpNext)+1)
	if c.app.playingItem != nil {
		items = append(items, *c.app.playingItem)
		c.app.playingIdx = 0
	} else {
		c.app.playingIdx = -1
	}
	for _, u := range st.UpNext {
		items = append(items, db.MediaItem{
			ID:          u.ID,
			Title:       u.Title,
			Artist:      u.Artist,
			SourceType:  u.SourceType,
			DurationSec: u.Duration,
		})
	}
	c.app.items = items
	c.app.miniLyric = st.Lyric
	c.app.frame = audio.Frame{
		Bars: st.FFT,
		Wave: st.Wave,
		Bass: st.Bass,
		Mid:  st.Mid,
		High: st.High,
		RMS:  st.RMS,
	}
}

func (c *ClientModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.app.width = msg.Width
		c.app.height = msg.Height
		return c, nil
	case RemoteStatusMsg:
		if msg.Err != nil {
			c.errText = "daemon offline: " + msg.Err.Error()
			c.attached = false
		} else {
			c.applyStatus(msg.Status)
		}
		return c, c.waitUpdate()
	case tea.MouseMsg:
		return c, c.handleMouse(msg)
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			c.close()
			return c, tea.Quit
		case "Q":
			_, _ = ipc.Send(c.sockPath, ipc.Request{Cmd: "shutdown"})
			c.close()
			return c, tea.Quit
		case " ":
			return c, c.sendCmd("playpause", "")
		case "n":
			return c, c.sendCmd("next", "")
		case "N":
			return c, c.sendCmd("prev", "")
		case "left":
			return c, c.sendCmd("seek", fmt.Sprintf("%d", max(0, c.status.PositionSec-c.seekStep())))
		case "right":
			return c, c.sendCmd("seek", fmt.Sprintf("%d", c.status.PositionSec+c.seekStep()))
		case "+", "=":
			pct := min(100, int(c.status.Volume*100+5.5))
			return c, c.sendCmd("vol", fmt.Sprintf("%d", pct))
		case "-", "_":
			pct := max(0, int(c.status.Volume*100-4.5))
			return c, c.sendCmd("vol", fmt.Sprintf("%d", pct))
		case "m":
			return c, c.sendCmd("mute", "")
		case "s", "z":
			return c, c.sendCmd("shuffle", "")
		case "r":
			return c, c.sendCmd("repeat", "")
		case "f":
			return c, c.sendCmd("fav", "")
		case "e":
			return c, c.cycleEQCmd()
		case "E":
			return c, c.sendCmd("eq", "toggle")
		case "[":
			return c, c.sendCmd("speed", "-0.25")
		case "]":
			return c, c.sendCmd("speed", "+0.25")
		case "v":
			return c, c.sendCmd("vis", "next")
		case "Z":
			c.SwitchToFull = true
			c.close()
			return c, tea.Quit
		case "t", "T":
			c.app.theme = nextThemeInList(c.app.themes, c.app.theme.Name)
			return c, nil
		case "1", "2", "3", "4", "5":
			idx := int(msg.String()[0] - '1')
			if idx >= 0 && idx < len(c.status.UpNext) {
				return c, c.sendCmd("jump", fmt.Sprintf("%d", idx))
			}
		}
	}
	return c, nil
}

func (c *ClientModel) View() string {
	w := c.app.width
	h := c.app.height
	if w <= 0 {
		w = 72
	}
	if h <= 0 {
		h = 16
	}
	if c.errText != "" && !c.attached {
		return lipgloss.NewStyle().Padding(1, 2).Foreground(c.app.theme.Peak).Render(c.errText + "\n\nPress q to exit.")
	}
	out := c.app.renderMini(w, h)
	return out
}

func (c *ClientModel) seekStep() int {
	if c.app.cfg.Player.SeekStepSec > 0 {
		return c.app.cfg.Player.SeekStepSec
	}
	return 10
}

func (c *ClientModel) cycleEQCmd() tea.Cmd {
	if !c.status.EQEnabled {
		return c.sendCmd("eq", "on")
	}
	presets := c.status.EQPresets
	if len(presets) == 0 {
		return c.sendCmd("eq", "toggle")
	}
	next := presets[0]
	for i, p := range presets {
		if p == c.status.EQPreset {
			next = presets[(i+1)%len(presets)]
			break
		}
	}
	return c.sendCmd("eq", next)
}

func (c *ClientModel) handleMouse(msg tea.MouseMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		pct := min(100, int(c.status.Volume*100+5.5))
		return c.sendCmd("vol", fmt.Sprintf("%d", pct))
	case tea.MouseButtonWheelDown:
		pct := max(0, int(c.status.Volume*100-4.5))
		return c.sendCmd("vol", fmt.Sprintf("%d", pct))
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return nil
		}
		if msg.Y == c.app.miniSeekY && c.status.DurationSec > 0 {
			innerW := max(16, c.app.width-4)
			rel := max(0, min(innerW-1, msg.X-2))
			target := int(float64(rel) / float64(max(1, innerW-1)) * float64(c.status.DurationSec))
			return c.sendCmd("seek", fmt.Sprintf("%d", target))
		}
		if msg.Y == c.app.miniPillsY {
			for _, sp := range c.app.miniPillSpans {
				if msg.X >= sp.startX && msg.X < sp.endX {
					switch sp.action {
					case "mute":
						return c.sendCmd("mute", "")
					case "eq":
						return c.cycleEQCmd()
					case "speed":
						return c.sendCmd("speed", "+0.25")
					case "shuffle":
						return c.sendCmd("shuffle", "")
					case "repeat":
						return c.sendCmd("repeat", "")
					}
				}
			}
		}
		if c.app.miniUpNextCount > 0 && msg.Y >= c.app.miniUpNextY && msg.Y < c.app.miniUpNextY+c.app.miniUpNextCount {
			idx := msg.Y - c.app.miniUpNextY
			if idx < len(c.status.UpNext) {
				return c.sendCmd("jump", fmt.Sprintf("%d", idx))
			}
		}
	}
	return nil
}
