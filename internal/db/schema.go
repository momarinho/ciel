package db

const schemaSQL = `
CREATE TABLE IF NOT EXISTS media_items (
    id                TEXT PRIMARY KEY,
    source_type       TEXT NOT NULL,
    source_uri        TEXT NOT NULL UNIQUE,
    media_kind        TEXT NOT NULL DEFAULT 'unknown',
    title             TEXT NOT NULL,
    artist            TEXT NOT NULL DEFAULT '',
    duration_sec      INTEGER NOT NULL DEFAULT 0,
    replaygain_track_db REAL,
    replaygain_album_db REAL,
    last_position_sec INTEGER NOT NULL DEFAULT 0,
    tags_json         TEXT NOT NULL DEFAULT '[]',
    indexed_at        TEXT,
    created_at        TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS chunks (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    media_id    TEXT NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    chunk_index INTEGER NOT NULL,
    start_sec   INTEGER NOT NULL DEFAULT 0,
    end_sec     INTEGER NOT NULL DEFAULT 0,
    content     TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chunks_media_id ON chunks(media_id);

CREATE VIRTUAL TABLE IF NOT EXISTS chunks_fts USING fts5(
    content,
    content='chunks',
    content_rowid='id',
    tokenize='unicode61'
);

CREATE TRIGGER IF NOT EXISTS chunks_ai AFTER INSERT ON chunks BEGIN
    INSERT INTO chunks_fts(rowid, content) VALUES (new.id, new.content);
END;

CREATE TRIGGER IF NOT EXISTS chunks_ad AFTER DELETE ON chunks BEGIN
    INSERT INTO chunks_fts(chunks_fts, rowid, content) VALUES ('delete', old.id, old.content);
END;

CREATE TRIGGER IF NOT EXISTS chunks_au AFTER UPDATE ON chunks BEGIN
    INSERT INTO chunks_fts(chunks_fts, rowid, content) VALUES ('delete', old.id, old.content);
    INSERT INTO chunks_fts(rowid, content) VALUES (new.id, new.content);
END;

CREATE TABLE IF NOT EXISTS ingestion_jobs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    media_id   TEXT NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    status     TEXT NOT NULL DEFAULT 'pending',
    stage      TEXT NOT NULL DEFAULT '',
    error_msg  TEXT,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ingestion_jobs_status ON ingestion_jobs(status);

CREATE TABLE IF NOT EXISTS telemetry_logs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at    TEXT NOT NULL,
    query         TEXT NOT NULL,
    route_tier    TEXT NOT NULL,
    model_name    TEXT NOT NULL,
    retrieval_ms  INTEGER NOT NULL,
    llm_ms        INTEGER NOT NULL,
    tokens_in     INTEGER NOT NULL DEFAULT 0,
    tokens_out    INTEGER NOT NULL DEFAULT 0,
    guardrail_ok  INTEGER NOT NULL,
    repaired      INTEGER NOT NULL DEFAULT 0,
    top_rrf_score REAL NOT NULL DEFAULT 0.0
);

CREATE TABLE IF NOT EXISTS playlists (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS playlist_items (
    playlist_id TEXT NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
    media_id    TEXT NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    PRIMARY KEY (playlist_id, media_id)
);

CREATE TABLE IF NOT EXISTS lyrics_cache (
    media_id   TEXT PRIMARY KEY REFERENCES media_items(id) ON DELETE CASCADE,
    source     TEXT NOT NULL DEFAULT '',
    synced     INTEGER NOT NULL DEFAULT 0,
    body       TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);
`
