package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/momarinho/ciel/internal/db"
)

func IsRadioURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case ".m3u", ".m3u8", ".pls", ".mp3", ".aac", ".ogg", ".opus", ".flac", ".wav":
		return true
	}
	return false
}

// ImportURL imports a direct HTTP audio stream, .m3u/.m3u8 playlist, or .pls playlist.
func (p *RadioProvider) ImportURL(ctx context.Context, rawURL string) ([]db.MediaItem, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid stream url: %q", rawURL)
	}

	ext := strings.ToLower(path.Ext(u.Path))
	if ext == ".m3u" || ext == ".m3u8" || ext == ".pls" {
		return p.fetchPlaylist(ctx, rawURL, ext)
	}
	if IsRadioURL(rawURL) {
		return []db.MediaItem{directRadioItem(rawURL, "")}, nil
	}

	// Probe headers for extensionless Icecast/Shoutcast streams or playlists.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ciel/1.0")
	req.Header.Set("Icy-MetaData", "1")

	resp, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	switch {
	case strings.Contains(ct, "mpegurl"), strings.Contains(ct, "x-mpegurl"):
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return nil, err
		}
		return parseM3U(string(body), rawURL), nil
	case strings.Contains(ct, "scpls"):
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return nil, err
		}
		return parsePLS(string(body)), nil
	case strings.HasPrefix(ct, "audio/"), resp.Header.Get("Icy-Name") != "":
		return []db.MediaItem{directRadioItem(rawURL, resp.Header.Get("Icy-Name"))}, nil
	default:
		return nil, fmt.Errorf("not a recognized audio stream or playlist (content-type: %s)", ct)
	}
}

func (p *RadioProvider) fetchPlaylist(ctx context.Context, rawURL, ext string) ([]db.MediaItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch playlist %s: %s", rawURL, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}

	var items []db.MediaItem
	if ext == ".pls" {
		items = parsePLS(string(body))
	} else {
		items = parseM3U(string(body), rawURL)
	}
	if len(items) == 0 {
		// HLS master/media playlists (.m3u8) are often best passed straight to ffmpeg.
		if ext == ".m3u8" {
			return []db.MediaItem{directRadioItem(rawURL, "")}, nil
		}
		return nil, fmt.Errorf("playlist contained no stream urls")
	}
	return items, nil
}

func parseM3U(content, baseURL string) []db.MediaItem {
	// If it looks like an HLS media playlist with TS/AAC segments, pass the .m3u8 directly to ffmpeg.
	if strings.Contains(content, "#EXT-X-TARGETDURATION") || strings.Contains(content, "#EXTINF:") && strings.Contains(content, ".ts") {
		return []db.MediaItem{directRadioItem(baseURL, "")}
	}

	var items []db.MediaItem
	var pendingTitle string
	var pendingDur int

	base, _ := url.Parse(baseURL)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			meta := strings.TrimPrefix(line, "#EXTINF:")
			if idx := strings.Index(meta, ","); idx >= 0 {
				if d, err := strconv.Atoi(strings.TrimSpace(meta[:idx])); err == nil && d > 0 {
					pendingDur = d
				}
				pendingTitle = strings.TrimSpace(meta[idx+1:])
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		streamURL := line
		if base != nil {
			if ref, err := url.Parse(line); err == nil {
				streamURL = base.ResolveReference(ref).String()
			}
		}

		title := pendingTitle
		if title == "" {
			title = streamTitleFromURL(streamURL)
		}
		items = append(items, db.MediaItem{
			ID:          DeterministicID("rad", streamURL),
			SourceType:  "radio",
			SourceURI:   streamURL,
			MediaKind:   "music",
			Title:       title,
			Artist:      "Radio",
			DurationSec: pendingDur,
			TagsJSON:    `["radio"]`,
		})
		pendingTitle = ""
		pendingDur = 0
	}
	return items
}

func parsePLS(content string) []db.MediaItem {
	files := make(map[string]string)
	titles := make(map[string]string)
	lengths := make(map[string]int)
	var order []string

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		switch {
		case strings.HasPrefix(key, "file"):
			idx := strings.TrimPrefix(key, "file")
			if _, exists := files[idx]; !exists {
				order = append(order, idx)
			}
			files[idx] = val
		case strings.HasPrefix(key, "title"):
			titles[strings.TrimPrefix(key, "title")] = val
		case strings.HasPrefix(key, "length"):
			if d, err := strconv.Atoi(val); err == nil && d > 0 {
				lengths[strings.TrimPrefix(key, "length")] = d
			}
		}
	}

	var items []db.MediaItem
	for _, idx := range order {
		u := files[idx]
		if u == "" {
			continue
		}
		title := titles[idx]
		if title == "" {
			title = streamTitleFromURL(u)
		}
		items = append(items, db.MediaItem{
			ID:          DeterministicID("rad", u),
			SourceType:  "radio",
			SourceURI:   u,
			MediaKind:   "music",
			Title:       title,
			Artist:      "Radio",
			DurationSec: lengths[idx],
			TagsJSON:    `["radio"]`,
		})
	}
	return items
}

func directRadioItem(streamURL, icyName string) db.MediaItem {
	title := strings.TrimSpace(icyName)
	if title == "" {
		title = streamTitleFromURL(streamURL)
	}
	return db.MediaItem{
		ID:          DeterministicID("rad", streamURL),
		SourceType:  "radio",
		SourceURI:   streamURL,
		MediaKind:   "music",
		Title:       title,
		Artist:      "Radio",
		DurationSec: 0,
		TagsJSON:    `["radio"]`,
	}
}

func streamTitleFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	base := path.Base(u.Path)
	if base == "" || base == "/" || base == "." {
		return u.Host
	}
	return strings.TrimSuffix(base, path.Ext(base))
}

func StationToMediaItem(st RadioStation) db.MediaItem {
	artist := st.Artist
	if artist == "" {
		parts := []string{"Radio"}
		if st.Codec != "" && st.Bitrate > 0 {
			parts = append(parts, fmt.Sprintf("%s %dk", st.Codec, st.Bitrate))
		} else if st.Codec != "" {
			parts = append(parts, st.Codec)
		}
		if st.Country != "" {
			parts = append(parts, st.Country)
		}
		artist = strings.Join(parts, " · ")
	}
	tags := []string{"radio"}
	if st.IsLive {
		tags = append(tags, "live")
	} else {
		tags = append(tags, "track")
	}
	if st.Tags != "" {
		tags = append(tags, st.Tags)
	}
	tagsJSON := `["radio"]`
	if b, err := json.Marshal(tags); err == nil {
		tagsJSON = string(b)
	}
	id := st.ID
	if id == "" {
		id = DeterministicID("rad", st.StreamURL)
	}
	return db.MediaItem{
		ID:          id,
		SourceType:  "radio",
		SourceURI:   st.StreamURL,
		MediaKind:   "music",
		Title:       st.Name,
		Artist:      artist,
		DurationSec: st.DurationSec,
		TagsJSON:    tagsJSON,
	}
}

// IsLiveRadioItem returns true for live/infinite radio streams (not on-demand tracks from radio playlists).
func IsLiveRadioItem(item db.MediaItem) bool {
	if item.SourceType != "radio" {
		return false
	}
	if strings.Contains(item.TagsJSON, `"track"`) {
		return false
	}
	if strings.Contains(item.TagsJSON, `"live"`) {
		return true
	}
	return item.DurationSec == 0
}
