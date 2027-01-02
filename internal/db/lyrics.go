package db

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type CachedLyrics struct {
	MediaID   string
	Source    string
	Synced    bool
	Body      string
	UpdatedAt string
}

var dbLRCTagRe = regexp.MustCompile(`^\[(\d{1,3}):(\d{2})(?:\.(\d{1,3}))?\]\s*(.*)$`)

func (s *Store) GetLyrics(ctx context.Context, mediaID string) (CachedLyrics, bool, error) {
	var out CachedLyrics
	var syncedInt int
	err := s.db.QueryRowContext(ctx, `
		SELECT media_id, source, synced, body, updated_at
		FROM lyrics_cache
		WHERE media_id = ?
	`, mediaID).Scan(&out.MediaID, &out.Source, &syncedInt, &out.Body, &out.UpdatedAt)
	if err == sql.ErrNoRows {
		return CachedLyrics{}, false, nil
	}
	if err != nil {
		return CachedLyrics{}, false, err
	}
	out.Synced = syncedInt != 0
	return out, true, nil
}

func (s *Store) SaveLyrics(ctx context.Context, mediaID, source string, synced bool, body string) error {
	syncedInt := 0
	if synced {
		syncedInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO lyrics_cache (media_id, source, synced, body, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(media_id) DO UPDATE SET
			source = excluded.source,
			synced = excluded.synced,
			body = excluded.body,
			updated_at = excluded.updated_at
	`, mediaID, source, syncedInt, body, now); err != nil {
		return err
	}

	if err := syncLyricsChunksTx(ctx, tx, mediaID, body, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteLyrics(ctx context.Context, mediaID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM lyrics_cache WHERE media_id = ?`, mediaID)
	return err
}

// BackfillLyricsChunks indexes any cached lyrics whose media item has no chunks yet.
// Safe to run repeatedly on startup; SQLite FTS5 triggers populate chunks_fts automatically.
func (s *Store) BackfillLyricsChunks(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.media_id, l.body
		FROM lyrics_cache l
		LEFT JOIN (SELECT DISTINCT media_id FROM chunks) c ON c.media_id = l.media_id
		WHERE c.media_id IS NULL AND TRIM(l.body) != ''
	`)
	if err != nil {
		return 0, err
	}
	type pending struct {
		mediaID string
		body    string
	}
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.mediaID, &p.body); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, p)
	}
	rows.Close()
	if len(todo) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	indexed := 0
	for _, p := range todo {
		if err := syncLyricsChunksTx(ctx, tx, p.mediaID, p.body, now); err != nil {
			return 0, err
		}
		indexed++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return indexed, nil
}

type lyricChunkRow struct {
	startSec int
	endSec   int
	content  string
}

func buildLyricsChunks(body string) []lyricChunkRow {
	var timed []struct {
		sec  int
		text string
	}
	var plain []string
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := dbLRCTagRe.FindStringSubmatch(line); m != nil {
			text := strings.TrimSpace(m[4])
			if text == "" {
				continue
			}
			mins, _ := strconv.Atoi(m[1])
			secs, _ := strconv.Atoi(m[2])
			timed = append(timed, struct {
				sec  int
				text string
			}{sec: mins*60 + secs, text: text})
		} else {
			plain = append(plain, line)
		}
	}

	var out []lyricChunkRow
	if len(timed) > 0 {
		const windowSec = 20
		curStart := timed[0].sec
		curEnd := timed[0].sec
		var parts []string
		flush := func() {
			if len(parts) == 0 {
				return
			}
			end := curEnd
			if end <= curStart {
				end = curStart + 4
			}
			out = append(out, lyricChunkRow{
				startSec: curStart,
				endSec:   end,
				content:  strings.Join(parts, " "),
			})
			parts = nil
		}
		for _, tl := range timed {
			if len(parts) > 0 && (tl.sec-curStart >= windowSec || len(parts) >= 5) {
				curEnd = tl.sec
				flush()
				curStart = tl.sec
			}
			parts = append(parts, tl.text)
			curEnd = tl.sec
		}
		flush()
		return out
	}

	for i := 0; i < len(plain); i += 4 {
		end := min(len(plain), i+4)
		out = append(out, lyricChunkRow{
			startSec: 0,
			endSec:   0,
			content:  strings.Join(plain[i:end], " "),
		})
	}
	return out
}

func syncLyricsChunksTx(ctx context.Context, tx *sql.Tx, mediaID, body, now string) error {
	chunks := buildLyricsChunks(body)
	if len(chunks) == 0 {
		return nil
	}
	// Preserve spoken/whisper transcript chunks if already indexed for this item.
	var mediaKind string
	var existing int
	_ = tx.QueryRowContext(ctx, `SELECT media_kind FROM media_items WHERE id = ?`, mediaID).Scan(&mediaKind)
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM chunks WHERE media_id = ?`, mediaID).Scan(&existing)
	if existing > 0 && mediaKind == "spoken" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chunks WHERE media_id = ?`, mediaID); err != nil {
		return err
	}
	for i, ch := range chunks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chunks (media_id, chunk_index, start_sec, end_sec, content)
			VALUES (?, ?, ?, ?, ?)
		`, mediaID, i, ch.startSec, ch.endSec, ch.content); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE media_items SET indexed_at = ? WHERE id = ?`, now, mediaID)
	return err
}
