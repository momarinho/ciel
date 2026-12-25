package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/momarinho/ciel/internal/db"
)

// PlaylistSource is implemented by remote providers that expose playlists.
type PlaylistSource interface {
	ListPlaylists(ctx context.Context) ([]db.Playlist, error)
	PlaylistTracks(ctx context.Context, playlistID string) ([]db.MediaItem, error)
}

// SyncResult summarizes one playlist sync run.
type SyncResult struct {
	Playlists int
	Tracks    int
	Errors    []string
}

// SyncPlaylists mirrors all playlists from source into the local store.
// It is idempotent: playlist contents and names are replaced on each run.
func SyncPlaylists(ctx context.Context, store *db.Store, source PlaylistSource, prefix string) (SyncResult, error) {
	var res SyncResult
	if store == nil {
		return res, fmt.Errorf("sync %s: database unavailable", prefix)
	}
	if source == nil {
		return res, fmt.Errorf("sync %s: provider unavailable", prefix)
	}
	pls, err := source.ListPlaylists(ctx)
	if err != nil {
		return res, fmt.Errorf("sync %s playlists: %w", prefix, err)
	}
	for _, pl := range pls {
		tracks, err := source.PlaylistTracks(ctx, pl.ID)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s/%s: %v", prefix, pl.Name, err))
			continue
		}
		id := DeterministicID("pl", prefix+":"+pl.ID)
		if err := store.ReplacePlaylist(ctx, id, pl.Name, tracks); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s/%s: %v", prefix, pl.Name, err))
			continue
		}
		res.Playlists++
		res.Tracks += len(tracks)
	}
	return res, errors.Join(syncErrors(res.Errors)...)
}

func syncErrors(messages []string) []error {
	out := make([]error, 0, len(messages))
	for _, msg := range messages {
		out = append(out, errors.New(msg))
	}
	return out
}

// SaveImportedPlaylist idempotently creates or updates a persistent playlist
// while avoiding UNIQUE(name) collisions with unrelated playlists.
func SaveImportedPlaylist(ctx context.Context, store *db.Store, id, name string, items []db.MediaItem) (string, error) {
	if store == nil {
		return "", fmt.Errorf("save playlist: database unavailable")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Imported Playlist"
	}

	pls, err := store.ListPlaylists(ctx)
	if err != nil {
		return "", err
	}
	byName := make(map[string]string, len(pls))
	for _, pl := range pls {
		byName[pl.Name] = pl.ID
	}

	finalName := name
	if existingID, taken := byName[finalName]; taken && existingID != id {
		candidate := name + " (YouTube)"
		if cID, cTaken := byName[candidate]; !cTaken || cID == id {
			finalName = candidate
		} else {
			for n := 2; ; n++ {
				cand := fmt.Sprintf("%s (%d)", name, n)
				if cID, cTaken := byName[cand]; !cTaken || cID == id {
					finalName = cand
					break
				}
			}
		}
	}

	if err := store.ReplacePlaylist(ctx, id, finalName, items); err != nil {
		return "", err
	}
	return finalName, nil
}

// CanonicalizeStoredRemoteURIs migrates old credential-bearing provider URLs
// to stable canonical URIs. It returns the number of updated rows.
func CanonicalizeStoredRemoteURIs(ctx context.Context, store *db.Store) (int, error) {
	if store == nil {
		return 0, nil
	}
	items, err := store.ListMediaItems(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, item := range items {
		uri, changed := canonicalRemoteURI(item)
		if !changed {
			continue
		}
		item.SourceURI = uri
		if err := store.UpsertMediaItem(ctx, item); err != nil {
			return updated, fmt.Errorf("migrate %s: %w", item.ID, err)
		}
		updated++
	}
	return updated, nil
}

func canonicalRemoteURI(item db.MediaItem) (string, bool) {
	switch item.SourceType {
	case "subsonic":
		if _, ok := canonicalID(item.SourceURI, subsonicURIPrefix); ok {
			return item.SourceURI, false
		}
		id := strings.TrimPrefix(item.ID, "sub_")
		if id == "" || id == item.ID {
			return item.SourceURI, false
		}
		return subsonicSourceURI(id), true
	default:
		return item.SourceURI, false
	}
}
