package provider

import (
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
