package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/tui/modals"
)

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
