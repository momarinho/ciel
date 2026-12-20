package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

type JellyfinConfig struct {
	URL       string
	UserID    string
	APIKeyEnv string
}

type JellyfinProvider struct {
	cfg        JellyfinConfig
	HTTPClient *http.Client
}

func NewJellyfinProvider(cfg JellyfinConfig) *JellyfinProvider {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	return &JellyfinProvider{
		cfg:        cfg,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *JellyfinProvider) apiKey() string {
	if p.cfg.APIKeyEnv == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(p.cfg.APIKeyEnv))
}

func (p *JellyfinProvider) Configured() bool {
	return p != nil && p.cfg.URL != "" && p.cfg.UserID != "" && p.apiKey() != ""
}

func (p *JellyfinProvider) client() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *JellyfinProvider) getJSON(ctx context.Context, path string, out any) error {
	if !p.Configured() {
		return fmt.Errorf("jellyfin server not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Emby-Token", p.apiKey())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jellyfin returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// Ping validates connectivity and credentials against the Jellyfin server.
func (p *JellyfinProvider) Ping(ctx context.Context) error {
	var out map[string]any
	return p.getJSON(ctx, "/System/Info", &out)
}

func (p *JellyfinProvider) StreamURL(itemID string) string {
	q := url.Values{}
	q.Set("api_key", p.apiKey())
	q.Set("static", "true")
	return p.cfg.URL + "/Audio/" + url.PathEscape(itemID) + "/stream?" + q.Encode()
}

func jellyfinSourceURI(itemID string) string {
	return jellyfinURIPrefix + url.PathEscape(itemID)
}

type jellyfinItemsResp struct {
	Items []struct {
		ID           string   `json:"Id"`
		Name         string   `json:"Name"`
		Type         string   `json:"Type"`
		Album        string   `json:"Album"`
		Artists      []string `json:"Artists"`
		RunTimeTicks int64    `json:"RunTimeTicks"`
		ChildCount   int      `json:"ChildCount"`
	} `json:"Items"`
}

func (p *JellyfinProvider) ListPlaylists(ctx context.Context) ([]db.Playlist, error) {
	path := fmt.Sprintf("/Users/%s/Items?IncludeItemTypes=Playlist&Recursive=true", url.PathEscape(p.cfg.UserID))
	var resp jellyfinItemsResp
	if err := p.getJSON(ctx, path, &resp); err != nil {
		return nil, err
	}
	out := make([]db.Playlist, 0, len(resp.Items))
	for _, it := range resp.Items {
		out = append(out, db.Playlist{ID: it.ID, Name: it.Name, ItemCount: it.ChildCount})
	}
	return out, nil
}

func (p *JellyfinProvider) PlaylistTracks(ctx context.Context, playlistID string) ([]db.MediaItem, error) {
	path := fmt.Sprintf("/Playlists/%s/Items?UserId=%s", url.PathEscape(playlistID), url.QueryEscape(p.cfg.UserID))
	var resp jellyfinItemsResp
	if err := p.getJSON(ctx, path, &resp); err != nil {
		return nil, err
	}
	return p.toMediaItems(resp), nil
}

func (p *JellyfinProvider) SearchTracks(ctx context.Context, query string, limit int) ([]db.MediaItem, error) {
	if limit <= 0 {
		limit = 50
	}
	q := url.Values{}
	q.Set("IncludeItemTypes", "Audio")
	q.Set("Recursive", "true")
	q.Set("Limit", fmt.Sprintf("%d", limit))
	if strings.TrimSpace(query) != "" {
		q.Set("SearchTerm", query)
	}
	path := fmt.Sprintf("/Users/%s/Items?%s", url.PathEscape(p.cfg.UserID), q.Encode())
	var resp jellyfinItemsResp
	if err := p.getJSON(ctx, path, &resp); err != nil {
		return nil, err
	}
	return p.toMediaItems(resp), nil
}

func (p *JellyfinProvider) toMediaItems(resp jellyfinItemsResp) []db.MediaItem {
	items := make([]db.MediaItem, 0, len(resp.Items))
	for _, it := range resp.Items {
		artist := ""
		if len(it.Artists) > 0 {
			artist = strings.Join(it.Artists, ", ")
		}
		durSec := int(it.RunTimeTicks / 10_000_000)
		items = append(items, db.MediaItem{
			ID:          "jf_" + it.ID,
			SourceType:  "jellyfin",
			SourceURI:   jellyfinSourceURI(it.ID),
			MediaKind:   "music",
			Title:       it.Name,
			Artist:      artist,
			Album:       it.Album,
			DurationSec: durSec,
			TagsJSON:    `["jellyfin"]`,
		})
	}
	return items
}
