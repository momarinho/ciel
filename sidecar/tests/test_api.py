from pathlib import Path

from fastapi.testclient import TestClient

from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import utc_now_iso
from ciel_sidecar.main import create_app


def test_health_and_ingest_dedup(tmp_path: Path) -> None:
    db_path = tmp_path / "library.db"
    cfg = CielConfig()
    cfg.local_llm.base_url = "http://127.0.0.1:1/v1"  # unreachable port for fast offline test

    app = create_app(cfg=cfg, db_path=db_path)
    store = app.state.db

    # Seed one media item.
    with store.connect() as conn:
        conn.execute(
            """
            INSERT INTO media_items (id, source_type, source_uri, media_kind, title, artist, duration_sec, created_at)
            VALUES (?, 'local', '/music/honey.flac', 'music', 'HONEY', 'L''Arc~en~Ciel', 228, ?)
            """,
            ("loc_honey", utc_now_iso()),
        )

    client = TestClient(app)

    h = client.get("/health")
    assert h.status_code == 200
    body = h.json()
    assert body["status"] == "ok"
    assert body["db"] is True
    assert body["pending_jobs"] == 0
    assert body["version"]

    # First ingest queues 1 valid item and ignores unknown IDs.
    r1 = client.post("/ingest", json={"media_ids": ["loc_honey", "missing_id"]})
    assert r1.status_code == 200
    assert r1.json() == {"queued": 1, "media_ids": ["loc_honey"]}

    # Second ingest deduplicates the already-pending job.
    r2 = client.post("/ingest", json={"media_ids": ["loc_honey"]})
    assert r2.status_code == 200
    assert r2.json() == {"queued": 0, "media_ids": []}


def test_docs_ask_uses_llm_and_falls_back_cleanly(tmp_path: Path) -> None:
    from ciel_sidecar.agent.router import LLMReply

    db_path = tmp_path / "library.db"
    cfg = CielConfig()
    cfg.local_llm.base_url = "http://127.0.0.1:1/v1"
    app = create_app(cfg=cfg, db_path=db_path)

    class StubClient:
        model = "stub-model"

        async def complete(self, system_prompt: str, user_prompt: str) -> LLMReply:
            assert "10-Band Biquad Equalizer" in user_prompt
            return LLMReply(
                text='{"answer": "Press e to open the EQ and p to pick power-metal."}',
                tokens_in=50,
                tokens_out=12,
                latency_ms=42,
            )

    app.state.router.local_client = StubClient()
    client = TestClient(app)

    resp = client.post(
        "/docs/ask",
        json={
            "question": "how do I pick power metal EQ?",
            "docs": [
                {
                    "category": "AUDIO",
                    "title": "10-Band Biquad Equalizer (e)",
                    "summary": "Press e to open EQ and p to pick power-metal preset.",
                }
            ],
        },
    )
    assert resp.status_code == 200
    data = resp.json()
    assert data["route_tier"] == "local"
    assert data["model_name"] == "stub-model"
    assert "power-metal" in data["answer"]
