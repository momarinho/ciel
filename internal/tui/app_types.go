package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/ipc"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
	"github.com/momarinho/ciel/internal/sidecar"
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
	OverlayVisPicker
	OverlayVisStudio
	OverlayRadio
	OverlayHelp
	OverlayEQ
	OverlayPlaylists
	OverlaySettings
)

type Options struct {
	ConfigPath       string
	Config           config.Config
	Store            *db.Store
	Player           AudioEngine
	Resolver         *provider.Resolver
	Local            *provider.LocalProvider
	RSS              *provider.RSSProvider
	Radio            *provider.RadioProvider
	Subsonic         *provider.SubsonicProvider
	MPRIS            *mpris.Server
	Scrobbler        *scrobble.Scrobbler
	Plugins          *plugin.Manager
	Sidecar          SidecarAPI
	Events           chan tea.Msg
	ThemesDir        string
	OnStatus         func(ipc.StatusInfo)
	HasFFTSubscriber func() bool
	OnFFT            func([]float64)
	OnAudio          func(ipc.AudioSnapshot)

	StartMonitor     bool
	StartFullscreen  bool
	StartMini        bool
	StartVis         VisMode
	InitialResumeID  string
	InitialResumeSec int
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
	items         []db.MediaItem
	playlistID    string
	playlistName  string
	playlistItems []db.MediaItem
	ytPlaylists   []db.Playlist
	ytGroupedIDs  map[string]bool
	notice        string
	err           error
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

type docsAskMsg struct {
	question string
	resp     sidecar.DocsAskResponse
	err      error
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
	playlists    []db.Playlist
	ytPlaylists  []db.Playlist
	ytGroupedIDs map[string]bool
	notice       string
	err          error
}

type ytCollection struct {
	ID    string
	Name  string
	Count int
	Kind  string // "playlist" | "ungrouped" | "all"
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
