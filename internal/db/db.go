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
	ID                string
	SourceType        string // local | youtube | rss | radio
	SourceURI         string
	MediaKind         string // music | spoken | unknown
	Title             string
	Artist            string
	Album             string
	DurationSec       int
	ReplayGainTrackDB sql.NullFloat64
	ReplayGainAlbumDB sql.NullFloat64
	LastPositionSec   int
	IsFavorite        bool
	PlayCount         int
	LastPlayedAt      sql.NullString
	TagsJSON          string
	IndexedAt         sql.NullString
	CreatedAt         string
}

type Playlist struct {
	ID        string
	Name      string
	CreatedAt string
	ItemCount int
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
	if _, err := s.db.Exec(schemaSQL); err != nil {
		return err
	}
	// Additive column migrations for existing library.db files.
	existing := make(map[string]bool)
	rows, err := s.db.Query(`PRAGMA table_info(media_items);`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	rows.Close()

	alters := []struct {
		col string
		sql string
	}{
		{"album", `ALTER TABLE media_items ADD COLUMN album TEXT NOT NULL DEFAULT ''`},
		{"replaygain_track_db", `ALTER TABLE media_items ADD COLUMN replaygain_track_db REAL`},
		{"replaygain_album_db", `ALTER TABLE media_items ADD COLUMN replaygain_album_db REAL`},
		{"is_favorite", `ALTER TABLE media_items ADD COLUMN is_favorite INTEGER NOT NULL DEFAULT 0`},
		{"play_count", `ALTER TABLE media_items ADD COLUMN play_count INTEGER NOT NULL DEFAULT 0`},
		{"last_played_at", `ALTER TABLE media_items ADD COLUMN last_played_at TEXT`},
	}
	for _, a := range alters {
		if !existing[a.col] {
			if _, err := s.db.Exec(a.sql); err != nil {
				return err
			}
		}
	}
	_, _ = s.BackfillLyricsChunks(context.Background())
	return nil
}

func (s *Store) UpsertMediaItem(ctx context.Context, item MediaItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := upsertMediaItemExec(ctx, tx, item); err != nil {
		return err
	}
	return tx.Commit()
}

type sqlExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func prepareMediaItem(item MediaItem) MediaItem {
	if item.TagsJSON == "" {
		item.TagsJSON = "[]"
	}
	if item.MediaKind == "" {
		item.MediaKind = "unknown"
	}
	if item.CreatedAt == "" {
		item.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return item
}

// upsertMediaItemExec inserts or updates an item and returns the stored ID.
// It resolves both the stable primary key and the unique source_uri, so remote
// providers can migrate to canonical URIs without duplicating catalog rows.
func upsertMediaItemExec(ctx context.Context, q sqlExecutor, item MediaItem) (string, error) {
	item = prepareMediaItem(item)

	const updateQ = `
	UPDATE media_items SET
		source_type = ?,
		source_uri = ?,
		media_kind = CASE WHEN ? != 'unknown' THEN ? ELSE media_kind END,
		title = ?,
		artist = ?,
		album = CASE WHEN ? != '' THEN ? ELSE album END,
		duration_sec = CASE WHEN ? > 0 THEN ? ELSE duration_sec END,
		replaygain_track_db = ?,
		replaygain_album_db = ?
	WHERE id = ?;
	`
	updateArgs := func(id string) []any {
		return []any{
			item.SourceType, item.SourceURI, item.MediaKind, item.MediaKind,
			item.Title, item.Artist, item.Album, item.Album,
			item.DurationSec, item.DurationSec,
			nullableFloat(item.ReplayGainTrackDB), nullableFloat(item.ReplayGainAlbumDB),
			id,
		}
	}
	res, err := q.ExecContext(ctx, updateQ, updateArgs(item.ID)...)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return item.ID, nil
	}

	var existingID string
	err = q.QueryRowContext(ctx, `SELECT id FROM media_items WHERE source_uri = ?`, item.SourceURI).Scan(&existingID)
	if err == nil {
		if _, err := q.ExecContext(ctx, updateQ, updateArgs(existingID)...); err != nil {
			return "", err
		}
		return existingID, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}

	const insertQ = `
	INSERT INTO media_items (
		id, source_type, source_uri, media_kind, title, artist, album,
		duration_sec, replaygain_track_db, replaygain_album_db,
		last_position_sec, tags_json, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = q.ExecContext(ctx, insertQ,
		item.ID, item.SourceType, item.SourceURI, item.MediaKind,
		item.Title, item.Artist, item.Album, item.DurationSec,
		nullableFloat(item.ReplayGainTrackDB), nullableFloat(item.ReplayGainAlbumDB),
		item.LastPositionSec, item.TagsJSON, item.CreatedAt,
	)
	if err != nil {
		return "", err
	}
	return item.ID, nil
}

func nullableFloat(v sql.NullFloat64) any {
	if v.Valid {
		return v.Float64
	}
	return nil
}

func (s *Store) ListMediaItems(ctx context.Context) ([]MediaItem, error) {
	const q = `
	SELECT id, source_type, source_uri, media_kind, title, artist, album,
	       duration_sec, replaygain_track_db, replaygain_album_db,
	       last_position_sec, is_favorite, play_count, last_played_at,
	       tags_json, indexed_at, created_at
	FROM media_items
	ORDER BY created_at DESC, title ASC;
	`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanMediaItems(rows)
}

func scanMediaItems(rows *sql.Rows) ([]MediaItem, error) {
	var items []MediaItem
	for rows.Next() {
		var m MediaItem
		var fav int
		if err := rows.Scan(
			&m.ID, &m.SourceType, &m.SourceURI, &m.MediaKind,
			&m.Title, &m.Artist, &m.Album, &m.DurationSec,
			&m.ReplayGainTrackDB, &m.ReplayGainAlbumDB, &m.LastPositionSec,
			&fav, &m.PlayCount, &m.LastPlayedAt,
			&m.TagsJSON, &m.IndexedAt, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		m.IsFavorite = fav != 0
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

func (s *Store) ToggleFavorite(ctx context.Context, mediaID string) (bool, error) {
	var cur int
	if err := s.db.QueryRowContext(ctx, `SELECT is_favorite FROM media_items WHERE id = ?`, mediaID).Scan(&cur); err != nil {
		return false, err
	}
	next := 1
	if cur != 0 {
		next = 0
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE media_items SET is_favorite = ? WHERE id = ?`, next, mediaID); err != nil {
		return false, err
	}
	return next == 1, nil
}

func (s *Store) RecordPlay(ctx context.Context, mediaID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`UPDATE media_items SET play_count = play_count + 1, last_played_at = ? WHERE id = ?`,
		now, mediaID,
	)
	return err
}

func (s *Store) CreatePlaylist(ctx context.Context, id, name string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO playlists (id, name, created_at) VALUES (?, ?, ?)`,
		id, name, now,
	)
	return err
}

func (s *Store) DeletePlaylist(ctx context.Context, playlistID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM playlists WHERE id = ?`, playlistID)
	return err
}

func (s *Store) ListPlaylists(ctx context.Context) ([]Playlist, error) {
	const q = `
	SELECT p.id, p.name, p.created_at, COUNT(pi.media_id)
	FROM playlists p
	LEFT JOIN playlist_items pi ON pi.playlist_id = p.id
	GROUP BY p.id
	ORDER BY p.name ASC;
	`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Playlist
	for rows.Next() {
		var pl Playlist
		if err := rows.Scan(&pl.ID, &pl.Name, &pl.CreatedAt, &pl.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, pl)
	}
	return out, rows.Err()
}

// ListYouTubePlaylists returns saved playlists that contain at least one YouTube track,
// along with the total item count in each playlist.
func (s *Store) ListYouTubePlaylists(ctx context.Context) ([]Playlist, error) {
	const q = `
	SELECT p.id, p.name, p.created_at, COUNT(pi.media_id)
	FROM playlists p
	JOIN playlist_items pi ON pi.playlist_id = p.id
	JOIN media_items m ON m.id = pi.media_id
	WHERE m.source_type = 'youtube'
	GROUP BY p.id
	ORDER BY p.name ASC;
	`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Playlist
	for rows.Next() {
		var pl Playlist
		if err := rows.Scan(&pl.ID, &pl.Name, &pl.CreatedAt, &pl.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, pl)
	}
	return out, rows.Err()
}

// ListPlaylistMediaIDsBySource returns the set of media IDs of the given source_type
// that belong to at least one saved playlist.
func (s *Store) ListPlaylistMediaIDsBySource(ctx context.Context, sourceType string) (map[string]bool, error) {
	const q = `
	SELECT DISTINCT pi.media_id
	FROM playlist_items pi
	JOIN media_items m ON m.id = pi.media_id
	WHERE m.source_type = ?;
	`
	rows, err := s.db.QueryContext(ctx, q, sourceType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) AddToPlaylist(ctx context.Context, playlistID, mediaID string) error {
	var maxPos int
	_ = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), -1) FROM playlist_items WHERE playlist_id = ?`,
		playlistID,
	).Scan(&maxPos)
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO playlist_items (playlist_id, media_id, position) VALUES (?, ?, ?)`,
		playlistID, mediaID, maxPos+1,
	)
	return err
}

// ReplacePlaylist idempotently creates/updates a playlist and replaces its
// ordered contents. Media rows are upserted in the same transaction.
func (s *Store) ReplacePlaylist(ctx context.Context, id, name string, items []MediaItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO playlists (id, name, created_at) VALUES (?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET name = excluded.name`,
		id, name, now,
	); err != nil {
		return err
	}

	ids := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		mediaID, err := upsertMediaItemExec(ctx, tx, item)
		if err != nil {
			return err
		}
		if seen[mediaID] {
			continue
		}
		seen[mediaID] = true
		ids = append(ids, mediaID)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_items WHERE playlist_id = ?`, id); err != nil {
		return err
	}
	for pos, mediaID := range ids {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO playlist_items (playlist_id, media_id, position) VALUES (?, ?, ?)`,
			id, mediaID, pos,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RenamePlaylist changes only the playlist display name.
func (s *Store) RenamePlaylist(ctx context.Context, playlistID, name string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE playlists SET name = ? WHERE id = ?`, name, playlistID)
	return err
}

// ReorderPlaylist persists a new media order for an existing playlist.
func (s *Store) ReorderPlaylist(ctx context.Context, playlistID string, mediaIDs []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM playlist_items WHERE playlist_id = ?`, playlistID); err != nil {
		return err
	}
	seen := make(map[string]bool, len(mediaIDs))
	pos := 0
	for _, mediaID := range mediaIDs {
		if seen[mediaID] {
			continue
		}
		seen[mediaID] = true
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO playlist_items (playlist_id, media_id, position) VALUES (?, ?, ?)`,
			playlistID, mediaID, pos,
		); err != nil {
			return err
		}
		pos++
	}
	return tx.Commit()
}

func (s *Store) RemoveFromPlaylist(ctx context.Context, playlistID, mediaID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM playlist_items WHERE playlist_id = ? AND media_id = ?`,
		playlistID, mediaID,
	)
	return err
}

func (s *Store) ListPlaylistItems(ctx context.Context, playlistID string) ([]MediaItem, error) {
	const q = `
	SELECT m.id, m.source_type, m.source_uri, m.media_kind, m.title, m.artist, m.album,
	       m.duration_sec, m.replaygain_track_db, m.replaygain_album_db,
	       m.last_position_sec, m.is_favorite, m.play_count, m.last_played_at,
	       m.tags_json, m.indexed_at, m.created_at
	FROM playlist_items pi
	JOIN media_items m ON m.id = pi.media_id
	WHERE pi.playlist_id = ?
	ORDER BY pi.position ASC;
	`
	rows, err := s.db.QueryContext(ctx, q, playlistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanMediaItems(rows)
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
