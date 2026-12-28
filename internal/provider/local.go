package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/audio"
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

func expandHomeDir(root string) string {
	if root == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return root
	}
	if strings.HasPrefix(root, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, root[2:])
		}
	}
	return root
}

func (p *LocalProvider) ScanDirs(ctx context.Context, dirs []string) ([]db.MediaItem, error) {
	var items []db.MediaItem
	seen := make(map[string]bool)

	for _, root := range dirs {
		root = expandHomeDir(strings.TrimSpace(root))
		if root == "" {
			continue
		}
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
	var trackGain, albumGain sql.NullFloat64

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
			trackGain = meta.trackGainDB
			albumGain = meta.albumGainDB
		}
	}

	return db.MediaItem{
		ID:                DeterministicID("loc", path),
		SourceType:        "local",
		SourceURI:         path,
		MediaKind:         inferMediaKind(durationSec, path),
		Title:             title,
		Artist:            artist,
		DurationSec:       durationSec,
		ReplayGainTrackDB: trackGain,
		ReplayGainAlbumDB: albumGain,
		TagsJSON:          "[]",
		CreatedAt:         time.Now().UTC().Format(time.RFC3339),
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
	trackGainDB sql.NullFloat64
	albumGainDB sql.NullFloat64
}

type ffprobeOutput struct {
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
	Streams []struct {
		Tags map[string]string `json:"tags"`
	} `json:"streams"`
}

func probeFile(ctx context.Context, path string) (ffprobeMeta, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, "ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return ffprobeMeta{}, err
	}

	meta, err := parseFFProbeOutput(out)
	if err != nil {
		return ffprobeMeta{}, err
	}
	return meta, nil
}

func parseFFProbeOutput(out []byte) (ffprobeMeta, error) {
	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return ffprobeMeta{}, err
	}
	meta := ffprobeMeta{}
	if f, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil {
		meta.durationSec = int(f + 0.5)
	}
	tagSets := []map[string]string{parsed.Format.Tags}
	for _, stream := range parsed.Streams {
		tagSets = append(tagSets, stream.Tags)
	}
	for _, tags := range tagSets {
		for k, v := range tags {
			switch strings.ToLower(k) {
			case "title":
				if meta.title == "" {
					meta.title = strings.TrimSpace(v)
				}
			case "artist", "album_artist":
				if meta.artist == "" {
					meta.artist = strings.TrimSpace(v)
				}
			case "replaygain_track_gain":
				if !meta.trackGainDB.Valid {
					if db, ok := audio.ParseReplayGainDB(v); ok {
						meta.trackGainDB = sql.NullFloat64{Float64: db, Valid: true}
					}
				}
			case "replaygain_album_gain":
				if !meta.albumGainDB.Valid {
					if db, ok := audio.ParseReplayGainDB(v); ok {
						meta.albumGainDB = sql.NullFloat64{Float64: db, Valid: true}
					}
				}
			}
		}
	}
	return meta, nil
}
