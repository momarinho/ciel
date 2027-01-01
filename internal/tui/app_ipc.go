package tui

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/ipc"
)

const ipcUpNextLimit = 5

func eqPresetNames() []string {
	names := make([]string, len(audio.EQPresets))
	for i, p := range audio.EQPresets {
		names[i] = p.Name
	}
	return names
}

func (a *App) handleIPCCommand(req ipc.Request) tea.Cmd {
	arg := strings.TrimSpace(req.Arg)
	switch req.Cmd {
	case "playpause", "toggle":
		a.togglePlayPause()
	case "next":
		return a.playNextTrack()
	case "prev":
		return a.playPrevTrack()
	case "stop":
		a.stopPlaybackWithEvent()
	case "mute":
		a.toggleMute()
	case "shuffle":
		a.setShuffle(!a.shuffle)
		a.persistPlayerState()
		a.syncMPRISCurrent()
	case "repeat":
		switch a.repeat {
		case "off":
			a.repeat = "all"
		case "all":
			a.repeat = "one"
		default:
			a.repeat = "off"
		}
		a.cfg.Player.Repeat = a.repeat
		a.persistPlayerState()
		a.syncMPRISCurrent()
	case "seek":
		if sec, err := strconv.Atoi(arg); err == nil {
			a.seekAbsolute(sec)
		}
	case "vol", "volume":
		if pct, err := strconv.Atoi(arg); err == nil {
			v := clampFloat(float64(pct)/100.0, 0, 1)
			if a.opts.Player != nil {
				a.opts.Player.SetVolume(v)
			}
			a.muted = v == 0
			if v > 0 {
				a.preMuteVol = v
			}
			a.cfg.Player.Volume = v
			a.persistPlayerState()
			a.syncMPRISCurrent()
		}
	case "favorite", "fav":
		return a.toggleFavoritePlaying()
	case "speed":
		a.applyIPCSpeed(arg)
	case "eq":
		a.applyIPCEQ(arg)
	case "jump":
		return a.applyIPCJump(arg)
	case "vis", "visualizer":
		if arg == "" || strings.EqualFold(arg, "next") {
			a.vis.NextMiniMode()
		} else {
			a.vis.SetMiniModeSlug(arg)
		}
		a.publishIPCStatus()
	}
	return nil
}

func (a *App) toggleFavoritePlaying() tea.Cmd {
	if a.playingItem == nil {
		return nil
	}
	id := a.playingItem.ID
	fav := !a.playingItem.IsFavorite
	a.playingItem.IsFavorite = fav
	for i := range a.items {
		if a.items[i].ID == id {
			a.items[i].IsFavorite = fav
			break
		}
	}
	for i := range a.library {
		if a.library[i].ID == id {
			a.library[i].IsFavorite = fav
			break
		}
	}
	if a.opts.Store != nil {
		return func() tea.Msg {
			_, _ = a.opts.Store.ToggleFavorite(context.Background(), id)
			return nil
		}
	}
	return nil
}

func (a *App) applyIPCSpeed(arg string) {
	if a.opts.Player == nil || arg == "" {
		return
	}
	if strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "-") {
		if delta, err := strconv.ParseFloat(arg, 64); err == nil {
			a.adjustSpeed(delta)
		}
		return
	}
	if sp, err := strconv.ParseFloat(arg, 64); err == nil {
		next := audio.ClampSpeed(sp)
		_ = a.opts.Player.SetSpeed(next)
	}
}

func (a *App) applyIPCEQ(arg string) {
	val := strings.ToLower(arg)
	switch val {
	case "", "toggle":
		a.eqModal.Enabled = !a.eqModal.Enabled
		a.applyEQState()
	case "off", "false", "0":
		a.eqModal.Enabled = false
		a.applyEQState()
	case "on", "true", "1":
		a.eqModal.Enabled = true
		a.applyEQState()
	default:
		bands, ok := audio.EQPresetBands(val)
		if !ok {
			return
		}
		a.eqModal.Enabled = true
		a.eqModal.Preset = val
		a.eqModal.Bands = bands
		a.applyEQState()
	}
	a.persistPlayerState()
}

func (a *App) applyIPCJump(arg string) tea.Cmd {
	if arg == "" {
		return nil
	}
	// Accept either a 0-based Up Next index or a media ID.
	if idx, err := strconv.Atoi(arg); err == nil && idx >= 0 {
		up := a.upcomingTracks(ipcUpNextLimit)
		if idx < len(up) {
			return a.jumpToMediaAt(up[idx].ID, 0)
		}
		return nil
	}
	return a.jumpToMediaAt(arg, 0)
}

// StepHeadless advances analyzer/state timers once without scheduling Bubble Tea's UI tick loop.
func (a *App) StepHeadless() {
	_, _ = a.Update(tickMsg(time.Now()))
}

func (a *App) maybePublishFFT() {
	if (a.opts.OnFFT == nil && a.opts.OnAudio == nil) || (len(a.frame.Bars) == 0 && len(a.frame.Wave) == 0) {
		return
	}
	if a.opts.HasFFTSubscriber != nil && !a.opts.HasFFTSubscriber() {
		return
	}
	// Throttle snapshot publishing slightly (~15 Hz) so IPC stays light.
	now := time.Now().UnixNano()
	if now-a.lastFFTPublish < int64(65*time.Millisecond) {
		return
	}
	a.lastFFTPublish = now
	if a.opts.OnFFT != nil && len(a.frame.Bars) > 0 {
		a.opts.OnFFT(ipc.ResampleFFT(a.frame.Bars, 28))
	}
	if a.opts.OnAudio != nil {
		a.vis.phase += 0.008 + a.frame.RMS*0.22
		snap := ipc.AudioSnapshot{
			Bars:  ipc.ResampleFFT(a.frame.Bars, 28),
			Wave:  ipc.ResampleWave(a.frame.Wave, 64),
			Bass:  ipc.RoundUnit(a.frame.Bass),
			Mid:   ipc.RoundUnit(a.frame.Mid),
			High:  ipc.RoundUnit(a.frame.High),
			RMS:   ipc.RoundUnit(a.frame.RMS),
			Phase: a.vis.phase,
		}
		a.opts.OnAudio(snap)
	}
}

// PublishIPCStatus pushes the current player/queue/visualizer snapshot to IPC subscribers.
func (a *App) PublishIPCStatus() {
	a.publishIPCStatus()
}

func (a *App) publishIPCStatus() {
	if a.opts.OnStatus == nil {
		return
	}
	info := ipc.StatusInfo{
		State:     "stopped",
		Volume:    a.cfg.Player.Volume,
		Speed:     1.0,
		Muted:     a.muted,
		Shuffle:   a.shuffle,
		Repeat:    a.repeat,
		EQEnabled: a.eqModal.Enabled,
		EQPreset:  a.eqModal.Preset,
		EQPresets: eqPresetNames(),
		VisMode:   a.vis.MiniVisSlug(),
		VisModes:  miniVisSlugs(),
	}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		info.State = st.State.String()
		info.PositionSec = int(st.PositionSec)
		info.Volume = st.Volume
		if st.Speed > 0 {
			info.Speed = st.Speed
		}
		if st.State != audio.StateMonitor {
			info.Lyric = a.activeLyricText(st.PositionSec)
		}
	}
	if a.playingItem != nil {
		info.ID = a.playingItem.ID
		info.Title = a.playingItem.Title
		info.Artist = a.playingItem.Artist
		info.SourceType = a.playingItem.SourceType
		info.DurationSec = a.playingItem.DurationSec
		info.Favorite = a.playingItem.IsFavorite
	}
	up := a.upcomingTracks(ipcUpNextLimit)
	if len(up) > 0 {
		info.UpNext = make([]ipc.QueueItem, len(up))
		for i, it := range up {
			info.UpNext[i] = ipc.QueueItem{
				ID:         it.ID,
				Title:      it.Title,
				Artist:     it.Artist,
				SourceType: it.SourceType,
				Duration:   it.DurationSec,
			}
		}
	}
	a.opts.OnStatus(info)
}

func (a *App) syncMPRISCurrent() {
	if a.opts.MPRIS == nil {
		return
	}
	status := "Stopped"
	if a.opts.Player != nil {
		switch a.opts.Player.Status().State {
		case audio.StatePlaying:
			status = "Playing"
		case audio.StatePaused:
			status = "Paused"
		}
	}
	a.syncMPRIS(status)
}

func (a *App) syncMPRIS(status string) {
	if a.opts.MPRIS == nil {
		return
	}
	posSec := 0
	vol := a.cfg.Player.Volume
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		posSec = int(st.PositionSec)
		vol = st.Volume
	}
	if a.playingItem != nil {
		it := *a.playingItem
		a.opts.MPRIS.UpdateFull(status, it.ID, it.Title, it.Artist, "", it.DurationSec, posSec, vol, a.shuffle, a.repeat)
	} else {
		a.opts.MPRIS.UpdateFull(status, "", "Ciel", "", "", 0, 0, vol, a.shuffle, a.repeat)
	}
}
