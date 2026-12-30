package provider

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/db"
)

func TestExportAndImportLocalM3U(t *testing.T) {
	dir := t.TempDir()
	plPath := filepath.Join(dir, "focus.m3u")

	src := []db.MediaItem{
		{ID: "loc_1", SourceType: "local", SourceURI: filepath.Join(dir, "song1.flac"), Title: "Rain", Artist: "Beats", DurationSec: 185},
		{ID: "rad_1", SourceType: "radio", SourceURI: "https://example.com/lofi.mp3", Title: "Lofi FM", Artist: "Radio", DurationSec: 0},
	}

	if !IsLocalPlaylistFile(plPath) || IsLocalPlaylistFile("https://example.com/list.m3u") {
		t.Fatalf("IsLocalPlaylistFile mismatch")
	}

	if err := ExportM3U(plPath, src); err != nil {
		t.Fatalf("ExportM3U: %v", err)
	}

	got, err := ImportPlaylistFile(plPath)
	if err != nil {
		t.Fatalf("ImportPlaylistFile: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(got))
	}
	if got[0].SourceType != "local" || got[0].DurationSec != 185 || !strings.Contains(got[0].Title, "Rain") {
		t.Fatalf("unexpected local entry: %+v", got[0])
	}
	if got[1].SourceType != "radio" || got[1].SourceURI != "https://example.com/lofi.mp3" {
		t.Fatalf("unexpected radio entry: %+v", got[1])
	}
}

func TestExportAndImportSubsonicM3U(t *testing.T) {
	dir := t.TempDir()
	plPath := filepath.Join(dir, "subsonic.m3u")

	src := []db.MediaItem{
		{
			ID:          "sub_42",
			SourceType:  "subsonic",
			SourceURI:   "subsonic://song/42",
			MediaKind:   "music",
			Title:       "Blue",
			Artist:      "Miles",
			DurationSec: 300,
		},
	}
	if err := ExportM3U(plPath, src); err != nil {
		t.Fatalf("ExportM3U: %v", err)
	}

	got, err := ImportPlaylistFile(plPath)
	if err != nil {
		t.Fatalf("ImportPlaylistFile: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got))
	}
	if got[0].SourceType != "subsonic" || got[0].SourceURI != "subsonic://song/42" {
		t.Fatalf("subsonic source not preserved: %+v", got[0])
	}
	if got[0].ID != "sub_42" {
		t.Fatalf("expected sync-compatible ID sub_42, got %q", got[0].ID)
	}
}

func TestExportM3URedactsRemoteCredentials(t *testing.T) {
	dir := t.TempDir()
	plPath := filepath.Join(dir, "remote.m3u")
	items := []db.MediaItem{
		{
			ID:         "sub_2",
			SourceType: "subsonic",
			SourceURI:  "https://sub.example/rest/stream?u=me&t=secret&s=salt&id=2",
			Title:      "Secret Sub",
		},
	}
	if err := ExportM3U(plPath, items); err != nil {
		t.Fatalf("ExportM3U: %v", err)
	}
	data, err := os.ReadFile(plPath)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, secret := range []string{"secret", "salt", "t=secret", "s=salt"} {
		if strings.Contains(out, secret) {
			t.Fatalf("export leaked %q:\n%s", secret, out)
		}
	}
}
