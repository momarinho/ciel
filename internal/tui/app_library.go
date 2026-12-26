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

func (a *App) fetchPlaylistsCmd(notice string) tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return playlistsLoadedMsg{notice: notice}
		}
		ctx := context.Background()
		pls, err := a.opts.Store.ListPlaylists(ctx)
		ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
		return playlistsLoadedMsg{
			playlists:    pls,
			ytPlaylists:  ytPls,
			ytGroupedIDs: ytGrouped,
			notice:       notice,
			err:          err,
		}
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
			ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
			return playlistsLoadedMsg{
				playlists:    pls,
				ytPlaylists:  ytPls,
				ytGroupedIDs: ytGrouped,
				notice:       "renamed playlist: " + name,
				err:          err,
			}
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
			ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
			return playlistsLoadedMsg{
				playlists:    pls,
				ytPlaylists:  ytPls,
				ytGroupedIDs: ytGrouped,
				notice:       fmt.Sprintf("saved queue: %s (%d)", name, len(items)),
				err:          err,
			}
		}
	case modals.PlaylistActionDelete:
		if pl, ok := a.playlistsModal.Selected(); ok && a.opts.Store != nil {
			return a, func() tea.Msg {
				if err := a.opts.Store.DeletePlaylist(context.Background(), pl.ID); err != nil {
					return playlistsLoadedMsg{playlists: a.playlistsModal.Playlists, err: err}
				}
				ctx := context.Background()
				pls, err := a.opts.Store.ListPlaylists(ctx)
				ytPls, ytGrouped := a.fetchYouTubePlaylistMeta(ctx)
				return playlistsLoadedMsg{
					playlists:    pls,
					ytPlaylists:  ytPls,
					ytGroupedIDs: ytGrouped,
					notice:       "deleted playlist: " + pl.Name,
					err:          err,
				}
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
