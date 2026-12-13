from __future__ import annotations

import sqlite3
from collections.abc import Iterator
from contextlib import contextmanager
from datetime import UTC, datetime
from pathlib import Path

import sqlite_vec

BASE_SCHEMA = """
CREATE TABLE IF NOT EXISTS media_items (
    id                TEXT PRIMARY KEY,
    source_type       TEXT NOT NULL,
    source_uri        TEXT NOT NULL UNIQUE,
    media_kind        TEXT NOT NULL DEFAULT 'unknown',
    title             TEXT NOT NULL,
    artist            TEXT NOT NULL DEFAULT '',
    duration_sec      INTEGER NOT NULL DEFAULT 0,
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
"""


def utc_now_iso() -> str:
    return datetime.now(UTC).replace(microsecond=0).isoformat()


class SidecarDB:
    def __init__(self, path: Path, embed_dims: int = 768) -> None:
        self.path = path
        self.embed_dims = embed_dims
        self.path.parent.mkdir(parents=True, exist_ok=True)
        self.init_schema()

    @contextmanager
    def connect(self) -> Iterator[sqlite3.Connection]:
        conn = sqlite3.connect(str(self.path), timeout=5.0)
        conn.row_factory = sqlite3.Row
        conn.execute("PRAGMA journal_mode=WAL;")
        conn.execute("PRAGMA busy_timeout=5000;")
        conn.execute("PRAGMA foreign_keys=ON;")
        conn.enable_load_extension(True)
        sqlite_vec.load(conn)
        conn.enable_load_extension(False)
        try:
            yield conn
            conn.commit()
        except Exception:
            conn.rollback()
            raise
        finally:
            conn.close()

    def init_schema(self) -> None:
        with self.connect() as conn:
            conn.executescript(BASE_SCHEMA)
            conn.execute(
                f"""
                CREATE VIRTUAL TABLE IF NOT EXISTS chunks_vec USING vec0(
                    chunk_id INTEGER PRIMARY KEY,
                    embedding FLOAT[{self.embed_dims}]
                );
                """
            )

    def ping(self) -> bool:
        try:
            with self.connect() as conn:
                conn.execute("SELECT 1").fetchone()
            return True
        except sqlite3.Error:
            return False

    def pending_job_count(self) -> int:
        with self.connect() as conn:
            row = conn.execute(
                "SELECT COUNT(*) AS cnt FROM ingestion_jobs WHERE status IN ('pending', 'running')"
            ).fetchone()
            return int(row["cnt"]) if row else 0

    def enqueue_jobs(self, media_ids: list[str]) -> list[str]:
        """Enqueue pending jobs for existing media_ids, skipping already active jobs."""
        queued: list[str] = []
        now = utc_now_iso()
        with self.connect() as conn:
            for mid in media_ids:
                exists = conn.execute(
                    "SELECT 1 FROM media_items WHERE id = ?", (mid,)
                ).fetchone()
                if not exists:
                    continue
                active = conn.execute(
                    """
                    SELECT 1 FROM ingestion_jobs
                    WHERE media_id = ? AND status IN ('pending', 'running')
                    LIMIT 1
                    """,
                    (mid,),
                ).fetchone()
                if active:
                    continue
                conn.execute(
                    """
                    INSERT INTO ingestion_jobs (media_id, status, stage, updated_at)
                    VALUES (?, 'pending', '', ?)
                    """,
                    (mid, now),
                )
                queued.append(mid)
        return queued

    def get_chunks(self, media_id: str) -> list[dict]:
        with self.connect() as conn:
            rows = conn.execute(
                """
                SELECT id, media_id, chunk_index, start_sec, end_sec, content
                FROM chunks
                WHERE media_id = ?
                ORDER BY chunk_index ASC
                """,
                (media_id,),
            ).fetchall()
            return [dict(r) for r in rows]

    def recent_telemetry(self, limit: int = 10) -> list[dict]:
        with self.connect() as conn:
            rows = conn.execute(
                """
                SELECT id, created_at, query, route_tier, model_name,
                       retrieval_ms, llm_ms, tokens_in, tokens_out,
                       guardrail_ok, repaired, top_rrf_score
                FROM telemetry_logs
                ORDER BY id DESC
                LIMIT ?
                """,
                (max(1, min(limit, 100)),),
            ).fetchall()
            return [dict(r) for r in rows]

    def reset_stale_running_jobs(self) -> int:
        now = utc_now_iso()
        with self.connect() as conn:
            cur = conn.execute(
                """
                UPDATE ingestion_jobs
                SET status = 'pending', stage = '', updated_at = ?
                WHERE status = 'running'
                """,
                (now,),
            )
            return int(cur.rowcount or 0)

    def claim_next_job(self) -> dict | None:
        now = utc_now_iso()
        with self.connect() as conn:
            row = conn.execute(
                """
                SELECT j.id AS job_id, j.media_id, m.source_type, m.source_uri,
                       m.media_kind, m.title, m.artist, m.duration_sec
                FROM ingestion_jobs j
                JOIN media_items m ON m.id = j.media_id
                WHERE j.status = 'pending'
                ORDER BY j.id ASC
                LIMIT 1
                """
            ).fetchone()
            if not row:
                return None
            conn.execute(
                """
                UPDATE ingestion_jobs
                SET status = 'running', stage = 'starting', error_msg = NULL, updated_at = ?
                WHERE id = ?
                """,
                (now, row["job_id"]),
            )
            return dict(row)

    def update_job_stage(self, job_id: int, stage: str) -> None:
        now = utc_now_iso()
        with self.connect() as conn:
            conn.execute(
                """
                UPDATE ingestion_jobs
                SET stage = ?, updated_at = ?
                WHERE id = ?
                """,
                (stage, now, job_id),
            )

    def replace_chunks(self, media_id: str, chunks: list[dict]) -> list[dict]:
        inserted: list[dict] = []
        with self.connect() as conn:
            conn.execute(
                """
                DELETE FROM chunks_vec
                WHERE chunk_id IN (SELECT id FROM chunks WHERE media_id = ?)
                """,
                (media_id,),
            )
            conn.execute("DELETE FROM chunks WHERE media_id = ?", (media_id,))
            for ch in chunks:
                cur = conn.execute(
                    """
                    INSERT INTO chunks (media_id, chunk_index, start_sec, end_sec, content)
                    VALUES (?, ?, ?, ?, ?)
                    """,
                    (
                        media_id,
                        int(ch["chunk_index"]),
                        int(ch.get("start_sec", 0)),
                        int(ch.get("end_sec", 0)),
                        str(ch["content"]),
                    ),
                )
                inserted.append(
                    {
                        "id": int(cur.lastrowid),
                        "media_id": media_id,
                        "chunk_index": int(ch["chunk_index"]),
                        "start_sec": int(ch.get("start_sec", 0)),
                        "end_sec": int(ch.get("end_sec", 0)),
                        "content": str(ch["content"]),
                    }
                )
        return inserted

    def complete_job(self, job_id: int, media_id: str) -> None:
        now = utc_now_iso()
        with self.connect() as conn:
            conn.execute(
                """
                UPDATE ingestion_jobs
                SET status = 'done', stage = 'done', error_msg = NULL, updated_at = ?
                WHERE id = ?
                """,
                (now, job_id),
            )
            conn.execute(
                "UPDATE media_items SET indexed_at = ? WHERE id = ?",
                (now, media_id),
            )

    def fail_job(self, job_id: int, error_msg: str) -> None:
        now = utc_now_iso()
        with self.connect() as conn:
            conn.execute(
                """
                UPDATE ingestion_jobs
                SET status = 'failed', stage = 'failed', error_msg = ?, updated_at = ?
                WHERE id = ?
                """,
                (error_msg[:500], now, job_id),
            )

    def upsert_chunk_vectors(self, vectors: list[tuple[int, list[float]]]) -> int:
        if not vectors:
            return 0
        with self.connect() as conn:
            for chunk_id, vec in vectors:
                cid = int(chunk_id)
                conn.execute("DELETE FROM chunks_vec WHERE chunk_id = ?", (cid,))
                conn.execute(
                    "INSERT INTO chunks_vec (chunk_id, embedding) VALUES (?, ?)",
                    (cid, sqlite_vec.serialize_float32(vec)),
                )
        return len(vectors)

    def bm25_search(
        self, fts_query: str, media_kind: str = "", limit: int = 25
    ) -> list[dict]:
        if not fts_query.strip():
            return []
        params: list[object] = [fts_query]
        kind_clause = ""
        if media_kind in ("music", "spoken"):
            kind_clause = "AND m.media_kind = ?"
            params.append(media_kind)
        params.append(max(1, limit))

        with self.connect() as conn:
            rows = conn.execute(
                f"""
                SELECT c.id AS chunk_id, c.media_id, m.title, m.artist, m.media_kind,
                       c.start_sec, c.end_sec, c.content,
                       bm25(chunks_fts) AS bm25_score
                FROM chunks_fts
                JOIN chunks c ON c.id = chunks_fts.rowid
                JOIN media_items m ON m.id = c.media_id
                WHERE chunks_fts MATCH ?
                {kind_clause}
                ORDER BY bm25(chunks_fts) ASC
                LIMIT ?
                """,
                params,
            ).fetchall()
            return [dict(r) for r in rows]

    def vector_search(
        self, query_vec: list[float], media_kind: str = "", limit: int = 25
    ) -> list[dict]:
        if not query_vec:
            return []
        k = max(limit * 4, 25)
        with self.connect() as conn:
            knn_rows = conn.execute(
                """
                SELECT chunk_id, distance
                FROM chunks_vec
                WHERE embedding MATCH ? AND k = ?
                ORDER BY distance ASC
                """,
                (sqlite_vec.serialize_float32(query_vec), k),
            ).fetchall()
            if not knn_rows:
                return []

            dist_by_id = {int(r["chunk_id"]): float(r["distance"]) for r in knn_rows}
            placeholders = ",".join("?" for _ in dist_by_id)
            params: list[object] = list(dist_by_id.keys())
            kind_clause = ""
            if media_kind in ("music", "spoken"):
                kind_clause = "AND m.media_kind = ?"
                params.append(media_kind)

            rows = conn.execute(
                f"""
                SELECT c.id AS chunk_id, c.media_id, m.title, m.artist, m.media_kind,
                       c.start_sec, c.end_sec, c.content
                FROM chunks c
                JOIN media_items m ON m.id = c.media_id
                WHERE c.id IN ({placeholders})
                {kind_clause}
                """,
                params,
            ).fetchall()

            by_id = {int(r["chunk_id"]): dict(r) for r in rows}
            ordered: list[dict] = []
            for r in knn_rows:
                cid = int(r["chunk_id"])
                item = by_id.get(cid)
                if item is None:
                    continue
                item["distance"] = dist_by_id[cid]
                ordered.append(item)
                if len(ordered) >= limit:
                    break
            return ordered

    def get_media_map(self, media_ids: list[str]) -> dict[str, dict]:
        clean = [m for m in dict.fromkeys(media_ids) if m]
        if not clean:
            return {}
        placeholders = ",".join("?" for _ in clean)
        with self.connect() as conn:
            rows = conn.execute(
                f"""
                SELECT id, title, artist, media_kind, duration_sec
                FROM media_items
                WHERE id IN ({placeholders})
                """,
                clean,
            ).fetchall()
            return {str(r["id"]): dict(r) for r in rows}

    def list_media_catalog(self, limit: int = 25) -> list[dict]:
        with self.connect() as conn:
            rows = conn.execute(
                """
                SELECT id, title, artist, media_kind, duration_sec
                FROM media_items
                ORDER BY created_at DESC, title ASC
                LIMIT ?
                """,
                (max(1, min(limit, 100)),),
            ).fetchall()
            return [dict(r) for r in rows]

    def log_telemetry(
        self,
        *,
        query: str,
        route_tier: str,
        model_name: str,
        retrieval_ms: int,
        llm_ms: int,
        tokens_in: int,
        tokens_out: int,
        guardrail_ok: bool,
        repaired: bool,
        top_rrf_score: float,
    ) -> int:
        now = utc_now_iso()
        with self.connect() as conn:
            cur = conn.execute(
                """
                INSERT INTO telemetry_logs (
                    created_at, query, route_tier, model_name,
                    retrieval_ms, llm_ms, tokens_in, tokens_out,
                    guardrail_ok, repaired, top_rrf_score
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                (
                    now,
                    query,
                    route_tier,
                    model_name,
                    int(retrieval_ms),
                    int(llm_ms),
                    int(tokens_in),
                    int(tokens_out),
                    1 if guardrail_ok else 0,
                    1 if repaired else 0,
                    float(top_rrf_score),
                ),
            )
            return int(cur.lastrowid)
