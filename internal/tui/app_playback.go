package tui

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
	"github.com/momarinho/ciel/internal/sidecar"
)

func (a *App) resolveAndPlayCmd(item db.MediaItem, forcedStartSec int) tea.Cmd {
	startSec := 0
	if forcedStartSec >= 0 {
		startSec = forcedStartSec
	} else if item.MediaKind == "spoken" && item.LastPositionSec > 5 &&
		(item.DurationSec == 0 || item.LastPositionSec < item.DurationSec-10) {
		startSec = item.LastPositionSec
	}

	return func() tea.Msg {
		if a.opts.Resolver == nil {
			return streamResolvedMsg{item: item, streamURL: item.SourceURI, startSec: startSec}
		}
		u, err := a.opts.Resolver.ResolveStream(context.Background(), item)
		return streamResolvedMsg{item: item, streamURL: u, startSec: startSec, err: err}
	}
}

func (a *App) applyShuffleOrder(pinIdx int) {
	if len(a.items) <= 1 {
		return
	}
	a.unshuffledItems = append([]db.MediaItem(nil), a.items...)
	var pinned *db.MediaItem
	rest := make([]db.MediaItem, 0, len(a.items))
	for i, it := range a.items {
		if i == pinIdx && pinIdx >= 0 {
			cp := it
			pinned = &cp
			continue
		}
		rest = append(rest, it)
	}
	rand.Shuffle(len(rest), func(i, j int) {
		rest[i], rest[j] = rest[j], rest[i]
	})
	if pinned != nil {
		a.items = append([]db.MediaItem{*pinned}, rest...)
	} else {
		a.items = rest
	}
	a.cursor = 0
	a.scroll = 0
	a.syncPlayingIdx()
}

func (a *App) setShuffle(on bool) {
	if a.shuffle == on && ((on && len(a.unshuffledItems) > 0) || (!on && len(a.unshuffledItems) == 0)) {
		return
	}
	a.shuffle = on
	a.cfg.Player.Shuffle = on
	if on {
		a.applyShuffleOrder(a.playingIdx)
	} else if len(a.unshuffledItems) > 0 {
		a.items = append([]db.MediaItem(nil), a.unshuffledItems...)
		a.unshuffledItems = nil
		a.scroll = 0
		a.syncPlayingIdx()
		if a.playingIdx >= 0 {
			a.cursor = a.playingIdx
		} else if a.cursor >= len(a.items) {
			a.cursor = max(0, len(a.items)-1)
		}
	}
}

func (a *App) syncPlayingIdx() {
	if a.playingItem == nil {
		a.playingIdx = -1
		return
	}
	a.playingIdx = -1
	for i, it := range a.items {
		if it.ID == a.playingItem.ID && it.SourceURI == a.playingItem.SourceURI {
			a.playingIdx = i
			return
		}
	}
}

func (a *App) startTrackAt(idx int) tea.Cmd {
	return a.startTrackAtWithSeek(idx, -1)
}

func (a *App) startTrackAtWithSeek(idx int, forcedStartSec int) tea.Cmd {
	if idx < 0 || idx >= len(a.items) {
		return nil
	}
	a.saveCurrentResumePos()
	a.lastPreloadURI = ""
	a.scrobbleSentID = ""
	a.stallRetriedID = ""
	a.playStartedAt = time.Now().Unix()
	a.playingIdx = idx
	a.items[idx].PlayCount++
	a.items[idx].LastPlayedAt.String = time.Now().UTC().Format(time.RFC3339)
	a.items[idx].LastPlayedAt.Valid = true
	for i := range a.library {
		if a.library[i].ID == a.items[idx].ID {
			a.library[i].PlayCount = a.items[idx].PlayCount
			a.library[i].LastPlayedAt = a.items[idx].LastPlayedAt
			break
		}
	}
	itCopy := a.items[idx]
	a.playingItem = &itCopy
	a.loading = true
	a.statusNotice = "loading stream..."
	it := a.items[idx]
	cmds := []tea.Cmd{a.resolveAndPlayCmd(it, forcedStartSec)}
	if a.opts.Store != nil {
		id := it.ID
		cmds = append(cmds, func() tea.Msg {
			_ = a.opts.Store.RecordPlay(context.Background(), id)
			return nil
		})
	}
	if a.opts.Scrobbler != nil && a.opts.Scrobbler.Enabled() && !provider.IsLiveRadioItem(it) && it.Artist != "" {
		tr := scrobble.Track{Artist: it.Artist, Title: it.Title, Album: it.Album, DurationSec: it.DurationSec, StartedAt: a.playStartedAt}
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			_ = a.opts.Scrobbler.NowPlaying(ctx, tr)
			return nil
		})
	}
	if it.SourceType == "local" && it.ID != a.artMediaID {
		artID := it.ID
		artPath := it.SourceURI
		cmds = append(cmds, func() tea.Msg {
			img, err := LoadLocalAlbumArt(artPath)
			if err != nil {
				return albumArtLoadedMsg{mediaID: artID}
			}
			return albumArtLoadedMsg{mediaID: artID, art: RenderImageHalfBlock(img, 16, 4)}
		})
	} else if it.SourceType != "local" {
		a.artMediaID = ""
		a.artRendered = ""
	}
	a.dispatchPluginEvent("on_track_change", &it)
	a.publishIPCStatus()
	if a.overlay == OverlayLyrics {
		a.lyricsModal.SetTrack(it.ID, it.Title, it.Artist)
		cmds = append(cmds, a.fetchChunksCmd(it.ID))
	}
	return tea.Batch(cmds...)
}

func (a *App) jumpToSearchResult(res sidecar.SearchResult) tea.Cmd {
	return a.jumpToMediaAt(res.MediaID, res.StartSec)
}

func (a *App) jumpToMediaAt(mediaID string, startSec int) tea.Cmd {
	a.overlay = OverlayNone
	for i, it := range a.items {
		if it.ID == mediaID {
			a.cursor = i
			return a.startTrackAtWithSeek(i, startSec)
		}
	}
	a.statusNotice = "track not in current library: " + truncate(mediaID, 28)
	return nil
}

func (a *App) focusPlayingTrack() {
	if a.queueFiltering || a.playingIdx < 0 || a.playingIdx >= len(a.items) {
		return
	}
	vis := a.visibleItemIndices()
	for vPos, idx := range vis {
		if idx == a.playingIdx {
			a.cursor = vPos
			return
		}
	}
}

func (a *App) playNextTrack() tea.Cmd {
	if len(a.items) == 0 {
		return nil
	}
	// Honor Play-Next queue first.
	for len(a.playNextIDs) > 0 {
		nextID := a.playNextIDs[0]
		a.playNextIDs = a.playNextIDs[1:]
		for i, it := range a.items {
			if it.ID == nextID {
				cmd := a.startTrackAt(i)
				a.focusPlayingTrack()
				return cmd
			}
		}
	}

	if a.repeat == "one" && a.playingIdx >= 0 {
		cmd := a.startTrackAt(a.playingIdx)
		a.focusPlayingTrack()
		return cmd
	}

	next := a.playingIdx + 1
	if next >= len(a.items) {
		if a.repeat == "all" {
			next = 0
		} else {
			a.syncMPRIS("Stopped")
			if a.cfg.Player.AutoMonitor && !a.autoMonitorOff && a.opts.Player != nil {
				_ = a.opts.Player.StartSystemMonitor()
			}
			return nil
		}
	}
	cmd := a.startTrackAt(next)
	a.focusPlayingTrack()
	return cmd
}

func (a *App) playPrevTrack() tea.Cmd {
	if len(a.items) == 0 {
		return nil
	}
	prev := a.playingIdx - 1
	if prev < 0 {
		prev = len(a.items) - 1
	}
	cmd := a.startTrackAt(prev)
	a.focusPlayingTrack()
	return cmd
}

func (a *App) togglePlayPause() {
	if a.opts.Player == nil {
		return
	}
	st := a.opts.Player.Status()
	if st.State == audio.StateMonitor {
		a.opts.Player.Stop()
		a.statusNotice = "monitor stopped"
		return
	}
	a.opts.Player.TogglePause()
	if a.opts.Player.Status().State == audio.StatePlaying {
		a.dispatchPluginEvent("on_play", a.playingItem)
		a.syncMPRIS("Playing")
	} else {
		a.dispatchPluginEvent("on_pause", a.playingItem)
		a.syncMPRIS("Paused")
	}
}

func (a *App) dispatchPluginEvent(event string, it *db.MediaItem) {
	if a.opts.Plugins == nil || it == nil {
		return
	}
	a.opts.Plugins.Dispatch(plugin.Event{
		Event:       event,
		Title:       it.Title,
		Artist:      it.Artist,
		Album:       it.Album,
		SourceType:  it.SourceType,
		DurationSec: it.DurationSec,
	})
}

func (a *App) stopPlaybackWithEvent() {
	if a.opts.Player == nil {
		return
	}
	state := a.opts.Player.Status().State
	if state == audio.StatePlaying || state == audio.StatePaused {
		a.dispatchPluginEvent("on_stop", a.playingItem)
	}
	a.opts.Player.Stop()
	a.syncMPRIS("Stopped")
}

func (a *App) toggleMonitor() {
	if a.opts.Player == nil {
		return
	}
	if a.opts.Player.Status().State == audio.StateMonitor {
		a.autoMonitorOff = true
		if am, ok := a.opts.Player.(interface{ SetAutoMonitor(bool) }); ok {
			am.SetAutoMonitor(false)
		}
		a.opts.Player.Stop()
		a.statusNotice = "system monitor stopped"
		return
	}
	a.autoMonitorOff = false
	if am, ok := a.opts.Player.(interface{ SetAutoMonitor(bool) }); ok {
		am.SetAutoMonitor(a.cfg.Player.AutoMonitor)
	}
	a.saveCurrentResumePos()
	a.stopPlaybackWithEvent()
	if err := a.opts.Player.StartSystemMonitor(); err != nil {
		a.statusNotice = "monitor error: " + err.Error()
	} else {
		a.statusNotice = "system monitor (@DEFAULT_MONITOR@)"
		a.syncMPRIS("Stopped")
	}
}

func (a *App) seekRelative(deltaSec int) {
	if a.opts.Player == nil {
		return
	}
	st := a.opts.Player.Status()
	a.seekAbsolute(max(0, int(st.PositionSec)+deltaSec))
}

func (a *App) seekAbsolute(targetSec int) {
	if a.opts.Player == nil {
		return
	}
	if a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem) {
		a.statusNotice = "cannot seek live radio"
		return
	}
	st := a.opts.Player.Status()
	if st.State != audio.StatePlaying && st.State != audio.StatePaused {
		return
	}
	if targetSec < 0 {
		targetSec = 0
	}
	if err := a.opts.Player.Seek(targetSec); err != nil {
		a.statusNotice = "seek error: " + err.Error()
		return
	}
	if a.opts.MPRIS != nil {
		a.opts.MPRIS.UpdatePosition(targetSec)
		a.opts.MPRIS.EmitSeeked(targetSec)
	}
}

func (a *App) adjustSpeed(delta float64) {
	if a.opts.Player == nil {
		return
	}
	st := a.opts.Player.Status()
	next := audio.ClampSpeed(st.Speed + delta)
	if err := a.opts.Player.SetSpeed(next); err != nil {
		a.statusNotice = "speed error: " + err.Error()
		return
	}
	a.statusNotice = fmt.Sprintf("speed: %.2fx", next)
}

func (a *App) adjustVolume(delta float64) {
	if a.opts.Player == nil {
		return
	}
	st := a.opts.Player.Status()
	next := clampFloat(round2(st.Volume+delta), 0, 1)
	a.opts.Player.SetVolume(next)
	a.muted = next == 0
	if next > 0 {
		a.preMuteVol = next
	}
	a.cfg.Player.Volume = next
	a.persistPlayerState()
	a.syncMPRISCurrent()
	a.statusNotice = fmt.Sprintf("volume: %d%%", int(next*100+0.5))
}

func (a *App) toggleMute() {
	if a.opts.Player == nil {
		return
	}
	st := a.opts.Player.Status()
	if !a.muted && st.Volume > 0 {
		a.preMuteVol = st.Volume
		a.muted = true
		a.opts.Player.SetVolume(0)
		a.statusNotice = "muted"
	} else {
		restore := a.preMuteVol
		if restore <= 0 {
			restore = 1.0
		}
		a.muted = false
		a.opts.Player.SetVolume(restore)
		a.cfg.Player.Volume = restore
		a.persistPlayerState()
		a.statusNotice = fmt.Sprintf("unmuted (%d%%)", int(restore*100+0.5))
	}
	a.syncMPRISCurrent()
}

func (a *App) cycleSleepTimer() {
	if a.sleepEndAt.IsZero() {
		a.sleepEndAt = time.Now().Add(15 * time.Minute)
		a.statusNotice = "sleep timer: 15m"
		return
	}
	rem := time.Until(a.sleepEndAt)
	switch {
	case rem <= 16*time.Minute:
		a.sleepEndAt = time.Now().Add(30 * time.Minute)
		a.statusNotice = "sleep timer: 30m"
	case rem <= 31*time.Minute:
		a.sleepEndAt = time.Now().Add(45 * time.Minute)
		a.statusNotice = "sleep timer: 45m"
	case rem <= 46*time.Minute:
		a.sleepEndAt = time.Now().Add(60 * time.Minute)
		a.statusNotice = "sleep timer: 60m"
	default:
		a.sleepEndAt = time.Time{}
		a.statusNotice = "sleep timer: off"
	}
}

func (a *App) checkSleepTimer() {
	if a.sleepEndAt.IsZero() || time.Now().Before(a.sleepEndAt) {
		return
	}
	a.sleepEndAt = time.Time{}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		if st.State == audio.StatePlaying {
			a.opts.Player.TogglePause()
			a.dispatchPluginEvent("on_pause", a.playingItem)
			a.syncMPRIS("Paused")
		} else if st.State == audio.StateMonitor {
			a.opts.Player.Stop()
			a.syncMPRIS("Stopped")
		}
	}
	a.statusNotice = "sleep timer expired — paused"
}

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
	_ = a.opts.Store.UpdateLastPosition(context.Background(), a.items[a.playingIdx].ID, pos)
	a.items[a.playingIdx].LastPositionSec = pos
	a.lastSaveAt = time.Now()
}

func (a *App) shutdown() {
	a.persistPlayerState()
	a.saveCurrentResumePos()
	a.stopPlaybackWithEvent()
}

// --- Rendering ---
