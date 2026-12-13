from __future__ import annotations

import asyncio
import json
from pathlib import Path

from ciel_sidecar.agent.guardrails import validate_action_against_db
from ciel_sidecar.agent.router import AgentRouter, LLMReply
from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB, utc_now_iso
from ciel_sidecar.rag.search import HybridSearcher

FIXTURE_PATH = Path(__file__).parent / "fixtures" / "corpus.json"


class ScriptedLLM:
    def __init__(self, model: str, replies: list[LLMReply | Exception]) -> None:
        self.model = model
        self._replies = list(replies)

    async def complete(self, _system_prompt: str, _user_prompt: str) -> LLMReply:
        nxt = self._replies.pop(0)
        if isinstance(nxt, Exception):
            raise nxt
        return nxt


def _seed(db: SidecarDB, corpus: dict) -> None:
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
    by_media: dict[str, list[dict]] = {}
    for ch in corpus["chunks"]:
        by_media.setdefault(ch["media_id"], []).append(ch)
    for mid, rows in by_media.items():
        db.replace_chunks(mid, rows)


def test_agent_tools_and_repair_eval(tmp_path: Path) -> None:
    corpus = json.loads(FIXTURE_PATH.read_text(encoding="utf-8"))
    db = SidecarDB(tmp_path / "eval.db", embed_dims=8)
    _seed(db, corpus)
    searcher = HybridSearcher(db, embedder=None)

    scenarios: list[tuple[str, ScriptedLLM, ScriptedLLM | None, str]] = [
        (
            "queue upbeat jazz",
            ScriptedLLM("qwen2.5:3b", [LLMReply('{"type":"queue_tracks","media_ids":["loc_tank"]}')]),
            None,
            "local",
        ),
        (
            "jump to WAL checkpointing",
            ScriptedLLM("qwen2.5:3b", [LLMReply('{"type":"seek_to","media_id":"yt_sqlite_wal","timestamp_sec":320}')]),
            None,
            "local",
        ),
        (
            "summarize RRF segment",
            ScriptedLLM("qwen2.5:3b", [LLMReply('{"type":"summarize_segment","media_id":"rss_rag_evals","start_sec":90,"end_sec":130,"summary":"Combines BM25 and vector."}')]),
            None,
            "local",
        ),
        (
            "jump to MVCC",
            ScriptedLLM(
                "qwen2.5:3b",
                [
                    LLMReply('{"type":"seek_to","media_id":"wrong_id","timestamp_sec":120}'),
                    LLMReply('{"type":"seek_to","media_id":"yt_pg_mvcc","timestamp_sec":120}'),
                ],
            ),
            None,
            "local_repaired",
        ),
        (
            "seek to HONEY chorus",
            ScriptedLLM(
                "qwen2.5:3b",
                [
                    LLMReply('{"type":"seek_to","media_id":"loc_honey","timestamp_sec":9999}'),
                    LLMReply('{"type":"seek_to","media_id":"loc_honey","timestamp_sec":64}'),
                ],
            ),
            None,
            "local_repaired",
        ),
        (
            "queue Driver's High",
            ScriptedLLM(
                "qwen2.5:3b",
                [
                    LLMReply("not json"),
                    LLMReply('{"type":"queue_tracks","media_ids":["loc_drivers_high"]}'),
                ],
            ),
            None,
            "local_repaired",
        ),
        (
            "summarize guardrails",
            ScriptedLLM(
                "qwen2.5:3b",
                [
                    LLMReply('{"type":"seek_to","media_id":"bad1","timestamp_sec":1}'),
                    LLMReply('{"type":"seek_to","media_id":"bad2","timestamp_sec":1}'),
                ],
            ),
            ScriptedLLM("gpt-4o-mini", [LLMReply('{"type":"summarize_segment","media_id":"rss_rag_evals","start_sec":410,"end_sec":450,"summary":"Guardrails validate IDs and timestamps."}')]),
            "cloud",
        ),
        (
            "jump to autovacuum",
            ScriptedLLM("qwen2.5:3b", [OSError("ollama offline")]),
            ScriptedLLM("gpt-4o-mini", [LLMReply('{"type":"seek_to","media_id":"yt_pg_mvcc","timestamp_sec":600}')]),
            "cloud",
        ),
        (
            "when does WAL prevent blocking",
            ScriptedLLM("qwen2.5:3b", [OSError("ollama offline")]),
            None,
            "fallback",
        ),
        (
            "explain reciprocal rank fusion",
            ScriptedLLM("qwen2.5:3b", [OSError("ollama offline")]),
            None,
            "fallback",
        ),
    ]

    schema_ok = 0
    grounded_ok = 0
    tier_ok = 0

    async def run_scenarios() -> None:
        nonlocal schema_ok, grounded_ok, tier_ok
        for prompt, local, cloud, expected_tier in scenarios:
            router = AgentRouter(db, searcher, CielConfig(), local_client=local, cloud_client=cloud)
            resp = await router.run(prompt)
            schema_ok += 1
            if validate_action_against_db(resp.action, db).ok:
                grounded_ok += 1
            if resp.telemetry.route_tier == expected_tier:
                tier_ok += 1

    asyncio.run(run_scenarios())
    logs = db.recent_telemetry(limit=20)

    print(
        f"\n[EVAL AGENT TOOLS] Schema={schema_ok}/{len(scenarios)} | "
        f"DB-Grounded={grounded_ok}/{len(scenarios)} | "
        f"Expected-Tier={tier_ok}/{len(scenarios)}"
    )

    assert schema_ok == len(scenarios)
    assert grounded_ok == len(scenarios)
    assert tier_ok == len(scenarios)
    assert len(logs) == len(scenarios)
