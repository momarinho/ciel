package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/daemon"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/ipc"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
	"github.com/momarinho/ciel/internal/sidecar"
	"github.com/momarinho/ciel/internal/tui"
	"github.com/momarinho/ciel/internal/version"
)

func versionLine() string {
	return "ciel " + version.String()
}

func parseCtlArgs(args []string) (string, string, error) {
	if len(args) == 0 {
		return "", "", fmt.Errorf("usage: ciel ctl <status|playpause|next|prev|stop|mute|shuffle|repeat|fav|seek <sec>|vol <0-100>|speed <val>|eq <preset|on|off>|vis <cava|bebop|scope|next>|jump <idx|id>|shutdown>")
	}
	arg := ""
	if len(args) >= 2 {
		arg = args[1]
	}
	return args[0], arg, nil
}

func syncRequested(flagValue, onStart bool) bool {
	return flagValue || onStart
}

func main() {
	// Fast-path headless daemon subcommand: `ciel daemon [start|stop|status]`
	daemonMode := false
	if len(os.Args) >= 2 && os.Args[1] == "daemon" {
		sub := "start"
		if len(os.Args) >= 3 {
			sub = strings.ToLower(strings.TrimSpace(os.Args[2]))
		}
		switch sub {
		case "status":
			if ipc.Probe("") {
				fmt.Println("ciel daemon is running")
				return
			}
			fmt.Println("ciel daemon is stopped")
			os.Exit(1)
		case "stop":
			resp, err := ipc.Send("", ipc.Request{Cmd: "shutdown"})
			if err != nil {
				fmt.Fprintf(os.Stderr, "ciel daemon stop error: %v\n", err)
				os.Exit(1)
			}
			if !resp.OK {
				fmt.Fprintf(os.Stderr, "ciel daemon stop failed: %s\n", resp.Error)
				os.Exit(1)
			}
			fmt.Println("ciel daemon stopped")
			return
		case "start":
			daemonMode = true
			os.Args = append([]string{os.Args[0]}, os.Args[3:]...)
		default:
			fmt.Fprintf(os.Stderr, "usage: ciel daemon [start|stop|status]\n")
			os.Exit(1)
		}
	}

	// Fast-path CLI remote control: `ciel ctl <cmd> [arg]`
	if len(os.Args) >= 2 && os.Args[1] == "ctl" {
		ctlCmd, arg, ctlErr := parseCtlArgs(os.Args[2:])
		if ctlErr != nil {
			fmt.Println(ctlErr)
			os.Exit(1)
		}
		resp, err := ipc.Send("", ipc.Request{Cmd: ctlCmd, Arg: arg})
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

	// Fast-path interactive setup wizard: `ciel setup`
	if len(os.Args) >= 2 && os.Args[1] == "setup" {
		cfgPath, err := config.ConfigPath()
		if err != nil {
			log.Fatalf("resolve config path: %v", err)
		}
		cfg, err := config.Load(cfgPath)
		if err != nil {
			log.Fatalf("load config: %v", err)
		}
		themesDir, _ := config.ThemesDir()
		setupModel := tui.NewSetupModel(cfgPath, cfg, themesDir)
		p := tea.NewProgram(setupModel, tea.WithAltScreen())
		finalModel, err := p.Run()
		if err != nil {
			log.Fatalf("ciel setup error: %v", err)
		}
		if sm, ok := finalModel.(*tui.SetupModel); !ok || !sm.LaunchPlayer {
			return
		}
		// Strip "setup" so flag.Parse() works seamlessly when launching straight into the player.
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	}

	monitorFlag := flag.Bool("monitor", false, "start in system audio monitor mode (cava-style)")
	fullscreenFlag := flag.Bool("fullscreen", false, "start in fullscreen visualizer mode")
	miniFlag := flag.Bool("mini", false, "start in compact standalone mini-player mode")
	standaloneFlag := flag.Bool("standalone", false, "run without attaching to or spawning ciel daemon")
	visFlag := flag.String("vis", "", "visualizer mode (arc-en-ciel, bebop, cava, hyperspace, drivers-high, scope, rooftop)")
	themeFlag := flag.String("theme", "", "override theme name")
	scanFlag := flag.Bool("scan", false, "scan configured local music_dirs on startup")
	subsonicSyncFlag := flag.Bool("subsonic-sync", false, "sync playlists from configured Navidrome/Subsonic server on startup")
	addFlag := flag.String("add", "", "import a YouTube playlist/video, RSS podcast, .m3u/.pls file, or stream URL on startup")
	versionFlag := flag.Bool("version", false, "print version and build metadata")
	flag.Parse()
	if *versionFlag {
		fmt.Println(versionLine())
		return
	}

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

	themesDir, _ := config.ThemesDir()

	// Limit interactive Ciel TUI windows to one at a time (daemon, ctl, and desktop shell stay free).
	var initialResumeID string
	var initialResumeSec int
	if !daemonMode {
		releaseUI, ok := daemon.AcquireUILock("")
		if !ok {
			fmt.Fprintln(os.Stderr, "ciel is already open in another window")
			return
		}
		defer releaseUI()
	}

	// Client attach path: keep audio in a single daemon/host process so shell + TUI stay synced.
	if !daemonMode && !*standaloneFlag {
		shouldAttach := false
		if *miniFlag {
			if !ipc.Probe("") {
				if err := daemon.SpawnBackground(""); err != nil {
					log.Printf("auto-spawn daemon failed (%v); falling back to standalone mini", err)
				} else {
					shouldAttach = true
				}
			} else {
				shouldAttach = true
			}
		} else if ipc.Probe("") {
			shouldAttach = true
		}
		if shouldAttach {
			if *miniFlag {
				tui.ApplyMiniWindow(true, cfg.Player.MiniResizeWindow)
			}
			client := tui.NewClientModel("", cfg, themesDir, *miniFlag)
			progOpts := []tea.ProgramOption{tea.WithAltScreen()}
			if cfg.Player.Mouse {
				progOpts = append(progOpts, tea.WithMouseCellMotion())
			}
			p := tea.NewProgram(client, progOpts...)
			if _, err := p.Run(); err != nil {
				fmt.Printf("ciel client error: %v\n", err)
			}
			if !client.SwitchToFull {
				if *miniFlag {
					tui.ApplyMiniWindow(false, cfg.Player.MiniResizeWindow)
				}
				return
			}
			tui.ApplyMiniWindow(false, cfg.Player.MiniResizeWindow)
			handoff := client.LastStatus()
			_, _ = ipc.Send("", ipc.Request{Cmd: "shutdown"})
			deadline := time.Now().Add(1500 * time.Millisecond)
			for ipc.Probe("") && time.Now().Before(deadline) {
				time.Sleep(30 * time.Millisecond)
			}
			*miniFlag = false
			if handoff.State == "monitor" {
				*monitorFlag = true
			} else if handoff.State == "playing" && handoff.ID != "" {
				initialResumeID = handoff.ID
				initialResumeSec = handoff.PositionSec
			}
		}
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
	var pluginMgr *plugin.Manager
	if cfg.Plugins.Enabled {
		if pDir, pErr := plugin.DefaultDir(); pErr == nil {
			pluginMgr = plugin.Load(pDir)
		}
	}
	scrobbler := scrobble.New(scrobble.Config{
		ListenBrainzEnabled:  cfg.Scrobble.ListenBrainzEnabled,
		ListenBrainzTokenEnv: cfg.Scrobble.ListenBrainzTokenEnv,
	})
	resolver := provider.NewResolver(ytProv)
	resolver.Subsonic = subsonicProv

	ctx := context.Background()
	if migrated, err := provider.CanonicalizeStoredRemoteURIs(ctx, store); err != nil {
		log.Printf("catalog migration: %v", err)
	} else if migrated > 0 {
		log.Printf("catalog migration: %d remote item(s) moved to canonical URIs", migrated)
	}
	if *scanFlag {
		if items, err := localProv.ScanDirs(ctx, cfg.Player.MusicDirs); err == nil {
			for _, it := range items {
				_ = store.UpsertMediaItem(ctx, it)
			}
		}
	}
	syncProvider := func(prefix string, source provider.PlaylistSource) {
		res, sErr := provider.SyncPlaylists(ctx, store, source, prefix)
		if sErr != nil {
			log.Printf("%s sync: %d playlist(s), %d track(s), errors: %v", prefix, res.Playlists, res.Tracks, sErr)
			return
		}
		log.Printf("%s sync: %d playlist(s), %d track(s)", prefix, res.Playlists, res.Tracks)
	}
	if syncRequested(*subsonicSyncFlag, cfg.Sync.OnStart) && subsonicProv.Configured() {
		syncProvider("subsonic", subsonicProv)
	}
	if u := strings.TrimSpace(*addFlag); u != "" {
		var imported []db.MediaItem
		savedPlaylist := false
		lower := strings.ToLower(u)
		if provider.IsLocalPlaylistFile(u) {
			imported, err = provider.ImportPlaylistFile(u)
		} else if strings.Contains(lower, "youtu") {
			var res provider.YouTubeImportResult
			res, err = ytProv.FetchURLWithMeta(ctx, u)
			if err == nil && res.PlaylistID != "" && len(res.Items) > 0 {
				if _, pErr := provider.SaveImportedPlaylist(ctx, store, res.PlaylistID, res.PlaylistTitle, res.Items); pErr != nil {
					err = pErr
				} else {
					savedPlaylist = true
				}
			} else {
				imported = res.Items
			}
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
		} else if !savedPlaylist {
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
	player.SetYouTubeCookies(cfg.YouTube.CookiesFrom)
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

	appOpts := tui.Options{
		ConfigPath:       cfgPath,
		Config:           cfg,
		Store:            store,
		Player:           player,
		Resolver:         resolver,
		Local:            localProv,
		RSS:              rssProv,
		Radio:            radioProv,
		Subsonic:         subsonicProv,
		MPRIS:            mprisSrv,
		Scrobbler:        scrobbler,
		Plugins:          pluginMgr,
		Sidecar:          sidecarAPI,
		Events:           events,
		ThemesDir:        themesDir,
		StartMonitor:     *monitorFlag,
		StartFullscreen:  *fullscreenFlag,
		StartMini:        *miniFlag,
		StartVis:         tui.ParseVisMode(startVisName),
		InitialResumeID:  initialResumeID,
		InitialResumeSec: initialResumeSec,
	}

	if daemonMode {
		sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := daemon.Run(sigCtx, daemon.Options{AppOptions: appOpts, Events: events}); err != nil {
			log.Fatalf("ciel daemon error: %v", err)
		}
		return
	}

	var lastStatus atomic.Pointer[ipc.StatusInfo]
	var lastAudio atomic.Pointer[ipc.AudioSnapshot]
	var lastFFTReq atomic.Int64
	var activeSubs atomic.Int64
	notifyMu := sync.Mutex{}
	notifyChans := make(map[chan struct{}]struct{})
	broadcast := func() {
		notifyMu.Lock()
		for ch := range notifyChans {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		notifyMu.Unlock()
	}

	initStatus := ipc.StatusInfo{State: "stopped", Volume: cfg.Player.Volume, Shuffle: cfg.Player.Shuffle, Repeat: cfg.Player.Repeat}
	lastStatus.Store(&initStatus)

	buildStatus := func(req ipc.Request) *ipc.StatusInfo {
		base := lastStatus.Load()
		if base == nil {
			return nil
		}
		c := *base
		if req.IncludeFFT || req.IncludeWave {
			lastFFTReq.Store(time.Now().UnixNano())
			ipc.AttachAudioSnapshot(&c, lastAudio.Load(), req)
		}
		return &c
	}

	ipcSrv, _ := ipc.StartServerWithStream(
		"",
		func(req ipc.Request) ipc.Response {
			if req.Cmd == "status" {
				return ipc.Response{OK: true, Status: buildStatus(req)}
			}
			emit(tui.IPCCommandMsg{Req: req})
			return ipc.Response{OK: true, Status: buildStatus(req)}
		},
		func(req ipc.Request, send func(ipc.Response) error, done <-chan struct{}) {
			activeSubs.Add(1)
			defer activeSubs.Add(-1)
			sig := make(chan struct{}, 1)
			notifyMu.Lock()
			notifyChans[sig] = struct{}{}
			notifyMu.Unlock()
			defer func() {
				notifyMu.Lock()
				delete(notifyChans, sig)
				notifyMu.Unlock()
			}()
			if err := send(ipc.Response{OK: true, Status: buildStatus(req)}); err != nil {
				return
			}
			for {
				select {
				case <-done:
					return
				case <-sig:
					if err := send(ipc.Response{OK: true, Status: buildStatus(req)}); err != nil {
						return
					}
				}
			}
		},
	)
	defer ipcSrv.Close()

	appOpts.OnStatus = func(info ipc.StatusInfo) {
		c := info
		lastStatus.Store(&c)
		broadcast()
	}
	appOpts.HasFFTSubscriber = func() bool {
		if activeSubs.Load() > 0 {
			return true
		}
		ts := lastFFTReq.Load()
		return ts > 0 && time.Since(time.Unix(0, ts)) < 3*time.Second
	}
	appOpts.OnAudio = func(snap ipc.AudioSnapshot) {
		cp := snap
		if len(snap.Bars) > 0 {
			cp.Bars = append([]float64(nil), snap.Bars...)
		}
		if len(snap.Wave) > 0 {
			cp.Wave = append([]float64(nil), snap.Wave...)
		}
		lastAudio.Store(&cp)
		broadcast()
	}

	app := tui.NewApp(appOpts)
	app.PublishIPCStatus()
	if *miniFlag {
		tui.ApplyMiniWindow(true, cfg.Player.MiniResizeWindow)
	}
	defer tui.ApplyMiniWindow(false, cfg.Player.MiniResizeWindow)

	progOpts := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.Player.Mouse {
		progOpts = append(progOpts, tea.WithMouseCellMotion())
	}
	p := tea.NewProgram(app, progOpts...)
	if _, err := p.Run(); err != nil {
		fmt.Printf("ciel error: %v\n", err)
	}
}
