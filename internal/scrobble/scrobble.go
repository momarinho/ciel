package scrobble

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type Track struct {
	Artist      string
	Title       string
	Album       string
	DurationSec int
	StartedAt   int64
}

type Config struct {
	ListenBrainzEnabled  bool
	ListenBrainzURL      string
	ListenBrainzTokenEnv string
}

type Scrobbler struct {
	cfg        Config
	httpClient *http.Client
}

func New(cfg Config) *Scrobbler {
	if strings.TrimSpace(cfg.ListenBrainzURL) == "" {
		cfg.ListenBrainzURL = "https://api.listenbrainz.org/1/submit-listens"
	}
	return &Scrobbler{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}
}

func (s *Scrobbler) client() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func (s *Scrobbler) Enabled() bool {
	return s.lbToken() != ""
}

func (s *Scrobbler) lbToken() string {
	if !s.cfg.ListenBrainzEnabled || s.cfg.ListenBrainzTokenEnv == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(s.cfg.ListenBrainzTokenEnv))
}

func (s *Scrobbler) NowPlaying(ctx context.Context, tr Track) error {
	if strings.TrimSpace(tr.Title) == "" || strings.TrimSpace(tr.Artist) == "" {
		return nil
	}
	if tok := s.lbToken(); tok != "" {
		return s.sendListenBrainz(ctx, tok, "playing_now", tr)
	}
	return nil
}

func (s *Scrobbler) Scrobble(ctx context.Context, tr Track) error {
	if strings.TrimSpace(tr.Title) == "" || strings.TrimSpace(tr.Artist) == "" {
		return nil
	}
	if tr.StartedAt <= 0 {
		tr.StartedAt = time.Now().Unix()
	}
	if tok := s.lbToken(); tok != "" {
		return s.sendListenBrainz(ctx, tok, "single", tr)
	}
	return nil
}

func (s *Scrobbler) sendListenBrainz(ctx context.Context, token, listenType string, tr Track) error {
	meta := map[string]any{
		"artist_name": tr.Artist,
		"track_name":  tr.Title,
	}
	if tr.Album != "" {
		meta["release_name"] = tr.Album
	}
	if tr.DurationSec > 0 {
		meta["additional_info"] = map[string]any{"duration": tr.DurationSec}
	}
	entry := map[string]any{"track_metadata": meta}
	if listenType == "single" {
		entry["listened_at"] = tr.StartedAt
	}
	payload := map[string]any{
		"listen_type": listenType,
		"payload":     []map[string]any{entry},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.ListenBrainzURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Token "+token)
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := s.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("listenbrainz returned %s", resp.Status)
	}
	return nil
}
