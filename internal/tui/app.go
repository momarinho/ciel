package tui

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/ipc"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
	"github.com/momarinho/ciel/internal/sidecar"
	"github.com/momarinho/ciel/internal/tui/modals"
)

// AudioEngine abstracts *audio.Player so the TUI can be tested without audio hardware.
type AudioEngine interface {
	Tap() *audio.SampleTap
	Play(source string, startSec int) error
	Seek(posSec int) error
	SetSpeed(speed float64) error
	TogglePause()
	SetVolume(v float64)
	SetEQ(enabled bool, bands [audio.EQBandCount]float64)
	SetNormalize(cfg audio.NormalizeConfig)
	SetReplayGain(g audio.ReplayGain)
	SetCrossfade(sec int)
	Preload(source string) error
	StartSystemMonitor() error
	Stop()
	Status() audio.Status
}

// SidecarAPI abstracts *sidecar.Client for offline-resilient TUI testing.
type SidecarAPI interface {
	Health(ctx context.Context) (sidecar.HealthResponse, error)
	EnqueueIngest(ctx context.Context, mediaIDs []string) (sidecar.IngestResponse, error)
	Search(ctx context.Context, query, mediaKind string, topK int) (sidecar.SearchResponse, error)
	Chunks(ctx context.Context, mediaID string) ([]sidecar.Chunk, error)
	AgentCommand(ctx context.Context, prompt, currentMediaID string) (sidecar.AgentCommandResponse, error)
	RecentTelemetry(ctx context.Context, limit int) ([]sidecar.TelemetryLog, error)
}

type LayoutMode int

const (
	LayoutCompact LayoutMode = iota
	LayoutCockpit
)

type OverlayMode int

const (
	OverlayNone OverlayMode = iota
	OverlayThemes
	OverlayAddURL
	OverlaySearch
	OverlayLyrics
	OverlayCopilot
	OverlayTelemetry
	OverlayVisConfig
	OverlayRadio
	OverlayHelp
	OverlayEQ
	OverlayPlaylists
	OverlaySettings
)

type Options struct {
	ConfigPath string
	Config     config.Config
	Store      *db.Store
	Player     AudioEngine
	Resolver   *provider.Resolver
	Local      *provider.LocalProvider
	RSS        *provider.RSSProvider
	Radio      *provider.RadioProvider
	Subsonic   *provider.SubsonicProvider
	Jellyfin   *provider.JellyfinProvider
	Plex       *provider.PlexProvider
	MPRIS      *mpris.Server
	Scrobbler  *scrobble.Scrobbler
	Plugins    *plugin.Manager
	Sidecar    SidecarAPI
	Events     chan tea.Msg
	ThemesDir  string
	OnStatus   func(ipc.StatusInfo)

	StartMonitor    bool
	StartFullscreen bool
	StartVis        VisMode
}

type TrackEndedMsg struct{}
type MPRISMsg struct{ Action mpris.Action }
type MPRISSeekMsg struct{ DeltaSec int }
type MPRISSetPosMsg struct{ PosSec int }
type MPRISSetVolumeMsg struct{ Volume float64 }
type MPRISSetShuffleMsg struct{ Shuffle bool }
type MPRISSetLoopMsg struct{ Repeat string }
type IPCCommandMsg struct{ Req ipc.Request }
type albumArtLoadedMsg struct {
	mediaID string
	art     string
}
type IngestEventMsg struct{ Event sidecar.IngestEvent }
type SidecarHealthMsg struct {
	Health sidecar.HealthResponse
	Err    error
}

type tickMsg time.Time

type libraryLoadedMsg struct {
	items  []db.MediaItem
	notice string
	err    error
}

type streamResolvedMsg struct {
	item      db.MediaItem
	streamURL string
	startSec  int
	err       error
}

type ingestEnqueuedMsg struct {
	mediaID string
	title   string
	queued  int
	err     error
}

type searchResultMsg struct {
	query string
	resp  sidecar.SearchResponse
	err   error
}

type chunksLoadedMsg struct {
	mediaID string
	chunks  []sidecar.Chunk
	err     error
}

type agentCommandMsg struct {
	prompt string
	resp   sidecar.AgentCommandResponse
	err    error
}

type telemetryLoadedMsg struct {
	logs []sidecar.TelemetryLog
	err  error
}

type radioStationsMsg struct {
	heading  string
	stations []provider.RadioStation
	err      error
}

type radioTracksMsg struct {
	heading      string
	tracks       []provider.RadioStation
	loadPlaylist bool
	err          error
}

type playlistsLoadedMsg struct {
	playlists []db.Playlist
	notice    string
	err       error
}

type playlistItemsLoadedMsg struct {
	id    string
	name  string
	items []db.MediaItem
	err   error
}

type statusNoticeMsg struct {
	notice string
	err    error
}

type settingsValidatedMsg struct {
	summary string
	errors  []string
}

type syncServersMsg struct {
	playlists int
	tracks    int
	errors    []string
	empty     bool
}

type sourceTabDef struct {
	label      string
	sourceType string // "" = all, "fav" = favorites, "recent" = played history
}

var sourceTabs = []sourceTabDef{
	{label: "All", sourceType: ""},
	{label: "Local", sourceType: "local"},
	{label: "YouTube", sourceType: "youtube"},
	{label: "Podcasts", sourceType: "rss"},
	{label: "Radio", sourceType: "radio"},
	{label: "Favorites", sourceType: "fav"},
	{label: "Recent", sourceType: "recent"},
	{label: "Music", sourceType: "music"},
}

func sourceTabIndex(name string) int {
	want := strings.ToLower(strings.TrimSpace(name))
	for i, tab := range sourceTabs {
		if strings.ToLower(tab.label) == want || tab.sourceType == want {
			return i
		}
	}
	return 0
}

type App struct {
	opts      Options
	cfg       config.Config
	themes    []Theme
	theme     Theme
	prevTheme Theme

	layout     LayoutMode
	overlay    OverlayMode
	fullscreen bool

	vis        *Visualizer
	analyzer   *audio.Analyzer
	sampleBuf  []float64
	sampleBufL []float64
	sampleBufR []float64
	frame      audio.Frame
	fps        int
	width      int
	height     int

	library            []db.MediaItem
	items              []db.MediaItem
	unshuffledItems    []db.MediaItem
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

	// Settings overlay state
	settingsCursor  int
	settingsEditing bool
	settingsInput   string

	// Add URL modal state
	urlInput string
	loading  bool

	// Sidecar & Phase 2/3 modals
	sidecarOnline  bool
	ollamaOnline   bool
	pendingJobs    int
	activeStage    string
	searchModal    *modals.SearchModal
	lyricsModal    *modals.LyricsModal
	copilotModal   *modals.CopilotModal
	telemetryModal *modals.TelemetryModal
	radioModal     *modals.RadioModal
	eqModal        *modals.EQModal
	playlistsModal *modals.PlaylistsModal
	telemetryLogs  []sidecar.TelemetryLog
	lastPreloadURI string
	artMediaID     string
	artRendered    string
	scrobbleSentID string
	playStartedAt  int64
	autoMonitorOff bool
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
	if opts.Jellyfin == nil {
		opts.Jellyfin = provider.NewJellyfinProvider(provider.JellyfinConfig{
			URL:       opts.Config.Jellyfin.URL,
			UserID:    opts.Config.Jellyfin.UserID,
			APIKeyEnv: opts.Config.Jellyfin.APIKeyEnv,
		})
	}
	if opts.Plex == nil {
		opts.Plex = provider.NewPlexProvider(provider.PlexConfig{
			URL:       opts.Config.Plex.URL,
			TokenEnv:  opts.Config.Plex.TokenEnv,
			LibraryID: opts.Config.Plex.LibraryID,
		})
	}
	if opts.Resolver != nil {
		if opts.Resolver.Subsonic == nil {
			opts.Resolver.Subsonic = opts.Subsonic
		}
		if opts.Resolver.Jellyfin == nil {
			opts.Resolver.Jellyfin = opts.Jellyfin
		}
		if opts.Resolver.Plex == nil {
			opts.Resolver.Plex = opts.Plex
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
	return &App{
		opts:           opts,
		cfg:            opts.Config,
		themes:         themes,
		theme:          theme,
		prevTheme:      theme,
		fullscreen:     opts.StartFullscreen,
		vis:            vis,
		analyzer:       analyzer,
		sampleBuf:      make([]float64, audio.FFTSize),
		sampleBufL:     make([]float64, audio.FFTSize),
		sampleBufR:     make([]float64, audio.FFTSize),
		fps:            fps,
		playingIdx:     -1,
		shuffle:        opts.Config.Player.Shuffle,
		repeat:         opts.Config.Player.Repeat,
		sourceTab:      sourceTabIndex(opts.Config.Player.DefaultTab),
		preMuteVol:     max(0.05, opts.Config.Player.Volume),
		width:          100,
		height:         30,
		themeCursor:    findThemeIndex(themes, theme.Name),
		searchModal:    modals.NewSearchModal(),
		lyricsModal:    modals.NewLyricsModal(),
		copilotModal:   modals.NewCopilotModal(),
		telemetryModal: modals.NewTelemetryModal(),
		radioModal:     modals.NewRadioModal(radioCats),
		eqModal:        modals.NewEQModal(opts.Config.Audio.EQ.Enabled, opts.Config.Audio.EQ.Preset, opts.Config.Audio.EQ.Bands),
		playlistsModal: modals.NewPlaylistsModal(),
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

func (a *App) loadLibraryCmd(notice string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return libraryLoadedMsg{notice: notice}
		}
		items, err := a.opts.Store.ListMediaItems(context.Background())
		return libraryLoadedMsg{items: items, notice: notice, err: err}
	}
}

func (a *App) scanLocalCmd() tea.Cmd {
	return func() tea.Msg {
		if a.opts.Local == nil || a.opts.Store == nil {
			return libraryLoadedMsg{notice: "local scanner unavailable"}
		}
		ctx := context.Background()
		scanned, err := a.opts.Local.ScanDirs(ctx, a.cfg.Player.MusicDirs)
		if err != nil {
			return libraryLoadedMsg{err: err}
		}
		for _, it := range scanned {
			_ = a.opts.Store.UpsertMediaItem(ctx, it)
		}
		items, err := a.opts.Store.ListMediaItems(ctx)
		return libraryLoadedMsg{
			items:  items,
			notice: fmt.Sprintf("scanned %d local track(s)", len(scanned)),
			err:    err,
		}
	}
}

func (a *App) importURLCmd(rawURL string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		var fetched []db.MediaItem
		var err error

		lower := strings.ToLower(rawURL)
		if provider.IsLocalPlaylistFile(rawURL) {
			fetched, err = provider.ImportPlaylistFile(rawURL)
		} else if strings.Contains(lower, "youtube.com") || strings.Contains(lower, "youtu.be") {
			if a.opts.Resolver == nil || a.opts.Resolver.YouTube == nil {
				return libraryLoadedMsg{err: fmt.Errorf("youtube provider unavailable")}
			}
			fetched, err = a.opts.Resolver.YouTube.FetchURL(ctx, rawURL)
		} else if a.opts.Radio != nil && provider.IsRadioURL(rawURL) {
			fetched, err = a.opts.Radio.ImportURL(ctx, rawURL)
		} else {
			if a.opts.RSS != nil {
				fetched, err = a.opts.RSS.FetchFeed(ctx, rawURL)
			} else {
				err = fmt.Errorf("rss provider unavailable")
			}
			// Fallback: probe extensionless Icecast/Shoutcast streams or playlists.
			if err != nil && a.opts.Radio != nil {
				if rItems, rErr := a.opts.Radio.ImportURL(ctx, rawURL); rErr == nil && len(rItems) > 0 {
					fetched = rItems
					err = nil
				}
			}
		}
		if err != nil {
			return libraryLoadedMsg{err: err}
		}
		if a.opts.Store != nil {
			for _, it := range fetched {
				_ = a.opts.Store.UpsertMediaItem(ctx, it)
			}
			items, lErr := a.opts.Store.ListMediaItems(ctx)
			return libraryLoadedMsg{
				items:  items,
				notice: fmt.Sprintf("imported %d item(s)", len(fetched)),
				err:    lErr,
			}
		}
		return libraryLoadedMsg{items: fetched, notice: fmt.Sprintf("imported %d item(s)", len(fetched))}
	}
}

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

func (a *App) enqueueIngestCmd(item db.MediaItem) tea.Cmd {
	if provider.IsLiveRadioItem(item) {
		return func() tea.Msg {
			return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, err: fmt.Errorf("cannot ingest live radio stream")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if a.opts.Sidecar != nil {
			resp, err := a.opts.Sidecar.EnqueueIngest(ctx, []string{item.ID})
			if err == nil {
				return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, queued: resp.Queued}
			}
			if a.opts.Store != nil {
				if _, sErr := a.opts.Store.EnqueueIngestion(ctx, item.ID); sErr == nil {
					return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, queued: 1}
				}
			}
			return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, err: err}
		}

		if a.opts.Store != nil {
			if _, err := a.opts.Store.EnqueueIngestion(ctx, item.ID); err != nil {
				return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, err: err}
			}
			return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title, queued: 1}
		}
		return ingestEnqueuedMsg{mediaID: item.ID, title: item.Title}
	}
}

func (a *App) runSearchCmd(query, mediaKind string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Sidecar == nil {
			return searchResultMsg{query: query, err: fmt.Errorf("sidecar offline")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		resp, err := a.opts.Sidecar.Search(ctx, query, mediaKind, 15)
		return searchResultMsg{query: query, resp: resp, err: err}
	}
}

func (a *App) fetchChunksCmd(mediaID string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Sidecar == nil {
			return chunksLoadedMsg{mediaID: mediaID, err: fmt.Errorf("sidecar offline")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		chunks, err := a.opts.Sidecar.Chunks(ctx, mediaID)
		return chunksLoadedMsg{mediaID: mediaID, chunks: chunks, err: err}
	}
}

func (a *App) agentCommandCmd(prompt string) tea.Cmd {
	curID := ""
	if a.playingIdx >= 0 && a.playingIdx < len(a.items) {
		curID = a.items[a.playingIdx].ID
	}
	return func() tea.Msg {
		if a.opts.Sidecar == nil {
			return agentCommandMsg{prompt: prompt, err: fmt.Errorf("sidecar offline")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		resp, err := a.opts.Sidecar.AgentCommand(ctx, prompt, curID)
		return agentCommandMsg{prompt: prompt, resp: resp, err: err}
	}
}

func (a *App) fetchRadioCategoryCmd(cat provider.RadioCategory) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Radio == nil {
			return radioStationsMsg{heading: cat.Label, err: fmt.Errorf("radio provider unavailable")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if cat.ServerURL != "" {
			stations, err := a.opts.Radio.FetchCustomServerStations(ctx, cat.ServerURL)
			return radioStationsMsg{heading: cat.Label, stations: stations, err: err}
		}
		stations, err := a.opts.Radio.SearchStations(ctx, "", cat.Tag, 30)
		return radioStationsMsg{heading: cat.Label, stations: stations, err: err}
	}
}

func (a *App) searchRadioCmd(query string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Radio == nil {
			return radioStationsMsg{heading: query, err: fmt.Errorf("radio provider unavailable")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		stations, err := a.opts.Radio.SearchStations(ctx, query, "", 30)
		return radioStationsMsg{heading: query, stations: stations, err: err}
	}
}

func (a *App) fetchRadioTracksCmd(st provider.RadioStation, loadPlaylist bool) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Radio == nil {
			return radioTracksMsg{heading: st.Name, loadPlaylist: loadPlaylist, err: fmt.Errorf("radio provider unavailable")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		tracks, err := a.opts.Radio.FetchCustomServerTracks(ctx, st.ServerURL, st.ID, st.Name, st.TracksURL)
		return radioTracksMsg{heading: st.Name, tracks: tracks, loadPlaylist: loadPlaylist, err: err}
	}
}

func (a *App) saveRadioStationCmd(st provider.RadioStation) tea.Cmd {
	if !st.IsLive && st.TrackCount > 0 {
		return a.saveRadioPlaylistCmd(st)
	}
	item := provider.StationToMediaItem(st)
	return func() tea.Msg {
		if a.opts.Store != nil {
			if err := a.opts.Store.UpsertMediaItem(context.Background(), item); err != nil {
				return libraryLoadedMsg{err: err}
			}
			items, err := a.opts.Store.ListMediaItems(context.Background())
			return libraryLoadedMsg{items: items, notice: "saved radio: " + truncate(item.Title, 24), err: err}
		}
		return libraryLoadedMsg{items: append(append([]db.MediaItem(nil), a.library...), item), notice: "saved radio: " + truncate(item.Title, 24)}
	}
}

// saveRadioPlaylistCmd fetches every track from a playlist-style radio station
// and stores them in SQLite as a persistent playlist (visible from 'p').
func (a *App) saveRadioPlaylistCmd(st provider.RadioStation) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return libraryLoadedMsg{err: fmt.Errorf("save playlist: database unavailable")}
		}
		if a.opts.Radio == nil {
			return libraryLoadedMsg{err: fmt.Errorf("save playlist: radio provider unavailable")}
		}

		fetchCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		tracks, err := a.opts.Radio.FetchCustomServerTracks(fetchCtx, st.ServerURL, st.ID, st.Name, st.TracksURL)
		cancel()
		if err != nil {
			return libraryLoadedMsg{err: fmt.Errorf("save playlist: %w", err)}
		}
		if len(tracks) == 0 {
			return libraryLoadedMsg{err: fmt.Errorf("save playlist: no tracks found")}
		}

		name := strings.TrimSpace(st.Name)
		if name == "" {
			name = "Radio Playlist"
		}
		ctx := context.Background()
		items := make([]db.MediaItem, 0, len(tracks))
		for _, tr := range tracks {
			item := provider.StationToMediaItem(tr)
			if err := a.opts.Store.UpsertMediaItem(ctx, item); err != nil {
				return libraryLoadedMsg{err: err}
			}
			items = append(items, item)
		}

		plID := provider.DeterministicID("pl", "radio:"+st.ServerURL+":"+st.ID)
		pls, err := a.opts.Store.ListPlaylists(ctx)
		if err != nil {
			return libraryLoadedMsg{err: err}
		}
		targetID := plID
		found := false
		for _, pl := range pls {
			if pl.ID == plID || pl.Name == name {
				targetID = pl.ID
				found = true
				break
			}
		}
		if !found {
			if err := a.opts.Store.CreatePlaylist(ctx, plID, name); err != nil {
				return libraryLoadedMsg{err: err}
			}
		}
		for _, item := range items {
			if err := a.opts.Store.AddToPlaylist(ctx, targetID, item.ID); err != nil {
				return libraryLoadedMsg{err: err}
			}
		}

		lib, err := a.opts.Store.ListMediaItems(ctx)
		notice := fmt.Sprintf("saved playlist: %s (%d)", truncate(name, 24), len(items))
		return libraryLoadedMsg{items: lib, notice: notice, err: err}
	}
}

func (a *App) loadCustomPlaylist(name string, stations []provider.RadioStation, playIdx int) tea.Cmd {
	if len(stations) == 0 {
		a.statusNotice = "playlist is empty"
		return nil
	}
	items := make([]db.MediaItem, len(stations))
	for i, st := range stations {
		items[i] = provider.StationToMediaItem(st)
	}
	pinIdx := playIdx
	if pinIdx >= len(items) {
		pinIdx = -1
	}
	a.customPlaylistID = ""
	a.customPlaylistName = name
	a.queueFilter = ""
	a.queueFiltering = false
	a.unshuffledItems = nil
	a.items = items
	if a.shuffle && len(a.items) > 1 {
		a.applyShuffleOrder(pinIdx)
		playIdx = 0
	} else if playIdx < 0 || playIdx >= len(items) {
		playIdx = 0
	}
	a.cursor = playIdx
	a.scroll = 0
	a.playNextIDs = nil
	a.overlay = OverlayNone
	a.statusNotice = fmt.Sprintf("playlist: %s (%d)", truncate(name, 20), len(items))
	return a.startTrackAtWithSeek(playIdx, 0)
}

func (a *App) playRadioSelection(selected provider.RadioStation) tea.Cmd {
	// Track-based playlist: load all tracks as a dedicated active playlist.
	if a.radioModal.ViewMode == modals.RadioViewTracks && len(a.radioModal.Tracks) > 0 {
		name := "Playlist"
		if a.radioModal.Heading != "" {
			name = a.radioModal.Heading
		}
		playIdx := 0
		for i, st := range a.radioModal.Tracks {
			if st.ID == selected.ID && st.StreamURL == selected.StreamURL {
				playIdx = i
				break
			}
		}
		return a.loadCustomPlaylist(name, a.radioModal.Tracks, playIdx)
	}

	// Live-only station: play just that station without dumping search results as a fake playlist.
	return a.loadCustomPlaylist("LIVE: "+selected.Name, []provider.RadioStation{selected}, 0)
}

func (a *App) applySourceTab() {
	tab := sourceTabs[a.sourceTab]
	a.customPlaylistID = ""
	a.customPlaylistName = ""
	switch tab.sourceType {
	case "":
		a.items = append([]db.MediaItem(nil), a.library...)
	case "fav":
		filtered := make([]db.MediaItem, 0, len(a.library))
		for _, it := range a.library {
			if it.IsFavorite {
				filtered = append(filtered, it)
			}
		}
		a.items = filtered
	case "recent":
		filtered := make([]db.MediaItem, 0, len(a.library))
		for _, it := range a.library {
			if it.PlayCount > 0 {
				filtered = append(filtered, it)
			}
		}
		sort.Slice(filtered, func(i, j int) bool {
			return filtered[i].LastPlayedAt.String > filtered[j].LastPlayedAt.String
		})
		a.items = filtered
	case "music":
		filtered := make([]db.MediaItem, 0, len(a.library))
		for _, it := range a.library {
			if it.SourceType != "rss" && !provider.IsLiveRadioItem(it) && it.MediaKind != "spoken" {
				filtered = append(filtered, it)
			}
		}
		a.items = filtered
	default:
		filtered := make([]db.MediaItem, 0, len(a.library))
		for _, it := range a.library {
			if it.SourceType == tab.sourceType {
				filtered = append(filtered, it)
			}
		}
		a.items = filtered
	}
	a.unshuffledItems = nil
	a.syncPlayingIdx()
	if a.shuffle && len(a.items) > 1 {
		a.applyShuffleOrder(a.playingIdx)
	}
	if a.cursor >= len(a.items) {
		a.cursor = max(0, len(a.items)-1)
	}
	a.scroll = 0
	a.syncPlayingIdx()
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

func (a *App) cycleSourceTab(dir int) {
	a.queueFilter = ""
	a.queueFiltering = false
	if a.customPlaylistName != "" {
		// Leaving a temporary radio playlist returns cleanly to library tabs.
		a.customPlaylistName = ""
		a.sourceTab = 0
	} else {
		a.sourceTab = (a.sourceTab + dir + len(sourceTabs)) % len(sourceTabs)
	}
	a.applySourceTab()
	a.statusNotice = "view: " + sourceTabs[a.sourceTab].label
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

func (a *App) fetchTelemetryCmd(limit int) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Sidecar == nil {
			return telemetryLoadedMsg{err: fmt.Errorf("sidecar offline")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		logs, err := a.opts.Sidecar.RecentTelemetry(ctx, limit)
		return telemetryLoadedMsg{logs: logs, err: err}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		return a, nil

	case tickMsg:
		if a.opts.Player != nil {
			if tap := a.opts.Player.Tap(); tap != nil {
				tap.SnapshotStereo(a.sampleBufL, a.sampleBufR)
				visW := max(16, a.width-4)
				if a.fullscreen {
					visW = max(16, a.width)
				}
				bars := CavaBarCount(visW, a.cfg.Visualizer)
				if a.vis.Mode != VisCava {
					bars = max(16, (a.width-6)/3)
				}
				a.frame = a.analyzer.AnalyzeStereo(a.sampleBufL, a.sampleBufR, bars)
			}
			a.maybeSaveResumePos()
		}
		a.checkSleepTimer()
		return a, a.tickCmd()

	case libraryLoadedMsg:
		a.loading = false
		if msg.err != nil {
			a.statusNotice = "error: " + msg.err.Error()
			return a, nil
		}
		a.library = msg.items
		if a.customPlaylistName == "" {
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
		if a.playingIdx >= 0 && a.playingIdx < len(a.items) && a.opts.Store != nil {
			_ = a.opts.Store.UpdateLastPosition(context.Background(), a.items[a.playingIdx].ID, 0)
			a.items[a.playingIdx].LastPositionSec = 0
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
		switch msg.String() {
		case "esc":
			a.queueFiltering = false
			a.queueFilter = ""
			a.cursor = 0
			a.scroll = 0
		case "enter":
			a.queueFiltering = false
		case "backspace":
			if len(a.queueFilter) > 0 {
				r := []rune(a.queueFilter)
				a.queueFilter = string(r[:len(r)-1])
				a.cursor = 0
				a.scroll = 0
			}
		case "up":
			if a.cursor > 0 {
				a.cursor--
			}
		case "down":
			if vis := a.visibleItemIndices(); a.cursor < len(vis)-1 {
				a.cursor++
			}
		default:
			if len(msg.Runes) > 0 {
				a.queueFilter += string(msg.Runes)
				a.cursor = 0
				a.scroll = 0
			}
		}
		return a, nil
	}

	visIndices := a.visibleItemIndices()

	switch msg.String() {
	case "q":
		a.shutdown()
		return a, tea.Quit
	case "?", "f1":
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
			a.overlay = OverlayRadio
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

type visConfigField struct {
	label string
	value func(c config.VisualizerConfig, mode VisMode) string
	step  func(c *config.VisualizerConfig, mode *VisMode, dir int)
}

var visBarStyles = []string{"cava", "led", "block", "dot"}
var visOrientations = []string{"bottom", "top", "center", "stereo-mirror"}

var visConfigFields = []visConfigField{
	{
		label: "Mode",
		value: func(_ config.VisualizerConfig, mode VisMode) string { return mode.String() },
		step: func(c *config.VisualizerConfig, mode *VisMode, dir int) {
			next := (int(*mode) + dir + int(visModeCount)) % int(visModeCount)
			*mode = VisMode(next)
			c.Mode = mode.Slug()
		},
	},
	{
		label: "Bar Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.BarStyle },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarStyle = cycleString(visBarStyles, c.BarStyle, dir)
		},
	},
	{
		label: "Orientation",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Orientation },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Orientation = cycleString(visOrientations, c.Orientation, dir)
		},
	},
	{
		label: "Bar Width",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.BarWidth) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarWidth = clampInt(c.BarWidth+dir, 1, 6)
		},
	},
	{
		label: "Bar Spacing",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.BarSpacing) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarSpacing = clampInt(c.BarSpacing+dir, 0, 4)
		},
	},
	{
		label: "Bars (0=auto)",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			if c.Bars == 0 {
				return "auto"
			}
			return fmt.Sprintf("%d", c.Bars)
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bars = clampInt(c.Bars+dir*4, 0, 128)
		},
	},
	{
		label: "Reverse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Reverse) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Reverse = !c.Reverse },
	},
	{
		label: "Peak Hold",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.PeakHold) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.PeakHold = !c.PeakHold },
	},
	{
		label: "Monstercat",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Monstercat) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Monstercat = !c.Monstercat },
	},
	{
		label: "Sensitivity",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Sensitivity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Sensitivity = round2(clampFloat(c.Sensitivity+float64(dir)*0.1, 0.2, 3.0))
		},
	},
	{
		label: "Gravity",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Gravity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Gravity = round2(clampFloat(c.Gravity+float64(dir)*0.1, 0.2, 3.0))
		},
	},
	{
		label: "Noise Reduction",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.2f", c.NoiseReduction) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.NoiseReduction = round2(clampFloat(c.NoiseReduction+float64(dir)*0.05, 0.0, 0.95))
		},
	},
}

var driversHighSunStyles = []string{"striped", "solid", "ring", "off"}
var driversHighSkylines = []string{"eq", "mountains", "off"}
var driversHighPalettes = []string{"theme", "outrun", "synth", "emerald", "mono"}

var driversHighConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Sun Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.SunStyle },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.SunStyle = cycleString(driversHighSunStyles, c.DriversHigh.SunStyle, dir)
		},
	},
	{
		label: "Skyline",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.Skyline },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Skyline = cycleString(driversHighSkylines, c.DriversHigh.Skyline, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Palette = cycleString(driversHighPalettes, c.DriversHigh.Palette, dir)
		},
	},
	{
		label: "Stars",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.DriversHigh.Stars) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.DriversHigh.Stars = !c.DriversHigh.Stars },
	},
	{
		label: "Horizon",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			return fmt.Sprintf("%d%%", int(c.DriversHigh.Horizon*100+0.5))
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Horizon = round2(clampFloat(c.DriversHigh.Horizon+float64(dir)*0.05, 0.20, 0.60))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.DriversHigh.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Speed = round2(clampFloat(c.DriversHigh.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	{
		label: "Grid Density",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.DriversHigh.GridDensity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.GridDensity = clampInt(c.DriversHigh.GridDensity+dir, 4, 12)
		},
	},
	{
		label: "Road Lanes",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.DriversHigh.RoadLanes) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.RoadLanes = clampInt(c.DriversHigh.RoadLanes+dir, 2, 8)
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			return fmt.Sprintf("%.1fx", c.DriversHigh.BeatPulse)
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.BeatPulse = round2(clampFloat(c.DriversHigh.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
}

var arcEnCielStyles = []string{"line", "filled", "dotted"}
var arcEnCielPalettes = []string{"theme", "prism", "ocean", "sunset", "mono"}

var arcEnCielConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Wave Count",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.ArcEnCiel.WaveCount) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.WaveCount = clampInt(c.ArcEnCiel.WaveCount+dir, 1, 3)
		},
	},
	{
		label: "Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.Style },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Style = cycleString(arcEnCielStyles, c.ArcEnCiel.Style, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Palette = cycleString(arcEnCielPalettes, c.ArcEnCiel.Palette, dir)
		},
	},
	{
		label: "Mirror",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.ArcEnCiel.Mirror) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.ArcEnCiel.Mirror = !c.ArcEnCiel.Mirror },
	},
	{
		label: "Amplitude",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.ArcEnCiel.Amplitude) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Amplitude = round2(clampFloat(c.ArcEnCiel.Amplitude+float64(dir)*0.1, 0.4, 1.6))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.ArcEnCiel.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Speed = round2(clampFloat(c.ArcEnCiel.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
}

var bebopPalettes = []string{"theme", "noir", "amber", "ocean", "mono"}

var bebopConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Bar Width",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.Bebop.BarWidth) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.BarWidth = clampInt(c.Bebop.BarWidth+dir, 1, 4)
		},
	},
	{
		label: "Bar Spacing",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.Bebop.BarSpacing) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.BarSpacing = clampInt(c.Bebop.BarSpacing+dir, 0, 3)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Bebop.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Palette = cycleString(bebopPalettes, c.Bebop.Palette, dir)
		},
	},
	{
		label: "Peak Hold",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Bebop.PeakHold) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Bebop.PeakHold = !c.Bebop.PeakHold },
	},
	{
		label: "Mirror",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Bebop.Mirror) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Bebop.Mirror = !c.Bebop.Mirror },
	},
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[10], // Gravity (shared FFT)
}

var hyperspaceDirections = []string{"forward", "reverse"}
var hyperspacePalettes = []string{"theme", "cyan", "amber", "crimson", "mono"}

var hyperspaceConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Stars",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.Hyperspace.Stars) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Stars = clampInt(c.Hyperspace.Stars+dir*12, 24, 160)
		},
	},
	{
		label: "Direction",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Hyperspace.Direction },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Direction = cycleString(hyperspaceDirections, c.Hyperspace.Direction, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Hyperspace.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Palette = cycleString(hyperspacePalettes, c.Hyperspace.Palette, dir)
		},
	},
	{
		label: "Trail",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.Trail) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Trail = round2(clampFloat(c.Hyperspace.Trail+float64(dir)*0.25, 0.5, 3.0))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Speed = round2(clampFloat(c.Hyperspace.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.BeatPulse) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.BeatPulse = round2(clampFloat(c.Hyperspace.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
}

var scopeStyles = []string{"line", "mirror", "bars", "dots"}
var scopePalettes = []string{"theme", "phosphor", "amber", "cyan", "mono"}

var scopeConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Scope.Style },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Style = cycleString(scopeStyles, c.Scope.Style, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Scope.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Palette = cycleString(scopePalettes, c.Scope.Palette, dir)
		},
	},
	{
		label: "Gain",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Scope.Gain) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Gain = round2(clampFloat(c.Scope.Gain+float64(dir)*0.1, 0.4, 2.5))
		},
	},
	{
		label: "Baseline",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Baseline) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Baseline = !c.Scope.Baseline },
	},
	{
		label: "Thickness",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Thickness) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Thickness = !c.Scope.Thickness },
	},
}

func (a *App) activeVisConfigFields() []visConfigField {
	switch a.vis.Mode {
	case VisArcEnCiel:
		return arcEnCielConfigFields
	case VisBebop:
		return bebopConfigFields
	case VisHyperspace:
		return hyperspaceConfigFields
	case VisDriversHigh:
		return driversHighConfigFields
	case VisPodcastScope:
		return scopeConfigFields
	default:
		return visConfigFields
	}
}

func (a *App) openVisConfig() {
	a.cfg.Visualizer.Normalize()
	a.prevVisCfg = a.cfg.Visualizer
	a.prevVisMode = a.vis.Mode
	a.visCursor = 0
	a.overlay = OverlayVisConfig
}

func (a *App) applyVisConfig() {
	a.cfg.Visualizer.Normalize()
	a.vis.SetCavaConfig(a.cfg.Visualizer)
	a.analyzer.SetConfig(audio.AnalyzerConfig{
		NoiseReduction: a.cfg.Visualizer.NoiseReduction,
		Gravity:        a.cfg.Visualizer.Gravity,
		Sensitivity:    a.cfg.Visualizer.Sensitivity,
		Monstercat:     a.cfg.Visualizer.Monstercat,
	})
}

func (a *App) handleVisConfigKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := a.activeVisConfigFields()
	if a.visCursor >= len(fields) {
		a.visCursor = 0
	}
	switch msg.String() {
	case "esc", "c":
		a.cfg.Visualizer = a.prevVisCfg
		a.vis.Mode = a.prevVisMode
		a.applyVisConfig()
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		a.cfg.Visualizer.Mode = a.vis.Mode.Slug()
		a.applyVisConfig()
		if a.opts.ConfigPath != "" {
			_ = config.Save(a.opts.ConfigPath, a.cfg)
		}
		a.statusNotice = "visualizer config saved"
		a.overlay = OverlayNone
		return a, nil
	case "up", "k":
		if a.visCursor > 0 {
			a.visCursor--
		}
		return a, nil
	case "down", "j":
		if a.visCursor < len(fields)-1 {
			a.visCursor++
		}
		return a, nil
	case "left", "h":
		fields[a.visCursor].step(&a.cfg.Visualizer, &a.vis.Mode, -1)
		a.applyVisConfig()
		return a, nil
	case "right", "l", " ":
		fields[a.visCursor].step(&a.cfg.Visualizer, &a.vis.Mode, 1)
		a.applyVisConfig()
		return a, nil
	}
	return a, nil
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

func (a *App) executeAgentAction(act sidecar.AgentAction) (string, tea.Cmd) {
	switch act.Type {
	case "queue_tracks":
		added := 0
		firstIdx := -1
		for _, id := range act.MediaIDs {
			for i, it := range a.items {
				if it.ID == id {
					if firstIdx == -1 {
						firstIdx = i
					}
					a.playNextIDs = append(a.playNextIDs, id)
					added++
					break
				}
			}
		}
		if added == 0 {
			return "no matching tracks in local library", nil
		}
		if a.playingIdx < 0 && firstIdx >= 0 {
			a.playNextIDs = a.playNextIDs[1:]
			return fmt.Sprintf("playing + queued %d track(s)", added), a.startTrackAtWithSeek(firstIdx, 0)
		}
		return fmt.Sprintf("queued %d track(s)", added), nil

	case "seek_to":
		if a.playingIdx >= 0 && a.playingIdx < len(a.items) && a.items[a.playingIdx].ID == act.MediaID && a.opts.Player != nil {
			if err := a.opts.Player.Seek(act.TimestampSec); err == nil {
				return fmt.Sprintf("seeked to %s", formatMMSS(act.TimestampSec)), nil
			}
		}
		for i, it := range a.items {
			if it.ID == act.MediaID {
				a.cursor = i
				return fmt.Sprintf("jumping to %s at %s", truncate(it.Title, 20), formatMMSS(act.TimestampSec)), a.startTrackAtWithSeek(i, act.TimestampSec)
			}
		}
		return "target track not in library", nil

	case "summarize_segment":
		return fmt.Sprintf("summary [%s-%s] (%d citations)", formatMMSS(act.StartSec), formatMMSS(act.EndSec), len(act.Citations)), nil
	default:
		return "unknown action: " + act.Type, nil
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
				return a.startTrackAt(i)
			}
		}
	}

	if a.repeat == "one" && a.playingIdx >= 0 {
		return a.startTrackAt(a.playingIdx)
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
	return a.startTrackAt(next)
}

func (a *App) playPrevTrack() tea.Cmd {
	if len(a.items) == 0 {
		return nil
	}
	prev := a.playingIdx - 1
	if prev < 0 {
		prev = len(a.items) - 1
	}
	return a.startTrackAt(prev)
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
	if a.customPlaylistID == "" || a.opts.Store == nil {
		a.statusNotice = "reorder: open a saved playlist first"
		return nil
	}
	vis := a.visibleItemIndices()
	if a.cursor < 0 || a.cursor >= len(vis) {
		return nil
	}
	target := a.cursor + delta
	if target < 0 || target >= len(vis) {
		return nil
	}
	rawA, rawB := vis[a.cursor], vis[target]
	a.items[rawA], a.items[rawB] = a.items[rawB], a.items[rawA]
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
		return statusNoticeMsg{notice: "reordered playlist: " + truncate(name, 24)}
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

func (a *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.fullscreen || a.overlay != OverlayNone {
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
		visH := max(5, min(9, innerH/3))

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

func (a *App) toggleFavoriteSelected() tea.Cmd {
	vis := a.visibleItemIndices()
	if len(vis) == 0 || a.cursor < 0 || a.cursor >= len(vis) {
		return nil
	}
	idx := vis[a.cursor]
	a.items[idx].IsFavorite = !a.items[idx].IsFavorite
	fav := a.items[idx].IsFavorite
	id := a.items[idx].ID
	for i := range a.library {
		if a.library[i].ID == id {
			a.library[i].IsFavorite = fav
			break
		}
	}
	if a.playingItem != nil && a.playingItem.ID == id {
		a.playingItem.IsFavorite = fav
	}
	if fav {
		a.statusNotice = "favorited ♥ " + truncate(a.items[idx].Title, 22)
	} else {
		a.statusNotice = "unfavorited " + truncate(a.items[idx].Title, 22)
	}
	if sourceTabs[a.sourceTab].sourceType == "fav" && a.customPlaylistName == "" {
		a.applySourceTab()
	}
	if a.opts.Store != nil {
		return func() tea.Msg {
			_, _ = a.opts.Store.ToggleFavorite(context.Background(), id)
			return nil
		}
	}
	return nil
}

func (a *App) fetchPlaylistsCmd(notice string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return playlistsLoadedMsg{notice: notice}
		}
		pls, err := a.opts.Store.ListPlaylists(context.Background())
		return playlistsLoadedMsg{playlists: pls, notice: notice, err: err}
	}
}

func (a *App) handlePlaylistsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	act := a.playlistsModal.HandleKey(msg)
	switch act {
	case modals.PlaylistActionClose:
		a.overlay = OverlayNone
	case modals.PlaylistActionOpen:
		if pl, ok := a.playlistsModal.Selected(); ok {
			return a, func() tea.Msg {
				if a.opts.Store == nil {
					return playlistItemsLoadedMsg{id: pl.ID, name: pl.Name, err: fmt.Errorf("db unavailable")}
				}
				items, err := a.opts.Store.ListPlaylistItems(context.Background(), pl.ID)
				return playlistItemsLoadedMsg{id: pl.ID, name: pl.Name, items: items, err: err}
			}
		}
	case modals.PlaylistActionCreate:
		name := strings.TrimSpace(a.playlistsModal.Input)
		if name == "" || a.opts.Store == nil {
			return a, nil
		}
		id := provider.DeterministicID("pl", name)
		return a, func() tea.Msg {
			if err := a.opts.Store.CreatePlaylist(context.Background(), id, name); err != nil {
				return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
			}
			pls, err := a.opts.Store.ListPlaylists(context.Background())
			return playlistsLoadedMsg{playlists: pls, notice: "created playlist: " + name, err: err}
		}
	case modals.PlaylistActionRename:
		pl, ok := a.playlistsModal.Selected()
		name := strings.TrimSpace(a.playlistsModal.Input)
		if !ok || name == "" || a.opts.Store == nil {
			return a, nil
		}
		return a, func() tea.Msg {
			ctx := context.Background()
			if err := a.opts.Store.RenamePlaylist(ctx, pl.ID, name); err != nil {
				return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
			}
			pls, err := a.opts.Store.ListPlaylists(ctx)
			return playlistsLoadedMsg{playlists: pls, notice: "renamed playlist: " + name, err: err}
		}
	case modals.PlaylistActionSaveQueue:
		name := strings.TrimSpace(a.playlistsModal.Input)
		if name == "" || a.opts.Store == nil {
			return a, nil
		}
		if len(a.items) == 0 {
			a.statusNotice = "queue is empty"
			return a, nil
		}
		items := append([]db.MediaItem(nil), a.items...)
		id := provider.DeterministicID("pl", name)
		return a, func() tea.Msg {
			ctx := context.Background()
			pls, err := a.opts.Store.ListPlaylists(ctx)
			if err != nil {
				return playlistsLoadedMsg{err: err}
			}
			for _, pl := range pls {
				if pl.Name == name {
					return playlistsLoadedMsg{playlists: pls, err: fmt.Errorf("playlist already exists: %s", name)}
				}
			}
			if err := a.opts.Store.ReplacePlaylist(ctx, id, name, items); err != nil {
				return playlistsLoadedMsg{playlists: pls, err: err}
			}
			pls, err = a.opts.Store.ListPlaylists(ctx)
			return playlistsLoadedMsg{playlists: pls, notice: fmt.Sprintf("saved queue: %s (%d)", name, len(items)), err: err}
		}
	case modals.PlaylistActionDelete:
		if pl, ok := a.playlistsModal.Selected(); ok && a.opts.Store != nil {
			return a, func() tea.Msg {
				if err := a.opts.Store.DeletePlaylist(context.Background(), pl.ID); err != nil {
					return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
				}
				pls, err := a.opts.Store.ListPlaylists(context.Background())
				return playlistsLoadedMsg{playlists: pls, notice: "deleted playlist: " + pl.Name, err: err}
			}
		}
	case modals.PlaylistActionAddCurrent:
		pl, ok := a.playlistsModal.Selected()
		if !ok || a.opts.Store == nil {
			return a, nil
		}
		var target *db.MediaItem
		if vis := a.visibleItemIndices(); len(vis) > 0 && a.cursor >= 0 && a.cursor < len(vis) {
			it := a.items[vis[a.cursor]]
			target = &it
		} else if a.playingItem != nil {
			it := *a.playingItem
			target = &it
		}
		if target == nil {
			a.statusNotice = "no track selected"
			return a, nil
		}
		item := *target
		return a, func() tea.Msg {
			ctx := context.Background()
			_ = a.opts.Store.UpsertMediaItem(ctx, item)
			if err := a.opts.Store.AddToPlaylist(ctx, pl.ID, item.ID); err != nil {
				return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
			}
			pls, err := a.opts.Store.ListPlaylists(ctx)
			return playlistsLoadedMsg{playlists: pls, notice: fmt.Sprintf("added to %s", pl.Name), err: err}
		}
	case modals.PlaylistActionAddQueue:
		pl, ok := a.playlistsModal.Selected()
		if !ok || a.opts.Store == nil {
			return a, nil
		}
		if len(a.items) == 0 {
			a.statusNotice = "queue is empty"
			return a, nil
		}
		items := append([]db.MediaItem(nil), a.items...)
		return a, func() tea.Msg {
			ctx := context.Background()
			for _, item := range items {
				if err := a.opts.Store.UpsertMediaItem(ctx, item); err != nil {
					return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
				}
				if err := a.opts.Store.AddToPlaylist(ctx, pl.ID, item.ID); err != nil {
					return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
				}
			}
			pls, err := a.opts.Store.ListPlaylists(ctx)
			return playlistsLoadedMsg{playlists: pls, notice: fmt.Sprintf("added %d track(s) to %s", len(items), pl.Name), err: err}
		}
	case modals.PlaylistActionImportFile:
		p := strings.TrimSpace(a.playlistsModal.Input)
		if p == "" || a.opts.Store == nil {
			return a, nil
		}
		return a, func() tea.Msg {
			items, err := provider.ImportPlaylistFile(p)
			if err != nil {
				return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
			}
			ctx := context.Background()
			name := strings.TrimSuffix(p[strings.LastIndex(p, "/")+1:], ".m3u8")
			name = strings.TrimSuffix(name, ".m3u")
			name = strings.TrimSuffix(name, ".pls")
			if name == "" {
				name = "Imported"
			}
			plID := provider.DeterministicID("pl", name+":"+p)
			_ = a.opts.Store.CreatePlaylist(ctx, plID, name)
			for _, it := range items {
				_ = a.opts.Store.UpsertMediaItem(ctx, it)
				_ = a.opts.Store.AddToPlaylist(ctx, plID, it.ID)
			}
			pls, lErr := a.opts.Store.ListPlaylists(ctx)
			return playlistsLoadedMsg{playlists: pls, notice: fmt.Sprintf("imported %s (%d)", name, len(items)), err: lErr}
		}
	case modals.PlaylistActionExportFile:
		p := strings.TrimSpace(a.playlistsModal.Input)
		if p == "" {
			return a, nil
		}
		itemsCopy := append([]db.MediaItem(nil), a.items...)
		return a, func() tea.Msg {
			if err := provider.ExportM3U(p, itemsCopy); err != nil {
				return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
			}
			return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, notice: fmt.Sprintf("exported %d tracks to %s", len(itemsCopy), p)}
		}
	}
	return a, nil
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

func (a *App) shutdown() {
	a.persistPlayerState()
	a.saveCurrentResumePos()
	a.stopPlaybackWithEvent()
}

// --- Rendering ---

func (a *App) View() string {
	w := max(48, a.width)
	h := max(16, a.height)

	// Fullscreen unobstructed visualizer mode.
	if a.fullscreen {
		return a.vis.Render(a.frame, w, h, a.theme)
	}

	innerW := w - 4 // Outer frame (2) + horizontal padding (2)
	innerH := h - 2 // Outer frame top/bottom (2)

	borderStyle := lipgloss.NewStyle().Foreground(a.theme.Border)
	hairline := borderStyle.Render(strings.Repeat("─", innerW))

	header := a.renderHeader(innerW)
	footer := a.renderFooter(innerW)

	// Visualizer height: clean unobstructed strip.
	visH := max(5, min(9, innerH/3))
	visBlock := a.vis.Render(a.frame, innerW, visH, a.theme)

	// Remaining height for body (header=3 lines, 3 hairlines=3, footer=1).
	bodyH := max(4, innerH-3-visH-3-1)

	var body string
	switch a.overlay {
	case OverlayThemes:
		body = a.renderThemePicker(innerW, bodyH)
	case OverlayVisConfig:
		body = a.renderVisConfig(innerW, bodyH)
	case OverlayAddURL:
		body = a.renderAddURL(innerW, bodyH)
	case OverlaySearch:
		body = a.searchModal.View(innerW, bodyH, a.modalPalette())
	case OverlayLyrics:
		posSec := 0
		if a.opts.Player != nil {
			posSec = int(a.opts.Player.Status().PositionSec)
		}
		body = a.lyricsModal.View(innerW, bodyH, posSec, a.modalPalette())
	case OverlayCopilot:
		body = a.copilotModal.View(innerW, bodyH, a.modalPalette())
	case OverlayTelemetry:
		body = a.telemetryModal.View(innerW, bodyH, a.modalPalette())
	case OverlayRadio:
		body = a.radioModal.View(innerW, bodyH, a.modalPalette())
	case OverlayHelp:
		body = a.renderHelp(innerW, bodyH)
	case OverlayEQ:
		body = a.eqModal.View(innerW, bodyH, a.modalPalette())
	case OverlayPlaylists:
		body = a.playlistsModal.View(innerW, bodyH, a.modalPalette())
	case OverlaySettings:
		body = a.renderSettings(innerW, bodyH)
	default:
		if a.layout == LayoutCockpit && innerW >= 72 {
			body = a.renderCockpitBody(innerW, bodyH)
		} else {
			body = a.renderQueue(innerW, bodyH)
		}
	}

	content := strings.Join([]string{
		header,
		hairline,
		visBlock,
		hairline,
		body,
		hairline,
		footer,
	}, "\n")

	frameStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(a.theme.Border).
		Padding(0, 1).
		Width(w - 2).
		Height(h - 2)

	return frameStyle.Render(content)
}

func (a *App) renderHeader(w int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	st := audio.Status{Speed: 1.0, Volume: 1.0}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	modeLabel := "compact"
	if a.layout == LayoutCockpit {
		modeLabel = "cockpit"
	}
	rightTop := muted.Render(fmt.Sprintf("%s · %s · %s", a.vis.Mode, modeLabel, a.theme.Name))
	line1 := joinLR(accent.Render("C I E L"), rightTop, w)

	var trackText string
	var dur int
	switch {
	case st.State == audio.StateMonitor:
		trackText = accent.Render("● PC AUDIO") + muted.Render("  bars follow system output · play a track to switch")
	case a.playingItem != nil:
		it := *a.playingItem
		dur = it.DurationSec
		badge := muted.Render("[" + strings.ToUpper(it.SourceType) + "] ")
		label := it.Title
		if it.Artist != "" {
			label = it.Artist + " - " + it.Title
		}
		suffix := ""
		if st.State == audio.StatePaused && a.cfg.Player.AutoMonitor && !a.autoMonitorOff {
			suffix = muted.Render("  · bars: PC audio")
		}
		trackText = badge + fg.Render(truncate(label, max(12, w-26-lipgloss.Width(suffix)))) + suffix
	default:
		trackText = muted.Render("♪ No track loaded  (R local · u URL · g radio)")
	}

	stateTag := muted.Render("■ Stopped")
	switch st.State {
	case audio.StatePlaying:
		stateTag = accent.Render("▶ Playing")
	case audio.StatePaused:
		stateTag = muted.Render("⏸ Paused")
	case audio.StateMonitor:
		stateTag = accent.Render("◎ Live")
	}
	line2 := joinLR(trackText, stateTag, w)

	posSec := int(st.PositionSec)
	durStr := formatMMSS(dur)
	if a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem) {
		durStr = "LIVE"
	}
	timeStr := fmt.Sprintf("%s / %s", formatMMSS(posSec), durStr)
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
		mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
		metaStr += fmt.Sprintf("  SLP:%dm", mins)
	}
	if a.cfg.Audio.EQ.Enabled {
		metaStr += "  EQ"
	}

	barW := max(8, w-len(timeStr)-len(metaStr)-2)
	ratio := 0.0
	if dur > 0 {
		ratio = min(1.0, float64(posSec)/float64(dur))
	}
	filled := int(ratio * float64(barW))
	bar := accent.Render(strings.Repeat("━", filled)) +
		muted.Render(strings.Repeat("─", max(0, barW-filled)))

	metaStyled := muted.Render(fmt.Sprintf("  %3d%%  %.2gx", int(st.Volume*100+0.5), st.Speed))
	if a.muted {
		metaStyled += lipgloss.NewStyle().Foreground(a.theme.Peak).Render("  MUTE")
	}
	if a.shuffle {
		metaStyled += accent.Render("  SHF")
	}
	if a.repeat != "off" {
		metaStyled += accent.Render("  RPT:" + strings.ToUpper(a.repeat))
	}
	if !a.sleepEndAt.IsZero() {
		mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
		metaStyled += accent.Render(fmt.Sprintf("  SLP:%dm", mins))
	}
	if a.cfg.Audio.EQ.Enabled {
		metaStyled += accent.Render("  EQ")
	}
	line3 := muted.Render(timeStr) + " " + bar + metaStyled
	return strings.Join([]string{line1, line2, line3}, "\n")
}

func (a *App) renderCockpitBody(w, h int) string {
	leftW := max(26, w/3)
	rightW := w - leftW - 3 // 3 cols for " │ "

	leftLines := strings.Split(a.renderSidePanels(leftW, h), "\n")
	rightLines := strings.Split(a.renderQueue(rightW, h), "\n")
	sep := lipgloss.NewStyle().Foreground(a.theme.Border).Render(" │ ")

	var out strings.Builder
	for i := 0; i < h; i++ {
		if i > 0 {
			out.WriteByte('\n')
		}
		l := ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := ""
		if i < len(rightLines) {
			r = rightLines[i]
		}
		out.WriteString(padRight(l, leftW) + sep + r)
	}
	return out.String()
}

func (a *App) renderSidePanels(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	border := lipgloss.NewStyle().Foreground(a.theme.Border)

	musicTotal, musicIdx, spokenTotal, spokenIdx := 0, 0, 0, 0
	for _, it := range a.items {
		if it.MediaKind == "spoken" {
			spokenTotal++
			if it.IndexedAt.Valid && it.IndexedAt.String != "" {
				spokenIdx++
			}
		} else {
			musicTotal++
			if it.IndexedAt.Valid && it.IndexedAt.String != "" {
				musicIdx++
			}
		}
	}

	workerLine := "Sidecar: offline"
	if a.sidecarOnline {
		mode := "bm25"
		if a.ollamaOnline {
			mode = "ollama"
		}
		if a.activeStage != "" {
			workerLine = fmt.Sprintf("Sidecar: %s (%s · q:%d)", a.activeStage, mode, a.pendingJobs)
		} else {
			workerLine = fmt.Sprintf("Sidecar: online (%s · q:%d)", mode, a.pendingJobs)
		}
	}

	routerLine := "Router: standby"
	sparkLine := "LLM ms: " + modals.BrailleSparkline(nil, min(12, max(6, w-10)))
	if len(a.telemetryLogs) > 0 {
		latest := a.telemetryLogs[0]
		pass := 0
		lats := make([]int, 0, len(a.telemetryLogs))
		for i := len(a.telemetryLogs) - 1; i >= 0; i-- {
			l := a.telemetryLogs[i]
			if l.GuardrailOK == 1 {
				pass++
			}
			lats = append(lats, l.LLMMS)
		}
		routerLine = fmt.Sprintf("Router: %s (%d%%)", latest.RouteTier, pass*100/len(a.telemetryLogs))
		sparkLine = "LLM ms: " + modals.BrailleSparkline(lats, min(12, max(6, w-10)))
	}

	barW := max(8, w-14)
	lines := []string{
		accent.Render("RAG / INGEST"),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Music "), miniBar(musicIdx, musicTotal, barW, a.theme), musicIdx, musicTotal),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Spoken"), miniBar(spokenIdx, spokenTotal, barW, a.theme), spokenIdx, spokenTotal),
		muted.Render(truncate(workerLine, w)),
		border.Render(strings.Repeat("─", w)),
		accent.Render("TELEMETRY"),
		fg.Render(truncate(routerLine, w)),
		accent.Render(truncate(sparkLine, w)),
		fg.Render("Engine: ") + muted.Render("ffmpeg s16le 44.1kHz"),
	}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		lines = append(lines, fmt.Sprintf("%s %s %d%%",
			muted.Render("Buffer"),
			miniBar(int(st.BufferFill*100), 100, barW, a.theme),
			int(st.BufferFill*100),
		))
	}

	if a.artRendered != "" && h >= 14 {
		lines = append(lines, border.Render(strings.Repeat("─", w)))
		artLines := strings.Split(a.artRendered, "\n")
		lines = append(lines, artLines...)
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) visibleItemIndices() []int {
	q := strings.ToLower(strings.TrimSpace(a.queueFilter))
	out := make([]int, 0, len(a.items))
	for i, it := range a.items {
		if q == "" {
			out = append(out, i)
			continue
		}
		hay := strings.ToLower(it.Title + " " + it.Artist + " " + it.SourceType)
		if strings.Contains(hay, q) {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) renderQueue(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	visIdx := a.visibleItemIndices()

	// Top line: active playlist / source tabs bar.
	var tabLine string
	if a.customPlaylistName != "" {
		shf := "[SHF:OFF]"
		if a.shuffle {
			shf = "[SHF:ON]"
		}
		rpt := "[RPT:" + strings.ToUpper(a.repeat) + "]"
		left := accent.Render("▸ "+truncate(a.customPlaylistName, max(8, w-42))) + "  " + muted.Render(shf+" "+rpt)
		right := muted.Render(fmt.Sprintf("%d/%d · Esc radio · Tab lib", min(a.cursor+1, len(visIdx)), len(visIdx)))
		tabLine = joinLR(left, right, w)
	} else {
		var parts []string
		for i, tab := range sourceTabs {
			if i == a.sourceTab {
				parts = append(parts, accent.Render("["+tab.label+"]"))
			} else {
				parts = append(parts, muted.Render(tab.label))
			}
		}
		left := strings.Join(parts, "  ")
		right := muted.Render(fmt.Sprintf("%d/%d", min(a.cursor+1, len(visIdx)), len(visIdx)))
		if len(visIdx) == 0 {
			right = muted.Render("0 items")
		}
		tabLine = joinLR(left, right, w)
	}

	headerLines := []string{tabLine}
	if a.queueFiltering || a.queueFilter != "" {
		cur := ""
		if a.queueFiltering {
			cur = "█"
		}
		headerLines = append(headerLines, fg.Render("filter> "+truncate(a.queueFilter, max(8, w-10))+cur))
	}

	listH := max(1, h-len(headerLines))
	if len(visIdx) == 0 {
		lines := make([]string, h)
		copy(lines, headerLines)
		pos := len(headerLines)
		if pos < h {
			if a.queueFilter != "" {
				lines[pos] = muted.Render("No tracks match filter. Press Esc to clear.")
			} else if a.sourceTab == 0 {
				lines[pos] = muted.Render("Library is empty.")
			} else {
				lines[pos] = muted.Render("No items in " + sourceTabs[a.sourceTab].label + ". Press Tab to switch source.")
			}
		}
		if a.queueFilter == "" {
			if pos+2 < h {
				lines[pos+2] = fg.Render("  R") + muted.Render("  Scan local music_dirs from config.toml")
			}
			if pos+3 < h {
				lines[pos+3] = fg.Render("  u") + muted.Render("  Import YouTube, RSS podcast, or radio URL")
			}
			if pos+4 < h {
				lines[pos+4] = fg.Render("  g") + muted.Render("  Open Radio Browser (categories & playlists)")
			}
		}
		return strings.Join(lines, "\n")
	}

	// Keep cursor in viewport.
	if a.cursor >= len(visIdx) {
		a.cursor = max(0, len(visIdx)-1)
	}
	if a.cursor < a.scroll {
		a.scroll = a.cursor
	}
	if a.cursor >= a.scroll+listH {
		a.scroll = a.cursor - listH + 1
	}

	lines := make([]string, 0, h)
	lines = append(lines, headerLines...)
	for row := 0; row < listH; row++ {
		vPos := a.scroll + row
		if vPos >= len(visIdx) {
			lines = append(lines, "")
			continue
		}
		idx := visIdx[vPos]
		it := a.items[idx]
		prefix := "  "
		if idx == a.playingIdx {
			prefix = "▶ "
		} else if vPos == a.cursor {
			prefix = "> "
		}

		ragBadge := "[---]"
		if it.IndexedAt.Valid && it.IndexedAt.String != "" {
			ragBadge = "[RAG]"
		}
		src := strings.ToUpper(it.SourceType)
		if len(src) > 3 {
			src = src[:3]
		}
		dur := formatMMSS(it.DurationSec)
		if provider.IsLiveRadioItem(it) {
			dur = "LIVE "
		} else if it.SourceType == "radio" && it.DurationSec == 0 {
			dur = " TRK "
		}
		rightMeta := fmt.Sprintf(" %s %s %s", src, ragBadge, dur)

		title := it.Title
		if it.Artist != "" {
			title = it.Artist + " — " + it.Title
		}
		favMark := ""
		if it.IsFavorite {
			favMark = "♥ "
		}
		avail := max(8, w-len(prefix)-len(rightMeta)-len(favMark)-6)
		numFmt := "%02d"
		if len(a.items) >= 100 {
			numFmt = "%03d"
		}
		left := fmt.Sprintf("%s"+numFmt+". %s%s", prefix, idx+1, favMark, truncate(title, avail))

		if vPos == a.cursor {
			lines = append(lines, joinLR(accent.Render(left), muted.Render(rightMeta), w))
		} else if idx == a.playingIdx {
			lines = append(lines, joinLR(fg.Bold(true).Render(left), muted.Render(rightMeta), w))
		} else {
			lines = append(lines, joinLR(fg.Render(left), muted.Render(rightMeta), w))
		}
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (a *App) renderThemePicker(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	list := a.filteredThemes()
	header := fmt.Sprintf("Themes %d/%d", min(a.themeCursor+1, len(list)), len(list))
	if a.themeFilter != "" || a.themeTyping {
		header += "   / " + a.themeFilter + "█"
	}

	lines := []string{muted.Render(header)}
	visRows := max(1, h-1)
	start := 0
	if a.themeCursor >= visRows {
		start = a.themeCursor - visRows + 1
	}

	for i := 0; i < visRows; i++ {
		idx := start + i
		if idx >= len(list) {
			lines = append(lines, "")
			continue
		}
		name := list[idx].Name
		if name == "default" {
			name = "default - terminal colors"
		}
		if idx == a.themeCursor {
			lines = append(lines, accent.Render("> "+truncate(name, w-2)))
		} else {
			lines = append(lines, fg.Render("  "+truncate(name, w-2)))
		}
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderVisConfig(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	fields := a.activeVisConfigFields()
	if a.visCursor >= len(fields) {
		a.visCursor = 0
	}

	lines := make([]string, 0, h)
	title := "VISUALIZER CONFIG · " + strings.ToUpper(a.vis.Mode.String()) + "  (←/→ adjust · Enter save · Esc revert)"
	lines = append(lines, accent.Render(truncate(title, w)))

	avail := max(1, h-1)
	start := 0
	if a.visCursor >= avail {
		start = a.visCursor - avail + 1
	}

	for i := start; i < len(fields) && len(lines) < h; i++ {
		f := fields[i]
		val := f.value(a.cfg.Visualizer, a.vis.Mode)
		row := fmt.Sprintf("%-16s  < %s >", f.label, val)
		if i == a.visCursor {
			lines = append(lines, accent.Render("▸ "+truncate(row, max(8, w-2))))
		} else {
			lines = append(lines, fg.Render("  "+truncate(row, max(8, w-2))))
		}
	}

	for len(lines) < h {
		if len(lines) == h-1 && a.vis.Mode == VisCava && len(a.cfg.Visualizer.Gradient) == 0 {
			lines = append(lines, muted.Render(truncate("  gradient: theme (Low → Mid → High → Peak) · override via config.toml", w)))
		} else {
			lines = append(lines, "")
		}
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderAddURL(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	lines := make([]string, h)
	lines[0] = accent.Render("Import YouTube, RSS Podcast, Radio Stream (.m3u/.m3u8/.pls) or Audio URL")
	if h > 2 {
		lines[2] = fg.Render("> " + truncate(a.urlInput, max(10, w-4)) + "█")
	}
	if h > 4 {
		lines[4] = muted.Render("Enter: import into SQLite library   Esc: cancel")
	}
	return strings.Join(lines, "\n")
}

func (a *App) renderHelp(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	rows := []string{
		accent.Render("KEYBOARD SHORTCUTS") + muted.Render("  (press ?, Esc, or Enter to close)"),
		"",
		accent.Render("Playback"),
		fg.Render("  Enter play   Space pause/resume   n/> next   N/< prev   ←/→ seek"),
		fg.Render("  s/z shuffle  r repeat   -/+ vol   m mute   e EQ   [/] spd   S sleep"),
		"",
		accent.Render("Playlists & Radio"),
		fg.Render("  Tab/S-Tab tabs   p playlists   f fav   / filter   A next   x remove   J/K reorder"),
		fg.Render("  g radio browser (/ filter, Enter load/play, o peek, s save)"),
		fg.Render("  u import URL (YouTube/RSS/.m3u/.pls/stream)   R scan local dirs"),
		fg.Render("  y sync servers   , settings"),
		"",
		accent.Render("Visuals, Themes & AI"),
		fg.Render("  v cycle vis   V fullscreen   c vis config   t/T theme   M monitor"),
		fg.Render("  o compact/cockpit   Ctrl+F RAG   l lyrics   a AI   i ingest   d stats"),
	}

	lines := make([]string, 0, h)
	for i := 0; i < len(rows) && i < h; i++ {
		lines = append(lines, truncate(rows[i], w))
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderFooter(w int) string {
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent)

	st := audio.Status{}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	var hints string
	switch a.overlay {
	case OverlayThemes:
		hints = "↑↓ preview · Enter apply · / filter · Esc cancel"
	case OverlayVisConfig:
		hints = "↑↓ field · ←→ adjust · Enter save · Esc revert"
	case OverlayAddURL:
		hints = "Enter import · Esc cancel"
	case OverlaySearch:
		hints = "Enter search/play · Tab filter · ↑↓ select · Esc close"
	case OverlayLyrics:
		hints = "↑↓ scroll · f follow · l/Esc close"
	case OverlayCopilot:
		hints = "Enter ask/jump · ↑↓ cite · Esc close"
	case OverlayTelemetry:
		hints = "r refresh · ↑↓ scroll · d/Esc close"
	case OverlayRadio:
		hints = "↑↓ nav · / filter · Enter load/play · o peek · s save · Esc back"
	case OverlayHelp:
		hints = "?/Esc/Enter close"
	case OverlayEQ:
		hints = "←→ band · ↑↓ ±1dB · p preset · ␣ on/off · r flat · Enter save · Esc revert"
	case OverlayPlaylists:
		hints = "Enter open · a add · A add queue · s save queue · r rename · n new · i import · w export · d delete"
	case OverlaySettings:
		hints = "↑↓ field · ←→ adjust · Enter edit · s save · Esc cancel"
	default:
		if a.queueFiltering {
			hints = "Type to filter · ↑↓ move · Enter keep · Esc clear"
		} else {
			isLive := a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem)
			switch st.State {
			case audio.StateMonitor:
				hints = "M stop mon · v/V vis · c cfg · t theme · ? help · q quit"
			case audio.StatePlaying:
				if isLive {
					hints = "␣ pause · m mute · g radio · -/+ vol · v/V vis · c cfg · ? help · q quit"
				} else {
					hints = "␣ pause · n/N skip · ←→ seek · s shf · r rpt · m mute · -/+ vol · / filter · ? help"
				}
			case audio.StatePaused:
				if isLive {
					hints = "␣ resume · m mute · g radio · -/+ vol · v/V vis · c cfg · ? help · q quit"
				} else {
					hints = "␣ resume · n/N skip · ←→ seek · s shf · r rpt · m mute · -/+ vol · / filter · ? help"
				}
			default:
				hints = "↵ play · Tab list · / filter · p playlists · g radio · v/V vis · c cfg · ? help · q quit"
			}
		}
	}

	if a.statusNotice != "" {
		return joinLR(muted.Render(truncate(hints, max(12, w-len(a.statusNotice)-2))), accent.Render(a.statusNotice), w)
	}
	return muted.Render(truncate(hints, w))
}

func (a *App) modalPalette() modals.Palette {
	return modals.Palette{
		Fg:      a.theme.Fg,
		Muted:   a.theme.Muted,
		Border:  a.theme.Border,
		Accent:  a.theme.Accent,
		Accent2: a.theme.Accent2,
		Peak:    a.theme.Peak,
	}
}

// --- Helpers ---

func formatMMSS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}

func joinLR(left, right string, width int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	gap := width - lw - rw
	if gap < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func miniBar(val, total, w int, t Theme) string {
	filled := 0
	if total > 0 && val > 0 {
		filled = min(w, val*w/total)
	}
	return lipgloss.NewStyle().Foreground(t.Accent).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("░", max(0, w-filled)))
}

func cycleString(options []string, current string, dir int) string {
	idx := 0
	for i, s := range options {
		if s == current {
			idx = i
			break
		}
	}
	next := (idx + dir + len(options)) % len(options)
	return options[next]
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round2(v float64) float64 {
	if v < 0 {
		return float64(int(v*100-0.5)) / 100
	}
	return float64(int(v*100+0.5)) / 100
}

func boolOnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
