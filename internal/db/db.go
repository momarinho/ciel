package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type MediaItem struct {
	ID              string
	SourceType      string // local | youtube | rss
	SourceURI       string
	MediaKind       string // music | spoken | unknown
	Title           string
	Artist          string
	DurationSec     int
	LastPositionSec int
	TagsJSON        string
	IndexedAt       sql.NullString
	CreatedAt       string
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Single writer pool prevents SQLITE_BUSY under concurrent goroutines.
	conn.SetMaxOpenConns(1)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	s := &Store{db: conn}
	if err := s.migrate(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(schemaSQL)
	return err
}

func (s *Store) UpsertMediaItem(ctx context.Context, item MediaItem) error {
	if item.TagsJSON == "" {
		item.TagsJSON = "[]"
	}
	if item.MediaKind == "" {
		item.MediaKind = "unknown"
	}
	if item.CreatedAt == "" {
		item.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	const q = `
	INSERT INTO media_items (
		id, source_type, source_uri, media_kind, title, artist,
		duration_sec, last_position_sec, tags_json, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(source_uri) DO UPDATE SET
		title = excluded.title,
		artist = excluded.artist,
		duration_sec = CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE media_items.duration_sec END,
		media_kind = CASE WHEN excluded.media_kind != 'unknown' THEN excluded.media_kind ELSE media_items.media_kind END;
	`
	_, err := s.db.ExecContext(ctx, q,
		item.ID, item.SourceType, item.SourceURI, item.MediaKind,
		item.Title, item.Artist, item.DurationSec, item.LastPositionSec,
		item.TagsJSON, item.CreatedAt,
	)
	return err
}

func (s *Store) ListMediaItems(ctx context.Context) ([]MediaItem, error) {
	const q = `
	SELECT id, source_type, source_uri, media_kind, title, artist,
	       duration_sec, last_position_sec, tags_json, indexed_at, created_at
	FROM media_items
	ORDER BY created_at DESC, title ASC;
	`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []MediaItem
	for rows.Next() {
		var m MediaItem
		if err := rows.Scan(
			&m.ID, &m.SourceType, &m.SourceURI, &m.MediaKind,
			&m.Title, &m.Artist, &m.DurationSec, &m.LastPositionSec,
			&m.TagsJSON, &m.IndexedAt, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (s *Store) UpdateLastPosition(ctx context.Context, mediaID string, posSec int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE media_items SET last_position_sec = ? WHERE id = ?`,
		posSec, mediaID,
	)
	return err
}

func (s *Store) DeleteMediaItem(ctx context.Context, mediaID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM media_items WHERE id = ?`, mediaID)
	return err
}

func (s *Store) EnqueueIngestion(ctx context.Context, mediaID string) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO ingestion_jobs (media_id, status, stage, updated_at) VALUES (?, 'pending', '', ?)`,
		mediaID, now,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
