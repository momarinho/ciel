package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	var mode string
	if err := store.db.QueryRow("PRAGMA journal_mode;").Scan(&mode); err != nil {
		t.Fatalf("check journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("expected wal mode, got %q", mode)
	}

	item := MediaItem{
		ID:          "track_01",
		SourceType:  "local",
		SourceURI:   "/music/honey.flac",
		MediaKind:   "music",
		Title:       "HONEY",
		Artist:      "L'Arc~en~Ciel",
		DurationSec: 228,
	}
	if err := store.UpsertMediaItem(ctx, item); err != nil {
		t.Fatalf("UpsertMediaItem: %v", err)
	}

	if err := store.UpdateLastPosition(ctx, item.ID, 95); err != nil {
		t.Fatalf("UpdateLastPosition: %v", err)
	}

	items, err := store.ListMediaItems(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 item, got %d (err=%v)", len(items), err)
	}
	if items[0].LastPositionSec != 95 {
		t.Fatalf("expected last_position_sec=95, got %d", items[0].LastPositionSec)
	}

	jobID, err := store.EnqueueIngestion(ctx, item.ID)
	if err != nil || jobID <= 0 {
		t.Fatalf("EnqueueIngestion failed: id=%d err=%v", jobID, err)
	}

	// Favorites, play history, and persistent playlists.
	fav, err := store.ToggleFavorite(ctx, item.ID)
	if err != nil || !fav {
		t.Fatalf("expected favorite=true, got %v err=%v", fav, err)
	}
	if err := store.RecordPlay(ctx, item.ID); err != nil {
		t.Fatalf("RecordPlay failed: %v", err)
	}
	items, err = store.ListMediaItems(ctx)
	if err != nil || !items[0].IsFavorite || items[0].PlayCount != 1 || !items[0].LastPlayedAt.Valid {
		t.Fatalf("expected favorite+play history persisted, got %+v err=%v", items, err)
	}

	if err := store.CreatePlaylist(ctx, "pl_lofi", "Lofi Focus"); err != nil {
		t.Fatalf("CreatePlaylist: %v", err)
	}
	if err := store.AddToPlaylist(ctx, "pl_lofi", item.ID); err != nil {
		t.Fatalf("AddToPlaylist: %v", err)
	}
	pls, err := store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].ItemCount != 1 {
		t.Fatalf("expected 1 playlist with 1 item, got %+v err=%v", pls, err)
	}
	plItems, err := store.ListPlaylistItems(ctx, "pl_lofi")
	if err != nil || len(plItems) != 1 || plItems[0].ID != item.ID {
		t.Fatalf("expected playlist item %q, got %+v err=%v", item.ID, plItems, err)
	}
	if err := store.RemoveFromPlaylist(ctx, "pl_lofi", item.ID); err != nil {
		t.Fatalf("RemoveFromPlaylist: %v", err)
	}
	if err := store.DeletePlaylist(ctx, "pl_lofi"); err != nil {
		t.Fatalf("DeletePlaylist: %v", err)
	}

	if err := store.DeleteMediaItem(ctx, item.ID); err != nil {
		t.Fatalf("DeleteMediaItem failed: %v", err)
	}
	items, err = store.ListMediaItems(ctx)
	if err != nil || len(items) != 0 {
		t.Fatalf("expected 0 items after delete, got %d (err=%v)", len(items), err)
	}
}
