from __future__ import annotations

import asyncio
import json
from pathlib import Path

from ciel_sidecar.db import SidecarDB, utc_now_iso
from ciel_sidecar.rag.embeddings import normalize_vector
from ciel_sidecar.rag.search import HybridSearcher

FIXTURE_PATH = Path(__file__).parent / "fixtures" / "corpus.json"


class FixtureEmbedder:
    def __init__(self, query_vecs: dict[str, list[float]]) -> None:
        self.query_vecs = query_vecs

    async def embed_query(self, query: str) -> list[float] | None:
        vec = self.query_vecs.get(query)
        return normalize_vector(vec) if vec else None


def _seed_corpus(db: SidecarDB, corpus: dict) -> None:
    now = utc_now_iso()
    with db.connect() as conn:
        for m in corpus["media_items"]:
            conn.execute(
                """
                INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, indexed_at, created_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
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
                    now,
                ),
            )

    by_media: dict[str, list[dict]] = {}
    for ch in corpus["chunks"]:
        by_media.setdefault(ch["media_id"], []).append(ch)

    vectors: list[tuple[int, list[float]]] = []
    for media_id, rows in by_media.items():
        inserted = db.replace_chunks(media_id, rows)
        for ins, raw in zip(inserted, rows, strict=True):
            vectors.append((int(ins["id"]), normalize_vector(raw["vec"])))
    db.upsert_chunk_vectors(vectors)


def _evaluate_mode(
    searcher: HybridSearcher, queries: list[dict], mode: str
) -> tuple[float, float, float]:
    recalls: list[float] = []
    mrrs: list[float] = []
    top1_ts_hits = 0

    async def run_all() -> None:
        nonlocal top1_ts_hits
        for q in queries:
            _ms, hits = await searcher.search(
                q["query"], media_kind=q["media_kind"], top_k=5, mode=mode
            )
            rank = 0
            for idx, h in enumerate(hits, start=1):
                if (
                    h.media_id == q["expected_media_id"]
                    and h.start_sec == q["expected_start_sec"]
                ):
                    rank = idx
                    break
            recalls.append(1.0 if rank > 0 else 0.0)
            mrrs.append(1.0 / rank if rank > 0 else 0.0)
            if rank == 1:
                top1_ts_hits += 1

    asyncio.run(run_all())
    n = len(queries)
    return sum(recalls) / n, sum(mrrs) / n, top1_ts_hits / n


def test_retrieval_eval_bm25_vs_vector_vs_hybrid_rrf(tmp_path: Path) -> None:
    corpus = json.loads(FIXTURE_PATH.read_text(encoding="utf-8"))
    db = SidecarDB(tmp_path / "eval.db", embed_dims=8)
    _seed_corpus(db, corpus)

    qvecs = {q["query"]: q["query_vec"] for q in corpus["queries"]}
    searcher = HybridSearcher(db, embedder=FixtureEmbedder(qvecs))
    queries = corpus["queries"]

    bm25_r5, bm25_mrr, _ = _evaluate_mode(searcher, queries, "bm25")
    vec_r5, vec_mrr, _ = _evaluate_mode(searcher, queries, "vector")
    hyb_r5, hyb_mrr, hyb_ts1 = _evaluate_mode(searcher, queries, "hybrid")

    print(
        f"\n[EVAL RETRIEVAL] BM25(R@5={bm25_r5:.3f}, MRR={bm25_mrr:.3f}) | "
        f"Vector(R@5={vec_r5:.3f}, MRR={vec_mrr:.3f}) | "
        f"Hybrid RRF(R@5={hyb_r5:.3f}, MRR={hyb_mrr:.3f}, Top1-TS={hyb_ts1:.3f})"
    )

    assert hyb_r5 >= 0.90
    assert hyb_r5 >= bm25_r5
    assert hyb_r5 >= vec_r5
    assert hyb_mrr >= 0.80
    assert hyb_mrr >= bm25_mrr
    assert hyb_ts1 >= 0.85
