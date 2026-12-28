package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
)

type lyricsLoadedMsg struct {
	mediaID string
	data    provider.LyricsData
	err     error
}

func (a *App) fetchLyricsCmd(item db.MediaItem, forceRefresh bool) tea.Cmd {
	store := a.opts.Store
	cookiesFrom := strings.TrimSpace(a.cfg.YouTube.CookiesFrom)
	return func() tea.Msg {
		if provider.IsLiveRadioItem(item) {
			return lyricsLoadedMsg{mediaID: item.ID}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()

		// 1. Check SQLite cache first for instant display.
		if !forceRefresh && store != nil {
			if cached, ok, err := store.GetLyrics(ctx, item.ID); err == nil && ok {
				if strings.TrimSpace(cached.Body) != "" {
					return lyricsLoadedMsg{
						mediaID: item.ID,
						data:    provider.LyricsFromCache(cached),
					}
				}
			}
		}

		// 2. Fetch live in pure Go (LRCLIB / YouTube VTT via yt-dlp).
		data, err := provider.FetchLyrics(ctx, nil, item, cookiesFrom)
		if err != nil {
			return lyricsLoadedMsg{mediaID: item.ID, err: err}
		}

		// 3. Persist into SQLite cache.
		if store != nil && len(data.Lines) > 0 {
			body := data.Raw
			if body == "" {
				body = provider.FormatLRC(data.Lines)
			}
			_ = store.SaveLyrics(ctx, item.ID, data.Source, data.Synced, body)
		}
		return lyricsLoadedMsg{mediaID: item.ID, data: data}
	}
}

func (a *App) activeLyricText(posSec float64) string {
	if a.playingItem == nil || a.liveLyricsMediaID != a.playingItem.ID || !a.liveLyricsData.Synced {
		return ""
	}
	active := ""
	for _, l := range a.liveLyricsData.Lines {
		if l.Timed && l.TimeSec <= posSec+0.15 {
			active = l.Text
		} else if l.Timed && l.TimeSec > posSec+0.15 {
			break
		}
	}
	return active
}
