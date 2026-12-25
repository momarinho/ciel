package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

const streamCacheTTL = 2 * time.Hour

type cachedStream struct {
	url       string
	expiresAt time.Time
}

type YouTubeProvider struct {
	CookiesFrom string

	mu    sync.Mutex
	cache map[string]cachedStream
}

func NewYouTubeProvider(cookiesFrom string) *YouTubeProvider {
	return &YouTubeProvider{
		CookiesFrom: strings.TrimSpace(cookiesFrom),
		cache:       make(map[string]cachedStream),
	}
}

func (y *YouTubeProvider) baseArgs(useCookies bool) []string {
	args := []string{"--no-warnings"}
	if useCookies && y.CookiesFrom != "" {
		args = append(args, "--cookies-from-browser", y.CookiesFrom)
	}
	return args
}

func formatYTDLPErr(err error) error {
	if ee, ok := err.(*exec.ExitError); ok {
		for _, ln := range strings.Split(string(ee.Stderr), "\n") {
			if s := strings.TrimSpace(ln); s != "" {
				return fmt.Errorf("%s", s)
			}
		}
	}
	return err
}

func (y *YouTubeProvider) runYTDLP(ctx context.Context, extraArgs ...string) ([]byte, error) {
	args := append(y.baseArgs(true), extraArgs...)
	out, err := exec.CommandContext(ctx, "yt-dlp", args...).Output()
	if err == nil {
		return out, nil
	}
	if y.CookiesFrom != "" {
		fallbackArgs := append(y.baseArgs(false), extraArgs...)
		if out2, err2 := exec.CommandContext(ctx, "yt-dlp", fallbackArgs...).Output(); err2 == nil {
			return out2, nil
		}
	}
	return nil, formatYTDLPErr(err)
}

// YouTubeImportResult contains imported items and optional playlist metadata
// when the source URL points to a YouTube playlist.
type YouTubeImportResult struct {
	PlaylistID    string
	PlaylistTitle string
	Items         []db.MediaItem
}

// FetchURL imports a YouTube playlist or single video URL into MediaItems using --flat-playlist.
func (y *YouTubeProvider) FetchURL(ctx context.Context, rawURL string) ([]db.MediaItem, error) {
	res, err := y.FetchURLWithMeta(ctx, rawURL)
	return res.Items, err
}

// FetchURLWithMeta imports a YouTube playlist or single video URL along with
// playlist metadata when available.
func (y *YouTubeProvider) FetchURLWithMeta(ctx context.Context, rawURL string) (YouTubeImportResult, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	out, err := y.runYTDLP(fetchCtx, "--flat-playlist", "--dump-single-json", rawURL)
	if err != nil {
		return YouTubeImportResult{}, fmt.Errorf("yt-dlp fetch playlist: %w", err)
	}
	return parseYTDLPImport(out, rawURL)
}

// ResolveStream returns a direct playable audio URL for ffmpeg, cached for 2 hours with 1 retry.
func (y *YouTubeProvider) ResolveStream(ctx context.Context, videoURL string) (string, error) {
	if cached, ok := y.getCached(videoURL); ok {
		return cached, nil
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(750 * time.Millisecond):
			}
		}

		resolveCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		out, err := y.runYTDLP(resolveCtx,
			"-f", "bestaudio[ext=m4a]/bestaudio/best",
			"--no-playlist",
			"-g",
			videoURL,
		)
		cancel()

		if err != nil {
			lastErr = err
			continue
		}

		streamURL := strings.TrimSpace(strings.Split(string(out), "\n")[0])
		if streamURL == "" {
			lastErr = fmt.Errorf("empty stream url from yt-dlp")
			continue
		}

		y.setCached(videoURL, streamURL)
		return streamURL, nil
	}
	return "", fmt.Errorf("yt-dlp resolve stream: %w", lastErr)
}

func (y *YouTubeProvider) getCached(videoURL string) (string, bool) {
	y.mu.Lock()
	defer y.mu.Unlock()
	entry, ok := y.cache[videoURL]
	if !ok || time.Now().After(entry.expiresAt) {
		return "", false
	}
	return entry.url, true
}

func (y *YouTubeProvider) setCached(videoURL, streamURL string) {
	y.mu.Lock()
	y.cache[videoURL] = cachedStream{
		url:       streamURL,
		expiresAt: time.Now().Add(streamCacheTTL),
	}
	y.mu.Unlock()
}

type ytdlpPayload struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Uploader   string       `json:"uploader"`
	Channel    string       `json:"channel"`
	Duration   float64      `json:"duration"`
	WebpageURL string       `json:"webpage_url"`
	Entries    []ytdlpEntry `json:"entries"`
}

type ytdlpEntry struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Uploader string  `json:"uploader"`
	Channel  string  `json:"channel"`
	Duration float64 `json:"duration"`
	URL      string  `json:"url"`
}

func parseYTDLPJSON(data []byte) ([]db.MediaItem, error) {
	res, err := parseYTDLPImport(data, "")
	return res.Items, err
}

func parseYTDLPImport(data []byte, rawURL string) (YouTubeImportResult, error) {
	var payload ytdlpPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return YouTubeImportResult{}, fmt.Errorf("parse yt-dlp json: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)

	// Single video response.
	if len(payload.Entries) == 0 && payload.ID != "" {
		uri := payload.WebpageURL
		if uri == "" {
			uri = "https://www.youtube.com/watch?v=" + payload.ID
		}
		artist := firstNonEmpty(payload.Channel, payload.Uploader)
		dur := int(payload.Duration + 0.5)
		return YouTubeImportResult{
			Items: []db.MediaItem{{
				ID:          "yt_" + payload.ID,
				SourceType:  "youtube",
				SourceURI:   uri,
				MediaKind:   inferMediaKind(dur, payload.Title),
				Title:       payload.Title,
				Artist:      artist,
				DurationSec: dur,
				TagsJSON:    "[]",
				CreatedAt:   now,
			}},
		}, nil
	}

	plTitle := firstNonEmpty(payload.Title, "YouTube Playlist")
	plID := DeterministicID("pl", "yt:"+firstNonEmpty(payload.ID, payload.WebpageURL, rawURL))

	items := make([]db.MediaItem, 0, len(payload.Entries))
	for _, e := range payload.Entries {
		if e.ID == "" || e.Title == "[Deleted video]" || e.Title == "[Private video]" {
			continue
		}
		uri := e.URL
		if !strings.HasPrefix(uri, "http") {
			uri = "https://www.youtube.com/watch?v=" + e.ID
		}
		artist := firstNonEmpty(e.Channel, e.Uploader, payload.Channel, payload.Uploader)
		dur := int(e.Duration + 0.5)
		items = append(items, db.MediaItem{
			ID:          "yt_" + e.ID,
			SourceType:  "youtube",
			SourceURI:   uri,
			MediaKind:   inferMediaKind(dur, e.Title),
			Title:       e.Title,
			Artist:      artist,
			Album:       plTitle,
			DurationSec: dur,
			TagsJSON:    "[]",
			CreatedAt:   now,
		})
	}
	return YouTubeImportResult{
		PlaylistID:    plID,
		PlaylistTitle: plTitle,
		Items:         items,
	}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
