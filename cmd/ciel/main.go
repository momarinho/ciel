package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"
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
	"github.com/momarinho/ciel/internal/tui"
)

func main() {
	// Fast-path CLI remote control: `ciel ctl <cmd> [arg]`
	if len(os.Args) >= 2 && os.Args[1] == "ctl" {
		if len(os.Args) < 3 {
			fmt.Println("usage: ciel ctl <status|playpause|next|prev|stop|mute|shuffle|repeat|seek <sec>|vol <0-100>>")
			os.Exit(1)
		}
		arg := ""
		if len(os.Args) >= 4 {
			arg = os.Args[3]
		}
		resp, err := ipc.Send("", ipc.Request{Cmd: os.Args[2], Arg: arg})
		if err != nil {
			fmt.Fprintf(os.Stderr, "ciel ctl error: %v\n", err)
			os.Exit(1)
		}
		if !resp.OK {
			fmt.Fprintf(os.Stderr, "ciel ctl failed: %s\n", resp.Error)
			os.Exit(1)
		}
		if resp.Status != nil {
			st := resp.Status
			label := st.Title
			if st.Artist != "" {
				label = st.Artist + " - " + st.Title
			}
			fmt.Printf("[%s] %s (%02d:%02d / %02d:%02d) vol=%d%% shf=%v rpt=%s\n",
				st.State, label, st.PositionSec/60, st.PositionSec%60, st.DurationSec/60, st.DurationSec%60,
				int(st.Volume*100+0.5), st.Shuffle, st.Repeat)
		}
		return
	}

	monitorFlag := flag.Bool("monitor", false, "start in system audio monitor mode (cava-style)")
	fullscreenFlag := flag.Bool("fullscreen", false, "start in fullscreen visualizer mode")
	visFlag := flag.String("vis", "", "visualizer mode (arc-en-ciel, bebop, cava, hyperspace, drivers-high, scope)")
	themeFlag := flag.String("theme", "", "override theme name")
	scanFlag := flag.Bool("scan", false, "scan configured local music_dirs on startup")
	subsonicSyncFlag := flag.Bool("subsonic-sync", false, "sync playlists from configured Navidrome/Subsonic server on startup")
	jellyfinSyncFlag := flag.Bool("jellyfin-sync", false, "sync playlists from configured Jellyfin server on startup")
	plexSyncFlag := flag.Bool("plex-sync", false, "sync playlists from configured Plex server on startup")
	addFlag := flag.String("add", "", "import a YouTube playlist/video, RSS podcast, .m3u/.pls file, or stream URL on startup")
	flag.Parse()

	cfgPath, err := config.ConfigPath()
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *themeFlag != "" {
		cfg.Player.Theme = *themeFlag
	}

	dbPath, err := config.DBPath()
	if err != nil {
		log.Fatalf("resolve db path: %v", err)
	}
	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	localProv := provider.NewLocalProvider()
	ytProv := provider.NewYouTubeProvider(cfg.YouTube.CookiesFrom)
	rssProv := provider.NewRSSProvider()
	radioProv := provider.NewRadioProvider(cfg.Radio.CustomServers)
	subsonicProv := provider.NewSubsonicProvider(provider.SubsonicConfig{
		URL:         cfg.Subsonic.URL,
		Username:    cfg.Subsonic.Username,
		PasswordEnv: cfg.Subsonic.PasswordEnv,
	})
	jellyfinProv := provider.NewJellyfinProvider(provider.JellyfinConfig{
		URL:       cfg.Jellyfin.URL,
		UserID:    cfg.Jellyfin.UserID,
		APIKeyEnv: cfg.Jellyfin.APIKeyEnv,
	})
	plexProv := provider.NewPlexProvider(provider.PlexConfig{
		URL:       cfg.Plex.URL,
		TokenEnv:  cfg.Plex.TokenEnv,
		LibraryID: cfg.Plex.LibraryID,
	})
	var pluginMgr *plugin.Manager
	if cfg.Plugins.Enabled {
		if pDir, pErr := plugin.DefaultDir(); pErr == nil {
			pluginMgr = plugin.Load(pDir)
		}
	}
	scrobbler := scrobble.New(scrobble.Config{
		ListenBrainzEnabled:  cfg.Scrobble.ListenBrainzEnabled,
		ListenBrainzTokenEnv: cfg.Scrobble.ListenBrainzTokenEnv,
		LastFMEnabled:        cfg.Scrobble.LastFMEnabled,
		LastFMAPIKeyEnv:      cfg.Scrobble.LastFMAPIKeyEnv,
		LastFMSecretEnv:      cfg.Scrobble.LastFMSecretEnv,
		LastFMSessionEnv:     cfg.Scrobble.LastFMSessionEnv,
	})
	resolver := provider.NewResolver(ytProv)

	ctx := context.Background()
	if *scanFlag {
		if items, err := localProv.ScanDirs(ctx, cfg.Player.MusicDirs); err == nil {
			for _, it := range items {
				_ = store.UpsertMediaItem(ctx, it)
			}
		}
	}
	if *subsonicSyncFlag && subsonicProv.Configured() {
		if pls, err := subsonicProv.ListPlaylists(ctx); err != nil {
			log.Printf("subsonic sync: %v", err)
		} else {
			for _, pl := range pls {
				plID := provider.DeterministicID("pl", "subsonic:"+pl.ID)
				_ = store.CreatePlaylist(ctx, plID, pl.Name)
				if tracks, tErr := subsonicProv.PlaylistTracks(ctx, pl.ID); tErr == nil {
					for _, tr := range tracks {
						_ = store.UpsertMediaItem(ctx, tr)
						_ = store.AddToPlaylist(ctx, plID, tr.ID)
					}
				}
			}
		}
	}
	if *jellyfinSyncFlag && jellyfinProv.Configured() {
		if pls, err := jellyfinProv.ListPlaylists(ctx); err != nil {
			log.Printf("jellyfin sync: %v", err)
		} else {
			for _, pl := range pls {
				plID := provider.DeterministicID("pl", "jellyfin:"+pl.ID)
				_ = store.CreatePlaylist(ctx, plID, pl.Name)
				if tracks, tErr := jellyfinProv.PlaylistTracks(ctx, pl.ID); tErr == nil {
					for _, tr := range tracks {
						_ = store.UpsertMediaItem(ctx, tr)
						_ = store.AddToPlaylist(ctx, plID, tr.ID)
					}
				}
			}
		}
	}
	if *plexSyncFlag && plexProv.Configured() {
		if pls, err := plexProv.ListPlaylists(ctx); err != nil {
			log.Printf("plex sync: %v", err)
		} else {
			for _, pl := range pls {
				plID := provider.DeterministicID("pl", "plex:"+pl.ID)
				_ = store.CreatePlaylist(ctx, plID, pl.Name)
				if tracks, tErr := plexProv.PlaylistTracks(ctx, pl.ID); tErr == nil {
					for _, tr := range tracks {
						_ = store.UpsertMediaItem(ctx, tr)
						_ = store.AddToPlaylist(ctx, plID, tr.ID)
					}
				}
			}
		}
	}
	if u := strings.TrimSpace(*addFlag); u != "" {
		var imported []db.MediaItem
		lower := strings.ToLower(u)
		if provider.IsLocalPlaylistFile(u) {
			imported, err = provider.ImportPlaylistFile(u)
		} else if strings.Contains(lower, "youtu") {
			imported, err = ytProv.FetchURL(ctx, u)
		} else if provider.IsRadioURL(u) {
			imported, err = radioProv.ImportURL(ctx, u)
		} else {
			imported, err = rssProv.FetchFeed(ctx, u)
			if err != nil {
				if rItems, rErr := radioProv.ImportURL(ctx, u); rErr == nil && len(rItems) > 0 {
					imported = rItems
					err = nil
				}
			}
		}
		if err != nil {
			log.Printf("import %s: %v", u, err)
		} else {
			for _, it := range imported {
				_ = store.UpsertMediaItem(ctx, it)
			}
		}
	}

	events := make(chan tea.Msg, 32)
	emit := func(msg tea.Msg) {
		select {
		case events <- msg:
		default:
		}
	}

	player, err := audio.NewPlayer(func() { emit(tui.TrackEndedMsg{}) })
	if err != nil {
		log.Fatalf("init audio player: %v", err)
	}
	player.SetNormalize(audio.NormalizeConfig{
		Enabled:  cfg.Audio.Normalize.Enabled,
		Mode:     cfg.Audio.Normalize.Mode,
		PreampDB: cfg.Audio.Normalize.PreampDB,
		Limiter:  cfg.Audio.Normalize.Limiter,
	})
	player.SetCrossfade(cfg.Audio.CrossfadeSec)
	defer player.Stop()

	// MPRIS is best-effort; skip silently if D-Bus session bus is absent.
	mprisSrv, _ := mpris.Start(func(a mpris.Action) {
		emit(tui.MPRISMsg{Action: a})
	})
	if mprisSrv != nil {
		mprisSrv.SetSeekHandler(func(deltaSec int) { emit(tui.MPRISSeekMsg{DeltaSec: deltaSec}) })
		mprisSrv.SetPositionHandler(func(posSec int) { emit(tui.MPRISSetPosMsg{PosSec: posSec}) })
		mprisSrv.SetVolumeHandler(func(vol float64) { emit(tui.MPRISSetVolumeMsg{Volume: vol}) })
		mprisSrv.SetShuffleHandler(func(on bool) { emit(tui.MPRISSetShuffleMsg{Shuffle: on}) })
		mprisSrv.SetLoopHandler(func(repeat string) { emit(tui.MPRISSetLoopMsg{Repeat: repeat}) })
	}
	defer mprisSrv.Close()

	var sidecarAPI tui.SidecarAPI
	if cfg.Sidecar.Enabled {
		sup := sidecar.NewSupervisor(cfg.Sidecar.Host, cfg.Sidecar.Port, "")
		defer sup.Stop()
		sidecarAPI = sup.Client

		sidecarCtx, sidecarCancel := context.WithCancel(context.Background())
		defer sidecarCancel()

		go func() {
			if err := sup.Start(sidecarCtx); err != nil {
				emit(tui.SidecarHealthMsg{Err: err})
				return
			}
			hCtx, hCancel := context.WithTimeout(sidecarCtx, 2*time.Second)
			h, hErr := sup.Client.Health(hCtx)
			hCancel()
			emit(tui.SidecarHealthMsg{Health: h, Err: hErr})

			for sidecarCtx.Err() == nil {
				_ = sup.Client.StreamEvents(sidecarCtx, func(ev sidecar.IngestEvent) {
					emit(tui.IngestEventMsg{Event: ev})
				})
				select {
				case <-sidecarCtx.Done():
					return
				case <-time.After(1 * time.Second):
				}
			}
		}()
	}

	startVisName := cfg.Visualizer.Mode
	if strings.TrimSpace(*visFlag) != "" {
		startVisName = *visFlag
	}

	themesDir, _ := config.ThemesDir()

	var lastStatus atomic.Pointer[ipc.StatusInfo]
	initStatus := ipc.StatusInfo{State: "stopped", Volume: cfg.Player.Volume, Shuffle: cfg.Player.Shuffle, Repeat: cfg.Player.Repeat}
	lastStatus.Store(&initStatus)

	ipcSrv, _ := ipc.StartServer("", func(req ipc.Request) ipc.Response {
		if req.Cmd == "status" {
			return ipc.Response{OK: true, Status: lastStatus.Load()}
		}
		emit(tui.IPCCommandMsg{Req: req})
		return ipc.Response{OK: true, Status: lastStatus.Load()}
	})
	defer ipcSrv.Close()

	app := tui.NewApp(tui.Options{
		ConfigPath:      cfgPath,
		Config:          cfg,
		Store:           store,
		Player:          player,
		Resolver:        resolver,
		Local:           localProv,
		RSS:             rssProv,
		Radio:           radioProv,
		MPRIS:           mprisSrv,
		Scrobbler:       scrobbler,
		Plugins:         pluginMgr,
		Sidecar:         sidecarAPI,
		Events:          events,
		ThemesDir:       themesDir,
		OnStatus:        func(info ipc.StatusInfo) { c := info; lastStatus.Store(&c) },
		StartMonitor:    *monitorFlag,
		StartFullscreen: *fullscreenFlag,
		StartVis:        tui.ParseVisMode(startVisName),
	})

	progOpts := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.Player.Mouse {
		progOpts = append(progOpts, tea.WithMouseCellMotion())
	}
	p := tea.NewProgram(app, progOpts...)
	if _, err := p.Run(); err != nil {
		fmt.Printf("ciel error: %v\n", err)
	}
}
