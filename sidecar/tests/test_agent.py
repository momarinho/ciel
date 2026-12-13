from __future__ import annotations

import asyncio
import json
from pathlib import Path

from fastapi.testclient import TestClient

from ciel_sidecar.agent.guardrails import parse_and_validate_action
from ciel_sidecar.agent.router import AgentRouter, LLMReply
from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB, utc_now_iso
from ciel_sidecar.main import create_app
from ciel_sidecar.rag.search import HybridSearcher


class ScriptedChatClient:
    def __init__(self, model: str, replies: list[LLMReply | Exception]) -> None:
        self.model = model
        self._replies = list(replies)
        self.calls: list[str] = []

    async def complete(self, _system_prompt: str, user_prompt: str) -> LLMReply:
        self.calls.append(user_prompt)
        if not self._replies:
            raise RuntimeError("no scripted replies left")
        nxt = self._replies.pop(0)
        if isinstance(nxt, Exception):
            raise nxt
        return nxt


def _seed_talk(db: SidecarDB, media_id: str = "yt_wal", duration_sec: int = 300) -> None:
    with db.connect() as conn:
        conn.execute(
            """
            INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, created_at)
            VALUES (?, 'youtube', ?, 'spoken', 'SQLite WAL Deep Dive', 'Systems', ?, ?)
            """,
            (media_id, f"https://youtu.be/{media_id}", duration_sec, utc_now_iso()),
        )
    db.replace_chunks(
        media_id,
        [
            {
                "chunk_index": 0,
                "start_sec": 45,
                "end_sec": 80,
                "content": "WAL mode allows concurrent readers while a writer commits.",
            }
        ],
    )


def test_guardrails_accept_valid_actions_and_reject_hallucinations(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_talk(db, "yt_wal", duration_sec=300)

    # Valid seek_to
    ok_seek = parse_and_validate_action(
        '{"type": "seek_to", "media_id": "yt_wal", "timestamp_sec": 45, "reason": "WAL"}',
        db,
    )
    assert ok_seek.ok and ok_seek.action is not None

    # Valid summarize_segment wrapped in markdown fence
    ok_sum = parse_and_validate_action(
        """```json
        {"type": "summarize_segment", "media_id": "yt_wal", "start_sec": 45, "end_sec": 80,
         "summary": "Explains WAL concurrency.", "citations": [{"media_id": "yt_wal", "start_sec": 45, "end_sec": 80, "quote": "concurrent readers"}]}
        ```""",
        db,
    )
    assert ok_sum.ok

    # Reject unknown media_id
    bad_id = parse_and_validate_action(
        '{"type": "queue_tracks", "media_ids": ["hallucinated_id"]}',
        db,
    )
    assert not bad_id.ok
    assert any("unknown media_id" in e for e in bad_id.errors)

    # Reject out-of-bounds timestamp
    bad_ts = parse_and_validate_action(
        '{"type": "seek_to", "media_id": "yt_wal", "timestamp_sec": 999}',
        db,
    )
    assert not bad_ts.ok
    assert any("exceeds duration_sec" in e for e in bad_ts.errors)

    # Reject inverted segment bounds
    bad_range = parse_and_validate_action(
        '{"type": "summarize_segment", "media_id": "yt_wal", "start_sec": 100, "end_sec": 50, "summary": "bad"}',
        db,
    )
    assert not bad_range.ok

    # Reject extra keys
    bad_extra = parse_and_validate_action(
        '{"type": "seek_to", "media_id": "yt_wal", "timestamp_sec": 10, "extra": 1}',
        db,
    )
    assert not bad_extra.ok


def test_router_local_pass_and_telemetry_logging(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_talk(db, "yt_wal", duration_sec=300)
    searcher = HybridSearcher(db, embedder=None)
    local = ScriptedChatClient(
        "qwen2.5:3b",
        [
            LLMReply(
                text=json.dumps({"type": "seek_to", "media_id": "yt_wal", "timestamp_sec": 45, "reason": "WAL"}),
                tokens_in=120,
                tokens_out=25,
                latency_ms=42,
            )
        ],
    )
    router = AgentRouter(db, searcher, CielConfig(), local_client=local)
    resp = asyncio.run(router.run("jump to WAL concurrency"))
    assert resp.action.type == "seek_to"
    assert resp.telemetry.route_tier == "local"
    assert resp.telemetry.guardrail_ok is True
    assert resp.telemetry.repaired is False

    logs = db.recent_telemetry(limit=5)
    assert len(logs) == 1
    assert logs[0]["route_tier"] == "local"
    assert logs[0]["tokens_in"] == 120


def test_router_repair_loop_fixes_hallucinated_id(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_talk(db, "yt_wal", duration_sec=300)
    searcher = HybridSearcher(db, embedder=None)
    local = ScriptedChatClient(
        "qwen2.5:3b",
        [
            LLMReply(text='{"type": "seek_to", "media_id": "fake_id", "timestamp_sec": 45}', tokens_in=100, tokens_out=20, latency_ms=30),
            LLMReply(text='{"type": "seek_to", "media_id": "yt_wal", "timestamp_sec": 45}', tokens_in=140, tokens_out=22, latency_ms=35),
        ],
    )
    router = AgentRouter(db, searcher, CielConfig(), local_client=local)
    resp = asyncio.run(router.run("jump to WAL"))
    assert resp.telemetry.route_tier == "local_repaired"
    assert resp.telemetry.repaired is True
    assert resp.telemetry.guardrail_ok is True
    assert len(local.calls) == 2
    assert "unknown media_id" in local.calls[1]


def test_router_escalates_to_cloud_after_local_failure(tmp_path: Path) -> None:
    db = SidecarDB(tmp_path / "library.db", embed_dims=4)
    _seed_talk(db, "yt_wal", duration_sec=300)
    searcher = HybridSearcher(db, embedder=None)
    local = ScriptedChatClient(
        "qwen2.5:3b",
        [
            LLMReply(text='{"type": "seek_to", "media_id": "bad1", "timestamp_sec": 10}'),
            LLMReply(text='{"type": "seek_to", "media_id": "bad2", "timestamp_sec": 10}'),
        ],
    )
    cloud = ScriptedChatClient(
        "gpt-4o-mini",
        [
            LLMReply(text='{"type": "queue_tracks", "media_ids": ["yt_wal"], "reason": "relevant"}', tokens_in=200, tokens_out=30, latency_ms=150),
        ],
    )
    router = AgentRouter(db, searcher, CielConfig(), local_client=local, cloud_client=cloud)
    resp = asyncio.run(router.run("queue sqlite talk"))
    assert resp.action.type == "queue_tracks"
    assert resp.telemetry.route_tier == "cloud"
    assert resp.telemetry.model_name == "gpt-4o-mini"
    assert resp.telemetry.guardrail_ok is True


def test_router_offline_fallback_and_endpoint_contract(tmp_path: Path) -> None:
    cfg = CielConfig()
    cfg.local_llm.embed_dims = 4
    app = create_app(cfg=cfg, db_path=tmp_path / "library.db", start_worker=False)
    store: SidecarDB = app.state.db
    _seed_talk(store, "yt_wal", duration_sec=300)

    offline_local = ScriptedChatClient("qwen2.5:3b", [OSError("connection refused")])
    app.state.router = AgentRouter(
        store,
        HybridSearcher(store, embedder=None),
        cfg,
        local_client=offline_local,
    )

    client = TestClient(app)
    resp = client.post("/agent/command", json={"prompt": "jump to WAL", "current_media_id": "yt_wal"})
    assert resp.status_code == 200
    body = resp.json()
    assert body["action"]["type"] == "seek_to"
    assert body["action"]["media_id"] == "yt_wal"
    assert body["telemetry"]["route_tier"] == "fallback"
    assert body["telemetry"]["guardrail_ok"] is False

    tel = client.get("/telemetry/recent?limit=5")
    assert tel.status_code == 200
    assert len(tel.json()["logs"]) == 1
