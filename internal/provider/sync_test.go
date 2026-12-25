package provider

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/db"
)

type fakePlaylistSource struct {
	playlists []db.Playlist
	tracks    map[string][]db.MediaItem
	errs      map[string]error
}

func (f fakePlaylistSource) ListPlaylists(context.Context) ([]db.Playlist, error) {
	return f.playlists, nil
}

func (f fakePlaylistSource) PlaylistTracks(_ context.Context, playlistID string) ([]db.MediaItem, error) {
	if err := f.errs[playlistID]; err != nil {
		return nil, err
	}
	return f.tracks[playlistID], nil
}

func TestSyncPlaylistsIsIdempotentAndUpdatesContents(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	track := func(id, title string) db.MediaItem {
		return db.MediaItem{ID: "sub_" + id, SourceType: "subsonic", SourceURI: "subsonic://song/" + id, MediaKind: "music", Title: title}
	}
	source := fakePlaylistSource{
		playlists: []db.Playlist{{ID: "pl1", Name: "Jazz", ItemCount: 2}},
		tracks: map[string][]db.MediaItem{
			"pl1": {track("1", "One"), track("2", "Two")},
		},
	}
	res, err := SyncPlaylists(ctx, store, source, "subsonic")
	if err != nil || res.Playlists != 1 || res.Tracks != 2 {
		t.Fatalf("first sync: res=%+v err=%v", res, err)
	}

	source.playlists = []db.Playlist{{ID: "pl1", Name: "Jazz Updated", ItemCount: 2}}
	source.tracks["pl1"] = []db.MediaItem{track("2", "Two Updated"), track("3", "Three")}
	res, err = SyncPlaylists(ctx, store, source, "subsonic")
	if err != nil || res.Playlists != 1 || res.Tracks != 2 {
		t.Fatalf("second sync: res=%+v err=%v", res, err)
	}
	pls, err := store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].Name != "Jazz Updated" || pls[0].ItemCount != 2 {
		t.Fatalf("expected one updated playlist, got %+v err=%v", pls, err)
	}
	items, err := store.ListPlaylistItems(ctx, pls[0].ID)
	if err != nil || len(items) != 2 || items[0].ID != "sub_2" || items[0].Title != "Two Updated" || items[1].ID != "sub_3" {
		t.Fatalf("unexpected synced items: %+v err=%v", items, err)
	}
}

func TestSyncPlaylistsReportsPerPlaylistErrors(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := fakePlaylistSource{
		playlists: []db.Playlist{{ID: "ok", Name: "OK"}, {ID: "bad", Name: "Bad"}},
		tracks: map[string][]db.MediaItem{
			"ok": {{ID: "sub_1", SourceType: "subsonic", SourceURI: "subsonic://song/1", Title: "Fine"}},
		},
		errs: map[string]error{"bad": errors.New("boom")},
	}
	res, err := SyncPlaylists(ctx, store, source, "subsonic")
	if err == nil || !strings.Contains(err.Error(), "Bad") {
		t.Fatalf("expected reported per-playlist error, got %v", err)
	}
	if res.Playlists != 1 || res.Tracks != 1 || len(res.Errors) != 1 {
		t.Fatalf("unexpected partial sync result: %+v", res)
	}
}

func TestCanonicalizeStoredRemoteURIs(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	seed := []db.MediaItem{
		{ID: "sub_2", SourceType: "subsonic", SourceURI: "https://sub.example/rest/stream?t=secret&s=salt&id=2", Title: "Sub"},
	}
	for _, item := range seed {
		if err := store.UpsertMediaItem(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	n, err := CanonicalizeStoredRemoteURIs(ctx, store)
	if err != nil || n != 1 {
		t.Fatalf("CanonicalizeStoredRemoteURIs: n=%d err=%v", n, err)
	}
	items, err := store.ListMediaItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range items {
		got[item.ID] = item.SourceURI
		if strings.Contains(item.SourceURI, "secret") || strings.Contains(item.SourceURI, "salt") {
			t.Fatalf("credential remained in %+v", item)
		}
	}
	if got["sub_2"] != "subsonic://song/2" {
		t.Fatalf("unexpected canonical URIs: %+v", got)
	}
}

func TestSaveImportedPlaylistIdempotentAndDisambiguatesName(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	yt1 := []db.MediaItem{
		{ID: "yt_1", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=1", MediaKind: "music", Title: "One", Album: "Rock"},
		{ID: "yt_2", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=2", MediaKind: "music", Title: "Two", Album: "Rock"},
	}
	plID := DeterministicID("pl", "yt:PL1")
	name, err := SaveImportedPlaylist(ctx, store, plID, "Rock", yt1)
	if err != nil || name != "Rock" {
		t.Fatalf("first SaveImportedPlaylist: name=%q err=%v", name, err)
	}
	if _, err := store.ToggleFavorite(ctx, "yt_1"); err != nil {
		t.Fatal(err)
	}

	// Re-importing the same playlist updates idempotently and preserves IsFavorite.
	yt1Updated := []db.MediaItem{
		{ID: "yt_1", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=1", MediaKind: "music", Title: "One Updated", Album: "Rock"},
		{ID: "yt_3", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=3", MediaKind: "music", Title: "Three", Album: "Rock"},
	}
	name, err = SaveImportedPlaylist(ctx, store, plID, "Rock", yt1Updated)
	if err != nil || name != "Rock" {
		t.Fatalf("re-import SaveImportedPlaylist: name=%q err=%v", name, err)
	}
	pls, err := store.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].ItemCount != 2 {
		t.Fatalf("expected 1 playlist with 2 items, got %+v err=%v", pls, err)
	}
	plItems, err := store.ListPlaylistItems(ctx, plID)
	if err != nil || len(plItems) != 2 || !plItems[0].IsFavorite || plItems[0].Title != "One Updated" {
		t.Fatalf("expected favorite preserved on re-import, got %+v err=%v", plItems, err)
	}

	// A different playlist with the same title is disambiguated cleanly.
	pl2ID := DeterministicID("pl", "yt:PL2")
	name2, err := SaveImportedPlaylist(ctx, store, pl2ID, "Rock", []db.MediaItem{
		{ID: "yt_4", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=4", MediaKind: "music", Title: "Four", Album: "Rock"},
	})
	if err != nil || name2 != "Rock (YouTube)" {
		t.Fatalf("expected disambiguated name 'Rock (YouTube)', got %q err=%v", name2, err)
	}

	pl3ID := DeterministicID("pl", "yt:PL3")
	name3, err := SaveImportedPlaylist(ctx, store, pl3ID, "Rock", []db.MediaItem{
		{ID: "yt_5", SourceType: "youtube", SourceURI: "https://www.youtube.com/watch?v=5", MediaKind: "music", Title: "Five", Album: "Rock"},
	})
	if err != nil || name3 != "Rock (2)" {
		t.Fatalf("expected disambiguated name 'Rock (2)', got %q err=%v", name3, err)
	}
}
