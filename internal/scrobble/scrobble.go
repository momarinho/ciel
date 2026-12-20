package scrobble

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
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

	LastFMEnabled    bool
	LastFMURL        string
	LastFMAPIKeyEnv  string
	LastFMSecretEnv  string
	LastFMSessionEnv string
}

type Scrobbler struct {
	cfg        Config
	httpClient *http.Client
}

func New(cfg Config) *Scrobbler {
	if strings.TrimSpace(cfg.ListenBrainzURL) == "" {
		cfg.ListenBrainzURL = "https://api.listenbrainz.org/1/submit-listens"
	}
	if strings.TrimSpace(cfg.LastFMURL) == "" {
		cfg.LastFMURL = "https://ws.audioscrobbler.com/2.0/"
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
	return s.lbToken() != "" || s.lastFMReady()
}

func (s *Scrobbler) lbToken() string {
	if !s.cfg.ListenBrainzEnabled || s.cfg.ListenBrainzTokenEnv == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(s.cfg.ListenBrainzTokenEnv))
}

func (s *Scrobbler) lastFMCreds() (apiKey, secret, session string) {
	if !s.cfg.LastFMEnabled {
		return "", "", ""
	}
	if s.cfg.LastFMAPIKeyEnv != "" {
		apiKey = strings.TrimSpace(os.Getenv(s.cfg.LastFMAPIKeyEnv))
	}
	if s.cfg.LastFMSecretEnv != "" {
		secret = strings.TrimSpace(os.Getenv(s.cfg.LastFMSecretEnv))
	}
	if s.cfg.LastFMSessionEnv != "" {
		session = strings.TrimSpace(os.Getenv(s.cfg.LastFMSessionEnv))
	}
	return apiKey, secret, session
}

func (s *Scrobbler) lastFMReady() bool {
	k, sec, ses := s.lastFMCreds()
	return k != "" && sec != "" && ses != ""
}

func (s *Scrobbler) NowPlaying(ctx context.Context, tr Track) error {
	if strings.TrimSpace(tr.Title) == "" || strings.TrimSpace(tr.Artist) == "" {
		return nil
	}
	var firstErr error
	if tok := s.lbToken(); tok != "" {
		if err := s.sendListenBrainz(ctx, tok, "playing_now", tr); err != nil {
			firstErr = err
		}
	}
	if s.lastFMReady() {
		if err := s.sendLastFM(ctx, "track.updateNowPlaying", tr); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Scrobbler) Scrobble(ctx context.Context, tr Track) error {
	if strings.TrimSpace(tr.Title) == "" || strings.TrimSpace(tr.Artist) == "" {
		return nil
	}
	if tr.StartedAt <= 0 {
		tr.StartedAt = time.Now().Unix()
	}
	var firstErr error
	if tok := s.lbToken(); tok != "" {
		if err := s.sendListenBrainz(ctx, tok, "single", tr); err != nil {
			firstErr = err
		}
	}
	if s.lastFMReady() {
		if err := s.sendLastFM(ctx, "track.scrobble", tr); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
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

func (s *Scrobbler) sendLastFM(ctx context.Context, method string, tr Track) error {
	apiKey, secret, session := s.lastFMCreds()
	params := map[string]string{
		"method":  method,
		"api_key": apiKey,
		"sk":      session,
		"artist":  tr.Artist,
		"track":   tr.Title,
	}
	if tr.Album != "" {
		params["album"] = tr.Album
	}
	if tr.DurationSec > 0 {
		params["duration"] = strconv.Itoa(tr.DurationSec)
	}
	if method == "track.scrobble" {
		params["timestamp"] = strconv.FormatInt(tr.StartedAt, 10)
	}

	sig := signLastFM(params, secret)
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	form.Set("api_sig", sig)
	form.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.LastFMURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "ciel/1.0")

	resp, err := s.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("lastfm returned %s", resp.Status)
	}
	return nil
}

func signLastFM(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params[k])
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
