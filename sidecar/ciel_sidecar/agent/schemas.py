from __future__ import annotations

from typing import Annotated, Literal

from pydantic import BaseModel, ConfigDict, Field, TypeAdapter


class QueueTracksAction(BaseModel):
    model_config = ConfigDict(extra="forbid")

    type: Literal["queue_tracks"] = "queue_tracks"
    media_ids: list[str] = Field(min_length=1, max_length=20)
    reason: str = ""


class SeekToAction(BaseModel):
    model_config = ConfigDict(extra="forbid")

    type: Literal["seek_to"] = "seek_to"
    media_id: str = Field(min_length=1)
    timestamp_sec: int = Field(ge=0)
    reason: str = ""


class Citation(BaseModel):
    model_config = ConfigDict(extra="forbid")

    media_id: str = Field(min_length=1)
    start_sec: int = Field(ge=0)
    end_sec: int = Field(ge=0)
    quote: str = ""


class SummarizeSegmentAction(BaseModel):
    model_config = ConfigDict(extra="forbid")

    type: Literal["summarize_segment"] = "summarize_segment"
    media_id: str = Field(min_length=1)
    start_sec: int = Field(ge=0)
    end_sec: int = Field(ge=0)
    summary: str = Field(min_length=1)
    citations: list[Citation] = Field(default_factory=list)


AgentAction = Annotated[
    QueueTracksAction | SeekToAction | SummarizeSegmentAction,
    Field(discriminator="type"),
]
ActionAdapter = TypeAdapter(AgentAction)


class TelemetryRecord(BaseModel):
    route_tier: Literal["local", "local_repaired", "cloud", "fallback"]
    model_name: str
    retrieval_ms: int = Field(ge=0)
    llm_ms: int = Field(ge=0)
    tokens_in: int = Field(default=0, ge=0)
    tokens_out: int = Field(default=0, ge=0)
    guardrail_ok: bool
    repaired: bool = False
    top_rrf_score: float = 0.0


class AgentCommandRequest(BaseModel):
    prompt: str = Field(min_length=1)
    current_media_id: str = ""


class AgentCommandResponse(BaseModel):
    action: AgentAction
    telemetry: TelemetryRecord
    error: str | None = None
