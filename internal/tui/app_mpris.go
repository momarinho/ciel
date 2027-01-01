package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/mpris"
)

func (a *App) handleMPRISMsg(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	if a.opts.Events != nil {
		cmds = append(cmds, waitForEvent(a.opts.Events))
	}

	switch msg := msg.(type) {
	case MPRISMsg:
		switch msg.Action {
		case mpris.ActionPlayPause:
			a.togglePlayPause()
		case mpris.ActionPlay:
			if a.opts.Player != nil && a.opts.Player.Status().State == audio.StatePaused {
				a.togglePlayPause()
			}
		case mpris.ActionPause:
			if a.opts.Player != nil && a.opts.Player.Status().State == audio.StatePlaying {
				a.togglePlayPause()
			}
		case mpris.ActionNext:
			if cmd := a.playNextTrack(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		case mpris.ActionPrev:
			if cmd := a.playPrevTrack(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		case mpris.ActionStop:
			a.stopPlaybackWithEvent()
		case mpris.ActionQuit:
			a.shutdown()
			return tea.Quit
		}

	case MPRISSeekMsg:
		a.seekRelative(msg.DeltaSec)

	case MPRISSetPosMsg:
		a.seekAbsolute(msg.PosSec)

	case MPRISSetVolumeMsg:
		if a.opts.Player != nil {
			a.muted = msg.Volume == 0
			a.opts.Player.SetVolume(msg.Volume)
			a.cfg.Player.Volume = msg.Volume
			a.syncMPRISCurrent()
		}

	case MPRISSetShuffleMsg:
		a.setShuffle(msg.Shuffle)
		a.persistPlayerState()
		a.syncMPRISCurrent()

	case MPRISSetLoopMsg:
		a.repeat = msg.Repeat
		a.cfg.Player.Repeat = a.repeat
		a.syncMPRISCurrent()
	}

	return tea.Batch(cmds...)
}
