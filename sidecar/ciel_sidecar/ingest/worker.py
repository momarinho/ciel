from __future__ import annotations

import asyncio
import logging
from collections.abc import Awaitable, Callable
from contextlib import suppress
from typing import Any

logger = logging.getLogger(__name__)

from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB
from ciel_sidecar.ingest.chunker import (
    TextChunk,
    TimedSegment,
    chunk_lyrics,
    chunk_transcript,
    parse_lrc,
)
from ciel_sidecar.ingest.lyrics import LyricsResult, fetch_lyrics
from ciel_sidecar.ingest.transcripts import extract_spoken_segments

LyricsFetcher = Callable[[str, str, int], Awaitable[LyricsResult | None]]
SpokenExtractor = Callable[
    [str, str, str, str, Callable[[str], Awaitable[None]] | None],
    Awaitable[list[TimedSegment]],
]
EmbedHook = Callable[[list[dict]], Awaitable[None]]


class IngestionWorker:
    def __init__(
        self,
        db: SidecarDB,
        broker: Any,
        cfg: CielConfig,
        poll_interval: float = 0.5,
        lyrics_fetcher: LyricsFetcher | None = None,
        spoken_extractor: SpokenExtractor | None = None,
        embed_hook: EmbedHook | None = None,
    ) -> None:
        self.db = db
        self.broker = broker
        self.cfg = cfg
        self.poll_interval = poll_interval
        self._lyrics_fetcher = lyrics_fetcher or fetch_lyrics
        self._spoken_extractor = spoken_extractor or extract_spoken_segments
        self._embed_hook = embed_hook

        self._wake = asyncio.Event()
        self._stop = asyncio.Event()
        self._task: asyncio.Task[None] | None = None

    def start(self) -> None:
        if self._task is not None and not self._task.done():
            return
        self.db.reset_stale_running_jobs()
        self._stop.clear()
        self._task = asyncio.create_task(self._run_loop())

    async def stop(self) -> None:
        self._stop.set()
        self._wake.set()
        if self._task is not None:
            self._task.cancel()
            with suppress(asyncio.CancelledError):
                await self._task
            self._task = None

    def notify(self) -> None:
        self._wake.set()

    async def _publish(
        self, media_id: str, status: str, stage: str, error: str | None = None
    ) -> None:
        payload: dict[str, Any] = {
            "media_id": media_id,
            "status": status,
            "stage": stage,
            "pending": self.db.pending_job_count(),
        }
        if error:
            payload["error"] = error
        await self.broker.publish("ingest_progress", payload)

    async def _run_loop(self) -> None:
        while not self._stop.is_set():
            try:
                processed = await self.process_one()
                if processed:
                    continue
            except Exception:
                logger.exception("ingestion worker loop iteration failed")

            self._wake.clear()
            with suppress(TimeoutError):
                await asyncio.wait_for(self._wake.wait(), timeout=self.poll_interval)

    async def process_one(self) -> bool:
        job = self.db.claim_next_job()
        if not job:
            return False

        job_id = int(job["job_id"])
        media_id = str(job["media_id"])
        media_kind = str(job["media_kind"])
        duration_sec = int(job["duration_sec"] or 0)
        title = str(job["title"] or "")
        artist = str(job["artist"] or "")

        try:
            await self._publish(media_id, "running", "starting")

            is_spoken = media_kind == "spoken" or (
                media_kind == "unknown" and duration_sec >= 1200
            )

            chunks: list[TextChunk]
            if is_spoken:
                async def on_stage(stage_name: str) -> None:
                    self.db.update_job_stage(job_id, stage_name)
                    await self._publish(media_id, "running", stage_name)

                segments = await self._spoken_extractor(
                    str(job["source_type"]),
                    str(job["source_uri"]),
                    self.cfg.sidecar.whisper_model,
                    self.cfg.youtube.cookies_from,
                    on_stage,
                )
                if not segments:
                    raise RuntimeError("no transcript segments extracted")

                self.db.update_job_stage(job_id, "chunking")
                await self._publish(media_id, "running", "chunking")
                chunks = chunk_transcript(segments)
            else:
                self.db.update_job_stage(job_id, "lyrics")
                await self._publish(media_id, "running", "lyrics")
                res = await self._lyrics_fetcher(title, artist, duration_sec)

                self.db.update_job_stage(job_id, "chunking")
                await self._publish(media_id, "running", "chunking")
                if res and res.synced_lrc:
                    segs = parse_lrc(res.synced_lrc)
                    chunks = chunk_lyrics(
                        segs, plain_text=res.plain_lyrics or "", duration_sec=duration_sec
                    )
                elif res and res.plain_lyrics:
                    chunks = chunk_lyrics(
                        [], plain_text=res.plain_lyrics, duration_sec=duration_sec
                    )
                else:
                    fallback = f"{artist} - {title}".strip(" -") or media_id
                    chunks = [
                        TextChunk(
                            chunk_index=0,
                            start_sec=0,
                            end_sec=max(0, duration_sec),
                            content=fallback,
                        )
                    ]

            rows = [
                {
                    "chunk_index": c.chunk_index,
                    "start_sec": c.start_sec,
                    "end_sec": c.end_sec,
                    "content": c.content,
                }
                for c in chunks
            ]
            inserted = self.db.replace_chunks(media_id, rows)

            if self._embed_hook is not None and inserted:
                self.db.update_job_stage(job_id, "embedding")
                await self._publish(media_id, "running", "embedding")
                with suppress(Exception):
                    await self._embed_hook(inserted)

            self.db.complete_job(job_id, media_id)
            await self._publish(media_id, "done", "done")
            return True
        except Exception as exc:  # noqa: BLE001
            err = str(exc) or exc.__class__.__name__
            self.db.fail_job(job_id, err)
            await self._publish(media_id, "failed", "failed", error=err)
            return True
