package db

import (
	"context"
	"database/sql"
	"time"
)

type CachedLyrics struct {
	MediaID   string
	Source    string
	Synced    bool
	Body      string
	UpdatedAt string
}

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
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO lyrics_cache (media_id, source, synced, body, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(media_id) DO UPDATE SET
			source = excluded.source,
			synced = excluded.synced,
			body = excluded.body,
			updated_at = excluded.updated_at
	`, mediaID, source, syncedInt, body, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) DeleteLyrics(ctx context.Context, mediaID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM lyrics_cache WHERE media_id = ?`, mediaID)
	return err
}
