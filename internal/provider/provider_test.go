package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalProviderScan(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"L'Arc~en~Ciel - HONEY.flac",
		"standalone_track.mp3",
		"notes.txt", // should be ignored
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("stub"), 0o644); err != nil {
			t.Fatalf("write stub %s: %v", f, err)
		}
	}

	lp := &LocalProvider{ProbeMetadata: false}
	items, err := lp.ScanDirs(context.Background(), []string{dir})
	if err != nil {
		t.Fatalf("ScanDirs: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 audio items, got %d", len(items))
	}

	var foundHoney bool
	for _, it := range items {
		if it.Title == "HONEY" && it.Artist == "L'Arc~en~Ciel" && strings.HasPrefix(it.ID, "loc_") {
			foundHoney = true
		}
	}
	if !foundHoney {
		t.Fatalf("expected parsed artist/title for HONEY, got %+v", items)
	}
}

func TestParseYTDLPPlaylistAndCache(t *testing.T) {
	raw := `{
		"title": "Coding Mix",
		"channel": "Tech Channel",
		"entries": [
			{"id": "abc123", "title": "Driver's High", "uploader": "L'Arc~en~Ciel", "duration": 250},
			{"id": "del999", "title": "[Deleted video]", "duration": 0},
			{"id": "pod456", "title": "Postgres Internals Deep Dive", "channel": "Systems Talk", "duration": 3600}
		]
	}`

	items, err := parseYTDLPJSON([]byte(raw))
	if err != nil {
		t.Fatalf("parseYTDLPJSON: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 valid items (skipping deleted), got %d", len(items))
	}
	if items[0].ID != "yt_abc123" || items[0].MediaKind != "music" {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1].ID != "yt_pod456" || items[1].MediaKind != "spoken" {
		t.Fatalf("expected long video to be classified as spoken, got %+v", items[1])
	}

	yt := NewYouTubeProvider("firefox")
	yt.setCached("https://www.youtube.com/watch?v=abc123", "https://cdn.example/audio.m4a")
	got, err := yt.ResolveStream(context.Background(), "https://www.youtube.com/watch?v=abc123")
	if err != nil || got != "https://cdn.example/audio.m4a" {
		t.Fatalf("expected cached stream URL, got %q (err=%v)", got, err)
	}
}

func TestParseRSSAndDurations(t *testing.T) {
	const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
	<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd">
	  <channel>
	    <title>Systems Engineering Cast</title>
	    <item>
	      <title>SQLite WAL &amp; Concurrency</title>
	      <itunes:duration>01:02:10</itunes:duration>
	      <enclosure url="https://cdn.example/ep1.mp3" type="audio/mpeg" />
	    </item>
	    <item>
	      <title>No Audio Item</title>
	    </item>
	  </channel>
	</rss>`

	items, err := ParseRSS(strings.NewReader(sampleRSS))
	if err != nil {
		t.Fatalf("ParseRSS: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 audio episode, got %d", len(items))
	}
	if items[0].DurationSec != 3730 || items[0].MediaKind != "spoken" || items[0].Artist != "Systems Engineering Cast" {
		t.Fatalf("unexpected rss item: %+v", items[0])
	}

	if parseRSSDuration("45:10") != 2710 || parseRSSDuration("180") != 180 {
		t.Fatalf("duration parser mismatch")
	}
}

func TestYouTubeBaseArgsAndErrFormat(t *testing.T) {
	yt := NewYouTubeProvider("firefox")
	withCookies := yt.baseArgs(true)
	if len(withCookies) != 3 || withCookies[1] != "--cookies-from-browser" || withCookies[2] != "firefox" {
		t.Fatalf("unexpected args with cookies: %v", withCookies)
	}
	noCookies := yt.baseArgs(false)
	if len(noCookies) != 1 || noCookies[0] != "--no-warnings" {
		t.Fatalf("unexpected args without cookies: %v", noCookies)
	}
}

func TestParseFFProbeReplayGainTags(t *testing.T) {
	raw := `{
		"format": {
			"duration": "215.4",
			"tags": {
				"title": "Honey",
				"artist": "L'Arc~en~Ciel",
				"REPLAYGAIN_TRACK_GAIN": "-6.50 dB"
			}
		},
		"streams": [
			{"tags": {"replaygain_album_gain": "+1.5 dB"}}
		]
	}`
	meta, err := parseFFProbeOutput([]byte(raw))
	if err != nil {
		t.Fatalf("parseFFProbeOutput: %v", err)
	}
	if meta.title != "Honey" || meta.artist != "L'Arc~en~Ciel" || meta.durationSec != 215 {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	if !meta.trackGainDB.Valid || meta.trackGainDB.Float64 != -6.5 {
		t.Fatalf("expected track gain -6.5, got %+v", meta.trackGainDB)
	}
	if !meta.albumGainDB.Valid || meta.albumGainDB.Float64 != 1.5 {
		t.Fatalf("expected album gain 1.5, got %+v", meta.albumGainDB)
	}
}

func TestParseYTDLPImportPlaylistVsSingleVideo(t *testing.T) {
	const plJSON = `{
		"id": "PLxyz123",
		"title": "City Pop Mix",
		"uploader": "Curator",
		"webpage_url": "https://www.youtube.com/playlist?list=PLxyz123",
		"entries": [
			{"id": "v1", "title": "Track One", "uploader": "Artist A", "duration": 210},
			{"id": "v2", "title": "[Deleted video]"}
		]
	}`
	res, err := parseYTDLPImport([]byte(plJSON), "https://www.youtube.com/playlist?list=PLxyz123")
	if err != nil {
		t.Fatalf("parseYTDLPImport playlist: %v", err)
	}
	wantID := DeterministicID("pl", "yt:PLxyz123")
	if res.PlaylistID != wantID || res.PlaylistTitle != "City Pop Mix" {
		t.Fatalf("unexpected playlist meta: id=%q title=%q wantID=%q", res.PlaylistID, res.PlaylistTitle, wantID)
	}
	if len(res.Items) != 1 || res.Items[0].Album != "City Pop Mix" {
		t.Fatalf("expected 1 item with Album set to playlist title, got %+v", res.Items)
	}

	const singleJSON = `{
		"id": "solo999",
		"title": "Standalone Talk",
		"channel": "Speaker",
		"duration": 1800,
		"webpage_url": "https://www.youtube.com/watch?v=solo999"
	}`
	single, err := parseYTDLPImport([]byte(singleJSON), "https://www.youtube.com/watch?v=solo999")
	if err != nil {
		t.Fatalf("parseYTDLPImport single: %v", err)
	}
	if single.PlaylistID != "" || single.PlaylistTitle != "" {
		t.Fatalf("expected empty playlist metadata for single video, got %+v", single)
	}
	if len(single.Items) != 1 || single.Items[0].ID != "yt_solo999" {
		t.Fatalf("unexpected single video result: %+v", single.Items)
	}
}
