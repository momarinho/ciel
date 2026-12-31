package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
)

func (a *App) removeSelectedItem() tea.Cmd {
	vis := a.visibleItemIndices()
	if len(vis) == 0 || a.cursor < 0 || a.cursor >= len(vis) {
		return nil
	}
	realIdx := vis[a.cursor]
	target := a.items[realIdx]

	// If viewing a saved SQLite playlist, remove from playlist_items only.
	if a.customPlaylistID != "" && a.opts.Store != nil {
		plID := a.customPlaylistID
		id := target.ID
		a.items = append(a.items[:realIdx], a.items[realIdx+1:]...)
		a.syncPlayingIdx()
		if a.cursor >= len(a.visibleItemIndices()) {
			a.cursor = max(0, len(a.visibleItemIndices())-1)
		}
		a.statusNotice = "removed from playlist: " + truncate(target.Title, 20)
		return func() tea.Msg {
			_ = a.opts.Store.RemoveFromPlaylist(context.Background(), plID, id)
			return nil
		}
	}

	// If viewing a temporary custom playlist, remove only from the active playlist.
	if a.customPlaylistName != "" {
		a.items = append(a.items[:realIdx], a.items[realIdx+1:]...)
		a.syncPlayingIdx()
		if a.cursor >= len(a.visibleItemIndices()) {
			a.cursor = max(0, len(a.visibleItemIndices())-1)
		}
		a.statusNotice = "removed: " + truncate(target.Title, 26)
		return nil
	}

	// Remove from library + current tab view and delete from SQLite if backed by DB.
	for i, it := range a.library {
		if it.ID == target.ID {
			a.library = append(a.library[:i], a.library[i+1:]...)
			break
		}
	}
	a.applySourceTab()
	if a.cursor >= len(a.visibleItemIndices()) {
		a.cursor = max(0, len(a.visibleItemIndices())-1)
	}
	a.statusNotice = "deleted: " + truncate(target.Title, 26)

	if a.opts.Store != nil {
		id := target.ID
		return func() tea.Msg {
			_ = a.opts.Store.DeleteMediaItem(context.Background(), id)
			return nil
		}
	}
	return nil
}

func (a *App) movePlaylistItem(delta int) tea.Cmd {
	vis := a.visibleItemIndices()
	if len(vis) == 0 || a.cursor < 0 || a.cursor >= len(vis) {
		return nil
	}
	return a.movePlaylistItemTo(a.cursor + delta)
}

func (a *App) movePlaylistItemTo(target int) tea.Cmd {
	if a.customPlaylistID == "" || a.opts.Store == nil {
		a.statusNotice = "reorder: open a saved playlist first"
		return nil
	}
	if a.shuffle {
		a.statusNotice = "reorder: disable shuffle (s) first"
		return nil
	}
	vis := a.visibleItemIndices()
	if a.cursor < 0 || a.cursor >= len(vis) || target < 0 || target >= len(vis) || target == a.cursor {
		return nil
	}
	rawFrom, rawTo := vis[a.cursor], vis[target]
	moved := a.items[rawFrom]
	if rawFrom < rawTo {
		copy(a.items[rawFrom:rawTo], a.items[rawFrom+1:rawTo+1])
	} else {
		copy(a.items[rawTo+1:rawFrom+1], a.items[rawTo:rawFrom])
	}
	a.items[rawTo] = moved
	a.cursor = target
	a.syncPlayingIdx()
	plID := a.customPlaylistID
	name := a.customPlaylistName
	ids := make([]string, len(a.items))
	for i := range a.items {
		ids[i] = a.items[i].ID
	}
	return func() tea.Msg {
		if err := a.opts.Store.ReorderPlaylist(context.Background(), plID, ids); err != nil {
			return statusNoticeMsg{err: err}
		}
		return statusNoticeMsg{notice: fmt.Sprintf("moved to #%d in %s", rawTo+1, truncate(name, 20))}
	}
}

func (a *App) persistPlayerState() {
	if a.opts.ConfigPath == "" {
		return
	}
	if a.opts.Player != nil && !a.muted {
		a.cfg.Player.Volume = a.opts.Player.Status().Volume
	}
	a.cfg.Player.Shuffle = a.shuffle
	a.cfg.Player.Repeat = a.repeat
	a.cfg.Player.Theme = a.theme.Name
	_ = config.Save(a.opts.ConfigPath, a.cfg)
}

func (a *App) applyEQState() {
	if a.opts.Player != nil {
		a.opts.Player.SetEQ(a.eqModal.Enabled, a.eqModal.Bands)
	}
	a.cfg.Audio.EQ.Enabled = a.eqModal.Enabled
	a.cfg.Audio.EQ.Preset = a.eqModal.Preset
	a.cfg.Audio.EQ.Bands = a.eqModal.Bands
}

func (a *App) maybePreloadNextTrack() {
	if a.opts.Player == nil || a.playingItem == nil || provider.IsLiveRadioItem(*a.playingItem) {
		return
	}
	dur := a.playingItem.DurationSec
	if dur <= 15 || a.shuffle || a.repeat == "one" {
		return
	}
	pos := int(a.opts.Player.Status().PositionSec)
	if dur-pos > 12 {
		return
	}
	var nextItem *db.MediaItem
	if len(a.playNextIDs) > 0 {
		nextID := a.playNextIDs[0]
		for i := range a.items {
			if a.items[i].ID == nextID {
				nextItem = &a.items[i]
				break
			}
		}
	} else if a.playingIdx >= 0 {
		nextIdx := a.playingIdx + 1
		if nextIdx >= len(a.items) {
			if a.repeat == "all" && len(a.items) > 0 {
				nextIdx = 0
			} else {
				return
			}
		}
		if nextIdx < len(a.items) {
			nextItem = &a.items[nextIdx]
		}
	}
	if nextItem == nil || nextItem.SourceURI == "" || provider.IsLiveRadioItem(*nextItem) {
		return
	}
	if a.lastPreloadURI == nextItem.SourceURI {
		return
	}
	a.lastPreloadURI = nextItem.SourceURI
	uri := nextItem.SourceURI
	go func() { _ = a.opts.Player.Preload(uri) }()
}

func (a *App) maybeScrobbleCurrent() {
	if a.opts.Scrobbler == nil || !a.opts.Scrobbler.Enabled() || a.opts.Player == nil || a.playingItem == nil {
		return
	}
	it := *a.playingItem
	if provider.IsLiveRadioItem(it) || it.Artist == "" || it.DurationSec < 30 || a.scrobbleSentID == it.ID {
		return
	}
	pos := int(a.opts.Player.Status().PositionSec)
	if pos < min(240, it.DurationSec/2) {
		return
	}
	a.scrobbleSentID = it.ID
	tr := scrobble.Track{Artist: it.Artist, Title: it.Title, Album: it.Album, DurationSec: it.DurationSec, StartedAt: a.playStartedAt}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		_ = a.opts.Scrobbler.Scrobble(ctx, tr)
	}()
}

func (a *App) maybeSaveResumePos() {
	if time.Since(a.lastSaveAt) < 5*time.Second {
		return
	}
	a.lastSaveAt = time.Now()
	a.checkPlaybackStall()
	a.saveCurrentResumePos()
	a.maybePreloadNextTrack()
	a.maybeScrobbleCurrent()
	a.publishIPCStatus()
	if a.opts.MPRIS != nil && a.opts.Player != nil {
		st := a.opts.Player.Status()
		if st.State == audio.StatePlaying || st.State == audio.StatePaused {
			a.opts.MPRIS.UpdatePosition(int(st.PositionSec))
		}
	}
}

func (a *App) checkPlaybackStall() {
	if a.opts.Player == nil || a.playingItem == nil {
		return
	}
	st := a.opts.Player.Status()
	if st.State != audio.StatePlaying || !st.Stalled {
		return
	}
	it := *a.playingItem
	if a.stallRetriedID == it.ID {
		a.statusNotice = "stream stalled — press Enter to retry"
		return
	}
	a.stallRetriedID = it.ID
	if provider.IsLiveRadioItem(it) {
		if err := a.opts.Player.Play(st.Source, 0); err == nil {
			a.statusNotice = "stream stalled — reconnecting..."
		}
		return
	}
	if err := a.opts.Player.Seek(int(st.PositionSec)); err == nil {
		a.statusNotice = "stream stalled — reconnecting..."
	}
}

func (a *App) saveCurrentResumePos() {
	if a.opts.Store == nil || a.opts.Player == nil || a.playingIdx < 0 || a.playingIdx >= len(a.items) {
		return
	}
	st := a.opts.Player.Status()
	if st.State != audio.StatePlaying && st.State != audio.StatePaused {
		return
	}
	pos := int(st.PositionSec)
	id := a.items[a.playingIdx].ID
	_ = a.opts.Store.UpdateLastPosition(context.Background(), id, pos)
	a.items[a.playingIdx].LastPositionSec = pos
	for i := range a.library {
		if a.library[i].ID == id {
			a.library[i].LastPositionSec = pos
			break
		}
	}
	a.lastSaveAt = time.Now()
}

func (a *App) Shutdown() {
	a.shutdown()
}

func (a *App) shutdown() {
	a.persistPlayerState()
	a.saveCurrentResumePos()
	a.stopPlaybackWithEvent()
}

// --- Rendering ---
