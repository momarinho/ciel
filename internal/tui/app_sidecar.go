package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/sidecar"
	"github.com/momarinho/ciel/internal/tui/modals"
)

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

func (a *App) sessionSnapshot() modals.SessionSnapshot {
	snap := modals.SessionSnapshot{
		Theme:         a.theme.Name,
		Visualizer:    a.vis.ModeLabel(),
		EQEnabled:     a.cfg.Audio.EQ.Enabled,
		EQPreset:      a.cfg.Audio.EQ.Preset,
		VolumePct:     int(a.cfg.Player.Volume*100 + 0.5),
		Speed:         1.0,
		Shuffle:       a.shuffle,
		Repeat:        a.repeat,
		TotalTracks:   len(a.library),
		SidecarOnline: a.sidecarOnline,
		OllamaOnline:  a.ollamaOnline,
	}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		snap.VolumePct = int(st.Volume*100 + 0.5)
		if st.Speed > 0 {
			snap.Speed = st.Speed
		}
	}
	if a.playingItem != nil {
		snap.Playing = a.playingItem.Title
		if a.playingItem.Artist != "" {
			snap.Playing = a.playingItem.Artist + " — " + a.playingItem.Title
		}
	}
	for _, it := range a.library {
		if it.IndexedAt.Valid && it.IndexedAt.String != "" {
			snap.IndexedTracks++
		}
	}
	return snap
}

func (a *App) askDocsCmd(question string, docs []modals.DocEntry) tea.Cmd {
	return func() tea.Msg {
		asker, ok := a.opts.Sidecar.(interface {
			AskDocs(ctx context.Context, question string, docs []sidecar.DocContext) (sidecar.DocsAskResponse, error)
		})
		if !ok || a.opts.Sidecar == nil {
			return docsAskMsg{question: question, err: fmt.Errorf("sidecar offline — showing matched docs")}
		}
		ctxDocs := make([]sidecar.DocContext, 0, min(6, len(docs)))
		for _, d := range docs[:min(6, len(docs))] {
			ctxDocs = append(ctxDocs, sidecar.DocContext{
				Category: d.Category,
				Title:    d.Title,
				Summary:  d.Summary,
			})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		resp, err := asker.AskDocs(ctx, question, ctxDocs)
		return docsAskMsg{question: question, resp: resp, err: err}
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
