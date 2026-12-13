package provider

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

type RSSProvider struct {
	Client *http.Client
}

func NewRSSProvider() *RSSProvider {
	return &RSSProvider{
		Client: &http.Client{Timeout: 15 * time.Second},
	}
}

func (r *RSSProvider) FetchFeed(ctx context.Context, feedURL string) ([]db.MediaItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build rss request: %w", err)
	}
	req.Header.Set("User-Agent", "ciel/0.1")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch rss feed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("rss feed returned HTTP %d", resp.StatusCode)
	}
	return ParseRSS(resp.Body)
}

type rssDocument struct {
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title  string    `xml:"title"`
	Author string    `xml:"author"`
	Items  []rssItem `xml:"item"`
}

type rssItem struct {
	Title     string       `xml:"title"`
	Author    string       `xml:"author"`
	Duration  string       `xml:"duration"`
	Enclosure rssEnclosure `xml:"enclosure"`
}

type rssEnclosure struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

func ParseRSS(r io.Reader) ([]db.MediaItem, error) {
	var doc rssDocument
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode rss xml: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	channelArtist := firstNonEmpty(doc.Channel.Author, doc.Channel.Title)
	items := make([]db.MediaItem, 0, len(doc.Channel.Items))

	for _, it := range doc.Channel.Items {
		audioURL := strings.TrimSpace(it.Enclosure.URL)
		if audioURL == "" {
			continue
		}
		if it.Enclosure.Type != "" && !strings.HasPrefix(it.Enclosure.Type, "audio/") {
			continue
		}

		items = append(items, db.MediaItem{
			ID:          DeterministicID("rss", audioURL),
			SourceType:  "rss",
			SourceURI:   audioURL,
			MediaKind:   "spoken",
			Title:       strings.TrimSpace(it.Title),
			Artist:      firstNonEmpty(it.Author, channelArtist),
			DurationSec: parseRSSDuration(it.Duration),
			TagsJSON:    "[]",
			CreatedAt:   now,
		})
	}
	return items, nil
}

// parseRSSDuration handles "HH:MM:SS", "MM:SS", and raw integer seconds.
func parseRSSDuration(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if sec, err := strconv.Atoi(s); err == nil && sec >= 0 {
		return sec
	}

	parts := strings.Split(s, ":")
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return total
}
