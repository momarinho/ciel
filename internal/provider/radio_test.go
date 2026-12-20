package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRadioBrowserSearchAndMirrorFallback(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer bad.Close()

	var gotUA, gotTag, gotName string
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotTag = r.URL.Query().Get("tag")
		gotName = r.URL.Query().Get("name")
		_ = json.NewEncoder(w).Encode([]rbStationJSON{
			{
				StationUUID: "abc12345-6789",
				Name:        "Lofi Study Beats",
				URLResolved: "https://stream.example.com/lofi.mp3",
				Tags:        "lofi,chill",
				CountryCode: "BR",
				Bitrate:     128,
				Codec:       "MP3",
			},
		})
	}))
	defer good.Close()

	rp := NewRadioProvider(nil)
	rp.Mirrors = []string{bad.URL, good.URL}

	stations, err := rp.SearchStations(context.Background(), "study", "lofi", 10)
	if err != nil {
		t.Fatalf("SearchStations failed: %v", err)
	}
	if len(stations) != 1 || stations[0].Name != "Lofi Study Beats" {
		t.Fatalf("unexpected stations: %+v", stations)
	}
	if gotUA != "ciel/1.0" || gotTag != "lofi" || gotName != "study" {
		t.Fatalf("unexpected request: ua=%q tag=%q name=%q", gotUA, gotTag, gotName)
	}
	if !stations[0].IsLive || stations[0].Bitrate != 128 {
		t.Fatalf("expected live 128k station, got %+v", stations[0])
	}
}

func TestRadioCustomServerStationsAndTracks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"stations": []map[string]any{
					{
						"id":          "lofi",
						"name":        "Lofi",
						"description": "Lofi 24/7",
						"stream":      "https://radio.example.com/lofi/stream",
						"tracks":      2,
						"tracks_url":  "/lofi/tracks",
					},
				},
			})
		case "/lofi/tracks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{"id": "t1", "title": "Midnight Tape", "artist": "Beatmaker", "url": "/audio/1.mp3"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rp := NewRadioProvider([]string{srv.URL})
	cats := rp.Categories()
	if len(cats) == 0 || cats[0].ServerURL != srv.URL {
		t.Fatalf("expected custom server at top of categories: %+v", cats)
	}

	stations, err := rp.FetchCustomServerStations(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("FetchCustomServerStations: %v", err)
	}
	if len(stations) != 1 || stations[0].TrackCount != 2 || stations[0].IsLive {
		t.Fatalf("unexpected custom stations: %+v", stations)
	}
	if stations[0].StreamURL != "https://radio.example.com/lofi/stream" {
		t.Fatalf("expected stream URL parsed from 'stream' field, got %q", stations[0].StreamURL)
	}
	if stations[0].TracksURL != srv.URL+"/lofi/tracks" {
		t.Fatalf("expected tracks_url resolved, got %q", stations[0].TracksURL)
	}

	tracks, err := rp.FetchCustomServerTracks(context.Background(), srv.URL, "lofi", "Lofi", stations[0].TracksURL)
	if err != nil {
		t.Fatalf("FetchCustomServerTracks: %v", err)
	}
	if len(tracks) != 1 || tracks[0].StreamURL != srv.URL+"/audio/1.mp3" {
		t.Fatalf("unexpected custom tracks: %+v", tracks)
	}
	item := StationToMediaItem(tracks[0])
	if IsLiveRadioItem(item) {
		t.Fatalf("expected custom playlist track to be seekable (not live): %+v", item)
	}
}

func TestRadioImportM3UAndPLSAndDirect(t *testing.T) {
	m3u := "#EXTM3U\n#EXTINF:-1,Night Lofi Radio\nhttps://ice.example.com/lofi.mp3\n"
	pls := "[playlist]\nFile1=https://ice.example.com/jazz.aac\nTitle1=Smooth Jazz FM\nLength1=-1\n"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list.m3u":
			_, _ = w.Write([]byte(m3u))
		case "/list.pls":
			_, _ = w.Write([]byte(pls))
		case "/stream":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Icy-Name", "Direct Icecast Lofi")
			_, _ = w.Write([]byte("fake"))
		}
	}))
	defer srv.Close()

	rp := NewRadioProvider(nil)

	if !IsRadioURL(srv.URL + "/list.m3u") {
		t.Fatalf("expected .m3u to be recognized as radio url")
	}

	items, err := rp.ImportURL(context.Background(), srv.URL+"/list.m3u")
	if err != nil || len(items) != 1 || items[0].Title != "Night Lofi Radio" {
		t.Fatalf("m3u import failed: items=%+v err=%v", items, err)
	}

	items, err = rp.ImportURL(context.Background(), srv.URL+"/list.pls")
	if err != nil || len(items) != 1 || items[0].Title != "Smooth Jazz FM" {
		t.Fatalf("pls import failed: items=%+v err=%v", items, err)
	}

	items, err = rp.ImportURL(context.Background(), srv.URL+"/stream")
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Title, "Direct Icecast Lofi") {
		t.Fatalf("direct icy import failed: items=%+v err=%v", items, err)
	}
}
