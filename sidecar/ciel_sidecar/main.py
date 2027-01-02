from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from importlib.metadata import PackageNotFoundError
from importlib.metadata import version as package_version
from pathlib import Path

import httpx
from fastapi import FastAPI, HTTPException, Query
from fastapi.responses import StreamingResponse
from pydantic import BaseModel, Field

from ciel_sidecar.agent.router import AgentRouter
from ciel_sidecar.agent.schemas import AgentCommandRequest, AgentCommandResponse
from ciel_sidecar.config import CielConfig, default_db_path, load_config
from ciel_sidecar.db import SidecarDB
from ciel_sidecar.ingest.worker import IngestionWorker
from ciel_sidecar.rag.embeddings import EmbeddingClient
from ciel_sidecar.rag.search import HybridSearcher


class EventBroker:
    """In-memory async pub/sub fanning out SSE events to connected Go clients."""

    def __init__(self) -> None:
        self._subscribers: set[asyncio.Queue[str]] = set()

    def subscribe(self) -> asyncio.Queue[str]:
        q: asyncio.Queue[str] = asyncio.Queue(maxsize=128)
        self._subscribers.add(q)
        return q

    def unsubscribe(self, q: asyncio.Queue[str]) -> None:
        self._subscribers.discard(q)

    async def publish(self, event: str, payload: dict) -> None:
        frame = f"event: {event}\ndata: {json.dumps(payload)}\n\n"
        for q in list(self._subscribers):
            if q.full():
                try:
                    q.get_nowait()
                except asyncio.QueueEmpty:
                    pass
            try:
                q.put_nowait(frame)
            except asyncio.QueueFull:
                pass


class HealthResponse(BaseModel):
    status: str
    db: bool
    ollama: bool
    cloud_configured: bool
    pending_jobs: int
    version: str


def app_version() -> str:
    try:
        return package_version("ciel-sidecar")
    except PackageNotFoundError:
        return "dev"


class IngestRequest(BaseModel):
    media_ids: list[str] = Field(min_length=1)


class IngestResponse(BaseModel):
    queued: int
    media_ids: list[str]


class SearchRequest(BaseModel):
    query: str = Field(min_length=1)
    media_kind: str = ""
    top_k: int = Field(default=10, ge=1, le=50)


class SearchResultModel(BaseModel):
    media_id: str
    title: str
    artist: str
    start_sec: int
    end_sec: int
    snippet: str
    rrf_score: float
    bm25_rank: int
    vec_rank: int


class SearchResponseModel(BaseModel):
    retrieval_ms: int
    results: list[SearchResultModel]


class DocContextModel(BaseModel):
    category: str
    title: str
    summary: str


class DocsAskRequest(BaseModel):
    question: str = Field(min_length=1)
    docs: list[DocContextModel] = Field(default_factory=list)


class DocsAskResponse(BaseModel):
    answer: str
    route_tier: str
    model_name: str
    llm_ms: int


async def check_ollama_reachable(base_url: str) -> bool:
    # Convert ".../v1" -> ".../api/tags" or fall back to "/models"
    root = base_url.rstrip("/")
    url = f"{root}/models"
    try:
        async with httpx.AsyncClient(timeout=1.0) as client:
            resp = await client.get(url)
            return resp.status_code < 500
    except httpx.HTTPError:
        return False


def create_app(
    cfg: CielConfig | None = None,
    db_path: Path | None = None,
    start_worker: bool = True,
) -> FastAPI:
    settings = cfg or load_config()
    store = SidecarDB(db_path or default_db_path(), embed_dims=settings.local_llm.embed_dims)
    broker = EventBroker()
    embedder = EmbeddingClient(settings.local_llm)
    searcher = HybridSearcher(store, embedder)
    router = AgentRouter(store, searcher, settings)

    async def embed_hook(inserted: list[dict]) -> None:
        vecs = await embedder.embed_texts([str(r["content"]) for r in inserted])
        if vecs is not None and len(vecs) == len(inserted):
            store.upsert_chunk_vectors(
                [(int(r["id"]), v) for r, v in zip(inserted, vecs, strict=True)]
            )

    worker = IngestionWorker(store, broker, settings, embed_hook=embed_hook)

    @asynccontextmanager
    async def lifespan(_app: FastAPI) -> AsyncIterator[None]:
        if start_worker:
            worker.start()
        try:
            yield
        finally:
            if start_worker:
                await worker.stop()
            await router.aclose()
            await embedder.aclose()

    app = FastAPI(title="Ciel AI Sidecar", version=app_version(), lifespan=lifespan)
    app.state.config = settings
    app.state.db = store
    app.state.broker = broker
    app.state.embedder = embedder
    app.state.searcher = searcher
    app.state.router = router
    app.state.worker = worker

    @app.get("/health", response_model=HealthResponse)
    async def health() -> HealthResponse:
        db_ok = store.ping()
        ollama_ok = await check_ollama_reachable(settings.local_llm.base_url)
        return HealthResponse(
            status="ok" if db_ok else "degraded",
            db=db_ok,
            ollama=ollama_ok,
            cloud_configured=settings.cloud_llm.is_configured,
            pending_jobs=store.pending_job_count() if db_ok else 0,
            version=app_version(),
        )

    @app.post("/ingest", response_model=IngestResponse)
    async def ingest(req: IngestRequest) -> IngestResponse:
        queued_ids = store.enqueue_jobs(req.media_ids)
        pending = store.pending_job_count()
        for mid in queued_ids:
            await broker.publish(
                "ingest_progress",
                {"media_id": mid, "status": "pending", "stage": "queued", "pending": pending},
            )
        if queued_ids:
            worker.notify()
        return IngestResponse(queued=len(queued_ids), media_ids=queued_ids)

    @app.get("/events")
    async def events() -> StreamingResponse:
        q = broker.subscribe()

        async def stream() -> AsyncIterator[str]:
            try:
                yield ": connected\n\n"
                while True:
                    try:
                        frame = await asyncio.wait_for(q.get(), timeout=15.0)
                        yield frame
                    except TimeoutError:
                        yield ": ping\n\n"
            finally:
                broker.unsubscribe(q)

        return StreamingResponse(
            stream(),
            media_type="text/event-stream",
            headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
        )

    @app.get("/chunks/{media_id}")
    async def chunks(media_id: str) -> dict:
        return {"media_id": media_id, "chunks": store.get_chunks(media_id)}

    @app.get("/telemetry/recent")
    async def telemetry_recent(limit: int = Query(default=10, ge=1, le=100)) -> dict:
        return {"logs": store.recent_telemetry(limit=limit)}

    @app.post("/search", response_model=SearchResponseModel)
    async def search(req: SearchRequest) -> SearchResponseModel:
        retrieval_ms, hits = await app.state.searcher.search(
            query=req.query,
            media_kind=req.media_kind,
            top_k=req.top_k,
        )
        return SearchResponseModel(
            retrieval_ms=retrieval_ms,
            results=[
                SearchResultModel(
                    media_id=h.media_id,
                    title=h.title,
                    artist=h.artist,
                    start_sec=h.start_sec,
                    end_sec=h.end_sec,
                    snippet=h.snippet,
                    rrf_score=h.rrf_score,
                    bm25_rank=h.bm25_rank,
                    vec_rank=h.vec_rank,
                )
                for h in hits
            ],
        )

    @app.post("/agent/command", response_model=AgentCommandResponse)
    async def agent_command(req: AgentCommandRequest) -> AgentCommandResponse:
        try:
            return await app.state.router.run(req.prompt, req.current_media_id)
        except RuntimeError as exc:
            raise HTTPException(status_code=503, detail=str(exc)) from exc

    @app.post("/docs/ask", response_model=DocsAskResponse)
    async def docs_ask(req: DocsAskRequest) -> DocsAskResponse:
        import time as _time

        from openai import OpenAIError

        context_blocks = [
            f"[{d.category}] {d.title}\n{d.summary}"
            for d in req.docs[:6]
        ]
        context_text = "\n\n".join(context_blocks) if context_blocks else "(no matching doc sections provided)"
        system_prompt = (
            "You are Ciel's built-in documentation assistant. "
            "Answer the user's question concisely in the SAME language the user wrote (Portuguese or English). "
            "Use ONLY facts from the provided Ciel documentation context below — include exact shortcuts, "
            "CLI flags, or config keys when relevant. Never invent features that are not in the context. "
            'Respond ONLY with a valid JSON object: {"answer": "<clear concise answer>"}.'
        )
        user_prompt = f"Question: {req.question}\n\nDocumentation context:\n{context_text}"

        router = app.state.router
        attempts: list[tuple[str, object]] = [("local", router.local_client)]
        if router.cloud_client is not None:
            attempts.append(("cloud", router.cloud_client))

        last_err = "no reachable LLM"
        for tier, client in attempts:
            t0 = _time.perf_counter()
            try:
                reply = await client.complete(system_prompt, user_prompt)
                llm_ms = int((_time.perf_counter() - t0) * 1000)
                raw = (reply.text or "").strip()
                answer = ""
                try:
                    parsed = json.loads(raw)
                    if isinstance(parsed, dict) and isinstance(parsed.get("answer"), str):
                        answer = parsed["answer"].strip()
                except json.JSONDecodeError:
                    answer = raw
                if answer:
                    return DocsAskResponse(
                        answer=answer,
                        route_tier=tier,
                        model_name=getattr(client, "model", ""),
                        llm_ms=reply.latency_ms or llm_ms,
                    )
            except (OpenAIError, OSError, ValueError) as exc:
                last_err = f"{tier} llm error: {exc}"
        raise HTTPException(status_code=503, detail=last_err)

    return app


app = create_app()
