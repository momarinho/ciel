package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/momarinho/ciel/internal/db"
)

// LyricLine represents a single line of synced or plain lyrics/captions.
type LyricLine struct {
	TimeSec float64
	Text    string
	Timed   bool
}

// LyricsData holds fetched lyrics or captions ready for display and caching.
type LyricsData struct {
	Source string // "lrclib" | "youtube-vtt" | "cache" | "plain"
	Synced bool
	Lines  []LyricLine
	Raw    string
}

var (
	lrcTagRe     = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:\.(\d{1,3}))?\]`)
	vttCueRe     = regexp.MustCompile(`(\d{1,2}:)?(\d{2}):(\d{2})\.(\d{3})\s*-->\s*(\d{1,2}:)?(\d{2}):(\d{2})\.(\d{3})`)
	htmlTagRe    = regexp.MustCompile(`<[^>]+>`)
	titleNoiseRe = regexp.MustCompile(`(?i)\s*[\(\[](?:official\s*(?:music\s*)?(?:video|audio|lyric(?:s)?\s*video|visualizer)|lyrics?|mv|hd|4k|remastered(?:\s+\d{4})?|explicit|audio|live|topic)[\)\]]`)
)

// CleanLyricsQuery strips common YouTube video suffixes for better LRCLIB matching.
func CleanLyricsQuery(title, artist string) (cleanTitle, cleanArtist string) {
	cleanTitle = strings.TrimSpace(titleNoiseRe.ReplaceAllString(title, ""))
	cleanTitle = strings.Join(strings.Fields(cleanTitle), " ")
	cleanArtist = strings.TrimSpace(strings.TrimSuffix(artist, " - Topic"))
	cleanArtist = strings.TrimSpace(strings.TrimSuffix(cleanArtist, "- Topic"))
	// If artist is empty and title looks like "Artist - Song", split it.
	if cleanArtist == "" {
		if idx := strings.Index(cleanTitle, " - "); idx > 0 {
			cleanArtist = strings.TrimSpace(cleanTitle[:idx])
			cleanTitle = strings.TrimSpace(cleanTitle[idx+3:])
		}
	}
	return cleanTitle, cleanArtist
}

// ParseLRC parses standard LRC timestamped lyrics into sorted LyricLines.
func ParseLRC(raw string) []LyricLine {
	var lines []LyricLine
	for _, row := range strings.Split(raw, "\n") {
		row = strings.TrimSpace(row)
		if row == "" {
			continue
		}
		matches := lrcTagRe.FindAllStringSubmatchIndex(row, -1)
		if len(matches) == 0 {
			continue
		}
		lastEnd := matches[len(matches)-1][1]
		text := strings.TrimSpace(row[lastEnd:])
		if text == "" {
			continue
		}
		for _, m := range matches {
			minVal, _ := strconv.Atoi(row[m[2]:m[3]])
			secVal, _ := strconv.Atoi(row[m[4]:m[5]])
			frac := 0.0
			if m[6] >= 0 && m[7] > m[6] {
				fStr := row[m[6]:m[7]]
				fNum, _ := strconv.Atoi(fStr)
				frac = float64(fNum) / math.Pow(10, float64(len(fStr)))
			}
			ts := float64(minVal*60+secVal) + frac
			lines = append(lines, LyricLine{TimeSec: ts, Text: text, Timed: true})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		return lines[i].TimeSec < lines[j].TimeSec
	})
	return lines
}

// FormatLRC serializes timed LyricLines back into standard LRC text for SQLite caching.
func FormatLRC(lines []LyricLine) string {
	var b strings.Builder
	for _, l := range lines {
		if l.Text == "" {
			continue
		}
		if l.Timed {
			total := l.TimeSec
			if total < 0 {
				total = 0
			}
			mins := int(total) / 60
			secs := int(total) % 60
			cs := int(math.Round((total - math.Floor(total)) * 100))
			if cs >= 100 {
				cs = 0
				secs++
				if secs >= 60 {
					secs = 0
					mins++
				}
			}
			fmt.Fprintf(&b, "[%02d:%02d.%02d]%s\n", mins, secs, cs, l.Text)
		} else {
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// PlainLines splits untimed plain lyrics into LyricLines.
func PlainLines(raw string) []LyricLine {
	var out []LyricLine
	for _, row := range strings.Split(raw, "\n") {
		text := strings.TrimSpace(row)
		if text == "" {
			continue
		}
		out = append(out, LyricLine{Text: text, Timed: false})
	}
	return out
}

func parseVTTTime(hPart, mPart, sPart, msPart string) float64 {
	hours := 0
	if hPart != "" {
		hours, _ = strconv.Atoi(strings.TrimSuffix(hPart, ":"))
	}
	mins, _ := strconv.Atoi(mPart)
	secs, _ := strconv.Atoi(sPart)
	ms, _ := strconv.Atoi(msPart)
	return float64(hours*3600+mins*60+secs) + float64(ms)/1000.0
}

// ParseVTT parses WebVTT subtitles into deduplicated timed LyricLines.
func ParseVTT(vtt string) []LyricLine {
	var lines []LyricLine
	var lastText string
	blocks := regexp.MustCompile(`\r?\n\r?\n+`).Split(strings.TrimSpace(vtt), -1)
	for _, block := range blocks {
		rows := strings.Split(strings.TrimSpace(block), "\n")
		if len(rows) < 2 {
			continue
		}
		cueIdx := -1
		var startSec float64
		for i, r := range rows {
			if m := vttCueRe.FindStringSubmatch(r); m != nil {
				cueIdx = i
				startSec = parseVTTTime(m[1], m[2], m[3], m[4])
				break
			}
		}
		if cueIdx < 0 || cueIdx+1 >= len(rows) {
			continue
		}
		for _, rawLine := range rows[cueIdx+1:] {
			cleaned := htmlTagRe.ReplaceAllString(rawLine, "")
			cleaned = html.UnescapeString(cleaned)
			cleaned = strings.Join(strings.Fields(cleaned), " ")
			if cleaned == "" || cleaned == lastText {
				continue
			}
			// YouTube auto-captions often repeat the previous cue line verbatim.
			if lastText != "" && strings.HasPrefix(lastText, cleaned) {
				continue
			}
			lines = append(lines, LyricLine{TimeSec: startSec, Text: cleaned, Timed: true})
			lastText = cleaned
		}
	}
	return lines
}

// LyricsFromCache reconstructs LyricsData from a SQLite cache entry.
func LyricsFromCache(cached db.CachedLyrics) LyricsData {
	if cached.Synced {
		if lines := ParseLRC(cached.Body); len(lines) > 0 {
			return LyricsData{Source: cached.Source, Synced: true, Lines: lines, Raw: cached.Body}
		}
	}
	return LyricsData{Source: cached.Source, Synced: false, Lines: PlainLines(cached.Body), Raw: cached.Body}
}

type lrclibEntry struct {
	SyncedLyrics string `json:"syncedLyrics"`
	PlainLyrics  string `json:"plainLyrics"`
}

// FetchLyrics retrieves synced lyrics from LRCLIB or YouTube VTT captions via yt-dlp.
func FetchLyrics(ctx context.Context, client *http.Client, item db.MediaItem, cookiesFrom string) (LyricsData, error) {
	if IsLiveRadioItem(item) {
		return LyricsData{}, fmt.Errorf("lyrics unavailable for live radio")
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}

	isYT := item.SourceType == "youtube" && strings.Contains(strings.ToLower(item.SourceURI), "youtu")
	// For spoken YouTube content, try captions first.
	if isYT && item.MediaKind == "spoken" {
		if data, err := fetchYouTubeVTT(ctx, item.SourceURI, cookiesFrom); err == nil && len(data.Lines) > 0 {
			return data, nil
		}
	}

	// Primary source for music: LRCLIB synced/plain lyrics.
	if data, err := fetchLRCLIB(ctx, client, item); err == nil && len(data.Lines) > 0 {
		return data, nil
	}

	// Fallback for YouTube tracks without LRCLIB entry: VTT captions.
	if isYT {
		if data, err := fetchYouTubeVTT(ctx, item.SourceURI, cookiesFrom); err == nil && len(data.Lines) > 0 {
			return data, nil
		}
	}
	return LyricsData{}, fmt.Errorf("no lyrics or captions found")
}

func fetchLRCLIB(ctx context.Context, client *http.Client, item db.MediaItem) (LyricsData, error) {
	title, artist := CleanLyricsQuery(item.Title, item.Artist)
	if title == "" {
		return LyricsData{}, fmt.Errorf("empty title")
	}

	doReq := func(rawURL string, dst any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "ciel/0.2 (+https://github.com/momarinho/ciel)")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("lrclib status %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(dst)
	}

	// 1. Exact lookup when artist is known.
	if artist != "" {
		q := url.Values{}
		q.Set("track_name", title)
		q.Set("artist_name", artist)
		if item.DurationSec > 0 {
			q.Set("duration", strconv.Itoa(item.DurationSec))
		}
		var exact lrclibEntry
		if err := doReq("https://lrclib.net/api/get?"+q.Encode(), &exact); err == nil {
			if data, ok := buildLRCLIBData(exact); ok {
				return data, nil
			}
		}
	}

	// 2. Fuzzy search fallback.
	query := strings.TrimSpace(artist + " " + title)
	var results []lrclibEntry
	if err := doReq("https://lrclib.net/api/search?q="+url.QueryEscape(query), &results); err != nil {
		return LyricsData{}, err
	}
	for _, r := range results {
		if strings.TrimSpace(r.SyncedLyrics) != "" {
			if data, ok := buildLRCLIBData(r); ok {
				return data, nil
			}
		}
	}
	for _, r := range results {
		if data, ok := buildLRCLIBData(r); ok {
			return data, nil
		}
	}
	return LyricsData{}, fmt.Errorf("lrclib miss")
}

func buildLRCLIBData(entry lrclibEntry) (LyricsData, bool) {
	if s := strings.TrimSpace(entry.SyncedLyrics); s != "" {
		if lines := ParseLRC(s); len(lines) > 0 {
			return LyricsData{Source: "lrclib", Synced: true, Lines: lines, Raw: s}, true
		}
	}
	if p := strings.TrimSpace(entry.PlainLyrics); p != "" {
		if lines := PlainLines(p); len(lines) > 0 {
			return LyricsData{Source: "lrclib", Synced: false, Lines: lines, Raw: p}, true
		}
	}
	return LyricsData{}, false
}

func fetchYouTubeVTT(ctx context.Context, rawURL, cookiesFrom string) (LyricsData, error) {
	tmpDir, err := os.MkdirTemp("", "ciel-vtt-*")
	if err != nil {
		return LyricsData{}, err
	}
	defer os.RemoveAll(tmpDir)

	ytCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	args := []string{
		"--no-warnings",
		"--skip-download",
		"--write-subs",
		"--write-auto-subs",
		"--sub-format", "vtt",
		"--sub-langs", "en.*,pt.*,es.*,ja.*",
		"-o", filepath.Join(tmpDir, "sub.%(ext)s"),
	}
	if strings.TrimSpace(cookiesFrom) != "" {
		args = append(args, "--cookies-from-browser", strings.TrimSpace(cookiesFrom))
	}
	args = append(args, rawURL)

	cmd := exec.CommandContext(ytCtx, "yt-dlp", args...)
	if err := cmd.Run(); err != nil {
		return LyricsData{}, err
	}
	matches, err := filepath.Glob(filepath.Join(tmpDir, "*.vtt"))
	if err != nil || len(matches) == 0 {
		return LyricsData{}, fmt.Errorf("no vtt captions")
	}
	sort.Strings(matches)
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		return LyricsData{}, err
	}
	lines := ParseVTT(string(raw))
	if len(lines) == 0 {
		return LyricsData{}, fmt.Errorf("empty vtt captions")
	}
	return LyricsData{
		Source: "youtube-vtt",
		Synced: true,
		Lines:  lines,
		Raw:    FormatLRC(lines),
	}, nil
}
