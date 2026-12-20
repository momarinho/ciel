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

	if err := store.DeleteMediaItem(ctx, item.ID); err != nil {
		t.Fatalf("DeleteMediaItem failed: %v", err)
	}
	items, err = store.ListMediaItems(ctx)
	if err != nil || len(items) != 0 {
		t.Fatalf("expected 0 items after delete, got %d (err=%v)", len(items), err)
	}
}
