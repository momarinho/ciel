package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/ipc"
)

func (a *App) handleIPCCommand(req ipc.Request) tea.Cmd {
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
		if sec, err := strconv.Atoi(strings.TrimSpace(req.Arg)); err == nil {
			a.seekAbsolute(sec)
		}
	case "vol", "volume":
		if pct, err := strconv.Atoi(strings.TrimSpace(req.Arg)); err == nil {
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
	}
	return nil
}

func (a *App) publishIPCStatus() {
	if a.opts.OnStatus == nil {
		return
	}
	info := ipc.StatusInfo{
		State:   "stopped",
		Volume:  a.cfg.Player.Volume,
		Shuffle: a.shuffle,
		Repeat:  a.repeat,
	}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		info.State = st.State.String()
		info.PositionSec = int(st.PositionSec)
		info.Volume = st.Volume
	}
	if a.playingItem != nil {
		info.Title = a.playingItem.Title
		info.Artist = a.playingItem.Artist
		info.SourceType = a.playingItem.SourceType
		info.DurationSec = a.playingItem.DurationSec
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
