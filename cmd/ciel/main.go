package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/mpris"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/sidecar"
	"github.com/momarinho/ciel/internal/tui"
)

func main() {
	monitorFlag := flag.Bool("monitor", false, "start in system audio monitor mode (cava-style)")
	fullscreenFlag := flag.Bool("fullscreen", false, "start in fullscreen visualizer mode")
	visFlag := flag.String("vis", "", "visualizer mode (arc-en-ciel, bebop, cava, hyperspace, drivers-high, scope)")
	themeFlag := flag.String("theme", "", "override theme name")
	scanFlag := flag.Bool("scan", false, "scan configured local music_dirs on startup")
	addFlag := flag.String("add", "", "import a YouTube playlist/video or RSS podcast URL on startup")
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
	resolver := provider.NewResolver(ytProv)

	ctx := context.Background()
	if *scanFlag {
		if items, err := localProv.ScanDirs(ctx, cfg.Player.MusicDirs); err == nil {
			for _, it := range items {
				_ = store.UpsertMediaItem(ctx, it)
			}
		}
	}
	if u := strings.TrimSpace(*addFlag); u != "" {
		var imported []db.MediaItem
		lower := strings.ToLower(u)
		if strings.Contains(lower, "youtu") {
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
		Sidecar:         sidecarAPI,
		Events:          events,
		ThemesDir:       themesDir,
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
