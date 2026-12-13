from __future__ import annotations

import asyncio
import json
from pathlib import Path

from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB, utc_now_iso
from ciel_sidecar.ingest.chunker import (
    TimedSegment,
    chunk_lyrics,
    chunk_transcript,
    parse_lrc,
)
from ciel_sidecar.ingest.lyrics import LyricsResult
from ciel_sidecar.ingest.transcripts import parse_vtt
from ciel_sidecar.ingest.worker import IngestionWorker
from ciel_sidecar.main import EventBroker


def test_parse_lrc_and_chunk_lyrics() -> None:
    lrc = """
[ar:L'Arc~en~Ciel]
[ti:HONEY]
[00:10.00][00:45.50]Zutto nagameteita
[00:14.20]Tooku osanai koro kara
[00:18.00]Ima mo iroasezu
[00:22.00]Sono keshiki wa
[00:26.00]Shiroi kumo no you ni
"""
    segs = parse_lrc(lrc)
    assert len(segs) == 6
    assert segs[0].start_sec == 10
    assert segs[0].end_sec == 14
    assert segs[-1].start_sec == 46
    assert segs[-1].end_sec == 50

    chunks = chunk_lyrics(segs, lines_per_chunk=4)
    assert len(chunks) == 2
    assert chunks[0].start_sec == 10
    assert chunks[0].end_sec == 26
    assert "Zutto nagameteita" in chunks[0].content

    plain_chunks = chunk_lyrics([], plain_text="Verse one\nLine two\n\nVerse two", duration_sec=120)
    assert len(plain_chunks) == 2
    assert plain_chunks[0].start_sec == 0
    assert plain_chunks[0].end_sec == 120


def test_parse_vtt_dedup_and_chunk_transcript() -> None:
    vtt = """WEBVTT

00:00:01.000 --> 00:00:04.000
Hello <c>world</c> &amp; welcome

00:00:04.000 --> 00:00:08.000
Hello world & welcome
Let's talk about SQLite WAL
"""
    segs = parse_vtt(vtt)
    assert len(segs) == 2
    assert segs[0].text == "Hello world & welcome"
    assert segs[1].text == "Let's talk about SQLite WAL"

    long_segs = [
        TimedSegment(start_sec=0, end_sec=15, text="First segment."),
        TimedSegment(start_sec=15, end_sec=32, text="Second segment."),
        TimedSegment(start_sec=32, end_sec=44, text="Third segment."),
        TimedSegment(start_sec=44, end_sec=60, text="Fourth segment."),
        TimedSegment(start_sec=60, end_sec=130, text="Oversized fifth segment."),
    ]
    chunks = chunk_transcript(long_segs, target_sec=35, max_sec=45, overlap_sec=5)
    assert len(chunks) >= 2
    assert chunks[0].start_sec == 0
    assert chunks[0].end_sec <= 45
    assert chunks[-1].content == "Oversized fifth segment."


def _seed_media(db: SidecarDB, media_id: str, kind: str, title: str, artist: str = "") -> None:
    with db.connect() as conn:
        conn.execute(
            """
            INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, created_at)
            VALUES (?, 'local', ?, ?, ?, ?, 180, ?)
            """,
            (media_id, f"/media/{media_id}.mp3", kind, title, artist, utc_now_iso()),
        )


def test_worker_music_and_spoken_end_to_end(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db")
    broker = EventBroker()
    q = broker.subscribe()
    cfg = CielConfig()

    _seed_media(db, "loc_song", "music", "HONEY", "L'Arc~en~Ciel")
    _seed_media(db, "loc_talk", "spoken", "SQLite Internals")
    db.enqueue_jobs(["loc_song", "loc_talk"])

    async def fake_lyrics(title: str, artist: str, dur: int) -> LyricsResult | None:
        return LyricsResult(
            synced_lrc="[00:05.00]Kawaita kaze wo karamase\n[00:10.00]Anata wo tsureteku",
            plain_lyrics=None,
        )

    async def fake_spoken(
        source_type: str,
        source_uri: str,
        whisper_model: str,
        cookies_from: str,
        on_stage,
    ) -> list[TimedSegment]:
        if on_stage:
            await on_stage("transcribing")
        return [
            TimedSegment(start_sec=0, end_sec=20, text="Write-ahead logging improves concurrency."),
            TimedSegment(start_sec=20, end_sec=40, text="Readers never block writers in WAL mode."),
        ]

    async def failing_embed(_rows: list[dict]) -> None:
        raise RuntimeError("ollama offline")

    worker = IngestionWorker(
        db=db,
        broker=broker,
        cfg=cfg,
        lyrics_fetcher=fake_lyrics,
        spoken_extractor=fake_spoken,
        embed_hook=failing_embed,
    )

    async def run_all() -> None:
        assert await worker.process_one() is True
        assert await worker.process_one() is True
        assert await worker.process_one() is False

    asyncio.run(run_all())

    song_chunks = db.get_chunks("loc_song")
    assert len(song_chunks) == 1
    assert "Kawaita kaze" in song_chunks[0]["content"]

    talk_chunks = db.get_chunks("loc_talk")
    assert len(talk_chunks) == 1
    assert talk_chunks[0]["start_sec"] == 0
    assert talk_chunks[0]["end_sec"] == 40

    with db.connect() as conn:
        fts_hits = conn.execute(
            "SELECT rowid FROM chunks_fts WHERE chunks_fts MATCH 'concurrency'"
        ).fetchall()
        assert len(fts_hits) == 1

        statuses = conn.execute(
            "SELECT media_id, status FROM ingestion_jobs ORDER BY id ASC"
        ).fetchall()
        assert [(r["media_id"], r["status"]) for r in statuses] == [
            ("loc_song", "done"),
            ("loc_talk", "done"),
        ]

        indexed = conn.execute(
            "SELECT COUNT(*) AS cnt FROM media_items WHERE indexed_at IS NOT NULL"
        ).fetchone()
        assert indexed["cnt"] == 2

    # Re-ingesting replaces chunks cleanly without duplicates.
    db.enqueue_jobs(["loc_song"])
    asyncio.run(worker.process_one())
    assert len(db.get_chunks("loc_song")) == 1

    # Verify SSE events were published.
    events: list[dict] = []
    while not q.empty():
        frame = q.get_nowait()
        for line in frame.splitlines():
            if line.startswith("data:"):
                events.append(json.loads(line.removeprefix("data:").strip()))
    assert any(e["media_id"] == "loc_song" and e["status"] == "done" for e in events)
    assert any(e["media_id"] == "loc_talk" and e["stage"] == "transcribing" for e in events)


def test_worker_failure_marks_job_failed(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db")
    broker = EventBroker()
    q = broker.subscribe()
    cfg = CielConfig()

    _seed_media(db, "loc_bad", "spoken", "Broken Audio")
    db.enqueue_jobs(["loc_bad"])

    async def empty_spoken(*_args) -> list[TimedSegment]:
        return []

    worker = IngestionWorker(db=db, broker=broker, cfg=cfg, spoken_extractor=empty_spoken)
    asyncio.run(worker.process_one())

    with db.connect() as conn:
        row = conn.execute(
            "SELECT status, error_msg FROM ingestion_jobs WHERE media_id = 'loc_bad'"
        ).fetchone()
        assert row["status"] == "failed"
        assert "no transcript" in row["error_msg"]

    events = []
    while not q.empty():
        frame = q.get_nowait()
        for line in frame.splitlines():
            if line.startswith("data:"):
                events.append(json.loads(line.removeprefix("data:").strip()))
    assert any(e["status"] == "failed" and "no transcript" in e.get("error", "") for e in events)
