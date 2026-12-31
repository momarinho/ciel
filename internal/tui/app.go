package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/sidecar"
	"github.com/momarinho/ciel/internal/tui/modals"
)

type App struct {
	opts      Options
	cfg       config.Config
	themes    []Theme
	theme     Theme
	prevTheme Theme

	layout            LayoutMode
	overlay           OverlayMode
	fullscreen        bool
	mini              bool
	fullscreenHideHUD bool

	vis            *Visualizer
	analyzer       *audio.Analyzer
	sampleBuf      []float64
	sampleBufL     []float64
	sampleBufR     []float64
	frame          audio.Frame
	lastFFTPublish int64
	fps            int
	width          int
	height         int

	library            []db.MediaItem
	items              []db.MediaItem
	unshuffledItems    []db.MediaItem
	ytPlaylists        []db.Playlist
	ytGroupedIDs       map[string]bool
	ytCursor           int
	ytScroll           int
	sourceTab          int
	customPlaylistID   string
	customPlaylistName string
	queueFilter        string
	queueFiltering     bool
	cursor             int
	scroll             int
	playingIdx         int
	playingItem        *db.MediaItem
	playNextIDs        []string
	shuffle            bool
	repeat             string // off | all | one
	muted              bool
	preMuteVol         float64
	sleepEndAt         time.Time
	confirmQuit        bool
	confirmQuitUntil   time.Time
	statusNotice       string
	lastSaveAt         time.Time

	// Theme picker state
	themeCursor int
	themeFilter string
	themeTyping bool

	// Visualizer config overlay state
	visCursor   int
	prevVisCfg  config.VisualizerConfig
	prevVisMode VisMode

	// Live visualizer picker state ('w')
	visPickerCursor  int
	visPickerPrev    VisMode
	visPickerPrevIdx int
	visPickerFilter  string
	visPickerTyping  bool
	customVisDir     string
	customVisCount   int
	customVisModTime time.Time

	// Embedded Visualizer Studio state ('W')
	studioTab           int
	studioCfg           config.CustomVisConfig
	studioCursor        int
	studioEditing       bool
	studioInput         string
	studioPrevMode      VisMode
	studioPrevCustomIdx int

	// Frame counter for smooth title marquee
	tickCount int

	// Settings overlay state
	settingsTab       int
	settingsCursor    int
	settingsEditing   bool
	settingsInput     string
	prevSettingsCfg   config.Config
	prevSettingsTheme Theme

	// Help overlay scroll state
	helpScroll int

	// Add URL modal state
	urlInput string
	loading  bool

	// Sidecar & Phase 2/3 modals
	sidecarOnline     bool
	ollamaOnline      bool
	pendingJobs       int
	activeStage       string
	searchModal       *modals.SearchModal
	lyricsModal       *modals.LyricsModal
	copilotModal      *modals.CopilotModal
	telemetryModal    *modals.TelemetryModal
	radioModal        *modals.RadioModal
	eqModal           *modals.EQModal
	playlistsModal    *modals.PlaylistsModal
	telemetryLogs     []sidecar.TelemetryLog
	liveLyricsMediaID string
	liveLyricsData    provider.LyricsData
	lastPreloadURI    string
	artMediaID        string
	artRendered       string
	scrobbleSentID    string
	stallRetriedID    string
	playStartedAt     int64
	autoMonitorOff    bool
}

func NewApp(opts Options) *App {
	fps := opts.Config.Player.FPS
	if fps < 15 || fps > 120 {
		fps = 60
	}
	if opts.Subsonic == nil {
		opts.Subsonic = provider.NewSubsonicProvider(provider.SubsonicConfig{
			URL:         opts.Config.Subsonic.URL,
			Username:    opts.Config.Subsonic.Username,
			PasswordEnv: opts.Config.Subsonic.PasswordEnv,
		})
	}
	if opts.Resolver != nil {
		if opts.Resolver.Subsonic == nil {
			opts.Resolver.Subsonic = opts.Subsonic
		}
	}
	themes := LoadThemeList(opts.ThemesDir)
	theme := findTheme(themes, opts.Config.Player.Theme)
	visCfg := opts.Config.Visualizer
	visCfg.Normalize()
	if opts.Player != nil {
		opts.Player.SetVolume(opts.Config.Player.Volume)
		opts.Config.Audio.EQ.Normalize()
		opts.Player.SetEQ(opts.Config.Audio.EQ.Enabled, opts.Config.Audio.EQ.Bands)
		if am, ok := opts.Player.(interface{ SetAutoMonitor(bool) }); ok {
			am.SetAutoMonitor(opts.Config.Player.AutoMonitor)
		}
	}
	vis := NewVisualizer(opts.StartVis)
	vis.SetCavaConfig(visCfg)
	customVisDir, customVisCount, customVisMod := initCustomVisualizers(vis, opts.Config.Visualizer.Mode, opts.StartVis)
	analyzer := audio.NewAnalyzer()
	analyzer.SetConfig(audio.AnalyzerConfig{
		NoiseReduction: visCfg.NoiseReduction,
		Gravity:        visCfg.Gravity,
		Sensitivity:    visCfg.Sensitivity,
		Monstercat:     visCfg.Monstercat,
	})
	var radioCats []provider.RadioCategory
	if opts.Radio != nil {
		radioCats = opts.Radio.Categories()
	} else {
		radioCats = provider.DefaultRadioCategories()
	}
	startLayout := LayoutCompact
	if strings.EqualFold(opts.Config.Player.DefaultLayout, "cockpit") {
		startLayout = LayoutCockpit
	}
	return &App{
		opts:              opts,
		cfg:               opts.Config,
		themes:            themes,
		theme:             theme,
		prevTheme:         theme,
		layout:            startLayout,
		fullscreen:        opts.StartFullscreen,
		mini:              opts.StartMini,
		fullscreenHideHUD: !opts.Config.Player.FullscreenHUD,
		vis:               vis,
		customVisDir:      customVisDir,
		customVisCount:    customVisCount,
		customVisModTime:  customVisMod,
		analyzer:          analyzer,
		sampleBuf:         make([]float64, audio.FFTSize),
		sampleBufL:        make([]float64, audio.FFTSize),
		sampleBufR:        make([]float64, audio.FFTSize),
		fps:               fps,
		playingIdx:        -1,
		shuffle:           opts.Config.Player.Shuffle,
		repeat:            opts.Config.Player.Repeat,
		sourceTab:         sourceTabIndex(opts.Config.Player.DefaultTab),
		preMuteVol:        max(0.05, opts.Config.Player.Volume),
		width:             100,
		height:            30,
		themeCursor:       findThemeIndex(themes, theme.Name),
		searchModal:       modals.NewSearchModal(),
		lyricsModal:       modals.NewLyricsModal(),
		copilotModal:      modals.NewCopilotModal(),
		telemetryModal:    modals.NewTelemetryModal(),
		radioModal:        modals.NewRadioModal(radioCats),
		eqModal:           modals.NewEQModal(opts.Config.Audio.EQ.Enabled, opts.Config.Audio.EQ.Preset, opts.Config.Audio.EQ.Bands),
		playlistsModal:    modals.NewPlaylistsModal(),
	}
}

func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		a.tickCmd(),
		a.loadLibraryCmd(""),
	}
	if a.opts.Events != nil {
		cmds = append(cmds, waitForEvent(a.opts.Events))
	}
	if a.opts.Player != nil && (a.opts.StartMonitor || a.cfg.Player.AutoMonitor) {
		if err := a.opts.Player.StartSystemMonitor(); err != nil {
			if a.opts.StartMonitor {
				a.statusNotice = "monitor error: " + err.Error()
			}
		} else {
			a.statusNotice = "system monitor active"
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) tickCmd() tea.Cmd {
	interval := time.Second / time.Duration(a.fps)
	return tea.Tick(interval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func waitForEvent(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		return a, nil

	case tickMsg:
		a.tickCount++
		if a.opts.Player != nil {
			if tap := a.opts.Player.Tap(); tap != nil {
				tap.SnapshotStereo(a.sampleBufL, a.sampleBufR)
				visW := max(16, a.width-4)
				if a.fullscreen {
					visW = max(16, a.width)
				}
				bars := CavaBarCount(visW, a.cfg.Visualizer)
				if a.vis.Mode != VisCava {
					bars = max(24, (visW)/2)
				}
				a.frame = a.analyzer.AnalyzeStereo(a.sampleBufL, a.sampleBufR, bars)
				a.maybePublishFFT()
			}
			a.maybeSaveResumePos()
		}
		a.checkSleepTimer()
		if a.confirmQuit && !a.confirmQuitUntil.IsZero() && time.Now().After(a.confirmQuitUntil) {
			a.confirmQuit = false
		}
		a.eqModal.ExpirePresetMenu(time.Now())
		a.hotReloadCustomVisualizers()
		return a, a.tickCmd()

	case libraryLoadedMsg:
		a.loading = false
		if msg.err != nil {
			a.statusNotice = "error: " + msg.err.Error()
			return a, nil
		}
		a.library = msg.items
		if msg.ytPlaylists != nil || msg.ytGroupedIDs != nil {
			a.ytPlaylists = msg.ytPlaylists
			a.ytGroupedIDs = msg.ytGroupedIDs
		}
		if msg.playlistID != "" && len(msg.playlistItems) > 0 {
			if msg.playlistItems[0].SourceType == "youtube" {
				a.sourceTab = sourceTabIndex("youtube")
			}
			a.customPlaylistID = msg.playlistID
			a.customPlaylistName = msg.playlistName
			a.queueFilter = ""
			a.queueFiltering = false
			a.unshuffledItems = nil
			a.items = append([]db.MediaItem(nil), msg.playlistItems...)
			a.syncPlayingIdx()
			if a.shuffle && len(a.items) > 1 {
				a.applyShuffleOrder(a.playingIdx)
			}
			a.cursor = 0
			a.scroll = 0
		} else if a.customPlaylistName == "" {
			a.applySourceTab()
		}
		if msg.notice != "" {
			a.statusNotice = msg.notice
		}
		return a, nil

	case streamResolvedMsg:
		a.loading = false
		if a.playingItem == nil || a.playingItem.ID != msg.item.ID {
			if a.playingIdx < 0 || a.playingIdx >= len(a.items) || a.items[a.playingIdx].ID != msg.item.ID {
				return a, nil
			}
		}
		if msg.err != nil {
			a.statusNotice = "stream error: " + msg.err.Error()
			return a, nil
		}
		if a.opts.Player != nil {
			a.opts.Player.SetReplayGain(audio.ReplayGain{
				TrackDB:  msg.item.ReplayGainTrackDB.Float64,
				AlbumDB:  msg.item.ReplayGainAlbumDB.Float64,
				HasTrack: msg.item.ReplayGainTrackDB.Valid,
				HasAlbum: msg.item.ReplayGainAlbumDB.Valid,
			})
			if err := a.opts.Player.Play(msg.streamURL, msg.startSec); err != nil {
				a.statusNotice = "playback error: " + err.Error()
				return a, nil
			}
		}
		a.dispatchPluginEvent("on_play", &msg.item)
		a.statusNotice = ""
		if msg.startSec > 0 {
			a.statusNotice = "resumed at " + formatMMSS(msg.startSec)
		}
		a.syncMPRIS("Playing")
		return a, nil

	case TrackEndedMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		if a.playingIdx >= 0 && a.playingIdx < len(a.items) {
			id := a.items[a.playingIdx].ID
			if a.opts.Store != nil {
				_ = a.opts.Store.UpdateLastPosition(context.Background(), id, 0)
			}
			a.items[a.playingIdx].LastPositionSec = 0
			for i := range a.library {
				if a.library[i].ID == id {
					a.library[i].LastPositionSec = 0
					break
				}
			}
		}
		if cmd := a.playNextTrack(); cmd != nil {
			cmds = append(cmds, cmd)
		}
		return a, tea.Batch(cmds...)

	case MPRISMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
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
			return a, tea.Quit
		}
		return a, tea.Batch(cmds...)

	case MPRISSeekMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		a.seekRelative(msg.DeltaSec)
		return a, tea.Batch(cmds...)

	case MPRISSetPosMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		a.seekAbsolute(msg.PosSec)
		return a, tea.Batch(cmds...)

	case MPRISSetVolumeMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		if a.opts.Player != nil {
			a.muted = msg.Volume == 0
			a.opts.Player.SetVolume(msg.Volume)
			a.cfg.Player.Volume = msg.Volume
			a.syncMPRISCurrent()
		}
		return a, tea.Batch(cmds...)

	case MPRISSetShuffleMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		a.setShuffle(msg.Shuffle)
		a.persistPlayerState()
		a.syncMPRISCurrent()
		return a, tea.Batch(cmds...)

	case MPRISSetLoopMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		a.repeat = msg.Repeat
		a.cfg.Player.Repeat = a.repeat
		a.syncMPRISCurrent()
		return a, tea.Batch(cmds...)

	case IPCCommandMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		if cmd := a.handleIPCCommand(msg.Req); cmd != nil {
			cmds = append(cmds, cmd)
		}
		a.publishIPCStatus()
		return a, tea.Batch(cmds...)

	case albumArtLoadedMsg:
		if a.playingItem != nil && a.playingItem.ID == msg.mediaID {
			a.artMediaID = msg.mediaID
			a.artRendered = msg.art
		}
		return a, nil

	case tea.MouseMsg:
		return a.handleMouse(msg)

	case SidecarHealthMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		if msg.Err != nil {
			a.sidecarOnline = false
			a.ollamaOnline = false
			a.statusNotice = "sidecar offline: " + truncate(msg.Err.Error(), 48)
		} else {
			a.sidecarOnline = true
			a.ollamaOnline = msg.Health.Ollama
			a.pendingJobs = msg.Health.PendingJobs
			cmds = append(cmds, a.fetchTelemetryCmd(12))
		}
		return a, tea.Batch(cmds...)

	case IngestEventMsg:
		var cmds []tea.Cmd
		if a.opts.Events != nil {
			cmds = append(cmds, waitForEvent(a.opts.Events))
		}
		ev := msg.Event
		a.sidecarOnline = true
		a.pendingJobs = ev.Pending
		a.activeStage = ev.Stage

		switch ev.Status {
		case "done":
			a.activeStage = ""
			cmds = append(cmds, a.loadLibraryCmd("indexed: "+ev.MediaID))
			if a.overlay == OverlayLyrics && a.lyricsModal.MediaID == ev.MediaID {
				cmds = append(cmds, a.fetchChunksCmd(ev.MediaID))
			}
		case "failed":
			a.activeStage = ""
			a.statusNotice = "ingest failed: " + truncate(ev.Error, 32)
		default:
			a.statusNotice = fmt.Sprintf("ingest [%s]: %s", ev.Stage, ev.MediaID)
		}
		return a, tea.Batch(cmds...)

	case ingestEnqueuedMsg:
		if msg.err != nil {
			a.statusNotice = "ingest error: " + msg.err.Error()
		} else if msg.queued == 0 {
			a.statusNotice = "already queued: " + truncate(msg.title, 28)
		} else {
			a.statusNotice = "queued for RAG ingest: " + truncate(msg.title, 28)
		}
		return a, nil

	case searchResultMsg:
		a.searchModal.SetResults(msg.query, msg.resp, msg.err)
		return a, nil

	case chunksLoadedMsg:
		a.lyricsModal.SetChunks(msg.mediaID, msg.chunks, msg.err)
		return a, nil

	case lyricsLoadedMsg:
		if msg.err == nil && a.playingItem != nil && a.playingItem.ID == msg.mediaID {
			a.liveLyricsMediaID = msg.mediaID
			a.liveLyricsData = msg.data
		}
		a.lyricsModal.SetLyrics(msg.mediaID, msg.data, msg.err)
		return a, nil

	case agentCommandMsg:
		if msg.err != nil {
			a.copilotModal.SetResult(msg.prompt, sidecar.AgentCommandResponse{}, "", msg.err)
			return a, nil
		}
		note, cmd := a.executeAgentAction(msg.resp.Action)
		a.copilotModal.SetResult(msg.prompt, msg.resp, note, nil)
		return a, tea.Batch(cmd, a.fetchTelemetryCmd(12))

	case telemetryLoadedMsg:
		if msg.err == nil {
			a.telemetryLogs = msg.logs
		}
		a.telemetryModal.SetLogs(msg.logs, msg.err)
		return a, nil

	case radioStationsMsg:
		a.radioModal.SetStations(msg.heading, msg.stations, msg.err)
		return a, nil

	case radioTracksMsg:
		if msg.loadPlaylist && msg.err == nil {
			return a, a.loadCustomPlaylist(msg.heading, msg.tracks, -1)
		}
		a.radioModal.SetTracks(msg.heading, msg.tracks, msg.err)
		return a, nil

	case playlistsLoadedMsg:
		a.playlistsModal.SetPlaylists(msg.playlists, msg.err)
		if msg.err == nil && (msg.ytPlaylists != nil || msg.ytGroupedIDs != nil) {
			a.ytPlaylists = msg.ytPlaylists
			a.ytGroupedIDs = msg.ytGroupedIDs
		}
		if msg.notice != "" {
			a.statusNotice = msg.notice
		}
		return a, nil

	case playlistItemsLoadedMsg:
		if msg.err != nil {
			a.statusNotice = "playlist error: " + msg.err.Error()
			return a, nil
		}
		a.customPlaylistID = msg.id
		a.customPlaylistName = msg.name
		a.queueFilter = ""
		a.queueFiltering = false
		a.unshuffledItems = nil
		a.items = append([]db.MediaItem(nil), msg.items...)
		a.syncPlayingIdx()
		if a.shuffle && len(a.items) > 1 {
			a.applyShuffleOrder(a.playingIdx)
		}
		a.cursor = 0
		a.scroll = 0
		a.overlay = OverlayNone
		a.statusNotice = fmt.Sprintf("playlist: %s (%d)", msg.name, len(msg.items))
		return a, nil

	case statusNoticeMsg:
		if msg.err != nil {
			a.statusNotice = "playlist error: " + msg.err.Error()
		} else if msg.notice != "" {
			a.statusNotice = msg.notice
		}
		return a, nil

	case settingsValidatedMsg:
		if len(msg.errors) > 0 {
			notice := strings.Join(msg.errors, "; ")
			if msg.summary != "" {
				notice = msg.summary + "; " + notice
			}
			a.statusNotice = "provider: " + notice
		} else if msg.summary != "" {
			a.statusNotice = "providers ok: " + msg.summary
		} else {
			a.statusNotice = "settings saved"
		}
		return a, nil

	case syncServersMsg:
		notice := fmt.Sprintf("sync: %d playlist(s), %d track(s)", msg.playlists, msg.tracks)
		if msg.empty {
			notice = "sync: no servers configured"
		}
		if len(msg.errors) > 0 {
			notice = "sync errors: " + strings.Join(msg.errors, "; ")
		}
		return a, a.loadLibraryCmd(notice)

	case tea.KeyMsg:
		return a.handleKey(msg)
	}
	return a, nil
}
