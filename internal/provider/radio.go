package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

var DefaultRadioMirrors = []string{
	"https://de1.api.radio-browser.info",
	"https://fi1.api.radio-browser.info",
	"https://nl1.api.radio-browser.info",
}

type RadioCategory struct {
	Label     string
	Tag       string
	Desc      string
	ServerURL string // non-empty for user-configured [radio] custom_servers
}

func DefaultRadioCategories() []RadioCategory {
	return []RadioCategory{
		{Label: "Lofi", Tag: "lofi", Desc: "Study beats, chillhop & 24/7 lo-fi streams"},
		{Label: "Synthwave", Tag: "synthwave", Desc: "Retrowave, outrun & analog synths"},
		{Label: "Ambient", Tag: "ambient", Desc: "Atmospheric, drone & deep focus"},
		{Label: "Jazz", Tag: "jazz", Desc: "Smooth jazz, bebop & café stations"},
		{Label: "Chiptune", Tag: "chiptune", Desc: "8-bit, tracker & demoscene"},
		{Label: "Electronic", Tag: "electronic", Desc: "House, techno, IDM & downtempo"},
		{Label: "Chillout", Tag: "chillout", Desc: "Downtempo, lounge & easy listening"},
		{Label: "Classical", Tag: "classical", Desc: "Orchestral, piano & baroque"},
		{Label: "Hip-Hop", Tag: "hiphop", Desc: "Boom bap, instrumental & rap"},
		{Label: "Rock", Tag: "rock", Desc: "Indie, classic & alternative rock"},
	}
}

type RadioStation struct {
	ID          string
	Name        string
	Description string
	StreamURL   string
	TracksURL   string
	Tags        string
	Country     string
	Bitrate     int
	Codec       string
	IsLive      bool
	DurationSec int
	Artist      string
	TrackCount  int
	ServerURL   string // set when station comes from a custom server playlist
	SourceLabel string
}

type RadioProvider struct {
	HTTPClient    *http.Client
	Mirrors       []string
	CustomServers []string
}

func NewRadioProvider(customServers []string) *RadioProvider {
	cleaned := make([]string, 0, len(customServers))
	for _, s := range customServers {
		s = strings.TrimRight(strings.TrimSpace(s), "/")
		if s != "" {
			cleaned = append(cleaned, s)
		}
	}
	return &RadioProvider{
		HTTPClient:    &http.Client{Timeout: 10 * time.Second},
		Mirrors:       append([]string(nil), DefaultRadioMirrors...),
		CustomServers: cleaned,
	}
}

func (p *RadioProvider) Categories() []RadioCategory {
	var cats []RadioCategory
	for _, srv := range p.CustomServers {
		label := srv
		if u, err := url.Parse(srv); err == nil && u.Host != "" {
			label = u.Host
		}
		cats = append(cats, RadioCategory{
			Label:     label,
			Desc:      "Custom playlists · " + srv,
			ServerURL: srv,
		})
	}
	return append(cats, DefaultRadioCategories()...)
}

func (p *RadioProvider) client() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *RadioProvider) mirrors() []string {
	if len(p.Mirrors) > 0 {
		return p.Mirrors
	}
	return DefaultRadioMirrors
}

type rbStationJSON struct {
	StationUUID string `json:"stationuuid"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	URLResolved string `json:"url_resolved"`
	Tags        string `json:"tags"`
	CountryCode string `json:"countrycode"`
	Bitrate     int    `json:"bitrate"`
	Codec       string `json:"codec"`
}

func (p *RadioProvider) SearchStations(ctx context.Context, query, tag string, limit int) ([]RadioStation, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	q := url.Values{}
	q.Set("order", "votes")
	q.Set("reverse", "true")
	q.Set("hidebroken", "true")
	q.Set("limit", strconv.Itoa(limit))
	if name := strings.TrimSpace(query); name != "" {
		q.Set("name", name)
	}
	if t := strings.TrimSpace(tag); t != "" {
		q.Set("tag", t)
	}

	var lastErr error
	for _, mirror := range p.mirrors() {
		endpoint := strings.TrimRight(mirror, "/") + "/json/stations/search?" + q.Encode()
		stations, err := p.fetchRadioBrowser(ctx, endpoint)
		if err == nil {
			return stations, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no radio-browser mirrors configured")
	}
	return nil, lastErr
}

func (p *RadioProvider) fetchRadioBrowser(ctx context.Context, endpoint string) ([]RadioStation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ciel/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("radio-browser returned %s", resp.Status)
	}

	var raw []rbStationJSON
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode radio-browser response: %w", err)
	}

	out := make([]RadioStation, 0, len(raw))
	for _, r := range raw {
		streamURL := strings.TrimSpace(r.URLResolved)
		if streamURL == "" {
			streamURL = strings.TrimSpace(r.URL)
		}
		if streamURL == "" {
			continue
		}
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = streamURL
		}
		id := r.StationUUID
		if id == "" {
			id = DeterministicID("rad", streamURL)
		} else {
			id = "rad_" + id
			if len(id) > 16 {
				id = id[:16]
			}
		}
		out = append(out, RadioStation{
			ID:          id,
			Name:        name,
			StreamURL:   streamURL,
			Tags:        strings.TrimSpace(r.Tags),
			Country:     strings.TrimSpace(r.CountryCode),
			Bitrate:     r.Bitrate,
			Codec:       strings.TrimSpace(r.Codec),
			IsLive:      true,
			SourceLabel: "radio-browser",
		})
	}
	return out, nil
}

// FetchCustomServerStations queries a user-configured server exposing GET /stations.
func (p *RadioProvider) FetchCustomServerStations(ctx context.Context, serverURL string) ([]RadioStation, error) {
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	if base == "" {
		return nil, fmt.Errorf("empty custom server url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/stations", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ciel/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("custom radio server returned %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	// Accept either a raw JSON array or {"stations": [...]}.
	var rawList []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Stream      string `json:"stream"`
		StreamURL   string `json:"stream_url"`
		URL         string `json:"url"`
		TracksURL   string `json:"tracks_url"`
		Live        bool   `json:"live"`
		TrackCount  int    `json:"track_count"`
		Tracks      int    `json:"tracks"`
		Genre       string `json:"genre"`
	}
	if err := json.Unmarshal(body, &rawList); err != nil {
		var wrapped struct {
			Stations json.RawMessage `json:"stations"`
		}
		if wErr := json.Unmarshal(body, &wrapped); wErr != nil || len(wrapped.Stations) == 0 {
			return nil, fmt.Errorf("decode custom stations: %w", err)
		}
		if uErr := json.Unmarshal(wrapped.Stations, &rawList); uErr != nil {
			return nil, fmt.Errorf("decode custom stations array: %w", uErr)
		}
	}

	out := make([]RadioStation, 0, len(rawList))
	for _, s := range rawList {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = strings.TrimSpace(s.Title)
		}
		if name == "" {
			name = s.ID
		}
		streamURL := strings.TrimSpace(s.Stream)
		if streamURL == "" {
			streamURL = strings.TrimSpace(s.StreamURL)
		}
		if streamURL == "" {
			streamURL = strings.TrimSpace(s.URL)
		}
		if streamURL != "" && strings.HasPrefix(streamURL, "/") {
			streamURL = base + streamURL
		}
		tracksURL := strings.TrimSpace(s.TracksURL)
		if tracksURL != "" && strings.HasPrefix(tracksURL, "/") {
			tracksURL = base + tracksURL
		}
		tc := s.TrackCount
		if tc == 0 {
			tc = s.Tracks
		}
		id := strings.TrimSpace(s.ID)
		if id == "" {
			id = name
		}
		if tracksURL == "" && tc > 0 {
			tracksURL = base + "/" + url.PathEscape(id) + "/tracks"
		}
		isLive := s.Live || (tc == 0 && streamURL != "")
		out = append(out, RadioStation{
			ID:          id,
			Name:        name,
			Description: strings.TrimSpace(s.Description),
			StreamURL:   streamURL,
			TracksURL:   tracksURL,
			Tags:        strings.TrimSpace(s.Genre),
			IsLive:      isLive,
			TrackCount:  tc,
			ServerURL:   base,
			SourceLabel: "custom",
		})
	}
	return out, nil
}

// FetchCustomServerTracks queries GET tracksURL (or <server>/<stationID>/tracks) for playlist-style stations.
func (p *RadioProvider) FetchCustomServerTracks(ctx context.Context, serverURL, stationID, stationName, tracksURL string) ([]RadioStation, error) {
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	endpoint := strings.TrimSpace(tracksURL)
	if endpoint == "" {
		endpoint = base + "/" + url.PathEscape(stationID) + "/tracks"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ciel/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("custom tracks returned %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var rawTracks []struct {
		ID       string  `json:"id"`
		Title    string  `json:"title"`
		Artist   string  `json:"artist"`
		URL      string  `json:"url"`
		Duration float64 `json:"duration"`
	}
	if err := json.Unmarshal(body, &rawTracks); err != nil {
		var wrapped struct {
			Tracks json.RawMessage `json:"tracks"`
		}
		if wErr := json.Unmarshal(body, &wrapped); wErr != nil || len(wrapped.Tracks) == 0 {
			return nil, fmt.Errorf("decode custom tracks: %w", err)
		}
		if uErr := json.Unmarshal(wrapped.Tracks, &rawTracks); uErr != nil {
			return nil, fmt.Errorf("decode custom tracks array: %w", uErr)
		}
	}

	out := make([]RadioStation, 0, len(rawTracks))
	for _, tr := range rawTracks {
		u := strings.TrimSpace(tr.URL)
		if u == "" {
			continue
		}
		if strings.HasPrefix(u, "/") {
			u = base + u
		}
		title := strings.TrimSpace(tr.Title)
		if title == "" {
			title = path.Base(u)
		}
		out = append(out, RadioStation{
			ID:          DeterministicID("rad", u),
			Name:        title,
			Artist:      strings.TrimSpace(tr.Artist),
			StreamURL:   u,
			Tags:        stationName,
			IsLive:      false,
			DurationSec: int(tr.Duration),
			SourceLabel: "custom",
		})
	}
	return out, nil
}

// IsRadioURL returns true if rawURL looks like a direct audio stream or M3U/PLS playlist.
