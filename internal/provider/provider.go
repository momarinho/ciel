package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
	YouTube *YouTubeProvider
}

func NewResolver(yt *YouTubeProvider) *Resolver {
	return &Resolver{YouTube: yt}
}

func (r *Resolver) ResolveStream(_ context.Context, item db.MediaItem) (string, error) {
	switch item.SourceType {
	case "local", "rss", "youtube", "radio", "subsonic", "jellyfin", "plex":
		return item.SourceURI, nil
	default:
		return "", fmt.Errorf("unsupported source type: %q", item.SourceType)
	}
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
