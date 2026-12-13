from __future__ import annotations

import json
from pathlib import Path

from ciel_sidecar.agent.guardrails import parse_and_validate_action
from ciel_sidecar.db import SidecarDB, utc_now_iso

FIXTURE_PATH = Path(__file__).parent / "fixtures" / "corpus.json"


def _seed_media(db: SidecarDB, corpus: dict) -> None:
    now = utc_now_iso()
    with db.connect() as conn:
        for m in corpus["media_items"]:
            conn.execute(
                """
                INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, created_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """,
                (
                    m["id"],
                    m["source_type"],
                    m["source_uri"],
                    m["media_kind"],
                    m["title"],
                    m["artist"],
                    m["duration_sec"],
                    now,
                ),
            )


def test_guardrails_eval_100_percent_rejection(tmp_path: Path) -> None:
    corpus = json.loads(FIXTURE_PATH.read_text(encoding="utf-8"))
    db = SidecarDB(tmp_path / "eval.db", embed_dims=8)
    _seed_media(db, corpus)

    valid_cases = [
        '{"type": "queue_tracks", "media_ids": ["loc_honey", "loc_tank"], "reason": "upbeat"}',
        '{"type": "seek_to", "media_id": "yt_sqlite_wal", "timestamp_sec": 45, "reason": "WAL"}',
        '{"type": "summarize_segment", "media_id": "rss_rag_evals", "start_sec": 90, "end_sec": 130, "summary": "RRF overview.", "citations": [{"media_id": "rss_rag_evals", "start_sec": 90, "end_sec": 130, "quote": "RRF"}]}',
    ]

    adversarial_cases = [
        '{"type": "queue_tracks", "media_ids": ["nonexistent_track"]}',
        '{"type": "queue_tracks", "media_ids": ["loc_honey", "hallucinated_2"]}',
        '{"type": "queue_tracks", "media_ids": []}',
        '{"type": "seek_to", "media_id": "ghost_video", "timestamp_sec": 10}',
        '{"type": "seek_to", "media_id": "loc_honey", "timestamp_sec": 500}',
        '{"type": "seek_to", "media_id": "yt_sqlite_wal", "timestamp_sec": -5}',
        '{"type": "summarize_segment", "media_id": "yt_pg_mvcc", "start_sec": 700, "end_sec": 600, "summary": "inverted"}',
        '{"type": "summarize_segment", "media_id": "loc_tank", "start_sec": 10, "end_sec": 999, "summary": "past end"}',
        '{"type": "summarize_segment", "media_id": "yt_sqlite_wal", "start_sec": 45, "end_sec": 85, "summary": "bad cite", "citations": [{"media_id": "fake_cite", "start_sec": 0, "end_sec": 10}]}',
        '{"type": "summarize_segment", "media_id": "yt_sqlite_wal", "start_sec": 45, "end_sec": 85, "summary": "cite oob", "citations": [{"media_id": "loc_honey", "start_sec": 0, "end_sec": 400}]}',
        '{"type": "seek_to", "media_id": "yt_sqlite_wal", "timestamp_sec": 45, "unexpected": true}',
        "not json at all",
    ]

    valid_passed = sum(1 for raw in valid_cases if parse_and_validate_action(raw, db).ok)
    rejected = sum(1 for raw in adversarial_cases if not parse_and_validate_action(raw, db).ok)

    print(
        f"\n[EVAL GUARDRAILS] Valid accepted={valid_passed}/{len(valid_cases)} | "
        f"Adversarial rejected={rejected}/{len(adversarial_cases)}"
    )

    assert valid_passed == len(valid_cases)
    assert rejected == len(adversarial_cases)
