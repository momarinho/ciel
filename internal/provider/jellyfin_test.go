package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJellyfinPlaylistsAndTracks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "jf-tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/Users/u1/Items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Items": []map[string]any{
					{"Id": "pl1", "Name": "Ambient", "Type": "Playlist", "ChildCount": 1},
				},
			})
		case "/Playlists/pl1/Items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Items": []map[string]any{
					{"Id": "s1", "Name": "Solaris", "Album": "Drift", "Artists": []string{"Orb"}, "RunTimeTicks": int64(240_0000000)},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("TEST_JF_KEY", "jf-tok")
	jp := NewJellyfinProvider(JellyfinConfig{URL: srv.URL, UserID: "u1", APIKeyEnv: "TEST_JF_KEY"})

	pls, err := jp.ListPlaylists(context.Background())
	if err != nil || len(pls) != 1 || pls[0].Name != "Ambient" {
		t.Fatalf("ListPlaylists: pls=%+v err=%v", pls, err)
	}
	tracks, err := jp.PlaylistTracks(context.Background(), "pl1")
	if err != nil || len(tracks) != 1 {
		t.Fatalf("PlaylistTracks: tracks=%+v err=%v", tracks, err)
	}
	if tracks[0].SourceType != "jellyfin" || tracks[0].DurationSec != 240 || tracks[0].Artist != "Orb" || !strings.Contains(tracks[0].SourceURI, "/Audio/s1/stream?") {
		t.Fatalf("unexpected jellyfin track: %+v", tracks[0])
	}
}
