from __future__ import annotations

import re
import time
from dataclasses import dataclass
from typing import Any

from ciel_sidecar.db import SidecarDB

_WORD_RE = re.compile(r"[^\W_]+", re.UNICODE)


def build_fts_query(query: str) -> str:
    tokens = _WORD_RE.findall(query)
    if not tokens:
        return ""
    return " OR ".join(f'"{tok}"' for tok in tokens)


def make_snippet(content: str, max_len: int = 220) -> str:
    collapsed = " ".join(content.split())
    if len(collapsed) <= max_len:
        return collapsed
    if max_len <= 3:
        return collapsed[:max_len]
    return collapsed[: max_len - 3].rstrip() + "..."


@dataclass
class SearchHit:
    chunk_id: int
    media_id: str
    title: str
    artist: str
    start_sec: int
    end_sec: int
    snippet: str
    rrf_score: float
    bm25_rank: int
    vec_rank: int


def reciprocal_rank_fusion(
    bm25_rows: list[dict],
    vec_rows: list[dict],
    k: int = 60,
    top_k: int = 10,
) -> list[SearchHit]:
    merged: dict[int, dict[str, Any]] = {}

    for rank, row in enumerate(bm25_rows, start=1):
        cid = int(row["chunk_id"])
        entry = merged.setdefault(
            cid,
            {
                "row": row,
                "bm25_rank": 0,
                "vec_rank": 0,
                "score": 0.0,
            },
        )
        entry["bm25_rank"] = rank
        entry["score"] += 1.0 / (k + rank)

    for rank, row in enumerate(vec_rows, start=1):
        cid = int(row["chunk_id"])
        entry = merged.setdefault(
            cid,
            {
                "row": row,
                "bm25_rank": 0,
                "vec_rank": 0,
                "score": 0.0,
            },
        )
        entry["vec_rank"] = rank
        entry["score"] += 1.0 / (k + rank)

    def sort_key(item: tuple[int, dict[str, Any]]) -> tuple[float, int, int]:
        cid, data = item
        ranks = [r for r in (data["bm25_rank"], data["vec_rank"]) if r > 0]
        best_rank = min(ranks) if ranks else 10**9
        return (-float(data["score"]), best_rank, cid)

    ranked = sorted(merged.items(), key=sort_key)[: max(1, top_k)]
    hits: list[SearchHit] = []
    for cid, data in ranked:
        row = data["row"]
        hits.append(
            SearchHit(
                chunk_id=cid,
                media_id=str(row["media_id"]),
                title=str(row["title"]),
                artist=str(row.get("artist") or ""),
                start_sec=int(row.get("start_sec") or 0),
                end_sec=int(row.get("end_sec") or 0),
                snippet=make_snippet(str(row.get("content") or "")),
                rrf_score=round(float(data["score"]), 6),
                bm25_rank=int(data["bm25_rank"]),
                vec_rank=int(data["vec_rank"]),
            )
        )
    return hits


class HybridSearcher:
    def __init__(
        self,
        db: SidecarDB,
        embedder: Any | None = None,
        rrf_k: int = 60,
    ) -> None:
        self.db = db
        self.embedder = embedder
        self.rrf_k = rrf_k

    async def search(
        self,
        query: str,
        media_kind: str = "",
        top_k: int = 10,
        mode: str = "hybrid",
    ) -> tuple[int, list[SearchHit]]:
        t0 = time.perf_counter()
        candidate_limit = max(top_k * 3, 25)

        bm25_rows: list[dict] = []
        if mode != "vector":
            fts_q = build_fts_query(query)
            if fts_q:
                bm25_rows = self.db.bm25_search(
                    fts_q, media_kind=media_kind, limit=candidate_limit
                )

        vec_rows: list[dict] = []
        if mode != "bm25" and self.embedder is not None and query.strip():
            q_vec = await self.embedder.embed_query(query)
            if q_vec is not None and len(q_vec) == self.db.embed_dims:
                vec_rows = self.db.vector_search(
                    q_vec, media_kind=media_kind, limit=candidate_limit
                )

        hits = reciprocal_rank_fusion(
            bm25_rows, vec_rows, k=self.rrf_k, top_k=top_k
        )
        elapsed_ms = int((time.perf_counter() - t0) * 1000)
        return elapsed_ms, hits
