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
