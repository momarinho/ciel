package provider

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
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

type SubsonicConfig struct {
	URL         string
	Username    string
	PasswordEnv string
}

type SubsonicProvider struct {
	cfg        SubsonicConfig
	HTTPClient *http.Client
}

func NewSubsonicProvider(cfg SubsonicConfig) *SubsonicProvider {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	return &SubsonicProvider{
		cfg:        cfg,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *SubsonicProvider) Configured() bool {
	return p != nil && p.cfg.URL != "" && p.cfg.Username != ""
}

func (p *SubsonicProvider) client() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *SubsonicProvider) authParams() url.Values {
	saltBytes := make([]byte, 6)
	_, _ = rand.Read(saltBytes)
	salt := hex.EncodeToString(saltBytes)
	pw := ""
	if p.cfg.PasswordEnv != "" {
		pw = os.Getenv(p.cfg.PasswordEnv)
	}
	sum := md5.Sum([]byte(pw + salt))
	token := hex.EncodeToString(sum[:])

	q := url.Values{}
	q.Set("u", p.cfg.Username)
	q.Set("t", token)
	q.Set("s", salt)
	q.Set("v", "1.16.1")
	q.Set("c", "ciel")
	q.Set("f", "json")
	return q
}

func (p *SubsonicProvider) StreamURL(songID string) string {
	q := p.authParams()
	q.Set("id", songID)
	return p.cfg.URL + "/rest/stream?" + q.Encode()
}

func subsonicSourceURI(songID string) string {
	return subsonicURIPrefix + url.PathEscape(songID)
}

func (p *SubsonicProvider) CoverArtURL(coverID string, size int) string {
	if coverID == "" {
		return ""
	}
	q := p.authParams()
	q.Set("id", coverID)
	if size > 0 {
		q.Set("size", fmt.Sprintf("%d", size))
	}
	return p.cfg.URL + "/rest/getCoverArt?" + q.Encode()
}

func (p *SubsonicProvider) getJSON(ctx context.Context, path string, extra url.Values, out any) error {
	if !p.Configured() {
		return fmt.Errorf("subsonic server not configured")
	}
	q := p.authParams()
	for k, vals := range extra {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.URL+"/rest/"+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("subsonic returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

type subsonicEnvelope struct {
	Response struct {
		Status string `json:"status"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		SearchResult3 struct {
			Song []subsonicSong `json:"song"`
		} `json:"searchResult3"`
		Playlists struct {
			Playlist []struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				SongCount int    `json:"songCount"`
			} `json:"playlist"`
		} `json:"playlists"`
		Playlist struct {
			ID    string         `json:"id"`
			Name  string         `json:"name"`
			Entry []subsonicSong `json:"entry"`
		} `json:"playlist"`
	} `json:"subsonic-response"`
}

type subsonicSong struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	CoverArt string `json:"coverArt"`
}

func (p *SubsonicProvider) Ping(ctx context.Context) error {
	var env subsonicEnvelope
	if err := p.getJSON(ctx, "ping", nil, &env); err != nil {
		return err
	}
	if env.Response.Status != "ok" {
		if env.Response.Error != nil {
			return fmt.Errorf("subsonic error %d: %s", env.Response.Error.Code, env.Response.Error.Message)
		}
		return fmt.Errorf("subsonic ping failed")
	}
	return nil
}

func (p *SubsonicProvider) SearchTracks(ctx context.Context, query string, limit int) ([]db.MediaItem, error) {
	if limit <= 0 {
		limit = 50
	}
	q := url.Values{}
	q.Set("query", query)
	q.Set("songCount", fmt.Sprintf("%d", limit))
	q.Set("artistCount", "0")
	q.Set("albumCount", "0")

	var env subsonicEnvelope
	if err := p.getJSON(ctx, "search3", q, &env); err != nil {
		return nil, err
	}
	if env.Response.Status != "ok" {
		return nil, fmt.Errorf("subsonic search failed")
	}
	return p.songsToItems(env.Response.SearchResult3.Song), nil
}

func (p *SubsonicProvider) ListPlaylists(ctx context.Context) ([]db.Playlist, error) {
	var env subsonicEnvelope
	if err := p.getJSON(ctx, "getPlaylists", nil, &env); err != nil {
		return nil, err
	}
	if env.Response.Status != "ok" {
		return nil, fmt.Errorf("subsonic getPlaylists failed")
	}
	out := make([]db.Playlist, 0, len(env.Response.Playlists.Playlist))
	for _, pl := range env.Response.Playlists.Playlist {
		out = append(out, db.Playlist{ID: pl.ID, Name: pl.Name, ItemCount: pl.SongCount})
	}
	return out, nil
}

func (p *SubsonicProvider) PlaylistTracks(ctx context.Context, playlistID string) ([]db.MediaItem, error) {
	q := url.Values{}
	q.Set("id", playlistID)
	var env subsonicEnvelope
	if err := p.getJSON(ctx, "getPlaylist", q, &env); err != nil {
		return nil, err
	}
	if env.Response.Status != "ok" {
		return nil, fmt.Errorf("subsonic getPlaylist failed")
	}
	return p.songsToItems(env.Response.Playlist.Entry), nil
}

func (p *SubsonicProvider) songsToItems(songs []subsonicSong) []db.MediaItem {
	items := make([]db.MediaItem, 0, len(songs))
	for _, s := range songs {
		items = append(items, db.MediaItem{
			ID:          "sub_" + s.ID,
			SourceType:  "subsonic",
			SourceURI:   subsonicSourceURI(s.ID),
			MediaKind:   "music",
			Title:       s.Title,
			Artist:      s.Artist,
			Album:       s.Album,
			DurationSec: s.Duration,
			TagsJSON:    `["subsonic"]`,
		})
	}
	return items
}
