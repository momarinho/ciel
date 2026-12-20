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
	"time"

	"github.com/momarinho/ciel/internal/db"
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
