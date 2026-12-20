package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"github.com/momarinho/ciel/internal/db"
)

// DeterministicID produces a stable, short ID from source type and URI.
func DeterministicID(prefix, uri string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + uri))
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(sum[:6]))
}

// Resolver maps any catalog MediaItem to a playable path or direct stream URL for ffmpeg.
type Resolver struct {
	YouTube  *YouTubeProvider
	Subsonic *SubsonicProvider
	Jellyfin *JellyfinProvider
	Plex     *PlexProvider
}

func NewResolver(yt *YouTubeProvider) *Resolver {
	return &Resolver{YouTube: yt}
}

func (r *Resolver) ResolveStream(_ context.Context, item db.MediaItem) (string, error) {
	switch item.SourceType {
	case "local", "rss", "youtube", "radio":
		return item.SourceURI, nil
	case "subsonic":
		if id, ok := canonicalID(item.SourceURI, subsonicURIPrefix); ok && r.Subsonic != nil {
			return r.Subsonic.StreamURL(id), nil
		}
	case "jellyfin":
		if id, ok := canonicalID(item.SourceURI, jellyfinURIPrefix); ok && r.Jellyfin != nil {
			return r.Jellyfin.StreamURL(id), nil
		}
	case "plex":
		if partKey, ok := canonicalID(item.SourceURI, plexURIPrefix); ok && r.Plex != nil {
			return r.Plex.StreamURL(partKey), nil
		}
	default:
		return "", fmt.Errorf("unsupported source type: %q", item.SourceType)
	}
	// Compatibility with catalog rows written before canonical URIs existed.
	if strings.HasPrefix(item.SourceURI, "http://") || strings.HasPrefix(item.SourceURI, "https://") {
		return item.SourceURI, nil
	}
	return "", fmt.Errorf("cannot resolve %s stream uri", item.SourceType)
}

const (
	subsonicURIPrefix = "subsonic://song/"
	jellyfinURIPrefix = "jellyfin://item/"
	plexURIPrefix     = "plex://part/"
)

func canonicalID(raw, prefix string) (string, bool) {
	if !strings.HasPrefix(raw, prefix) {
		return "", false
	}
	id, err := url.PathUnescape(strings.TrimPrefix(raw, prefix))
	if err != nil || id == "" {
		return "", false
	}
	return id, true
}

func inferMediaKind(durationSec int, hint string) string {
	lower := strings.ToLower(hint)
	if strings.Contains(lower, "podcast") ||
		strings.Contains(lower, "lecture") ||
		strings.Contains(lower, "interview") ||
		strings.Contains(lower, "talk") ||
		durationSec >= 1200 {
		return "spoken"
	}
	return "music"
}
