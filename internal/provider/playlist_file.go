package provider

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/momarinho/ciel/internal/db"
)

// IsLocalPlaylistFile returns true if raw looks like a local .m3u, .m3u8, or .pls path.
func IsLocalPlaylistFile(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "http://") || strings.HasPrefix(strings.ToLower(s), "https://") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(s))
	return ext == ".m3u" || ext == ".m3u8" || ext == ".pls"
}

// ImportPlaylistFile parses a local .m3u, .m3u8, or .pls file into MediaItems.
func ImportPlaylistFile(filePath string) ([]db.MediaItem, error) {
	filePath = expandHomePath(strings.TrimSpace(strings.TrimPrefix(filePath, "file://")))
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	var items []db.MediaItem
	if ext == ".pls" {
		items = parsePLS(string(data))
	} else {
		items = parseM3U(string(data), "")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("playlist file contained no entries")
	}

	baseDir := filepath.Dir(filePath)
	for i := range items {
		uri := strings.TrimSpace(items[i].SourceURI)
		lower := strings.ToLower(uri)
		if strings.HasPrefix(lower, "subsonic://") {
			items[i].SourceURI = uri
			items[i].SourceType = "subsonic"
			// Catalog rows created by Subsonic sync use "sub_"+songID. Preserve
			// that form so imported URIs resolve to the same item.
			if id, ok := canonicalID(uri, subsonicURIPrefix); ok {
				items[i].ID = "sub_" + id
			} else {
				items[i].ID = DeterministicID("sub", uri)
			}
			if items[i].Artist == "Radio" {
				items[i].Artist = ""
			}
			items[i].TagsJSON = `["playlist"]`
			continue
		}
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			if !filepath.IsAbs(uri) {
				uri = filepath.Join(baseDir, uri)
			}
			items[i].SourceURI = uri
			items[i].SourceType = "local"
			items[i].ID = DeterministicID("loc", uri)
			if items[i].Artist == "Radio" {
				items[i].Artist = ""
			}
			items[i].TagsJSON = `["playlist"]`
		}
	}
	return items, nil
}

// ExportM3U writes items to an #EXTM3U playlist file.
func ExportM3U(filePath string, items []db.MediaItem) error {
	filePath = expandHomePath(strings.TrimSpace(filePath))
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	for _, it := range items {
		dur := it.DurationSec
		if dur <= 0 {
			dur = -1
		}
		label := it.Title
		if it.Artist != "" {
			label = it.Artist + " - " + it.Title
		}
		fmt.Fprintf(&b, "#EXTINF:%d,%s\n%s\n", dur, label, exportSourceURI(it))
	}
	return os.WriteFile(filePath, []byte(b.String()), 0o644)
}

// exportSourceURI strips credential-like query parameters from remote provider
// URLs as a last line of defense for exports of legacy catalog rows.
func exportSourceURI(item db.MediaItem) string {
	switch item.SourceType {
	case "subsonic":
	default:
		return item.SourceURI
	}
	u, err := url.Parse(item.SourceURI)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return item.SourceURI
	}
	q := u.Query()
	redacted := false
	for key := range q {
		switch strings.ToLower(key) {
		case "t", "s":
			q.Del(key)
			redacted = true
		}
	}
	if !redacted {
		return item.SourceURI
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func expandHomePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}
