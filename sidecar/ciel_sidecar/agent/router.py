from __future__ import annotations

import logging
import time
from dataclasses import dataclass
from typing import Protocol

from openai import AsyncOpenAI, OpenAIError

from ciel_sidecar.agent.guardrails import parse_and_validate_action
from ciel_sidecar.agent.schemas import (
    AgentAction,
    AgentCommandResponse,
    Citation,
    QueueTracksAction,
    SeekToAction,
    SummarizeSegmentAction,
    TelemetryRecord,
)
from ciel_sidecar.config import CielConfig
from ciel_sidecar.db import SidecarDB
from ciel_sidecar.rag.search import HybridSearcher, SearchHit

logger = logging.getLogger(__name__)

_SYSTEM_PROMPT = """You are Ciel's terminal audio copilot.
Respond ONLY with a single valid JSON object matching one of these 3 schemas:
1. {"type": "queue_tracks", "media_ids": ["<id>"], "reason": "<short reason>"}
2. {"type": "seek_to", "media_id": "<id>", "timestamp_sec": <int>, "reason": "<short reason>"}
3. {"type": "summarize_segment", "media_id": "<id>", "start_sec": <int>, "end_sec": <int>, "summary": "<text>", "citations": [{"media_id": "<id>", "start_sec": <int>, "end_sec": <int>, "quote": "<short quote>"}]}

Hard rules:
- Use ONLY media_id values from the provided catalog or retrieved chunks.
- Keep all timestamps within [0, duration_sec].
- Do not include markdown fences or extra keys."""


@dataclass
class LLMReply:
    text: str
    tokens_in: int = 0
    tokens_out: int = 0
    latency_ms: int = 0


class ChatClient(Protocol):
    model: str

    async def complete(self, system_prompt: str, user_prompt: str) -> LLMReply: ...


class OpenAIChatClient:
    def __init__(
        self,
        *,
        base_url: str,
        api_key: str,
        model: str,
        timeout: float = 25.0,
    ) -> None:
        self.model = model
        self._client = AsyncOpenAI(
            base_url=base_url,
            api_key=api_key or "ollama",
            timeout=timeout,
        )

    async def complete(self, system_prompt: str, user_prompt: str) -> LLMReply:
        t0 = time.perf_counter()
        resp = await self._client.chat.completions.create(
            model=self.model,
            temperature=0.1,
            response_format={"type": "json_object"},
            messages=[
                {"role": "system", "content": system_prompt},
                {"role": "user", "content": user_prompt},
            ],
        )
        latency_ms = int((time.perf_counter() - t0) * 1000)
        text = (resp.choices[0].message.content or "").strip() if resp.choices else ""
        usage = resp.usage
        return LLMReply(
            text=text,
            tokens_in=int(usage.prompt_tokens or 0) if usage else 0,
            tokens_out=int(usage.completion_tokens or 0) if usage else 0,
            latency_ms=latency_ms,
        )

    async def aclose(self) -> None:
        await self._client.close()


class AgentRouter:
    def __init__(
        self,
        db: SidecarDB,
        searcher: HybridSearcher,
        cfg: CielConfig,
        local_client: ChatClient | None = None,
        cloud_client: ChatClient | None = None,
    ) -> None:
        self.db = db
        self.searcher = searcher
        self.cfg = cfg

        self._owned_clients: list[OpenAIChatClient] = []
        if local_client is not None:
            self.local_client: ChatClient = local_client
        else:
            c = OpenAIChatClient(
                base_url=cfg.local_llm.base_url,
                api_key=cfg.local_llm.api_key,
                model=cfg.local_llm.chat_model,
            )
            self._owned_clients.append(c)
            self.local_client = c

        if cloud_client is not None:
            self.cloud_client: ChatClient | None = cloud_client
        elif cfg.cloud_llm.is_configured:
            c = OpenAIChatClient(
                base_url=cfg.cloud_llm.base_url,
                api_key=cfg.cloud_llm.api_key,
                model=cfg.cloud_llm.chat_model,
            )
            self._owned_clients.append(c)
            self.cloud_client = c
        else:
            self.cloud_client = None

    async def aclose(self) -> None:
        for c in self._owned_clients:
            await c.aclose()

    def _build_user_prompt(
        self,
        prompt: str,
        current_media_id: str,
        hits: list[SearchHit],
        catalog: list[dict],
    ) -> str:
        lines = [f"User request: {prompt}"]
        if current_media_id:
            lines.append(f"Currently playing media_id: {current_media_id}")

        if hits:
            lines.append("\nRetrieved Hybrid RAG chunks:")
            dur_map = self.db.get_media_map([h.media_id for h in hits])
            for h in hits:
                dur = int(dur_map.get(h.media_id, {}).get("duration_sec") or 0)
                lines.append(
                    f"- media_id={h.media_id} title={h.title!r} duration_sec={dur} "
                    f"[{h.start_sec}s..{h.end_sec}s] rrf={h.rrf_score}: {h.snippet}"
                )

        if catalog:
            lines.append("\nCatalog sample (valid media_ids):")
            for item in catalog[:15]:
                lines.append(
                    f"- {item['id']} | {item['media_kind']} | {item['artist']} - {item['title']} "
                    f"(duration_sec={item['duration_sec']})"
                )
        return "\n".join(lines)

    def _record(
        self,
        *,
        prompt: str,
        route_tier: str,
        model_name: str,
        retrieval_ms: int,
        llm_ms: int,
        tokens_in: int,
        tokens_out: int,
        guardrail_ok: bool,
        repaired: bool,
        top_rrf_score: float,
    ) -> TelemetryRecord:
        self.db.log_telemetry(
            query=prompt,
            route_tier=route_tier,
            model_name=model_name,
            retrieval_ms=retrieval_ms,
            llm_ms=llm_ms,
            tokens_in=tokens_in,
            tokens_out=tokens_out,
            guardrail_ok=guardrail_ok,
            repaired=repaired,
            top_rrf_score=top_rrf_score,
        )
        return TelemetryRecord(
            route_tier=route_tier,  # type: ignore[arg-type]
            model_name=model_name,
            retrieval_ms=retrieval_ms,
            llm_ms=llm_ms,
            tokens_in=tokens_in,
            tokens_out=tokens_out,
            guardrail_ok=guardrail_ok,
            repaired=repaired,
            top_rrf_score=top_rrf_score,
        )

    def _deterministic_fallback(
        self, prompt: str, hits: list[SearchHit], catalog: list[dict]
    ) -> AgentAction | None:
        lower = prompt.lower()
        if hits:
            top = hits[0]
            if any(w in lower for w in ("jump", "seek", "when", "where", "timestamp")):
                return SeekToAction(
                    media_id=top.media_id,
                    timestamp_sec=top.start_sec,
                    reason="Fallback jump to top Hybrid RAG match",
                )
            return SummarizeSegmentAction(
                media_id=top.media_id,
                start_sec=top.start_sec,
                end_sec=max(top.start_sec, top.end_sec),
                summary=top.snippet,
                citations=[
                    Citation(
                        media_id=top.media_id,
                        start_sec=top.start_sec,
                        end_sec=max(top.start_sec, top.end_sec),
                        quote=top.snippet[:120],
                    )
                ],
            )
        if catalog:
            return QueueTracksAction(
                media_ids=[str(catalog[0]["id"])],
                reason="Fallback queue from local catalog",
            )
        return None

    async def run(self, prompt: str, current_media_id: str = "") -> AgentCommandResponse:
        retrieval_ms, hits = await self.searcher.search(prompt, top_k=6)
        top_rrf = hits[0].rrf_score if hits else 0.0
        catalog = self.db.list_media_catalog(limit=15)
        user_prompt = self._build_user_prompt(prompt, current_media_id, hits, catalog)

        total_llm_ms = 0
        total_in = 0
        total_out = 0
        repaired_attempted = False
        last_err = ""

        # 1. Local LLM pass
        local_raw = ""
        try:
            reply = await self.local_client.complete(_SYSTEM_PROMPT, user_prompt)
            total_llm_ms += reply.latency_ms
            total_in += reply.tokens_in
            total_out += reply.tokens_out
            local_raw = reply.text

            res = parse_and_validate_action(local_raw, self.db)
            if res.ok and res.action is not None:
                tel = self._record(
                    prompt=prompt,
                    route_tier="local",
                    model_name=self.local_client.model,
                    retrieval_ms=retrieval_ms,
                    llm_ms=total_llm_ms,
                    tokens_in=total_in,
                    tokens_out=total_out,
                    guardrail_ok=True,
                    repaired=False,
                    top_rrf_score=top_rrf,
                )
                return AgentCommandResponse(action=res.action, telemetry=tel)
            last_err = res.error_summary
        except (OpenAIError, OSError, ValueError) as exc:
            last_err = f"local llm error: {exc}"
            logger.warning("local LLM call failed: %s", exc)

        # 2. Targeted 1-shot repair pass on local LLM if it produced output
        if local_raw:
            repaired_attempted = True
            repair_prompt = (
                f"{user_prompt}\n\n"
                f"Your previous JSON failed validation: {last_err}\n"
                f"Previous output: {local_raw}\n"
                "Return a corrected JSON object using ONLY valid media_ids and in-bounds timestamps."
            )
            try:
                r_reply = await self.local_client.complete(_SYSTEM_PROMPT, repair_prompt)
                total_llm_ms += r_reply.latency_ms
                total_in += r_reply.tokens_in
                total_out += r_reply.tokens_out

                r_res = parse_and_validate_action(r_reply.text, self.db)
                if r_res.ok and r_res.action is not None:
                    tel = self._record(
                        prompt=prompt,
                        route_tier="local_repaired",
                        model_name=self.local_client.model,
                        retrieval_ms=retrieval_ms,
                        llm_ms=total_llm_ms,
                        tokens_in=total_in,
                        tokens_out=total_out,
                        guardrail_ok=True,
                        repaired=True,
                        top_rrf_score=top_rrf,
                    )
                    return AgentCommandResponse(action=r_res.action, telemetry=tel)
                last_err = r_res.error_summary
            except (OpenAIError, OSError, ValueError) as exc:
                last_err = f"local repair error: {exc}"

        # 3. Cloud escalation if configured
        if self.cloud_client is not None:
            try:
                c_reply = await self.cloud_client.complete(_SYSTEM_PROMPT, user_prompt)
                total_llm_ms += c_reply.latency_ms
                total_in += c_reply.tokens_in
                total_out += c_reply.tokens_out

                c_res = parse_and_validate_action(c_reply.text, self.db)
                if c_res.ok and c_res.action is not None:
                    tel = self._record(
                        prompt=prompt,
                        route_tier="cloud",
                        model_name=self.cloud_client.model,
                        retrieval_ms=retrieval_ms,
                        llm_ms=total_llm_ms,
                        tokens_in=total_in,
                        tokens_out=total_out,
                        guardrail_ok=True,
                        repaired=repaired_attempted,
                        top_rrf_score=top_rrf,
                    )
                    return AgentCommandResponse(action=c_res.action, telemetry=tel)
                last_err = c_res.error_summary
            except (OpenAIError, OSError, ValueError) as exc:
                last_err = f"cloud llm error: {exc}"

        # 4. Deterministic fallback if media exists
        fallback = self._deterministic_fallback(prompt, hits, catalog)
        tel = self._record(
            prompt=prompt,
            route_tier="fallback",
            model_name=self.local_client.model,
            retrieval_ms=retrieval_ms,
            llm_ms=total_llm_ms,
            tokens_in=total_in,
            tokens_out=total_out,
            guardrail_ok=False,
            repaired=repaired_attempted,
            top_rrf_score=top_rrf,
        )
        if fallback is None:
            raise RuntimeError(last_err or "no indexed media or reachable LLM")
        return AgentCommandResponse(
            action=fallback,
            telemetry=tel,
            error=last_err or "used deterministic RAG fallback",
        )
