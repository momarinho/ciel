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
		{ID: "jf_1", SourceType: "jellyfin", SourceURI: "https://jf.example/Audio/1/stream?api_key=secret", Title: "JF"},
		{ID: "px_7", SourceType: "plex", SourceURI: "https://plex.example/library/parts/7/file.flac?X-Plex-Token=secret", Title: "PX"},
	}
	for _, item := range seed {
		if err := store.UpsertMediaItem(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	n, err := CanonicalizeStoredRemoteURIs(ctx, store)
	if err != nil || n != 3 {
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
	if got["sub_2"] != "subsonic://song/2" || got["jf_1"] != "jellyfin://item/1" || !strings.HasPrefix(got["px_7"], "plex://part/") {
		t.Fatalf("unexpected canonical URIs: %+v", got)
	}
}
