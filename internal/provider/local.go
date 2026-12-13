package provider

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

var audioExts = map[string]bool{
	".mp3":  true,
	".flac": true,
	".ogg":  true,
	".opus": true,
	".wav":  true,
	".m4a":  true,
	".aac":  true,
}

type LocalProvider struct {
	ProbeMetadata bool // Set false in tests or fast scans to skip ffprobe
}

func NewLocalProvider() *LocalProvider {
	return &LocalProvider{ProbeMetadata: true}
}

func (p *LocalProvider) ScanDirs(ctx context.Context, dirs []string) ([]db.MediaItem, error) {
	var items []db.MediaItem
	seen := make(map[string]bool)

	for _, root := range dirs {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}

			ext := strings.ToLower(filepath.Ext(path))
			if !audioExts[ext] {
				return nil
			}

			abs, err := filepath.Abs(path)
			if err != nil || seen[abs] {
				return nil
			}
			seen[abs] = true

			item := p.inspectFile(ctx, abs)
			items = append(items, item)
			return nil
		})
		if err != nil {
			return items, err
		}
	}
	return items, nil
}

func (p *LocalProvider) inspectFile(ctx context.Context, path string) db.MediaItem {
	title, artist := parseFilename(path)
	durationSec := 0

	if p.ProbeMetadata {
		if meta, err := probeFile(ctx, path); err == nil {
			if meta.title != "" {
				title = meta.title
			}
			if meta.artist != "" {
				artist = meta.artist
			}
			if meta.durationSec > 0 {
				durationSec = meta.durationSec
			}
		}
	}

	return db.MediaItem{
		ID:          DeterministicID("loc", path),
		SourceType:  "local",
		SourceURI:   path,
		MediaKind:   inferMediaKind(durationSec, path),
		Title:       title,
		Artist:      artist,
		DurationSec: durationSec,
		TagsJSON:    "[]",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
}

func parseFilename(path string) (title, artist string) {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if parts := strings.SplitN(base, " - ", 2); len(parts) == 2 {
		return strings.TrimSpace(parts[1]), strings.TrimSpace(parts[0])
	}
	return strings.TrimSpace(base), ""
}

type ffprobeMeta struct {
	title       string
	artist      string
	durationSec int
}

type ffprobeOutput struct {
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

func probeFile(ctx context.Context, path string) (ffprobeMeta, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, "ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return ffprobeMeta{}, err
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return ffprobeMeta{}, err
	}

	meta := ffprobeMeta{}
	if f, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		meta.durationSec = int(f + 0.5)
	}
	for k, v := range parsed.Format.Tags {
		switch strings.ToLower(k) {
		case "title":
			meta.title = strings.TrimSpace(v)
		case "artist", "album_artist":
			if meta.artist == "" {
				meta.artist = strings.TrimSpace(v)
			}
		}
	}
	return meta, nil
}
