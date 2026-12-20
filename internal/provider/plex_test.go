package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlexPlaylistsAndTracks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "px-tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/identity":
			_ = json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{"machineIdentifier": "plex1"}})
		case "/playlists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"MediaContainer": map[string]any{
					"Metadata": []map[string]any{
						{"ratingKey": "99", "title": "Vinyl", "playlistType": "audio", "leafCount": 1},
					},
				},
			})
		case "/playlists/99/items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"MediaContainer": map[string]any{
					"Metadata": []map[string]any{
						{
							"ratingKey":        "7",
							"title":            "So What",
							"grandparentTitle": "Miles Davis",
							"parentTitle":      "Kind of Blue",
							"duration":         int64(562000),
							"Media": []map[string]any{
								{"Part": []map[string]any{{"key": "/library/parts/7/file.flac"}}},
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("TEST_PX_TOK", "px-tok")
	pp := NewPlexProvider(PlexConfig{URL: srv.URL, TokenEnv: "TEST_PX_TOK"})
	if err := pp.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	pls, err := pp.ListPlaylists(context.Background())
	if err != nil || len(pls) != 1 || pls[0].Name != "Vinyl" {
		t.Fatalf("ListPlaylists: pls=%+v err=%v", pls, err)
	}
	tracks, err := pp.PlaylistTracks(context.Background(), "99")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("PlaylistTracks: tracks=%+v err=%v", tracks, err)
	}
	if tracks[0].SourceType != "plex" || tracks[0].DurationSec != 562 || tracks[0].Album != "Kind of Blue" || !strings.HasPrefix(tracks[0].SourceURI, "plex://part/") || strings.Contains(tracks[0].SourceURI, "px-tok") {
		t.Fatalf("unexpected plex track: %+v", tracks[0])
	}
	resolver := NewResolver(nil)
	resolver.Plex = pp
	resolved, err := resolver.ResolveStream(context.Background(), tracks[0])
	if err != nil || !strings.Contains(resolved, "/library/parts/7/file.flac") || !strings.Contains(resolved, "X-Plex-Token=px-tok") {
		t.Fatalf("ResolveStream: resolved=%q err=%v", resolved, err)
	}
}
