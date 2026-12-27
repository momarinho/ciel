package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/tui/modals"
)

func (a *App) loadLibraryCmd(notice string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return libraryLoadedMsg{notice: notice}
		}
		ctx := context.Background()
		items, err := a.opts.Store.ListMediaItems(ctx)
		ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
		return libraryLoadedMsg{
			items:        items,
			ytPlaylists:  ytPls,
			ytGroupedIDs: ytGrouped,
			notice:       notice,
			err:          err,
		}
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
		ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
		return libraryLoadedMsg{
			items:        items,
			ytPlaylists:  ytPls,
			ytGroupedIDs: ytGrouped,
			notice:       fmt.Sprintf("scanned %d local track(s)", len(scanned)),
			err:          err,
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
			ytRes, yErr := a.opts.Resolver.YouTube.FetchURLWithMeta(ctx, rawURL)
			if yErr != nil {
				return libraryLoadedMsg{err: yErr}
			}
			if ytRes.PlaylistID != "" && len(ytRes.Items) > 0 && a.opts.Store != nil {
				savedName, pErr := provider.SaveImportedPlaylist(ctx, a.opts.Store, ytRes.PlaylistID, ytRes.PlaylistTitle, ytRes.Items)
				if pErr != nil {
					return libraryLoadedMsg{err: pErr}
				}
				items, lErr := a.opts.Store.ListMediaItems(ctx)
				plItems, plErr := a.opts.Store.ListPlaylistItems(ctx, ytRes.PlaylistID)
				if plErr != nil {
					plItems = ytRes.Items
				}
				ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
				return libraryLoadedMsg{
					items:         items,
					playlistID:    ytRes.PlaylistID,
					playlistName:  savedName,
					playlistItems: plItems,
					ytPlaylists:   ytPls,
					ytGroupedIDs:  ytGrouped,
					notice:        fmt.Sprintf("playlist saved: %s (%d) · p playlists", truncate(savedName, 24), len(plItems)),
					err:           lErr,
				}
			}
			fetched = ytRes.Items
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
			ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
			return libraryLoadedMsg{
				items:        items,
				ytPlaylists:  ytPls,
				ytGroupedIDs: ytGrouped,
				notice:       fmt.Sprintf("imported %d item(s)", len(fetched)),
				err:          lErr,
			}
		}
		return libraryLoadedMsg{items: fetched, notice: fmt.Sprintf("imported %d item(s)", len(fetched))}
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
	if tab.sourceType == "youtube" {
		if cols := a.youtubeCollections(); a.ytCursor >= len(cols) {
			a.ytCursor = max(0, len(cols)-1)
		}
		if a.ytScroll > a.ytCursor {
			a.ytScroll = a.ytCursor
		}
	}
	a.syncPlayingIdx()
}

// visibleSourceTabs returns indices into sourceTabs, hiding empty optional tabs
// (YouTube, Podcasts, Radio, Favorites, Recent) to keep the header bar uncluttered.
func (a *App) visibleSourceTabs() []int {
	out := make([]int, 0, len(sourceTabs))
	for i, tab := range sourceTabs {
		if i == a.sourceTab || tab.sourceType == "" || tab.sourceType == "local" || tab.sourceType == "music" {
			out = append(out, i)
			continue
		}
		hasItem := false
		for _, it := range a.library {
			switch tab.sourceType {
			case "fav":
				hasItem = it.IsFavorite
			case "recent":
				hasItem = it.PlayCount > 0
			default:
				hasItem = it.SourceType == tab.sourceType
			}
			if hasItem {
				break
			}
		}
		if hasItem {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) cycleSourceTab(dir int) {
	a.queueFilter = ""
	a.queueFiltering = false
	if a.customPlaylistName != "" {
		// Leaving a temporary radio playlist returns cleanly to library tabs.
		a.customPlaylistName = ""
		a.sourceTab = 0
	} else {
		visible := a.visibleSourceTabs()
		pos := 0
		for i, idx := range visible {
			if idx == a.sourceTab {
				pos = i
				break
			}
		}
		nextPos := (pos + dir + len(visible)) % len(visible)
		a.sourceTab = visible[nextPos]
	}
	a.applySourceTab()
	a.statusNotice = "view: " + sourceTabs[a.sourceTab].label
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
