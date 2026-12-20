package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

type PlexConfig struct {
	URL       string
	TokenEnv  string
	LibraryID string
}

type PlexProvider struct {
	cfg        PlexConfig
	HTTPClient *http.Client
}

func NewPlexProvider(cfg PlexConfig) *PlexProvider {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	return &PlexProvider{
		cfg:        cfg,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *PlexProvider) token() string {
	if p.cfg.TokenEnv == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(p.cfg.TokenEnv))
}

func (p *PlexProvider) Configured() bool {
	return p != nil && p.cfg.URL != "" && p.token() != ""
}

func (p *PlexProvider) client() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *PlexProvider) getJSON(ctx context.Context, path string, out any) error {
	if !p.Configured() {
		return fmt.Errorf("plex server not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Plex-Token", p.token())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("plex returned %s", resp.Status)
	}
	body, err := ioReadLimit(resp, 8<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// Ping validates connectivity and credentials against the Plex server.
func (p *PlexProvider) Ping(ctx context.Context) error {
	var out map[string]any
	return p.getJSON(ctx, "/identity", &out)
}

func ioReadLimit(resp *http.Response, limit int64) ([]byte, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	var read int64
	for read < limit {
		n, err := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			read += int64(n)
		}
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return buf, err
		}
	}
	return buf, nil
}

func (p *PlexProvider) StreamURL(partKey string) string {
	if partKey == "" {
		return ""
	}
	sep := "?"
	if strings.Contains(partKey, "?") {
		sep = "&"
	}
	return p.cfg.URL + partKey + sep + "X-Plex-Token=" + url.QueryEscape(p.token())
}

func plexSourceURI(partKey string) string {
	return plexURIPrefix + url.PathEscape(partKey)
}

type plexEnvelope struct {
	MediaContainer struct {
		Metadata []struct {
			RatingKey        string `json:"ratingKey"`
			Title            string `json:"title"`
			PlaylistType     string `json:"playlistType"`
			LeafCount        int    `json:"leafCount"`
			GrandparentTitle string `json:"grandparentTitle"` // Artist
			ParentTitle      string `json:"parentTitle"`      // Album
			Duration         int64  `json:"duration"`         // ms
			Media            []struct {
				Part []struct {
					Key string `json:"key"`
				} `json:"Part"`
			} `json:"Media"`
		} `json:"Metadata"`
	} `json:"MediaContainer"`
}

func (p *PlexProvider) ListPlaylists(ctx context.Context) ([]db.Playlist, error) {
	var env plexEnvelope
	if err := p.getJSON(ctx, "/playlists?playlistType=audio", &env); err != nil {
		return nil, err
	}
	out := make([]db.Playlist, 0, len(env.MediaContainer.Metadata))
	for _, m := range env.MediaContainer.Metadata {
		out = append(out, db.Playlist{ID: m.RatingKey, Name: m.Title, ItemCount: m.LeafCount})
	}
	return out, nil
}

func (p *PlexProvider) PlaylistTracks(ctx context.Context, playlistID string) ([]db.MediaItem, error) {
	path := fmt.Sprintf("/playlists/%s/items", url.PathEscape(playlistID))
	var env plexEnvelope
	if err := p.getJSON(ctx, path, &env); err != nil {
		return nil, err
	}
	return p.toMediaItems(env), nil
}

func (p *PlexProvider) toMediaItems(env plexEnvelope) []db.MediaItem {
	items := make([]db.MediaItem, 0, len(env.MediaContainer.Metadata))
	for _, m := range env.MediaContainer.Metadata {
		partKey := ""
		if len(m.Media) > 0 && len(m.Media[0].Part) > 0 {
			partKey = m.Media[0].Part[0].Key
		}
		if partKey == "" {
			continue
		}
		items = append(items, db.MediaItem{
			ID:          "px_" + m.RatingKey,
			SourceType:  "plex",
			SourceURI:   plexSourceURI(partKey),
			MediaKind:   "music",
			Title:       m.Title,
			Artist:      m.GrandparentTitle,
			Album:       m.ParentTitle,
			DurationSec: int(m.Duration / 1000),
			TagsJSON:    `["plex"]`,
		})
	}
	return items
}
