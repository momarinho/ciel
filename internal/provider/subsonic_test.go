package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSubsonicPingSearchAndPlaylists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("u") != "mateus" || r.URL.Query().Get("t") == "" || r.URL.Query().Get("s") == "" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/rest/ping":
			_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok"}})
		case "/rest/search3":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"searchResult3": map[string]any{
						"song": []map[string]any{
							{"id": "42", "title": "Blue in Green", "artist": "Miles Davis", "album": "Kind of Blue", "duration": 337},
						},
					},
				},
			})
		case "/rest/getPlaylists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"playlists": map[string]any{
						"playlist": []map[string]any{
							{"id": "pl1", "name": "Jazz", "songCount": 1},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("TEST_SUB_PW", "secret")
	sp := NewSubsonicProvider(SubsonicConfig{URL: srv.URL, Username: "mateus", PasswordEnv: "TEST_SUB_PW"})

	if err := sp.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	tracks, err := sp.SearchTracks(context.Background(), "miles", 10)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("SearchTracks: tracks=%+v err=%v", tracks, err)
	}
	if tracks[0].SourceType != "subsonic" || tracks[0].Album != "Kind of Blue" || tracks[0].SourceURI != "subsonic://song/42" {
		t.Fatalf("unexpected subsonic track: %+v", tracks[0])
	}
	resolver := NewResolver(nil)
	resolver.Subsonic = sp
	resolved, err := resolver.ResolveStream(context.Background(), tracks[0])
	if err != nil || !strings.Contains(resolved, "/rest/stream?") || !strings.Contains(resolved, "id=42") {
		t.Fatalf("ResolveStream: resolved=%q err=%v", resolved, err)
	}
	pls, err := sp.ListPlaylists(context.Background())
	if err != nil || len(pls) != 1 || pls[0].Name != "Jazz" {
		t.Fatalf("ListPlaylists: pls=%+v err=%v", pls, err)
	}
}
