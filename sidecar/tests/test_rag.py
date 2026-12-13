from __future__ import annotations

import asyncio
from pathlib import Path

from fastapi.testclient import TestClient

from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB, utc_now_iso
from ciel_sidecar.ingest.lyrics import LyricsResult
from ciel_sidecar.ingest.worker import IngestionWorker
from ciel_sidecar.main import EventBroker, create_app
from ciel_sidecar.rag.embeddings import normalize_vector
from ciel_sidecar.rag.search import HybridSearcher, reciprocal_rank_fusion


class FakeEmbedder:
    def __init__(self, mapping: dict[str, list[float]] | None = None) -> None:
        self.mapping = mapping or {}

    async def embed_query(self, query: str) -> list[float] | None:
        for key, vec in self.mapping.items():
            if key in query.lower():
                return normalize_vector(vec)
        return normalize_vector([0.0, 0.0, 0.0, 1.0])

    async def embed_texts(self, texts: list[str]) -> list[list[float]] | None:
        return [await self.embed_query(t) or [0.0, 0.0, 0.0, 1.0] for t in texts]


class OfflineEmbedder:
    async def embed_query(self, _query: str) -> list[float] | None:
        return None


def _seed_item(db: SidecarDB, media_id: str, kind: str, title: str, artist: str) -> None:
    with db.connect() as conn:
        conn.execute(
            """
            INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, created_at)
            VALUES (?, 'local', ?, ?, ?, ?, 180, ?)
            """,
            (media_id, f"/media/{media_id}.mp3", kind, title, artist, utc_now_iso()),
        )


def test_rrf_fusion_boosts_overlapping_hits() -> None:
    bm25_rows = [
        {"chunk_id": 1, "media_id": "m1", "title": "A", "artist": "", "start_sec": 0, "end_sec": 10, "content": "alpha"},
        {"chunk_id": 2, "media_id": "m2", "title": "B", "artist": "", "start_sec": 0, "end_sec": 10, "content": "beta"},
    ]
    vec_rows = [
        {"chunk_id": 2, "media_id": "m2", "title": "B", "artist": "", "start_sec": 0, "end_sec": 10, "content": "beta"},
        {"chunk_id": 3, "media_id": "m3", "title": "C", "artist": "", "start_sec": 0, "end_sec": 10, "content": "gamma"},
    ]
    hits = reciprocal_rank_fusion(bm25_rows, vec_rows, k=60, top_k=3)
    assert [h.chunk_id for h in hits] == [2, 1, 3]
    assert hits[0].bm25_rank == 2
    assert hits[0].vec_rank == 1
    assert hits[0].rrf_score > hits[1].rrf_score


def test_hybrid_search_with_sqlite_vec_and_fts5(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_item(db, "loc_music", "music", "HONEY", "L'Arc~en~Ciel")
    _seed_item(db, "loc_talk", "spoken", "SQLite Concurrency", "Systems")

    c_music = db.replace_chunks(
        "loc_music",
        [{"chunk_index": 0, "start_sec": 12, "end_sec": 24, "content": "Kawaita kaze wo karamase"}],
    )[0]["id"]
    c_talk = db.replace_chunks(
        "loc_talk",
        [{"chunk_index": 0, "start_sec": 35, "end_sec": 70, "content": "SQLite WAL mode lets readers run concurrently."}],
    )[0]["id"]

    db.upsert_chunk_vectors([
        (c_music, normalize_vector([1.0, 0.0, 0.0, 0.0])),
        (c_talk, normalize_vector([0.0, 1.0, 0.0, 0.0])),
    ])

    embedder = FakeEmbedder({"concurrency": [0.0, 1.0, 0.0, 0.0], "kaze": [1.0, 0.0, 0.0, 0.0]})
    searcher = HybridSearcher(db, embedder=embedder)

    # Hybrid query hits spoken chunk in both BM25 and Vector.
    _ms, hits = asyncio.run(searcher.search("SQLite concurrency! (WAL?)", top_k=5))
    assert len(hits) >= 1
    assert hits[0].media_id == "loc_talk"
    assert hits[0].start_sec == 35
    assert hits[0].bm25_rank > 0
    assert hits[0].vec_rank > 0

    # media_kind filter restricts results to music.
    _ms, music_hits = asyncio.run(searcher.search("kaze", media_kind="music", top_k=5))
    assert len(music_hits) == 1
    assert music_hits[0].media_id == "loc_music"


def test_offline_embedder_degrades_gracefully_to_bm25(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_item(db, "loc_talk", "spoken", "SQLite Talk", "Host")
    db.replace_chunks(
        "loc_talk",
        [{"chunk_index": 0, "start_sec": 10, "end_sec": 40, "content": "Write-ahead logging keeps readers fast."}],
    )

    searcher = HybridSearcher(db, embedder=OfflineEmbedder())
    _ms, hits = asyncio.run(searcher.search("logging readers", top_k=5))
    assert len(hits) == 1
    assert hits[0].bm25_rank == 1
    assert hits[0].vec_rank == 0


def test_post_search_endpoint_contract(tmp_path: Path) -> None:
    cfg = CielConfig()
    cfg.local_llm.embed_dims = 4
    app = create_app(cfg=cfg, db_path=tmp_path / "library.db", start_worker=False)
    store: SidecarDB = app.state.db
    _seed_item(store, "loc_talk", "spoken", "Postgres Talk", "Host")
    cid = store.replace_chunks(
        "loc_talk",
        [{"chunk_index": 0, "start_sec": 50, "end_sec": 85, "content": "MVCC snapshots avoid read locks."}],
    )[0]["id"]
    store.upsert_chunk_vectors([(cid, normalize_vector([0.0, 1.0, 0.0, 0.0]))])
    app.state.searcher = HybridSearcher(store, embedder=FakeEmbedder({"mvcc": [0.0, 1.0, 0.0, 0.0]}))

    client = TestClient(app)
    resp = client.post("/search", json={"query": "MVCC snapshots", "media_kind": "spoken", "top_k": 5})
    assert resp.status_code == 200
    body = resp.json()
    assert "retrieval_ms" in body
    assert len(body["results"]) == 1
    assert body["results"][0]["media_id"] == "loc_talk"
    assert body["results"][0]["start_sec"] == 50


def test_worker_persists_vectors_via_embed_hook(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    broker = EventBroker()
    cfg = CielConfig()
    cfg.local_llm.embed_dims = 4

    _seed_item(db, "loc_song", "music", "HONEY", "L'Arc~en~Ciel")
    db.enqueue_jobs(["loc_song"])

    async def fake_lyrics(_t: str, _a: str, _d: int) -> LyricsResult:
        return LyricsResult(synced_lrc="[00:05.00]Kawaita kaze", plain_lyrics=None)

    embedder = FakeEmbedder({"kaze": [1.0, 0.0, 0.0, 0.0]})

    async def embed_hook(inserted: list[dict]) -> None:
        vecs = await embedder.embed_texts([r["content"] for r in inserted])
        assert vecs is not None
        db.upsert_chunk_vectors([(r["id"], v) for r, v in zip(inserted, vecs, strict=True)])

    worker = IngestionWorker(
        db=db,
        broker=broker,
        cfg=cfg,
        lyrics_fetcher=fake_lyrics,
        embed_hook=embed_hook,
    )
    assert asyncio.run(worker.process_one()) is True

    with db.connect() as conn:
        cnt = conn.execute("SELECT COUNT(*) AS cnt FROM chunks_vec").fetchone()["cnt"]
        assert cnt == 1
