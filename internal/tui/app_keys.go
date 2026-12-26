package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/tui/modals"
)

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		a.shutdown()
		return a, tea.Quit
	}

	switch a.overlay {
	case OverlayThemes:
		return a.handleThemeKey(msg)
	case OverlayVisConfig:
		return a.handleVisConfigKey(msg)
	case OverlayAddURL:
		return a.handleAddURLKey(msg)
	case OverlaySearch:
		switch a.searchModal.HandleKey(msg) {
		case modals.SearchActionClose:
			a.overlay = OverlayNone
		case modals.SearchActionRun:
			return a, a.runSearchCmd(a.searchModal.Query, a.searchModal.MediaKind)
		case modals.SearchActionSelect:
			if res, ok := a.searchModal.Selected(); ok {
				return a, a.jumpToSearchResult(res)
			}
		}
		return a, nil
	case OverlayLyrics:
		if a.lyricsModal.HandleKey(msg) {
			a.overlay = OverlayNone
		}
		return a, nil
	case OverlayCopilot:
		switch a.copilotModal.HandleKey(msg) {
		case modals.CopilotActionClose:
			a.overlay = OverlayNone
		case modals.CopilotActionSubmit:
			return a, a.agentCommandCmd(a.copilotModal.Input)
		case modals.CopilotActionJumpCitation:
			if cit, ok := a.copilotModal.SelectedCitation(); ok {
				return a, a.jumpToMediaAt(cit.MediaID, cit.StartSec)
			}
		}
		return a, nil
	case OverlayTelemetry:
		closed, refresh := a.telemetryModal.HandleKey(msg)
		if closed {
			a.overlay = OverlayNone
			return a, nil
		}
		if refresh {
			return a, a.fetchTelemetryCmd(20)
		}
		return a, nil
	case OverlayRadio:
		switch a.radioModal.HandleKey(msg) {
		case modals.RadioActionClose:
			a.overlay = OverlayNone
		case modals.RadioActionOpenCategory:
			return a, a.fetchRadioCategoryCmd(a.radioModal.SelectedCat)
		case modals.RadioActionSearch:
			return a, a.searchRadioCmd(a.radioModal.Query)
		case modals.RadioActionOpenTracks:
			return a, a.fetchRadioTracksCmd(a.radioModal.SelectedSt, false)
		case modals.RadioActionLoadPlaylist:
			if a.radioModal.ViewMode == modals.RadioViewTracks && len(a.radioModal.Tracks) > 0 {
				return a, a.loadCustomPlaylist(a.radioModal.Heading, a.radioModal.Tracks, a.radioModal.TrCursor)
			}
			return a, a.fetchRadioTracksCmd(a.radioModal.SelectedSt, true)
		case modals.RadioActionPlay:
			if st, ok := a.radioModal.ActiveStation(); ok {
				return a, a.playRadioSelection(st)
			}
		case modals.RadioActionSave:
			if st, ok := a.radioModal.ActiveStation(); ok {
				return a, a.saveRadioStationCmd(st)
			}
		}
		return a, nil
	case OverlayHelp:
		switch msg.String() {
		case "esc", "?", "f1", "q", "enter":
			a.overlay = OverlayNone
		case "up", "k":
			if a.helpScroll > 0 {
				a.helpScroll--
			}
		case "down", "j":
			a.helpScroll++
		case "pgup":
			a.helpScroll = max(0, a.helpScroll-5)
		case "pgdown":
			a.helpScroll += 5
		case "home", "g":
			a.helpScroll = 0
		case "end", "G":
			a.helpScroll = 999
		}
		return a, nil
	case OverlayEQ:
		switch a.eqModal.HandleKey(msg) {
		case modals.EQActionChanged:
			a.applyEQState()
		case modals.EQActionSave:
			a.applyEQState()
			a.cfg.Audio.EQ = config.EQConfig{
				Enabled: a.eqModal.Enabled,
				Preset:  a.eqModal.Preset,
				Bands:   a.eqModal.Bands,
			}
			a.persistPlayerState()
			a.statusNotice = "eq saved: " + a.eqModal.Preset
			a.overlay = OverlayNone
		case modals.EQActionRevert:
			a.applyEQState()
			a.overlay = OverlayNone
		}
		return a, nil
	case OverlayPlaylists:
		return a.handlePlaylistsKey(msg)
	case OverlaySettings:
		return a.handleSettingsKey(msg)
	}

	// Fullscreen visualizer mode keys.
	if a.fullscreen {
		switch msg.String() {
		case "V", "esc":
			a.fullscreen = false
		case "i":
			a.fullscreenHideHUD = !a.fullscreenHideHUD
		case "v":
			a.vis.NextMode()
		case "c":
			a.openVisConfig()
		case "m":
			a.toggleMute()
		case "M":
			a.toggleMonitor()
		case "n", ">":
			return a, a.playNextTrack()
		case "N", "<":
			return a, a.playPrevTrack()
		case "left":
			a.seekRelative(-10)
		case "right":
			a.seekRelative(10)
		case "-", "_":
			a.adjustVolume(-0.05)
		case "+", "=":
			a.adjustVolume(0.05)
		case "s", "z":
			a.setShuffle(!a.shuffle)
			a.persistPlayerState()
			a.syncMPRISCurrent()
		case "r":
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
		case "e":
			a.fullscreen = false
			a.eqModal.Open(a.cfg.Audio.EQ.Enabled, a.cfg.Audio.EQ.Preset, a.cfg.Audio.EQ.Bands)
			a.overlay = OverlayEQ
		case "t":
			a.openThemePicker()
		case "T":
			a.theme = nextThemeInList(a.themes, a.theme.Name)
			a.cfg.Player.Theme = a.theme.Name
			a.persistPlayerState()
		case " ":
			a.togglePlayPause()
		case "q":
			a.shutdown()
			return a, tea.Quit
		}
		return a, nil
	}

	// Live queue filter typing mode ('/').
	if a.queueFiltering {
		isYT := a.isYouTubeIndexView()
		switch msg.String() {
		case "esc":
			a.queueFiltering = false
			a.queueFilter = ""
			if isYT {
				a.ytCursor = 0
				a.ytScroll = 0
			} else {
				a.cursor = 0
				a.scroll = 0
			}
		case "enter":
			a.queueFiltering = false
		case "backspace":
			if len(a.queueFilter) > 0 {
				r := []rune(a.queueFilter)
				a.queueFilter = string(r[:len(r)-1])
				if isYT {
					a.ytCursor = 0
					a.ytScroll = 0
				} else {
					a.cursor = 0
					a.scroll = 0
				}
			}
		case "up":
			if isYT {
				if a.ytCursor > 0 {
					a.ytCursor--
				}
			} else if a.cursor > 0 {
				a.cursor--
			}
		case "down":
			if isYT {
				if cols := a.visibleYouTubeCollections(); a.ytCursor < len(cols)-1 {
					a.ytCursor++
				}
			} else if vis := a.visibleItemIndices(); a.cursor < len(vis)-1 {
				a.cursor++
			}
		default:
			if len(msg.Runes) > 0 {
				a.queueFilter += string(msg.Runes)
				if isYT {
					a.ytCursor = 0
					a.ytScroll = 0
				} else {
					a.cursor = 0
					a.scroll = 0
				}
			}
		}
		return a, nil
	}

	if a.isYouTubeIndexView() {
		cols := a.visibleYouTubeCollections()
		switch msg.String() {
		case "up", "k":
			if a.ytCursor > 0 {
				a.ytCursor--
			}
			return a, nil
		case "down", "j":
			if a.ytCursor < len(cols)-1 {
				a.ytCursor++
			}
			return a, nil
		case "enter":
			if len(cols) > 0 && a.ytCursor >= 0 && a.ytCursor < len(cols) {
				return a, a.openYouTubeCollection(cols[a.ytCursor])
			}
			return a, nil
		case "esc":
			if a.queueFilter != "" {
				a.queueFilter = ""
				a.ytCursor = 0
				a.ytScroll = 0
			}
			return a, nil
		case "f", "x", "delete", "A", "i":
			return a, nil
		}
	}

	visIndices := a.visibleItemIndices()

	switch msg.String() {
	case "q":
		a.shutdown()
		return a, tea.Quit
	case "?", "f1":
		a.helpScroll = 0
		a.overlay = OverlayHelp
	case "/":
		a.queueFiltering = true
	case "up", "k":
		if a.cursor > 0 {
			a.cursor--
		}
	case "down", "j":
		if a.cursor < len(visIndices)-1 {
			a.cursor++
		}
	case "enter":
		if len(visIndices) > 0 && a.cursor < len(visIndices) {
			return a, a.startTrackAt(visIndices[a.cursor])
		}
	case " ":
		a.togglePlayPause()
	case "n", ">":
		return a, a.playNextTrack()
	case "N", "<":
		return a, a.playPrevTrack()
	case "left":
		a.seekRelative(-10)
	case "right":
		a.seekRelative(10)
	case "[":
		a.adjustSpeed(-0.25)
	case "]":
		a.adjustSpeed(0.25)
	case "-", "_":
		a.adjustVolume(-0.05)
	case "+", "=":
		a.adjustVolume(0.05)
	case "v":
		a.vis.NextMode()
	case "V":
		a.fullscreen = true
	case "c":
		a.openVisConfig()
	case "o":
		if a.layout == LayoutCompact {
			a.layout = LayoutCockpit
			if a.opts.Sidecar != nil {
				return a, a.fetchTelemetryCmd(12)
			}
		} else {
			a.layout = LayoutCompact
		}
	case "m":
		a.toggleMute()
	case "M":
		a.toggleMonitor()
	case "t":
		a.openThemePicker()
	case "T":
		a.theme = nextThemeInList(a.themes, a.theme.Name)
		a.cfg.Player.Theme = a.theme.Name
		a.persistPlayerState()
		a.statusNotice = "theme: " + a.theme.Name
	case "S":
		a.cycleSleepTimer()
	case "e":
		a.eqModal.Open(a.cfg.Audio.EQ.Enabled, a.cfg.Audio.EQ.Preset, a.cfg.Audio.EQ.Bands)
		a.overlay = OverlayEQ
	case "f":
		return a, a.toggleFavoriteSelected()
	case "p":
		a.overlay = OverlayPlaylists
		return a, a.fetchPlaylistsCmd("")
	case "x", "delete":
		return a, a.removeSelectedItem()
	case "esc":
		if a.queueFilter != "" {
			a.queueFilter = ""
			a.cursor = 0
			a.scroll = 0
			return a, nil
		}
		if a.customPlaylistName != "" {
			a.customPlaylistID = ""
			a.customPlaylistName = ""
			a.queueFilter = ""
			a.queueFiltering = false
			a.applySourceTab()
			a.statusNotice = "view: " + sourceTabs[a.sourceTab].label
			return a, nil
		}
	case "tab":
		a.cycleSourceTab(1)
	case "shift+tab":
		a.cycleSourceTab(-1)
	case "s", "z":
		a.setShuffle(!a.shuffle)
		a.persistPlayerState()
		a.syncMPRISCurrent()
		if a.shuffle {
			a.statusNotice = "shuffle: ON (queue reordered)"
		} else {
			a.statusNotice = "shuffle: OFF (order restored)"
		}
	case "r":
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
		a.statusNotice = "repeat: " + a.repeat
	case "A":
		if vis := a.visibleItemIndices(); len(vis) > 0 && a.cursor < len(vis) {
			it := a.items[vis[a.cursor]]
			a.playNextIDs = append(a.playNextIDs, it.ID)
			a.statusNotice = "play next: " + truncate(it.Title, 36)
		}
	case "J":
		if a.customPlaylistID != "" {
			return a, a.movePlaylistItem(1)
		}
	case "K":
		if a.customPlaylistID != "" {
			return a, a.movePlaylistItem(-1)
		}
	case "H":
		if a.customPlaylistID != "" {
			return a, a.movePlaylistItemTo(0)
		}
	case "G":
		if a.customPlaylistID != "" {
			if vis := a.visibleItemIndices(); len(vis) > 0 {
				return a, a.movePlaylistItemTo(len(vis) - 1)
			}
		}
	case "u":
		a.overlay = OverlayAddURL
		a.urlInput = ""
	case "R":
		a.loading = true
		a.statusNotice = "scanning local music dirs..."
		return a, a.scanLocalCmd()
	case "i":
		if vis := a.visibleItemIndices(); len(vis) > 0 && a.cursor < len(vis) {
			return a, a.enqueueIngestCmd(a.items[vis[a.cursor]])
		}
	case "ctrl+f":
		a.searchModal.Reset()
		a.overlay = OverlaySearch
	case "l":
		idx := a.playingIdx
		if idx < 0 || idx >= len(a.items) {
			if vis := a.visibleItemIndices(); a.cursor >= 0 && a.cursor < len(vis) {
				idx = vis[a.cursor]
			}
		}
		if idx >= 0 && idx < len(a.items) {
			it := a.items[idx]
			a.lyricsModal.SetTrack(it.ID, it.Title, it.Artist)
			a.overlay = OverlayLyrics
			return a, a.fetchChunksCmd(it.ID)
		}
		a.statusNotice = "no track selected"
	case "a":
		a.copilotModal.Reset()
		a.overlay = OverlayCopilot
	case "d":
		a.telemetryModal.Loading = true
		a.overlay = OverlayTelemetry
		return a, a.fetchTelemetryCmd(20)
	case "g":
		var cats []provider.RadioCategory
		if a.opts.Radio != nil {
			cats = a.opts.Radio.Categories()
		} else {
			cats = provider.DefaultRadioCategories()
		}
		a.radioModal.Open(cats)
		a.overlay = OverlayRadio
	case ",":
		a.overlay = OverlaySettings
		a.settingsCursor = 0
		a.settingsEditing = false
		a.settingsInput = ""
	case "y":
		a.statusNotice = "syncing servers..."
		return a, a.syncServersCmd()
	}
	return a, nil
}

func (a *App) openThemePicker() {
	a.prevTheme = a.theme
	a.themeFilter = ""
	a.themeTyping = false
	a.themeCursor = findThemeIndex(a.themes, a.theme.Name)
	a.overlay = OverlayThemes
}

func (a *App) filteredThemes() []Theme {
	if a.themeFilter == "" {
		return a.themes
	}
	q := strings.ToLower(a.themeFilter)
	var out []Theme
	for _, t := range a.themes {
		if strings.Contains(strings.ToLower(t.Name), q) {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) handleThemeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := a.filteredThemes()
	switch msg.String() {
	case "esc":
		a.theme = a.prevTheme
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		if len(list) > 0 && a.themeCursor < len(list) {
			a.theme = list[a.themeCursor]
			a.cfg.Player.Theme = a.theme.Name
			if a.opts.ConfigPath != "" {
				_ = config.Save(a.opts.ConfigPath, a.cfg)
			}
			a.statusNotice = "theme applied: " + a.theme.Name
		}
		a.overlay = OverlayNone
		return a, nil
	case "/":
		a.themeTyping = true
		return a, nil
	case "up", "k":
		if !a.themeTyping || msg.String() == "up" {
			if a.themeCursor > 0 {
				a.themeCursor--
				a.theme = list[a.themeCursor]
			}
			return a, nil
		}
	case "down", "j":
		if !a.themeTyping || msg.String() == "down" {
			if a.themeCursor < len(list)-1 {
				a.themeCursor++
				a.theme = list[a.themeCursor]
			}
			return a, nil
		}
	case "backspace":
		if len(a.themeFilter) > 0 {
			r := []rune(a.themeFilter)
			a.themeFilter = string(r[:len(r)-1])
			a.themeCursor = 0
			if nl := a.filteredThemes(); len(nl) > 0 {
				a.theme = nl[0]
			}
		}
		return a, nil
	}

	if a.themeTyping && len(msg.Runes) > 0 {
		a.themeFilter += string(msg.Runes)
		a.themeCursor = 0
		if nl := a.filteredThemes(); len(nl) > 0 {
			a.theme = nl[0]
		}
	}
	return a, nil
}

func (a *App) handleAddURLKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		u := strings.TrimSpace(a.urlInput)
		a.overlay = OverlayNone
		if u == "" {
			return a, nil
		}
		a.loading = true
		a.statusNotice = "importing URL..."
		return a, a.importURLCmd(u)
	case "backspace":
		if len(a.urlInput) > 0 {
			r := []rune(a.urlInput)
			a.urlInput = string(r[:len(r)-1])
		}
	default:
		if len(msg.Runes) > 0 {
			a.urlInput += string(msg.Runes)
		}
	}
	return a, nil
}

func (a *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.fullscreen || a.overlay != OverlayNone {
		return a, nil
	}
	if a.isYouTubeIndexView() {
		cols := a.visibleYouTubeCollections()
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if a.ytCursor > 0 {
				a.ytCursor--
			}
			return a, nil
		case tea.MouseButtonWheelDown:
			if a.ytCursor < len(cols)-1 {
				a.ytCursor++
			}
			return a, nil
		case tea.MouseButtonLeft:
			if msg.Action != tea.MouseActionPress {
				return a, nil
			}
			h := max(16, a.height)
			visH := a.visualizerHeight(h - 2)
			listStartY := 7 + visH
			if a.queueFiltering || a.queueFilter != "" {
				listStartY++
			}
			if msg.Y >= listStartY && msg.Y < h-2 {
				clicked := a.ytScroll + (msg.Y - listStartY)
				if clicked >= 0 && clicked < len(cols) {
					if clicked == a.ytCursor {
						return a, a.openYouTubeCollection(cols[clicked])
					}
					a.ytCursor = clicked
				}
			}
		}
		return a, nil
	}
	vis := a.visibleItemIndices()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if a.cursor > 0 {
			a.cursor--
		}
		return a, nil
	case tea.MouseButtonWheelDown:
		if a.cursor < len(vis)-1 {
			a.cursor++
		}
		return a, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return a, nil
		}
		w := max(48, a.width)
		h := max(16, a.height)
		innerW := w - 4
		innerH := h - 2
		visH := a.visualizerHeight(innerH)

		// Row 3 is header line 3 (progress bar).
		if msg.Y == 3 && a.playingItem != nil && a.playingItem.DurationSec > 0 && !provider.IsLiveRadioItem(*a.playingItem) {
			st := audio.Status{Speed: 1.0, Volume: 1.0}
			if a.opts.Player != nil {
				st = a.opts.Player.Status()
			}
			timeStr := fmt.Sprintf("%s / %s", formatMMSS(int(st.PositionSec)), formatMMSS(a.playingItem.DurationSec))
			metaStr := fmt.Sprintf("  %3d%%  %.2gx", int(st.Volume*100+0.5), st.Speed)
			if a.muted {
				metaStr += "  MUTE"
			}
			if a.shuffle {
				metaStr += "  SHF"
			}
			if a.repeat != "off" {
				metaStr += "  RPT:" + strings.ToUpper(a.repeat)
			}
			if !a.sleepEndAt.IsZero() {
				metaStr += "  SLP"
			}
			barStart := 2 + len(timeStr) + 1
			barW := max(8, innerW-len(timeStr)-len(metaStr)-2)
			if msg.X >= barStart && msg.X < barStart+barW {
				ratio := float64(msg.X-barStart) / float64(max(1, barW-1))
				a.seekAbsolute(int(ratio * float64(a.playingItem.DurationSec)))
				return a, nil
			}
		}

		// Track rows start after border(1) + header(3) + hairline(1) + visH + hairline(1) + tabLine(1) [+ filterLine].
		listStartY := 7 + visH
		if a.queueFiltering || a.queueFilter != "" {
			listStartY++
		}
		if msg.Y >= listStartY && msg.Y < h-2 {
			clickedVPos := a.scroll + (msg.Y - listStartY)
			if clickedVPos >= 0 && clickedVPos < len(vis) {
				if clickedVPos == a.cursor {
					return a, a.startTrackAt(vis[clickedVPos])
				}
				a.cursor = clickedVPos
			}
		}
	}
	return a, nil
}
