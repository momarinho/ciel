package db

import (
	"context"
	"database/sql"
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

func TestReplayGainMetadataRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	item := MediaItem{
		ID:                "loc_gain",
		SourceType:        "local",
		SourceURI:         "/music/gain.flac",
		MediaKind:         "music",
		Title:             "Gain",
		ReplayGainTrackDB: sql.NullFloat64{Float64: -7.5, Valid: true},
		ReplayGainAlbumDB: sql.NullFloat64{Float64: -5.0, Valid: true},
	}
	if err := store.UpsertMediaItem(ctx, item); err != nil {
		t.Fatalf("UpsertMediaItem: %v", err)
	}
	items, err := store.ListMediaItems(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListMediaItems: items=%+v err=%v", items, err)
	}
	got := items[0]
	if !got.ReplayGainTrackDB.Valid || got.ReplayGainTrackDB.Float64 != -7.5 ||
		!got.ReplayGainAlbumDB.Valid || got.ReplayGainAlbumDB.Float64 != -5.0 {
		t.Fatalf("expected ReplayGain metadata to round-trip, got %+v", got)
	}
}

func TestReplacePlaylistIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	items := []MediaItem{
		{ID: "remote_1", SourceType: "subsonic", SourceURI: "subsonic://song/1", MediaKind: "music", Title: "One"},
		{ID: "remote_2", SourceType: "subsonic", SourceURI: "subsonic://song/2", MediaKind: "music", Title: "Two"},
	}
	if err := store.ReplacePlaylist(ctx, "pl_test", "Remote", items); err != nil {
		t.Fatalf("ReplacePlaylist: %v", err)
	}
	renamed := []MediaItem{
		{ID: "remote_2", SourceType: "subsonic", SourceURI: "subsonic://song/2", MediaKind: "music", Title: "Two Updated"},
		{ID: "remote_3", SourceType: "subsonic", SourceURI: "subsonic://song/3", MediaKind: "music", Title: "Three"},
	}
	if err := store.ReplacePlaylist(ctx, "pl_test", "Remote Renamed", renamed); err != nil {
		t.Fatalf("ReplacePlaylist repeat: %v", err)
	}
	pls, err := store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].Name != "Remote Renamed" || pls[0].ItemCount != 2 {
		t.Fatalf("unexpected playlists after replace: %+v err=%v", pls, err)
	}
	got, err := store.ListPlaylistItems(ctx, "pl_test")
	if err != nil || len(got) != 2 || got[0].ID != "remote_2" || got[0].Title != "Two Updated" || got[1].ID != "remote_3" {
		t.Fatalf("unexpected playlist items: %+v err=%v", got, err)
	}

	// A legacy row with a changing signed URL must migrate by stable ID.
	legacy := MediaItem{ID: "sub_9", SourceType: "subsonic", SourceURI: "https://old.example/rest/stream?t=old&s=old&id=9", MediaKind: "music", Title: "Legacy"}
	if err := store.UpsertMediaItem(ctx, legacy); err != nil {
		t.Fatalf("seed legacy item: %v", err)
	}
	migrated := legacy
	migrated.SourceURI = "subsonic://song/9"
	if err := store.UpsertMediaItem(ctx, migrated); err != nil {
		t.Fatalf("migrate legacy item: %v", err)
	}
	list, err := store.ListMediaItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range list {
		if it.ID == "sub_9" && it.SourceURI != "subsonic://song/9" {
			t.Fatalf("expected stable-ID migration to canonical URI, got %+v", it)
		}
	}
}

func TestListYouTubePlaylistsAndGroupedIDs(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	items := []MediaItem{
		{ID: "yt_1", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=1", MediaKind: "music", Title: "YT One"},
		{ID: "yt_2", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=2", MediaKind: "music", Title: "YT Two"},
		{ID: "yt_loose", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=3", MediaKind: "music", Title: "YT Loose"},
		{ID: "loc_1", SourceType: "local", SourceURI: "/tmp/a.mp3", MediaKind: "music", Title: "Local One"},
	}
	for _, it := range items {
		if err := store.UpsertMediaItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreatePlaylist(ctx, "pl_yt", "Favorites"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddToPlaylist(ctx, "pl_yt", "yt_1"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddToPlaylist(ctx, "pl_yt", "yt_2"); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePlaylist(ctx, "pl_local", "Local Mix"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddToPlaylist(ctx, "pl_local", "loc_1"); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePlaylist(ctx, "pl_empty", "Empty"); err != nil {
		t.Fatal(err)
	}

	pls, err := store.ListYouTubePlaylists(ctx)
	if err != nil {
		t.Fatalf("ListYouTubePlaylists: %v", err)
	}
	if len(pls) != 1 || pls[0].ID != "pl_yt" || pls[0].Name != "Favorites" || pls[0].ItemCount != 2 {
		t.Fatalf("expected only pl_yt (2 items), got %+v", pls)
	}

	grouped, err := store.ListPlaylistMediaIDsBySource(ctx, "youtube")
	if err != nil {
		t.Fatalf("ListPlaylistMediaIDsBySource: %v", err)
	}
	if !grouped["yt_1"] || !grouped["yt_2"] || grouped["yt_loose"] || grouped["loc_1"] || len(grouped) != 2 {
		t.Fatalf("unexpected grouped youtube IDs: %+v", grouped)
	}
}
