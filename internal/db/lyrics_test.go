package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestSaveLyricsAndBackfillIndexChunks(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	if err := store.UpsertMediaItem(ctx, MediaItem{
		ID:          "m1",
		SourceType:  "local",
		SourceURI:   "/tmp/song.mp3",
		MediaKind:   "music",
		Title:       "Persephone",
		Artist:      "Madam Snowflake",
		DurationSec: 120,
		CreatedAt:   "2027-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertMediaItem: %v", err)
	}

	lrc := "[00:00.00] He held the lantern\n[00:05.00] Whispered my name\n[00:25.00] Her soul in hiding\n[00:30.00] A galaxy turning\n"
	if err := store.SaveLyrics(ctx, "m1", "lrclib", true, lrc); err != nil {
		t.Fatalf("SaveLyrics: %v", err)
	}

	var chunkCount, ftsCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM chunks WHERE media_id = 'm1'`).Scan(&chunkCount); err != nil {
		t.Fatal(err)
	}
	if chunkCount < 2 {
		t.Fatalf("expected >=2 auto-indexed lyric chunks, got %d", chunkCount)
	}
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM chunks_fts WHERE chunks_fts MATCH 'galaxy'`).Scan(&ftsCount); err != nil {
		t.Fatal(err)
	}
	if ftsCount != 1 {
		t.Fatalf("expected FTS5 match for 'galaxy', got %d", ftsCount)
	}

	// Simulate pre-existing cached lyrics without chunks and verify backfill.
	if _, err := store.db.Exec(`DELETE FROM chunks WHERE media_id = 'm1'`); err != nil {
		t.Fatal(err)
	}
	n, err := store.BackfillLyricsChunks(ctx)
	if err != nil || n != 1 {
		t.Fatalf("expected BackfillLyricsChunks to index 1 item, got n=%d err=%v", n, err)
	}
}
